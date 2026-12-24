package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	clientv3 "go.etcd.io/etcd/client/v3"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/gateway/downlink"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	logicpkg "github.com/xiaofeng/im/server/internal/logic"
	channelpkg "github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	conversationpkg "github.com/xiaofeng/im/server/internal/logic/conversation"
	"github.com/xiaofeng/im/server/internal/logic/fanout"
	grouppkg "github.com/xiaofeng/im/server/internal/logic/group"
	messagepkg "github.com/xiaofeng/im/server/internal/logic/message"
	readpkg "github.com/xiaofeng/im/server/internal/logic/read"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	syncpkg "github.com/xiaofeng/im/server/internal/logic/sync"
	pushpkg "github.com/xiaofeng/im/server/internal/push"
	kafkastore "github.com/xiaofeng/im/server/internal/store/kafka"
	"github.com/xiaofeng/im/server/pkg/metrics"
	"github.com/xiaofeng/im/server/pkg/snowflake"
	"github.com/xiaofeng/im/server/pkg/snowflake/etcdnode"
)

// logicRole 是 Logic 角色（P3）：启动 gRPC Uplink 服务、注册 etcd，
// 装配 MySQL / Snowflake / 频道类型 / 消息处理器。
type logicRole struct {
	deps  Deps
	log   *slog.Logger
	fatal chan error

	srv     *logicpkg.Server
	cancel  context.CancelFunc
	etcdCli *clientv3.Client
	alloc   *etcdnode.Allocator
	db      *sql.DB
	redis   redis.UniversalClient
	pool    *downlink.ClientPool
	readSvc *readpkg.Service
	kafka   *kafkastore.Producer
	worker  *fanout.EventWorker
	lagMon  *kafkastore.LagMonitor
	watchWG sync.WaitGroup
	started bool
	stopped bool
}

// NewLogicRole 构造 Logic 角色（业务核心），P3 实现。
func NewLogicRole(deps Deps) (Role, error) {
	return &logicRole{
		deps:  deps,
		fatal: make(chan error, 1),
	}, nil
}

// Fatal 实现 fatalReporter：etcd 注册租约或 snowflake 节点号租约丢失时上报。
func (r *logicRole) Fatal() <-chan error { return r.fatal }

func (r *logicRole) Name() string { return "logic" }

func (r *logicRole) reportFatal(err error) {
	select {
	case r.fatal <- err:
	default:
	}
}

