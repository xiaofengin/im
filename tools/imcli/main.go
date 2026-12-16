// Command imcli 是 IM 的命令行调试客户端（P3-14 临时版）。
//
// 直接使用 WebSocket 协议（api/proto + docs/design/protocol.md），用于本地
// 联调、M1 验收（两个客户端单聊收发、离线同步、多端已读）等场景。P4 完成
// Go Core SDK 后按 P4-17 切换实现，本临时版届时删除。
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
	"github.com/xiaofeng/im/server/tools/imcli/internal/state"
)

const (
	defaultJWTIssuer  = "im"
	defaultJWTPrivate = "deploy/dev/keys/jwt_private.pem"
	defaultJWTPublic  = "deploy/dev/keys/jwt_public.pem"
	defaultURL        = "ws://127.0.0.1:8080/ws"
	defaultTimeout    = 10 * time.Second
	defaultTokenTTL   = time.Hour
)

type globalOpts struct {
	url         string
	token       string
	uid         string
	jwtIssuer   string
	jwtPrivate  string
	jwtPublic   string
	tokenTTL    time.Duration
	deviceID    string
	deviceName  string
	platform    string
	appVersion  string
	sdkVersion  string
	timeout     time.Duration
	statePath   string
	full        bool
	limit       uint
	jsonOut     bool
	debug       bool
	showVersion bool
}

func envOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func defaultPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	default:
		return "linux"
	}
}

func defaultDeviceID() string {
	host, _ := os.Hostname()
	host = sanitizeDevicePart(host)
	if host == "" {
		host = "local"
	}
	var b [3]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("imcli-%s-%s", host, hex.EncodeToString(b[:]))
}

func sanitizeDevicePart(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func bindGlobals(fs *flag.FlagSet, g *globalOpts) {
	fs.StringVar(&g.url, "url", envOr("IM_URL", defaultURL), "gateway WebSocket URL")
	fs.StringVar(&g.token, "token", envOr("IM_TOKEN", ""), "JWT token (default: issue locally from --uid)")
	fs.StringVar(&g.uid, "uid", envOr("IM_UID", ""), "user uid for local token issuance")
	fs.StringVar(&g.jwtIssuer, "jwt-issuer", envOr("IM_JWT_ISSUER", defaultJWTIssuer), "JWT issuer")
	fs.StringVar(&g.jwtPrivate, "jwt-private", envOr("IM_JWT_PRIVATE", defaultJWTPrivate), "JWT private key PEM path")
	fs.StringVar(&g.jwtPublic, "jwt-public", envOr("IM_JWT_PUBLIC", defaultJWTPublic), "JWT public key PEM path")
	fs.DurationVar(&g.tokenTTL, "token-ttl", defaultTokenTTL, "locally issued token TTL")
	fs.StringVar(&g.deviceID, "device-id", envOr("IM_DEVICE_ID", defaultDeviceID()), "device id")
	host, _ := os.Hostname()
	fs.StringVar(&g.deviceName, "device-name", envOr("IM_DEVICE_NAME", host), "device name")
	fs.StringVar(&g.platform, "platform", envOr("IM_PLATFORM", defaultPlatform()), "platform: linux/android/ios/ipados/windows/macos/web")
	fs.StringVar(&g.appVersion, "app-version", envOr("IM_APP_VERSION", "imcli-dev"), "app version")
	fs.StringVar(&g.sdkVersion, "sdk-version", envOr("IM_SDK_VERSION", "imcli-temp/P3-14"), "sdk version")
	fs.DurationVar(&g.timeout, "timeout", defaultTimeout, "request timeout")
	fs.StringVar(&g.statePath, "state", envOr("IMCLI_STATE", ""), "local sync state file")
	fs.BoolVar(&g.full, "full", false, "full resync ignoring local cursors")
	fs.UintVar(&g.limit, "limit", 0, "sync page limit (0 = server default)")
	fs.BoolVar(&g.jsonOut, "json", false, "machine-readable JSON lines")
	fs.BoolVar(&g.debug, "debug", false, "debug logs to stderr")
	fs.BoolVar(&g.showVersion, "version", false, "print version and exit")
}

func parsePlatform(s string) (commonv1.Platform, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return commonv1.Platform_PLATFORM_LINUX, nil
	case "ios":
		return commonv1.Platform_PLATFORM_IOS, nil
	case "android":
		return commonv1.Platform_PLATFORM_ANDROID, nil
	case "ipados":
		return commonv1.Platform_PLATFORM_IPADOS, nil
	case "windows":
		return commonv1.Platform_PLATFORM_WINDOWS, nil
	case "macos", "darwin":
		return commonv1.Platform_PLATFORM_MACOS, nil
	case "linux":
		return commonv1.Platform_PLATFORM_LINUX, nil
	case "web":
		return commonv1.Platform_PLATFORM_WEB, nil
	default:
		return 0, fmt.Errorf("未知 platform %q（可选 linux/android/ios/ipados/windows/macos/web）", s)
	}
}

