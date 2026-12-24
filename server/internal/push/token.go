// Package push 实现推送 token 注册与后续离线推送基础（P11-3 / P9）。
package push

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

var supportedProviders = map[string]bool{
	"apns": true, "fcm": true, "huawei": true, "honor": true,
	"xiaomi": true, "oppo": true, "vivo": true, "meizu": true,
}

// TokenService 处理 CMD_SET_PUSH_TOKEN (704)：按 (uid, device_id) 绑定推送 token，
// 保证同一推送 token 只归属一个当前用户/设备（换账号登录时清理旧绑定）。
type TokenService struct {
	db  *sql.DB
	now func() time.Time
}

func NewTokenService(db *sql.DB) (*TokenService, error) {
	if db == nil {
		return nil, errors.New("push: db 不能为空")
	}
	return &TokenService{db: db, now: time.Now}, nil
}

func (s *TokenService) HandleSetPushToken(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil || req.UID == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if err := channel.ValidateUID(req.UID); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" || len(deviceID) > 64 {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "device_id 缺失或超长")
	}
	var pb userv1.SetPushTokenReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	token := strings.TrimSpace(pb.Token)
	provider := strings.ToLower(strings.TrimSpace(pb.Provider))
	if len(token) > 512 {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "push token 长度不能超过 512 字节")
	}
	if token != "" {
		if !supportedProviders[provider] {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "未知的推送 provider: "+pb.Provider)
		}
	}

	platform := int8(2)
	if provider == "apns" {
		platform = 1
	}
	nowMs := s.now().UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, wrapTokenInternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	if err := q.EnsureDevicePush(ctx, sqlcgen.EnsureDevicePushParams{
		Uid: req.UID, DeviceID: deviceID, Platform: platform, DeviceClass: "mobile",
		LastLoginAt: nowMs, LastActiveAt: nowMs,
	}); err != nil {
		return nil, wrapTokenInternal(err)
	}
	if token == "" {
		if err := q.ClearPushToken(ctx, sqlcgen.ClearPushTokenParams{Uid: req.UID, DeviceID: deviceID}); err != nil {
			return nil, wrapTokenInternal(err)
		}
	} else {
		if err := q.ClearOtherPushTokens(ctx, sqlcgen.ClearOtherPushTokensParams{
			PushToken: token, Uid: req.UID, DeviceID: deviceID,
		}); err != nil {
			return nil, wrapTokenInternal(err)
		}
		if err := q.SetPushToken(ctx, sqlcgen.SetPushTokenParams{
			PushProvider: provider, PushToken: token, Uid: req.UID, DeviceID: deviceID,
		}); err != nil {
			return nil, wrapTokenInternal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, wrapTokenInternal(err)
	}
	return nil, nil
}

// HandleLogout 处理 CMD_LOGOUT (104)：标记设备已登出并清除推送 token 与 provider。
// 登出后的设备不再参与离线推送，重新登录或重新上报 token 时 EnsureDevicePush 会恢复 logged_out=0。
func (s *TokenService) HandleLogout(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil || req.UID == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if err := channel.ValidateUID(req.UID); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" || len(deviceID) > 64 {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "device_id 缺失或超长")
	}
	q := sqlcgen.New(s.db)
	if _, err := q.LogoutDevicePush(ctx, sqlcgen.LogoutDevicePushParams{
		Uid: req.UID, DeviceID: deviceID,
	}); err != nil {
		return nil, wrapTokenInternal(err)
	}
	return nil, nil
}

// InvalidateToken 在推送通道判定 token 已失效时清理对应绑定（APNs 410 / FCM UNREGISTERED 等），返回清理行数。
func (s *TokenService) InvalidateToken(ctx context.Context, provider, token string) (int64, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	token = strings.TrimSpace(token)
	if provider == "" || token == "" {
		return 0, nil
	}
	q := sqlcgen.New(s.db)
	n, err := q.ClearPushTokenByProviderToken(ctx, sqlcgen.ClearPushTokenByProviderTokenParams{
		PushProvider: provider, PushToken: token,
	})
	if err != nil {
		return 0, wrapTokenInternal(err)
	}
	return n, nil
}

// CleanupStaleTokens 清理已登出或超过 maxIdle 未活跃设备残留的推送 token。
// 分批执行并限制单轮最大批次数，避免长时间占锁；maxIdle<=0 默认 30 天，batchSize<=0 默认 500。
func (s *TokenService) CleanupStaleTokens(ctx context.Context, maxIdle time.Duration, batchSize int) (int64, error) {
	if maxIdle <= 0 {
		maxIdle = 30 * 24 * time.Hour
	}
	if batchSize <= 0 {
		batchSize = 500
	}
	q := sqlcgen.New(s.db)
	cutoffMs := s.now().Add(-maxIdle).UnixMilli()
	var total int64
	for i := 0; i < 100; i++ {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := q.ClearStalePushTokens(ctx, sqlcgen.ClearStalePushTokensParams{
			LastActiveAt: cutoffMs, Limit: int32(batchSize),
		})
		if err != nil {
			return total, wrapTokenInternal(err)
		}
		total += n
		if n < int64(batchSize) {
			break
		}
	}
	return total, nil
}

func wrapTokenInternal(err error) error {
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
