// Package message 实现消息发送主链路（P3-5 起）。
//
// # SEND_MSG（cmd 200）流程
//
//  1. 参数校验：cid、client_msg_id、消息类型与内容；
//  2. 幂等检查：按 (cid, sender, client_msg_id) 查询 messages，命中直接返回原
//     seq / msg_id / created_at（重复请求、断线重试不会重复写入）；
//  3. 内容校验：按消息类型解码 Content，校验必填字段、URL、数值与长度；
//  4. 发送前校验：会话存在且状态正常，当前用户是成员，频道类型允许用户发送；
//  5. 生成 msg_id（Snowflake）；
//  6. 事务落库（MySQLStore.SendMessage）：
//     - seqgen 在事务内分配 channel_seq，同时推进 msg_count / last_msg_seq / last_msg_at；
//     - 写 messages、channel_events（payload 为完整 Event{type=message.new, payload=Message}）；
//     - 推进发送者自己的 user_conversations.read_seq / read_msg_index；
//  7. 返回 ACK（SendMsgResp）。
//
// 并发重复请求（同一幂等键同时到达）依赖 messages.uk_client 唯一索引：
// 败者命中唯一键冲突（ErrDuplicateKey）后回滚事务，重新查出胜者写入的消息并
// 返回相同的 ACK。
//
// 落库成功后，若配置了 EventPublisher，会在后台异步执行在线扩散（P3-6）：
// 查成员在线路由 → 按网关聚合 → 批量 Push 完整事件；投递失败不影响 ACK。
package message

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const (
	maxCIDLen         = 140
	maxClientMsgIDLen = 64
	maxContentBytes   = 64 * 1024
	maxContentURLLen  = 2048
	maxFileNameLen    = 255
	maxFormatLen      = 32
	maxMIMELen        = 128
	maxCustomTypeLen  = 64
	maxCommandTextLen = 500
	fallbackTextMax   = 5000
	// fanoutTimeout 是异步在线投递的总超时（查路由 + 各网关 Push）。
	// 不阻塞 ACK；超时或失败只影响实时推送，客户端仍可通过 sync 补齐。
	fanoutTimeout = 5 * time.Second
)

// ConfigProvider 返回当前生效配置（*config.Store / 角色 configProvider 满足）。
type ConfigProvider interface {
	Get() *config.Config
}

// TypeProvider 按 ConvType 查询频道类型配置（*channeltype.Registry 满足）。
type TypeProvider interface {
	ByConvType(ct channelv1.ConvType) (channeltype.Type, bool)
}

// IDGenerator 生成全局唯一 msg_id（*snowflake.Node 满足）。
type IDGenerator interface {
	Next() (int64, error)
}

// EventPublisher 是在线事件扩散能力（*fanout.Publisher 满足）。
// 可为 nil：只写库不实时推送（单元测试或暂未装配 fanout 时）。
type EventPublisher interface {
	PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error
}

// ChannelEventProducer 把会话事件写入 Kafka im.channel.events（*kafka.Producer 满足）。
// 可为 nil：只写库不写 Kafka（单元测试或暂未装配时）。
type ChannelEventProducer interface {
	PublishChannelEvent(ctx context.Context, event *eventv1.Event) error
}

type UserEventProducer interface {
	PublishUserEvent(ctx context.Context, uid string, event *eventv1.Event) error
}

// Options 是 New 的参数。Store、IDs、Config、Types 均必填。
type Options struct {
	Store  Store
	IDs    IDGenerator
	Config ConfigProvider
	Types  TypeProvider
	// Publisher 是异步在线投递（fanout），可为 nil。
	Publisher EventPublisher
	// Kafka 是异步 Kafka 生产（im.channel.events），可为 nil。
	Kafka ChannelEventProducer
	// UserKafka 是异步用户事件生产（im.user.events），可为 nil。
	UserKafka UserEventProducer
	// Logger 可为 nil。
	Logger *slog.Logger
	// Clock 注入时钟，仅供测试；默认 time.Now。
	Clock func() time.Time
	// ExtraChecks 在默认内置校验之后、ModerationCheck 预留环节之前追加的自定义校验。
	ExtraChecks []Check
}

