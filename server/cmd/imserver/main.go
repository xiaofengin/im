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
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/pkg/logx"
	"github.com/xiaofeng/im/server/pkg/version"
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
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Info())
		return nil
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	if *printConfig {
		// 注意：会打印 DSN、密码等敏感字段，仅用于本地排查。
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(cfg)
	}

	log := logx.New(logx.Options{
		Level:  logx.Level(cfg.Log.Level),
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
		Source: cfg.Log.Source,
	})

	roleNames, err := app.ParseRoles(*rolesSpec)
	if err != nil {
		return err
	}

	deps := app.Deps{
		Cfg:     cfg,
		Log:     log,
		Version: version.Version,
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

	// SIGINT / SIGTERM 触发优雅退出；第二次信号强制退出。
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		stop() // 恢复默认信号处理，第二次 Ctrl+C 直接终止进程
		log.Warn("收到退出信号，开始优雅退出；再次发送信号将强制退出")
	}()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// 优雅退出总超时：作为兜底，避免某个角色卡死导致进程无法退出。
	done := make(chan error, 1)
	go func() {
		done <- app.Run(runCtx, roles, log, app.Options{
			StopTimeout: cfg.Server.RoleStopTimeout.Std(),
		})
	}()

	select {
	case err := <-done:
		if err != nil {
			log.Error("imserver 异常退出", "err", err)
		} else {
			log.Info("imserver 已退出")
		}
		return err
	case <-time.After(cfg.Server.ShutdownTimeout.Std() + cfg.Server.RoleStopTimeout.Std()):
		log.Error("优雅退出超时，强制退出",
			"shutdown_timeout", cfg.Server.ShutdownTimeout,
			"role_stop_timeout", cfg.Server.RoleStopTimeout)
		return errors.New("优雅退出超时")
	}
}

func configPathOrEmpty(p string) string {
	if p == "" {
		return "<defaults>"
	}
	return p
}