// resolveRepoPath 让默认的相对密钥路径在仓库根目录或 tools/imcli 目录下都能找到：
// 若路径不存在，向上最多 4 层查找同名相对路径。
func resolveRepoPath(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	dir, err := os.Getwd()
	if err != nil {
		return p
	}
	for i := 0; i < 4; i++ {
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
		cand := filepath.Join(dir, p)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return p
}

// resolveToken 返回 --token，或基于 --uid 与本地 JWT 私钥签发一个 token。
func (g *globalOpts) resolveToken() (string, error) {
	if g.token != "" {
		return g.token, nil
	}
	if g.uid == "" {
		return "", errors.New("需要 --token 或 --uid（用本地私钥签发 token）")
	}
	if g.tokenTTL <= 0 {
		return "", errors.New("--token-ttl 必须大于 0")
	}
	keys, err := auth.New(auth.Options{
		Issuer:     g.jwtIssuer,
		TTL:        g.tokenTTL,
		PrivateKey: resolveRepoPath(g.jwtPrivate),
		PublicKey:  resolveRepoPath(g.jwtPublic),
	})
	if err != nil {
		return "", fmt.Errorf("加载本地 JWT 密钥失败: %w", err)
	}
	tok, _, err := keys.Issue(g.uid, auth.IssueOptions{TTL: g.tokenTTL})
	if err != nil {
		return "", fmt.Errorf("签发 token 失败: %w", err)
	}
	return tok, nil
}

func (g *globalOpts) dial(ctx context.Context, log *slog.Logger) (*client.Client, error) {
	token, err := g.resolveToken()
	if err != nil {
		return nil, err
	}
	platform, err := parsePlatform(g.platform)
	if err != nil {
		return nil, err
	}
	if g.timeout <= 0 {
		return nil, errors.New("--timeout 必须大于 0")
	}
	return client.Dial(ctx, client.Config{
		URL:            g.url,
		Token:          token,
		DeviceID:       g.deviceID,
		Platform:       platform,
		DeviceName:     g.deviceName,
		AppVersion:     g.appVersion,
		SDKVersion:     g.sdkVersion,
		ProtoVersion:   client.ProtoVersion,
		RequestTimeout: g.timeout,
		DialTimeout:    g.timeout,
		Logger:         log,
	})
}

func newLogger(debug bool, w io.Writer) *slog.Logger {
	level := slog.LevelWarn
	if debug {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}

func parseCmdFlags(name string, stderr io.Writer, args []string, bind func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	bind(fs)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return fs.Args(), nil
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "imcli: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var g globalOpts
	fs := flag.NewFlagSet("imcli", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(stderr) }
	bindGlobals(fs, &g)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if g.showVersion {
		fmt.Fprintln(stdout, "imcli (temporary P3-14, protocol im.v1)")
		return nil
	}
	rest := fs.Args()
	if len(rest) == 0 {
		printUsage(stderr)
		return errors.New("缺少命令")
	}
	cmd, cmdArgs := rest[0], rest[1:]
	out := newPrinter(stdout, g.jsonOut)
	log := newLogger(g.debug, stderr)

	switch cmd {
	case "help":
		printUsage(stdout)
		return nil
	case "token":
		tok, err := g.resolveToken()
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, tok)
		return nil
	case "send":
		return cmdSend(&g, cmdArgs, stderr, out, log)
	case "listen":
		return cmdListen(&g, cmdArgs, stderr, out, log)
	case "chat":
		return cmdChat(&g, cmdArgs, stdin, stderr, out, log)
	case "sync":
		return cmdSync(&g, cmdArgs, stderr, out, log)
	case "mark-read":
		return cmdMarkRead(&g, cmdArgs, stderr, out, log)
	case "conv-settings":
		return cmdConvSettings(&g, cmdArgs, stderr, out, log)
	case "conv-create":
		return cmdConvCreate(&g, cmdArgs, stderr, out, log)
	case "ping":
		return cmdPing(&g, cmdArgs, stderr, out, log)
	default:
		printUsage(stderr)
		return fmt.Errorf("未知命令 %q", cmd)
	}
}

func cmdSend(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid, text, clientMsgID string
	positional, err := parseCmdFlags("send", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "conversation cid")
		fs.StringVar(&text, "text", "", "text message content")
		fs.StringVar(&clientMsgID, "client-msg-id", "", "idempotency key (default UUID v7)")
	})
	if err != nil {
		return err
	}
	if cid == "" {
		return errors.New("--cid 不能为空")
	}
	if text == "" && len(positional) > 0 {
		text = strings.Join(positional, " ")
	}
	if text == "" {
		return errors.New("消息内容不能为空（--text 或位置参数）")
	}
	if clientMsgID == "" {
		clientMsgID, err = newUUIDv7()
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	resp, err := c.SendText(ctx, cid, text, clientMsgID)
	if err != nil {
		return err
	}
	out.SendAck(resp)
	return nil
}