// Service 是消息业务逻辑。除可注入的时钟外无状态，并发安全。
type Service struct {
	store     Store
	ids       IDGenerator
	cfg       ConfigProvider
	types     TypeProvider
	pub       EventPublisher
	kafka     ChannelEventProducer
	userKafka UserEventProducer
	log       *slog.Logger
	clock     func() time.Time
	checks    []Check
}

// New 创建 Service。依赖缺失返回错误。
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("message: Store 不能为 nil")
	}
	if opts.IDs == nil {
		return nil, errors.New("message: IDGenerator 不能为 nil")
	}
	if opts.Config == nil {
		return nil, errors.New("message: ConfigProvider 不能为 nil")
	}
	if opts.Types == nil {
		return nil, errors.New("message: TypeProvider 不能为 nil")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	s := &Service{
		store:     opts.Store,
		ids:       opts.IDs,
		cfg:       opts.Config,
		types:     opts.Types,
		pub:       opts.Publisher,
		kafka:     opts.Kafka,
		userKafka: opts.UserKafka,
		log:       log,
		clock:     clock,
	}
	s.checks = s.buildChecks(opts.ExtraChecks)
	return s, nil
}

// Handle 是 logic.Server 的 SEND_MSG 处理器：解码请求后调用 Send。
func (s *Service) Handle(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.SendMsgReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.Send(ctx, req.UID, &pb)
}