// Start 连接 etcd / MySQL，装配消息处理器并启动 Logic gRPC 服务。
func (r *logicRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("logic: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("logic: 配置为空")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "logic")
	r.log = log

	lifeCtx, lifeCancel := context.WithCancel(context.Background())

	var closers []func()
	cleanup := func() {
		lifeCancel()
		r.watchWG.Wait()
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	fail := func(err error) error {
		cleanup()
		return err
	}

	// etcd：服务注册与 snowflake 节点号。
	etcdCli, err := clientv3.New(clientv3.Config{
		Endpoints:   conf.Etcd.Endpoints,
		DialTimeout: time.Duration(conf.Etcd.DialTimeout),
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 连接 etcd: %w", err))
	}
	closers = append(closers, func() { _ = etcdCli.Close() })

	// snowflake：msg_id 全局唯一生成器。
	var alloc *etcdnode.Allocator
	var node *snowflake.Node
	if conf.Snowflake.NodeID >= 0 {
		node, err = snowflake.New(conf.Snowflake.NodeID)
		if err != nil {
			return fail(fmt.Errorf("logic: 初始化 snowflake: %w", err))
		}
	} else {
		prefix := strings.TrimRight(conf.Etcd.Prefix, "/")
		nodePrefix := etcdnode.DefaultPrefix
		if prefix != "" {
			nodePrefix = prefix + "/snowflake/nodes"
		}
		host, _ := os.Hostname()
		alloc = etcdnode.New(etcdCli,
			etcdnode.WithPrefix(nodePrefix),
			etcdnode.WithTTL(time.Duration(conf.Snowflake.EtcdLeaseTTL)),
			etcdnode.WithValue(host),
			etcdnode.WithLogger(log),
		)
		closers = append(closers, func() { _ = alloc.Close() })
		allocCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		nodeID, err := alloc.Allocate(allocCtx)
		cancel()
		if err != nil {
			return fail(fmt.Errorf("logic: 分配 snowflake 节点号: %w", err))
		}
		node, err = snowflake.New(nodeID)
		if err != nil {
			return fail(fmt.Errorf("logic: 初始化 snowflake: %w", err))
		}
	}

	// MySQL：业务数据主库。
	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		return fail(fmt.Errorf("logic: 连接 MySQL: %w", err))
	}
	closers = append(closers, func() { _ = db.Close() })
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = db.PingContext(pingCtx)
	cancel()
	if err != nil {
		return fail(fmt.Errorf("logic: MySQL 不可达: %w", err))
	}

	// Kafka：会话事件（im.channel.events）与用户事件（im.user.events）的
	// 异步生产，供 push / webhook / analytics 消费。
	kafkaProducer, err := kafkastore.NewProducer(kafkastore.Options{
		Brokers:  conf.Kafka.Brokers,
		ClientID: conf.Kafka.ClientID,
		Logger:   log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建 Kafka 生产者: %w", err))
	}
	closers = append(closers, func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ccancel()
		if err := kafkaProducer.Close(cctx); err != nil {
			log.Warn("logic: 关闭 Kafka 生产者失败", "err", err)
		}
	})

	// Redis：在线路由查询（fanout 查路由表）。
	rc := newRedisClient(conf.Redis)
	closers = append(closers, func() { _ = rc.Close() })
	routeReg, err := route.NewRegistry(rc)
	if err != nil {
		return fail(fmt.Errorf("logic: 创建路由查询器: %w", err))
	}

	// 服务发现：监听网关实例列表，供 fanout 解析目标网关 gRPC 地址。
	directory := discovery.NewDirectory()
	watcher, err := discovery.NewWatcher(etcdCli, discovery.WatcherOptions{
		Prefix: conf.Etcd.Prefix,
		Logger: log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建服务发现: %w", err))
	}
	r.watchWG.Go(func() {
		if err := watcher.WatchInto(lifeCtx, discovery.ServiceGateway, directory); err != nil && lifeCtx.Err() == nil {
			log.Warn("Logic 监听网关实例变化失败", "err", err)
		}
	})
	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{
		Resolver: directory,
		Logger:   log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建网关客户端池: %w", err))
	}
	closers = append(closers, func() { _ = pool.Close() })
	publisher, err := fanout.New(fanout.Options{
		Routes:  routeReg,
		Clients: pool,
		Logger:  log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建在线投递器: %w", err))
	}

	// 频道类型配置（感知 config.Store 热更新）。
	types, err := channeltype.New(provider, log)
	if err != nil {
		return fail(fmt.Errorf("logic: 初始化频道类型: %w", err))
	}
	singleSvc, err := channelpkg.New(types)
	if err != nil {
		return fail(err)
	}
	conversationSvc, err := channelpkg.NewConversationService(channelpkg.ConversationOptions{
		DB: db, Single: singleSvc, Publisher: publisher, Kafka: kafkaProducer, Logger: log,
	})
	if err != nil {
		return fail(err)
	}
	msgStore, err := messagepkg.NewMySQLStore(db, seqgen.New())
	if err != nil {
		return fail(err)
	}
	msgSvc, err := messagepkg.New(messagepkg.Options{
		Store:     msgStore,
		IDs:       node,
		Config:    provider,
		Types:     types,
		Publisher: publisher,
		Kafka:     kafkaProducer,
		UserKafka: kafkaProducer,
		Logger:    log,
	})
	if err != nil {
		return fail(err)
	}
	groupStore, err := grouppkg.NewMySQLStore(db, seqgen.New())
	if err != nil {
		return fail(err)
	}
	groupSvc, err := grouppkg.New(grouppkg.Options{
		Store: groupStore, IDs: node, Types: types,
		Publisher: publisher, Kafka: kafkaProducer, UserKafka: kafkaProducer, Logger: log,
	})
	if err != nil {
		return fail(err)
	}
	readStore, err := readpkg.NewMySQLStore(db, seqgen.New())
	if err != nil {
		return fail(err)
	}
	readPending, err := readpkg.NewRedisPending(rc)
	if err != nil {
		return fail(err)
	}
	readSvc, err := readpkg.New(readpkg.Options{
		Store:     readStore,
		Pending:   readPending,
		Types:     types,
		Publisher: publisher,
		Kafka:     kafkaProducer,
		Logger:    log,
	})
	if err != nil {
		return fail(err)
	}
	convStore, err := conversationpkg.NewMySQLStore(db, seqgen.New())
	if err != nil {
		return fail(err)
	}
	convSvc, err := conversationpkg.New(conversationpkg.Options{
		Store:     convStore,
		Publisher: publisher,
		Kafka:     kafkaProducer,
		Logger:    log,
	})
	if err != nil {
		return fail(err)
	}
	syncStore, err := syncpkg.NewMySQLStore(db)
	if err != nil {
		return fail(err)
	}
	syncSvc, err := syncpkg.New(syncpkg.Options{Store: syncStore, Types: types})
	if err != nil {
		return fail(err)
	}
	fanoutGroup := conf.Logic.FanoutGroup
	if fanoutGroup == "" {
		fanoutGroup = "im-fanout-worker"
	}
	consumer, err := kafkastore.NewConsumer(kafkastore.ConsumerOptions{
		Brokers: conf.Kafka.Brokers, GroupID: fanoutGroup, Logger: log, AtEndOnReset: true,
	})
	if err != nil {
		return fail(err)
	}
	worker, err := fanout.NewEventWorker(consumer, msgStore, publisher, types)
	if err != nil {
		consumer.Close()
		return fail(err)
	}
	closers = append(closers, worker.Close)

	reg, err := discovery.NewRegistry(etcdCli, discovery.RegistryOptions{
		Prefix: conf.Etcd.Prefix,
		TTL:    time.Duration(conf.Etcd.RegisterTTL),
		Logger: log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建服务注册器: %w", err))
	}

	srv, err := logicpkg.New(logicpkg.Options{
		Config:    provider,
		Logger:    log,
		Registrar: reg,
	})
	if err != nil {
		return fail(err)
	}
	if err := srv.Register(framev1.Cmd_CMD_SEND_MSG, msgSvc.Handle); err != nil {
		return fail(fmt.Errorf("logic: 注册 SEND_MSG 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_EDIT_MSG, msgSvc.HandleEdit); err != nil {
		return fail(fmt.Errorf("logic: 注册 EDIT_MSG 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_RECALL_MSG, msgSvc.HandleRecall); err != nil {
		return fail(fmt.Errorf("logic: 注册 RECALL_MSG 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_DELETE_MSG, msgSvc.HandleDelete); err != nil {
		return fail(fmt.Errorf("logic: 注册 DELETE_MSG 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_CLEAR_HISTORY, msgSvc.HandleClearHistory); err != nil {
		return fail(fmt.Errorf("logic: 注册 CLEAR_HISTORY 处理器: %w", err))
	}
	for cmd, h := range map[framev1.Cmd]logicpkg.Handler{
		framev1.Cmd_CMD_CREATE_CONVERSATION: conversationSvc.HandleCreateConversation,
		framev1.Cmd_CMD_CREATE_GROUP:        groupSvc.HandleCreateGroup,
		framev1.Cmd_CMD_UPDATE_GROUP:        groupSvc.HandleUpdateGroup,
		framev1.Cmd_CMD_DISMISS_GROUP:       groupSvc.HandleDismissGroup,
		framev1.Cmd_CMD_TRANSFER_GROUP:      groupSvc.HandleTransferGroup,
		framev1.Cmd_CMD_ADD_MEMBERS:         groupSvc.HandleAddMembers,
		framev1.Cmd_CMD_REMOVE_MEMBERS:      groupSvc.HandleRemoveMembers,
		framev1.Cmd_CMD_QUIT_GROUP:          groupSvc.HandleQuitGroup,
		framev1.Cmd_CMD_SET_MEMBER_ROLE:     groupSvc.HandleSetMemberRole,
		framev1.Cmd_CMD_MUTE_MEMBER:         groupSvc.HandleMuteMember,
		framev1.Cmd_CMD_MUTE_ALL:            groupSvc.HandleMuteAll,
		framev1.Cmd_CMD_GET_GROUP:           groupSvc.HandleGetGroup,
		framev1.Cmd_CMD_GET_MEMBERS:         groupSvc.HandleGetMembers,
	} {
		if err := srv.Register(cmd, h); err != nil {
			return fail(fmt.Errorf("logic: 注册群管理处理器 %v: %w", cmd, err))
		}
	}
	pushTokenSvc, err := pushpkg.NewTokenService(db)
	if err != nil {
		return fail(fmt.Errorf("logic: 初始化推送 token 服务: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_SET_PUSH_TOKEN, pushTokenSvc.HandleSetPushToken); err != nil {
		return fail(fmt.Errorf("logic: 注册 SET_PUSH_TOKEN 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_LOGOUT, pushTokenSvc.HandleLogout); err != nil {
		return fail(fmt.Errorf("logic: 注册 LOGOUT 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_MARK_READ, readSvc.Handle); err != nil {
		return fail(fmt.Errorf("logic: 注册 MARK_READ 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_GET_READ_RECEIPT, readSvc.HandleGetReadReceipt); err != nil {
		return fail(fmt.Errorf("logic: 注册 GET_READ_RECEIPT 处理器: %w", err))
	}
	if err := srv.Register(framev1.Cmd_CMD_SET_CONV_SETTINGS, convSvc.Handle); err != nil {
		return fail(fmt.Errorf("logic: 注册 SET_CONV_SETTINGS 处理器: %w", err))
	}
	for cmd, h := range map[framev1.Cmd]logicpkg.Handler{
		framev1.Cmd_CMD_SYNC_USER_EVENTS:    syncSvc.HandleSyncUserEvents,
		framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS: syncSvc.HandleSyncChannelEvents,
		framev1.Cmd_CMD_SYNC_CONVERSATIONS:  syncSvc.HandleSyncConversations,
		framev1.Cmd_CMD_GET_MESSAGES:        syncSvc.HandleGetMessages,
	} {
		if err := srv.Register(cmd, h); err != nil {
			return fail(fmt.Errorf("logic: 注册同步处理器 %v: %w", cmd, err))
		}
	}
	if err := srv.Start(ctx); err != nil {
		return fail(err)
	}

	r.srv = srv
	r.cancel = lifeCancel
	r.etcdCli = etcdCli
	r.alloc = alloc
	r.db = db
	r.redis = rc
	r.pool = pool
	r.readSvc = readSvc
	r.kafka = kafkaProducer
	r.worker = worker
	r.started = true
	metrics.Init()
	metrics.RegisterDBPool("logic", db)
	if lagMon, lerr := kafkastore.NewLagMonitor(conf.Kafka.Brokers); lerr == nil {
		r.lagMon = lagMon
		fanoutG := conf.Logic.FanoutGroup
		if fanoutG == "" {
			fanoutG = "im-fanout-worker"
		}
		go lagMon.Run(lifeCtx, []string{fanoutG, "im-webhook", "im-webhook-user", "im-push", "im-push-user"}, 15*time.Second, log)
	}

	go runFanoutSupervised(lifeCtx, worker.Run, log.With("role", "logic"), ctxSleep)

	go func() {
		select {
		case err := <-srv.Fatal():
			r.reportFatal(err)
		case <-lifeCtx.Done():
		}
	}()
	if alloc != nil {
		go func() {
			select {
			case <-alloc.Lost():
				r.reportFatal(errors.New("logic: snowflake 节点号租约丢失"))
			case <-lifeCtx.Done():
			}
		}()
	}
	return nil
}

// Stop 停止 Logic 服务并释放依赖连接。可重复调用。
// runFanoutSupervised 监督在线投递 worker：Kafka 短暂断连/重平衡失败时退避重启消费循环，
// 不因单次 Kafka dial/join 失败直接把整个 Logic 进程判为致命退出（对齐 webhook.supervise）。
func runFanoutSupervised(ctx context.Context, run func(context.Context) error, log *slog.Logger, sleep func(context.Context, time.Duration) error) {
	if sleep == nil {
		sleep = ctxSleep
	}
	for {
		err := run(ctx)
		if ctx.Err() != nil {
			return
		}
		if log != nil {
			log.Warn("fanout worker 消费循环异常退出，2s 后重试重连", "err", err)
		}
		if err := sleep(ctx, 2*time.Second); err != nil {
			return
		}
	}
}

func ctxSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (r *logicRole) Stop(ctx context.Context) error {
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
	if r.cancel != nil {
		r.cancel()
	}
	if r.lagMon != nil {
		r.lagMon.Close()
	}
	if r.worker != nil {
		r.worker.Close()
	}
	r.watchWG.Wait()
	var errs []error
	if r.srv != nil {
		if err := r.srv.Stop(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if r.readSvc != nil {
		cctx, ccancel := context.WithTimeout(ctx, 5*time.Second)
		if err := r.readSvc.Close(cctx); err != nil {
			errs = append(errs, err)
		}
		ccancel()
	}
	if r.kafka != nil {
		cctx, ccancel := context.WithTimeout(ctx, 5*time.Second)
		if err := r.kafka.Close(cctx); err != nil {
			errs = append(errs, err)
		}
		ccancel()
	}
	if r.alloc != nil {
		if err := r.alloc.Close(); err != nil {
			errs = append(errs, fmt.Errorf("logic: 释放 snowflake 节点号: %w", err))
		}
	}
	if r.pool != nil {
		if err := r.pool.Close(); err != nil {
			errs = append(errs, fmt.Errorf("logic: 关闭网关客户端池: %w", err))
		}
	}
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	if r.db != nil {
		_ = r.db.Close()
	}
	if r.redis != nil {
		_ = r.redis.Close()
	}
	return errors.Join(errs...)
}

func buildMySQLDSN(c config.MySQLConfig) string {
	dsn := c.DSN
	if c.InterpolateParams && !strings.Contains(dsn, "interpolateParams=") {
		if strings.Contains(dsn, "?") {
			dsn += "&interpolateParams=true"
		} else {
			dsn += "?interpolateParams=true"
		}
	}
	return dsn
}

func openMySQLDB(c config.MySQLConfig) (*sql.DB, error) {
	db, err := sql.Open("mysql", buildMySQLDSN(c))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(c.MaxOpenConns)
	db.SetMaxIdleConns(c.MaxIdleConns)
	db.SetConnMaxLifetime(time.Duration(c.ConnMaxLifetime))
	db.SetConnMaxIdleTime(time.Duration(c.ConnMaxIdleTime))
	return db, nil
}
