// Command imserver 是 IM 服务端的唯一可执行文件。
//
// 通过 --roles 决定运行哪些角色（见 docs/PLAN.md §2.4）：
//
//	imserver --config=config.json --roles=all          # 单机：全部角色
//	imserver --config=config.json --roles=gateway      # K8s：仅网关
//	imserver --config=config.json --roles=push,webhook # K8s：多个角色合并
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/store/migrate"
	"github.com/xiaofeng/im/server/pkg/logx"
	"github.com/xiaofeng/im/server/pkg/metrics"
	"github.com/xiaofeng/im/server/pkg/tracing"
	"github.com/xiaofeng/im/server/pkg/version"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "imserver: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath  = flag.String("config", "", "配置文件路径（JSON）；为空时使用默认值 + 环境变量")
		rolesSpec   = flag.String("roles", "all", "运行的角色，逗号分隔；可选 all、logic、push、webhook、api、gateway、janitor")
		printConfig = flag.Bool("print-config", false, "打印最终生效的配置后退出（用于排查）")
		showVersion = flag.Bool("version", false, "打印版本信息后退出")
		migrateCmd  = flag.String("migrate", "", "执行数据库迁移后退出：up / down / status / version")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Info())
		return nil
	}

	// 先建一个临时 logger 用于启动阶段的报错；正式 logger 依赖配置内容。
	startupLog := logx.Default()

	// SIGINT / SIGTERM 触发优雅退出；第二次信号强制退出。
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		stop() // 恢复默认信号处理，第二次 Ctrl+C 直接终止进程
	}()

	store, err := config.LoadStore(*configPath, startupLog)
	if err != nil {
		return err
	}
	defer store.Close()
	cfg := store.Get()

	if *printConfig {
		// 注意：会打印 DSN、密码等敏感字段，仅用于本地排查。
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(cfg)
	}

	if *migrateCmd != "" {
		return runMigrate(cfg.MySQL.DSN, *migrateCmd, os.Stdout)
	}

	log, err := logx.New(logx.Options{
		Level:  logx.Level(cfg.Log.Level),
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
		Source: cfg.Log.Source,
	})
	if err != nil {
		return err
	}
	logx.SetDefault(log)

	// 配置热更新：文件变化且通过校验后，各角色订阅的 OnChange 收到通知。
	// 目前只记录日志；具体字段的热应用从 P2-5（多端数量）开始接入。
	if *configPath != "" {
		store.OnChange(func(_, next *config.Config) {
			log.Info("配置已热更新", "path", *configPath)
		})
		go func() {
			if err := store.Watch(ctx); err != nil {
				log.Error("配置监听退出", "err", err)
			}
		}()
	}

	// 指标：Prometheus 拉取 /metrics。
	metricsShutdown := startMetrics(cfg, log)
	defer metricsShutdown()

	// 可选本地性能剖析端点：仅当显式设置 IM_PPROF_ADDR（建议 127.0.0.1:端口）时开启，便于压测调优采集 pprof。
	if pprofAddr := strings.TrimSpace(os.Getenv("IM_PPROF_ADDR")); pprofAddr != "" {
		pprofMux := http.NewServeMux()
		pprofMux.HandleFunc("/debug/pprof/", pprof.Index)
		pprofMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		pprofMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		pprofMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		pprofMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		pprofSrv := &http.Server{Addr: pprofAddr, Handler: pprofMux, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := pprofSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Warn("pprof 调试监听退出", "err", err)
			}
		}()
		defer func() {
			sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = pprofSrv.Shutdown(sctx)
			scancel()
		}()
	}

	// 链路追踪：OTLP 导出到 Jaeger/Tempo；未启用时为 noop。
	traceCfg := cfg.Observability.Tracing
	traceShutdown, err := tracing.Init(ctx, tracing.Config{
		Enabled:     traceCfg.Enabled,
		ServiceName: cfg.Server.Name,
		Endpoint:    traceCfg.Endpoint,
		Insecure:    traceCfg.Insecure,
		Ratio:       traceCfg.Ratio,
	})
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = traceShutdown(shutdownCtx)
	}()

	// 预先加载 JWT 密钥：密钥缺失或公私钥不匹配要在启动期失败，
	// 而不是等第一个客户端连上来才发现所有鉴权都失败。
	jwtKeys, err := auth.New(auth.FromConfig(cfg.JWT))
	if err != nil {
		return err
	}

	roleNames, err := app.ParseRoles(*rolesSpec)
	if err != nil {
		return err
	}

	deps := app.Deps{
		Cfg:         cfg,
		ConfigStore: store,
		Log:         log,
		Version:     version.Version,
		Auth:        jwtKeys,
	}

	roles, err := app.Resolve(roleNames, deps)
	if err != nil {
		return err
	}

	log.Info("imserver 启动",
		"version", version.Info(),
		"roles", roleNames,
		"config", configPathOrEmpty(*configPath),
	)

	go func() {
		<-ctx.Done()
		log.Warn("收到退出信号，开始优雅退出；再次发送信号将强制退出")
	}()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- app.Run(runCtx, roles, log, app.Options{
			StopTimeout: cfg.Server.RoleStopTimeout.Std(),
		})
	}()

	return waitForRunWithShutdownBudget(done, ctx.Done(), cfg.Server.ShutdownTimeout.Std()+cfg.Server.RoleStopTimeout.Std(), func(err error) {
		if err != nil {
			log.Error("imserver 异常退出", "err", err)
		} else {
			log.Info("imserver 已退出")
		}
	}, func() {
		log.Error("优雅退出超时，强制退出",
			"shutdown_timeout", cfg.Server.ShutdownTimeout.Std().String(),
			"role_stop_timeout", cfg.Server.RoleStopTimeout.Std().String())
	})
}