// Send 发送一条消息并返回 ACK。错误均为 *errs.Error 或可包装的底层错误。
func (s *Service) Send(ctx context.Context, senderUID string, req *messagev1.SendMsgReq) (*messagev1.SendMsgResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("message: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateSendParams(senderUID, req); err != nil {
		return nil, err
	}

	// 1) 幂等检查优先于内容/会话校验：同一幂等键的重试直接拿回原 ACK。
	existing, err := s.store.FindMessageByClientID(ctx, req.Cid, senderUID, req.ClientMsgId)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if existing != nil {
		return respFromStored(existing), nil
	}

	// 2) 消息类型与内容校验。
	if err := s.validateSendContent(ctx, req.Type, req.Content); err != nil {
		return nil, err
	}

	// 3) 发送前校验链：Channel -> Disabled -> Muted -> (RateLimit，P7-6) -> 自定义 -> Moderation 预留。
	sc := &SendContext{SenderUID: senderUID, Req: req, IsAdmin: perm.RoleFromContext(ctx) == auth.RoleAdmin}
	for _, check := range s.checks {
		if check == nil {
			continue
		}
		if err := check.Check(ctx, sc); err != nil {
			return nil, err
		}
	}
	ch := sc.Channel

	// 4) 生成全局唯一 msg_id。
	rawID, err := s.ids.Next()
	if err != nil {
		return nil, wrapInternal(err)
	}
	if rawID <= 0 {
		return nil, errs.Wrap(fmt.Errorf("message: snowflake 返回非正 msg_id %d", rawID),
			commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	msgID := uint64(rawID)
	now := s.clock().UnixMilli()

	// 5) 事务落库。
	out, err := s.store.SendMessage(ctx, SendInput{
		CID:         req.Cid,
		SenderUID:   senderUID,
		ClientMsgID: req.ClientMsgId,
		MsgType:     req.Type,
		Content:     req.Content,
		MsgID:       msgID,
		Now:         now,
	})
	if err != nil {
		if errors.Is(err, ErrDuplicateKey) {
			// 并发重复请求：胜者已提交，重新查出它的消息返回相同 ACK。
			existing, findErr := s.store.FindMessageByClientID(ctx, req.Cid, senderUID, req.ClientMsgId)
			if findErr != nil {
				return nil, wrapInternal(findErr)
			}
			if existing != nil {
				return respFromStored(existing), nil
			}
			// 唯一键冲突不是来自幂等键（例如 msg_id 冲突），不能当成成功。
			return nil, errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
		}
		if errors.Is(err, seqgen.ErrChannelNotFound) {
			// 校验后会话被解散/删除的竞态。
			return nil, errs.ErrConvNotFound
		}
		return nil, wrapInternal(err)
	}
	resp := &messagev1.SendMsgResp{
		Cid:         req.Cid,
		Seq:         out.Seq,
		MsgId:       msgID,
		CreatedAt:   out.CreatedAt,
		ClientMsgId: req.ClientMsgId,
	}
	// 异步在线投递，不阻塞 ACK；失败不影响已落库的消息。
	s.publishAsync(ctx, ch, senderUID, out.Event)
	return resp, nil
}

// publishAsync 在后台把刚落库的完整事件写入 Kafka（im.channel.events）
// 并推给频道成员的在线设备。
// 使用脱离请求取消/超时的上下文（handler 返回后请求 ctx 会被取消），
// 带独立总超时，防止慢网关堆积 goroutine。
func (s *Service) publishAsync(ctx context.Context, ch *sqlcgen.Channel, senderUID string, event *eventv1.Event) {
	if (s.pub == nil && s.kafka == nil) || ch == nil || event == nil {
		return
	}
	base := context.WithoutCancel(ctx)
	asyncOnly := s.kafka != nil && s.largeGroup(ch)
	go func() {
		fctx, cancel := context.WithTimeout(base, fanoutTimeout)
		defer cancel()
		if s.kafka != nil {
			if err := s.kafka.PublishChannelEvent(fctx, event); err != nil {
				s.log.WarnContext(fctx, "Kafka 会话事件写入失败",
					"cid", ch.Cid, "event_type", event.GetType(), "err", err)
			}
		}
		if asyncOnly || s.pub == nil {
			return
		}
		recipients, err := s.recipients(fctx, ch, senderUID)
		if err != nil {
			s.log.WarnContext(fctx, "fanout 解析接收者失败", "cid", ch.Cid, "err", err)
			return
		}
		if len(recipients) == 0 {
			return
		}
		// Publisher 的 PublishEvent 内部会记录投递失败日志。
		_ = s.pub.PublishEvent(fctx, recipients, event)
	}()
}

func (s *Service) publishUserAsync(ctx context.Context, uid string, event *eventv1.Event) {
	if (s.pub == nil && s.userKafka == nil) || uid == "" || event == nil {
		return
	}
	base := context.WithoutCancel(ctx)
	go func() {
		fctx, cancel := context.WithTimeout(base, fanoutTimeout)
		defer cancel()
		if s.userKafka != nil {
			if err := s.userKafka.PublishUserEvent(fctx, uid, event); err != nil {
				s.log.WarnContext(fctx, "Kafka 用户事件写入失败", "uid", uid, "event_type", event.GetType(), "err", err)
			}
		}
		if s.pub != nil {
			_ = s.pub.PublishEvent(fctx, []string{uid}, event)
		}
	}()
}

func (s *Service) largeGroup(ch *sqlcgen.Channel) bool {
	if channelv1.ConvType(ch.Type) != channelv1.ConvType_CONV_TYPE_GROUP || s.types == nil {
		return false
	}
	typ, ok := s.types.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP)
	return ok && typ.FullPushThreshold > 0 && ch.MemberCount > int32(typ.FullPushThreshold)
}

// recipients 返回应接收该频道事件的成员 uid（含发送者本人的其他在线设备）。
func (s *Service) recipients(ctx context.Context, ch *sqlcgen.Channel, senderUID string) ([]string, error) {
	switch channelv1.ConvType(ch.Type) {
	case channelv1.ConvType_CONV_TYPE_SINGLE:
		a, b, err := channel.ParseSingleCID(ch.Cid)
		if err != nil {
			return nil, fmt.Errorf("message: 解析单聊 cid %s: %w", ch.Cid, err)
		}
		return []string{a, b}, nil
	case channelv1.ConvType_CONV_TYPE_GROUP:
		return s.store.ListChannelMemberUIDs(ctx, ch.Cid)
	case channelv1.ConvType_CONV_TYPE_SYSTEM:
		if uid, ok := strings.CutPrefix(ch.Cid, "n:"); ok && uid != "" {
			return []string{uid}, nil
		}
		return nil, nil
	default:
		return nil, nil
	}
}

func respFromStored(m *sqlcgen.Message) *messagev1.SendMsgResp {
	return &messagev1.SendMsgResp{
		Cid:         m.Cid,
		Seq:         m.Seq,
		MsgId:       m.MsgID,
		CreatedAt:   m.CreatedAt,
		ClientMsgId: m.ClientMsgID,
	}
}

func validateSendParams(senderUID string, req *messagev1.SendMsgReq) error {
	if senderUID == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if req.Cid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(req.Cid) > maxCIDLen {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	if hasControl(req.Cid) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
	}
	if req.ClientMsgId == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "client_msg_id 不能为空")
	}
	if utf8.RuneCountInString(req.ClientMsgId) > maxClientMsgIDLen {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "client_msg_id 过长")
	}
	if hasControl(req.ClientMsgId) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "client_msg_id 含非法字符")
	}
	return nil
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func (s *Service) validateSendContent(ctx context.Context, msgType messagev1.MsgType, content []byte) error {
	if msgType == messagev1.MsgType_MSG_SYSTEM {
		if perm.RoleFromContext(ctx) != auth.RoleAdmin {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "系统通知只能由服务端发送")
		}
		if len(content) == 0 || len(content) > maxContentBytes {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "系统通知内容长度非法")
		}
		var c messagev1.SystemNoticeContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if c.Text == "" && len(c.Data) == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "系统通知 text 和 data 不能同时为空")
		}
		return nil
	}
	return s.validateContent(msgType, content)
}

