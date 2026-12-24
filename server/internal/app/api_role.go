package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/storage"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// apiRole 是 REST API 角色（P12）：对外提供 HMAC 鉴权、限流与 OpenAPI，
// 业务请求通过 Logic Uplink gRPC 调用同一套业务处理器。
type apiRole struct {
	deps Deps

	lifeCancel  context.CancelFunc
	httpServer  *http.Server
	logicClient *api.LogicClient
	db          *sql.DB
	etcdCli     *clientv3.Client
	addr        string
	fatal       chan error

	started bool
	stopped bool
}

// NewAPIRole 构造 REST API 角色。
func NewAPIRole(deps Deps) (Role, error) {
	return &apiRole{deps: deps, fatal: make(chan error, 1)}, nil
}

func (r *apiRole) Name() string { return "api" }

func (r *apiRole) Fatal() <-chan error { return r.fatal }

func (r *apiRole) Addr() string { return r.addr }

func (r *apiRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("api: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("api: 配置为空")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "api")
	if len(conf.API.Keys) == 0 {
		log.Warn("api: 未配置 api.keys，所有 /api/ 请求将被拒绝（401）")
	}

	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	var etcdCli *clientv3.Client
	var dir *discovery.Directory
	cleanupNet := func() {
		lifeCancel()
		if etcdCli != nil {
			_ = etcdCli.Close()
		}
	}

	if len(conf.API.LogicAddrs) == 0 {
		cli, err := clientv3.New(clientv3.Config{
			Endpoints:   conf.Etcd.Endpoints,
			DialTimeout: time.Duration(conf.Etcd.DialTimeout),
		})
		if err != nil {
			cleanupNet()
			return fmt.Errorf("api: 连接 etcd: %w", err)
		}
		etcdCli = cli
		dir = discovery.NewDirectory()
		watcher, err := discovery.NewWatcher(cli, discovery.WatcherOptions{
			Prefix: conf.Etcd.Prefix,
			Logger: log,
		})
		if err != nil {
			cleanupNet()
			return fmt.Errorf("api: 创建 Logic 服务发现: %w", err)
		}
		go func() {
			if err := watcher.WatchInto(lifeCtx, discovery.ServiceLogic, dir); err != nil && lifeCtx.Err() == nil {
				log.Warn("api: 监听 Logic 实例变化退出", "err", err)
			}
		}()
	}

	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		cleanupNet()
		return fmt.Errorf("api: 打开 MySQL: %w", err)
	}
	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	pingErr := db.PingContext(pingCtx)
	pingCancel()
	if pingErr != nil {
		_ = db.Close()
		cleanupNet()
		return fmt.Errorf("api: MySQL 不可达: %w", pingErr)
	}

	lc := api.NewLogicClient(api.LogicClientOptions{
		Addrs:     conf.API.LogicAddrs,
		Directory: dir,
		Logger:    log,
	})
	s3Client, err := storage.NewS3(conf.Upload, nil)
	if err != nil {
		_ = lc.Close()
		_ = db.Close()
		cleanupNet()
		return fmt.Errorf("api: 初始化 S3 客户端: %w", err)
	}
	ensureCtx, ensureCancel := context.WithTimeout(context.Background(), 3*time.Second)
	if err := s3Client.EnsureBucket(ensureCtx); err != nil {
		log.Warn("api: 预创建 S3 bucket 未成功（上传时仍会重试对应操作）", "bucket", conf.Upload.Bucket, "err", err)
	}
	ensureCancel()

	mgmt := &api.ManagementHandler{DB: sqlcgen.New(db), Keys: r.deps.Auth, Logic: lc}
	files := &api.FileHandler{Store: s3Client, Config: provider, Logger: log}
	var verifier api.TokenVerifier
	if r.deps.Auth != nil {
		verifier = r.deps.Auth
	}
	srv, err := api.NewServer(api.ServerOptions{
		Config:        provider,
		Logic:         lc,
		TokenVerifier: verifier,
		ExtraRoutes: func(mux *http.ServeMux) {
			mgmt.Register(mux)
			files.Register(mux)
			(&api.SDKMetricsHandler{}).Register(mux)
		},
	})
	if err != nil {
		_ = lc.Close()
		_ = db.Close()
		cleanupNet()
		return fmt.Errorf("api: 构建 REST 路由: %w", err)
	}

	lis, err := net.Listen("tcp", conf.API.Listen)
	if err != nil {
		_ = lc.Close()
		_ = db.Close()
		cleanupNet()
		return fmt.Errorf("api: 监听 %s: %w", conf.API.Listen, err)
	}

	hs := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	r.lifeCancel = lifeCancel
	r.httpServer = hs
	r.logicClient = lc
	r.db = db
	r.etcdCli = etcdCli
	r.addr = lis.Addr().String()
	r.started = true

	host, _ := os.Hostname()
	log.Info("api: REST 服务已启动", "addr", r.addr, "instance", host, "logic_static", conf.API.LogicAddrs)

	go func() {
		if err := hs.Serve(lis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case r.fatal <- fmt.Errorf("api: HTTP 服务异常退出: %w", err):
			default:
			}
		}
	}()
	return nil
}

func (r *apiRole) Stop(ctx context.Context) error {
	if r.stopped {
		return nil
	}
	r.stopped = true
	if !r.started {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var errs []error
	if r.httpServer != nil {
		if err := r.httpServer.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if r.logicClient != nil {
		if err := r.logicClient.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if r.lifeCancel != nil {
		r.lifeCancel()
	}
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	if r.db != nil {
		_ = r.db.Close()
	}
	return errors.Join(errs...)
}