func cmdListen(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid string
	var autoRead, noSync bool
	if _, err := parseCmdFlags("listen", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "only auto-read/startup-sync this conversation cid")
		fs.BoolVar(&autoRead, "auto-read", false, "automatically MARK_READ incoming message.new events for --cid")
		fs.BoolVar(&noSync, "no-sync", false, "skip startup recovery sync")
	}); err != nil {
		return err
	}
	st, err := state.Load(g.statePath)
	if err != nil {
		return err
	}
	ctx, cancel := signalContext()
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	r := &runner{c: c, st: st, out: out, log: log, selfUID: c.AuthResp().GetUid(), statePath: g.statePath, limit: uint32(g.limit)}
	if !noSync {
		if err := r.syncAll(ctx, cid, g.full, autoRead); err != nil {
			return err
		}
	}
	return r.consumeEvents(ctx, cid, autoRead, nil)
}

func cmdChat(g *globalOpts, args []string, stdin io.Reader, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid string
	var noSync bool
	if _, err := parseCmdFlags("chat", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "conversation cid")
		fs.BoolVar(&noSync, "no-sync", false, "skip startup recovery sync")
	}); err != nil {
		return err
	}
	if cid == "" {
		return errors.New("--cid 不能为空")
	}
	st, err := state.Load(g.statePath)
	if err != nil {
		return err
	}
	ctx, cancel := signalContext()
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	r := &runner{c: c, st: st, out: out, log: log, selfUID: c.AuthResp().GetUid(), statePath: g.statePath, limit: uint32(g.limit)}
	if !noSync {
		if err := r.syncAll(ctx, cid, g.full, true); err != nil {
			return err
		}
	}
	eventErr := make(chan error, 1)
	go func() {
		eventErr <- r.consumeEvents(ctx, cid, true, nil)
	}()

	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		id, err := newUUIDv7()
		if err != nil {
			fmt.Fprintf(stderr, "imcli: %v\n", err)
			continue
		}
		resp, err := c.SendText(ctx, cid, line, id)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			fmt.Fprintf(stderr, "imcli: 发送失败: %v\n", err)
			continue
		}
		out.SendAck(resp)
	}
	scanErr := scanner.Err()
	cancel()
	_ = c.Close()
	<-eventErr
	if scanErr != nil {
		return scanErr
	}
	return nil
}

func cmdSync(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid string
	if _, err := parseCmdFlags("sync", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "also sync channel events for this conversation cid")
	}); err != nil {
		return err
	}
	st, err := state.Load(g.statePath)
	if err != nil {
		return err
	}
	ctx, cancel := signalContext()
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	r := &runner{c: c, st: st, out: out, log: log, selfUID: c.AuthResp().GetUid(), statePath: g.statePath, limit: uint32(g.limit)}
	if err := r.syncAll(ctx, cid, g.full, false); err != nil {
		return err
	}
	out.Info("SYNC_OK", "uid", r.selfUID, "user_seq", st.UserSeqValue(),
		"conv_sync_ts", st.ConvSyncTsValue(), "cid", cid)
	return nil
}

func cmdMarkRead(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid string
	var seq uint64
	if _, err := parseCmdFlags("mark-read", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "conversation cid")
		fs.Uint64Var(&seq, "seq", 0, "read position (channel_seq)")
	}); err != nil {
		return err
	}
	if cid == "" {
		return errors.New("--cid 不能为空")
	}
	if seq == 0 {
		return errors.New("--seq 必须大于 0")
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	resp, err := c.MarkRead(ctx, cid, seq)
	if err != nil {
		return err
	}
	out.MarkReadAck(resp)
	return nil
}

func cmdConvSettings(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var cid string
	var pinned, muted bool
	if _, err := parseCmdFlags("conv-settings", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&cid, "cid", "", "conversation cid")
		fs.BoolVar(&pinned, "pinned", false, "target pinned state")
		fs.BoolVar(&muted, "muted", false, "target muted state")
	}); err != nil {
		return err
	}
	if cid == "" {
		return errors.New("--cid 不能为空")
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetConvSettings(ctx, cid, pinned, muted); err != nil {
		return err
	}
	out.Info("OK SET_CONV_SETTINGS", "cid", cid, "pinned", pinned, "muted", muted)
	return nil
}

func cmdConvCreate(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	var peer string
	positional, err := parseCmdFlags("conv-create", stderr, args, func(fs *flag.FlagSet) {
		fs.StringVar(&peer, "peer", "", "peer uid")
	})
	if err != nil {
		return err
	}
	if peer == "" && len(positional) > 0 {
		peer = positional[0]
	}
	if peer == "" {
		return errors.New("--peer 不能为空")
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	conv, err := c.CreateConversation(ctx, peer)
	if err != nil {
		return err
	}
	out.Conversation(conv)
	return nil
}

func cmdPing(g *globalOpts, args []string, stderr io.Writer, out *printer, log *slog.Logger) error {
	if _, err := parseCmdFlags("ping", stderr, args, func(fs *flag.FlagSet) {}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	c, err := g.dial(ctx, log)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	start := time.Now()
	if err := c.Ping(ctx); err != nil {
		return err
	}
	rtt := time.Since(start)
	out.Info("PONG", "uid", c.AuthResp().GetUid(), "rtt", rtt.Round(time.Microsecond).String(),
		"heartbeat_sec", c.AuthResp().GetHeartbeatSec(), "user_seq", c.AuthResp().GetUserSeq())
	return nil
}