// checkChannel 执行 ChannelCheck：会话状态正常、频道类型允许发送、发送者是成员（admin 可豁免类型与成员限制）。
func (s *Service) checkChannel(ctx context.Context, senderUID string, ch *sqlcgen.Channel) error {
	isAdmin := perm.RoleFromContext(ctx) == auth.RoleAdmin
	if ch.Status != 1 {
		if ch.Type == int8(channelv1.ConvType_CONV_TYPE_GROUP) {
			return errs.ErrGroupDismissed
		}
		return errs.ErrConvNotFound
	}
	convType := channelv1.ConvType(ch.Type)
	typ, ok := s.types.ByConvType(convType)
	if !ok || !typ.Enabled {
		return errs.New(commonv1.Code_CODE_MSG_FORBIDDEN, "该会话类型不允许发送消息")
	}
	if !typ.AllowUserSend && !isAdmin {
		return errs.New(commonv1.Code_CODE_MSG_FORBIDDEN, "该会话类型不允许用户发送消息")
	}
	if isAdmin {
		return nil
	}

	switch convType {
	case channelv1.ConvType_CONV_TYPE_SINGLE:
		// 单聊成员就是 cid 中的两个 uid。
		if _, err := channel.SinglePeer(ch.Cid, senderUID); err != nil {
			return errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_GROUP:
		member, err := s.store.GetChannelMember(ctx, ch.Cid, senderUID)
		if err != nil {
			return wrapInternal(err)
		}
		if member == nil {
			return errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_SYSTEM:
		if ch.Cid != "n:"+senderUID {
			return errs.ErrNotMember
		}
	default:
		return errs.ErrNotMember
	}
	return nil
}

// validateContent 校验类型、protobuf 编码及各内容类型的必填字段。
func (s *Service) validateContent(msgType messagev1.MsgType, content []byte) error {
	if len(content) == 0 {
		return errs.New(commonv1.Code_CODE_MSG_INVALID, "消息内容不能为空")
	}
	if len(content) > maxContentBytes {
		return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "消息内容不能超过 %d 字节", maxContentBytes)
	}
	switch msgType {
	case messagev1.MsgType_MSG_TEXT:
		var c messagev1.TextContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		n := utf8.RuneCountInString(c.Text)
		if n == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "文本内容不能为空")
		}
		max := s.textMaxLen()
		if n > max {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "文本消息长度不能超过 %d 字符", max)
		}
	case messagev1.MsgType_MSG_IMAGE:
		var c messagev1.ImageContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if err := validateContentURL(c.Url, "url", true); err != nil {
			return err
		}
		if err := validateContentURL(c.ThumbUrl, "thumb_url", false); err != nil {
			return err
		}
		if c.Width == 0 || c.Height == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "图片宽高必须大于 0")
		}
		if c.Size == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "图片大小必须大于 0")
		}
		if err := validateFormat(c.Format); err != nil {
			return err
		}
	case messagev1.MsgType_MSG_VOICE:
		var c messagev1.VoiceContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if err := validateContentURL(c.Url, "url", true); err != nil {
			return err
		}
		if c.DurationMs == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "语音时长必须大于 0")
		}
		if c.Size == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "语音大小必须大于 0")
		}
		if err := validateFormat(c.Format); err != nil {
			return err
		}
	case messagev1.MsgType_MSG_VIDEO:
		var c messagev1.VideoContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if err := validateContentURL(c.Url, "url", true); err != nil {
			return err
		}
		if err := validateContentURL(c.CoverUrl, "cover_url", false); err != nil {
			return err
		}
		if c.DurationMs == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "视频时长必须大于 0")
		}
		if c.Width == 0 || c.Height == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "视频宽高必须大于 0")
		}
		if c.Size == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "视频大小必须大于 0")
		}
	case messagev1.MsgType_MSG_FILE:
		var c messagev1.FileContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if err := validateContentURL(c.Url, "url", true); err != nil {
			return err
		}
		if strings.TrimSpace(c.Name) == "" {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "文件名不能为空")
		}
		if utf8.RuneCountInString(c.Name) > maxFileNameLen {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "文件名不能超过 %d 字符", maxFileNameLen)
		}
		if hasControl(c.Name) || strings.ContainsAny(c.Name, `/\\`) {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "文件名含非法字符")
		}
		if c.Size == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "文件大小必须大于 0")
		}
		if len(c.Mime) > maxMIMELen {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "MIME 不能超过 %d 字节", maxMIMELen)
		}
		if !strings.Contains(c.Mime, "/") {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "MIME 格式错误")
		}
		if _, _, err := mime.ParseMediaType(c.Mime); err != nil {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "MIME 格式错误")
		}
	case messagev1.MsgType_MSG_COMMAND:
		var c messagev1.CommandContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if c.Text == "" && len(c.Data) == 0 {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "命令消息的 text 和 data 不能同时为空")
		}
		if utf8.RuneCountInString(c.Text) > maxCommandTextLen {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "命令消息文本不能超过 %d 字符", maxCommandTextLen)
		}
	case messagev1.MsgType_MSG_CUSTOM:
		var c messagev1.CustomContent
		if err := unmarshalContent(content, &c); err != nil {
			return err
		}
		if strings.TrimSpace(c.CustomType) == "" {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "custom_type 不能为空")
		}
		if utf8.RuneCountInString(c.CustomType) > maxCustomTypeLen {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "custom_type 不能超过 %d 字符", maxCustomTypeLen)
		}
		if hasControl(c.CustomType) {
			return errs.New(commonv1.Code_CODE_MSG_INVALID, "custom_type 含非法字符")
		}
	case messagev1.MsgType_MSG_SYSTEM:
		return errs.New(commonv1.Code_CODE_MSG_INVALID, "系统通知只能由服务端发送")
	default:
		return errs.New(commonv1.Code_CODE_MSG_INVALID, "不支持的消息类型")
	}
	return nil
}

