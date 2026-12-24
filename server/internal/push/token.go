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

func wrapTokenInternal(err error) error {
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