// waitForRunWithShutdownBudget 只在收到退出信号（shutdownSignal 关闭）后才启动停机兜底超时。
// 原先直接在 select 中 time.After(shutdown+stop)，会从进程启动起无条件计时，导致正常运行的 imserver 到点自杀。
func waitForRunWithShutdownBudget(done <-chan error, shutdownSignal <-chan struct{}, budget time.Duration, onDone func(error), onTimeout func()) error {
	select {
	case err := <-done:
		if onDone != nil {
			onDone(err)
		}
		return err
	case <-shutdownSignal:
	}

	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case err := <-done:
		if onDone != nil {
			onDone(err)
		}
		return err
	case <-timer.C:
		if onTimeout != nil {
			onTimeout()
		}
		return errors.New("优雅退出超时")
	}
}

// startMetrics 启动 /metrics 监听；未启用时返回 no-op 关闭函数。
func startMetrics(cfg *config.Config, log *slog.Logger) func() {
	if !cfg.Observability.Metrics.Enabled {
		return func() {}
	}
	metrics.Init()

	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	srv := &http.Server{
		Addr:              cfg.Observability.Metrics.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Info("metrics 监听已启动", "addr", cfg.Observability.Metrics.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics 监听异常退出", "err", err)
		}
	}()
	return func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}
}

// runMigrate 执行表结构迁移后退出，不启动任何角色。
// 单机部署在首次启动或升级时调用：imserver --config=... --migrate=up
func runMigrate(dsn, cmd string, out io.Writer) error {
	m, err := migrate.New(dsn)
	if err != nil {
		return err
	}
	defer m.Close()

	switch cmd {
	case "up":
		return m.Up()
	case "down":
		return m.Down()
	case "status":
		return m.Status(out)
	case "version":
		v, err := m.Version()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "schema version: %d\n", v)
		return nil
	default:
		return fmt.Errorf("未知 --migrate 值 %q，可选 up / down / status / version", cmd)
	}
}

func configPathOrEmpty(p string) string {
	if p == "" {
		return "<defaults>"
	}
	return p
}