func unmarshalContent(content []byte, dst proto.Message) error {
	if err := proto.Unmarshal(content, dst); err != nil {
		return errs.Wrap(err, commonv1.Code_CODE_MSG_INVALID, "消息内容格式错误")
	}
	return nil
}

func validateContentURL(raw, field string, required bool) error {
	if raw == "" {
		if required {
			return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "%s 不能为空", field)
		}
		return nil
	}
	if len(raw) > maxContentURLLen {
		return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "%s 不能超过 %d 字节", field, maxContentURLLen)
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "%s 必须是有效的 HTTP(S) URL", field)
	}
	return nil
}

func validateFormat(format string) error {
	if format == "" {
		return errs.New(commonv1.Code_CODE_MSG_INVALID, "format 不能为空")
	}
	if len(format) > maxFormatLen {
		return errs.Newf(commonv1.Code_CODE_MSG_INVALID, "format 不能超过 %d 字节", maxFormatLen)
	}
	for i := 0; i < len(format); i++ {
		c := format[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || strings.ContainsRune("-+._", rune(c)) {
			continue
		}
		return errs.New(commonv1.Code_CODE_MSG_INVALID, "format 含非法字符")
	}
	return nil
}

func (s *Service) textMaxLen() int {
	if s.cfg != nil {
		if cfg := s.cfg.Get(); cfg != nil && cfg.Gateway.Client.TextMaxLen > 0 {
			return int(cfg.Gateway.Client.TextMaxLen)
		}
	}
	return fallbackTextMax
}

// wrapInternal 把底层错误转为 10001，保留 context 错误以便上层映射 10004，
// 已有的 *errs.Error 原样保留。
func wrapInternal(err error) error {
	if err == nil {
		return nil
	}
	var ee *errs.Error
	if errors.As(err, &ee) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
