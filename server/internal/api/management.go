package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/pkg/errs"
	"google.golang.org/protobuf/proto"
)

// UserRepository 是管理 API 直接读写的用户与会话表能力（*sqlcgen.Queries 满足）。
type UserRepository interface {
	GetUser(ctx context.Context, uid string) (sqlcgen.User, error)
	UpsertUser(ctx context.Context, arg sqlcgen.UpsertUserParams) error
	SetUserStatus(ctx context.Context, arg sqlcgen.SetUserStatusParams) error
	BumpTokenVersion(ctx context.Context, arg sqlcgen.BumpTokenVersionParams) error
	GetChannel(ctx context.Context, cid string) (sqlcgen.Channel, error)
}

// TokenIssuer 签发 JWT（*auth.Keys 满足）。
type TokenIssuer interface {
	Issue(uid string, opts auth.IssueOptions) (string, time.Time, error)
}

// ManagementHandler 实现 P12-2 服务端管理 API。业务处理器经 Logic gRPC 调用，
// 用户资料与 token_version 走 MySQL（sqlc）。
type ManagementHandler struct {
	DB    UserRepository
	Keys  TokenIssuer
	Logic LogicCaller
	Now   func() time.Time
}

func (h *ManagementHandler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *ManagementHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/tokens", http.HandlerFunc(h.issueToken))
	mux.Handle("POST /api/v1/users", http.HandlerFunc(h.importUsers))
	mux.Handle("GET /api/v1/users/{uid}", http.HandlerFunc(h.getUser))
	mux.Handle("PUT /api/v1/users/{uid}", http.HandlerFunc(h.updateUser))
	mux.Handle("POST /api/v1/users/{uid}/status", http.HandlerFunc(h.setUserStatus))
	mux.Handle("POST /api/v1/users/{uid}/revoke-tokens", http.HandlerFunc(h.revokeTokens))
	mux.Handle("POST /api/v1/messages", http.HandlerFunc(h.sendMessage))
	mux.Handle("POST /api/v1/groups", http.HandlerFunc(h.createGroup))
	mux.Handle("GET /api/v1/groups/{cid}", http.HandlerFunc(h.getGroup))
	mux.Handle("GET /api/v1/groups/{cid}/members", http.HandlerFunc(h.getMembers))
	mux.Handle("POST /api/v1/groups/{cid}/members", http.HandlerFunc(h.manageMembers))
	mux.Handle("GET /api/v1/conversations", http.HandlerFunc(h.listConversations))
	mux.Handle("GET /api/v1/conversations/{cid}", http.HandlerFunc(h.getConversation))
	mux.Handle("GET /api/v1/conversations/{cid}/messages", http.HandlerFunc(h.getMessages))
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求 JSON 非法")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求包含多余 JSON")
	}
	return nil
}

func writeOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
}

type tokenRequest struct {
	UID    string `json:"uid"`
	Role   string `json:"role"`
	TTLSec int64  `json:"ttl_sec"`
}

func (h *ManagementHandler) issueToken(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if h.Keys == nil || h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "token 服务未配置"))
		return
	}
	if err := channel.ValidateUID(req.UID); err != nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法"))
		return
	}
	role := auth.Role(req.Role)
	if role == "" {
		role = auth.RoleUser
	}
	if role != auth.RoleUser && role != auth.RoleAdmin {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "role 必须为 user 或 admin"))
		return
	}
	if req.TTLSec < 0 || req.TTLSec > 30*24*3600 {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "ttl_sec 必须在 0–2592000 之间"))
		return
	}
	ctx := r.Context()
	tv, err := h.ensureUserTokenVersion(ctx, req.UID)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	tok, exp, err := h.Keys.Issue(req.UID, auth.IssueOptions{Role: role, TokenVersion: tv, TTL: time.Duration(req.TTLSec) * time.Second})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, map[string]any{"uid": req.UID, "token": tok, "expires_at": exp.UnixMilli(), "token_version": tv})
}

func (h *ManagementHandler) ensureUserTokenVersion(ctx context.Context, uid string) (int64, error) {
	u, err := h.DB.GetUser(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) {
		now := h.now().UnixMilli()
		if upErr := h.DB.UpsertUser(ctx, sqlcgen.UpsertUserParams{Uid: uid, Status: 1, CreatedAt: now, UpdatedAt: now}); upErr != nil {
			return 0, upErr
		}
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	return int64(u.TokenVersion), nil
}

type userInput struct {
	UID      string `json:"uid"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Extra    string `json:"extra"`
}

func validateUserInput(u *userInput) error {
	if err := channel.ValidateUID(u.UID); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法: "+u.UID)
	}
	if utf8.RuneCountInString(u.Nickname) > 64 || utf8.RuneCountInString(u.Avatar) > 512 || len(u.Extra) > 4096 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "用户资料字段超长: "+u.UID)
	}
	return nil
}

func (h *ManagementHandler) upsertOne(ctx context.Context, in *userInput) error {
	if err := validateUserInput(in); err != nil {
		return err
	}
	now := h.now().UnixMilli()
	return h.DB.UpsertUser(ctx, sqlcgen.UpsertUserParams{
		Uid: in.UID, Nickname: in.Nickname, Avatar: in.Avatar,
		Extra:  sql.NullString{String: in.Extra, Valid: in.Extra != ""},
		Status: 1, CreatedAt: now, UpdatedAt: now,
	})
}

func (h *ManagementHandler) importUsers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Users []userInput `json:"users"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if len(req.Users) == 0 || len(req.Users) > 100 {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "users 数量必须在 1–100 之间"))
		return
	}
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	for i := range req.Users {
		if err := h.upsertOne(r.Context(), &req.Users[i]); err != nil {
			writeAPIError(w, err)
			return
		}
	}
	writeOK(w, map[string]any{"count": len(req.Users)})
}

func userView(u *sqlcgen.User) map[string]any {
	return map[string]any{
		"uid": u.Uid, "nickname": u.Nickname, "avatar": u.Avatar, "extra": u.Extra.String,
		"status": u.Status, "token_version": u.TokenVersion, "created_at": u.CreatedAt, "updated_at": u.UpdatedAt,
	}
}

func (h *ManagementHandler) loadUser(ctx context.Context, uid string) (*sqlcgen.User, error) {
	u, err := h.DB.GetUser(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (h *ManagementHandler) getUser(w http.ResponseWriter, r *http.Request) {
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	u, err := h.loadUser(r.Context(), r.PathValue("uid"))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, userView(u))
}

func (h *ManagementHandler) updateUser(w http.ResponseWriter, r *http.Request) {
	var req userInput
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	uid := r.PathValue("uid")
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	if _, err := h.loadUser(r.Context(), uid); err != nil {
		writeAPIError(w, err)
		return
	}
	in := &userInput{UID: uid, Nickname: req.Nickname, Avatar: req.Avatar, Extra: req.Extra}
	if err := h.upsertOne(r.Context(), in); err != nil {
		writeAPIError(w, err)
		return
	}
	u, err := h.loadUser(r.Context(), uid)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, userView(u))
}

func (h *ManagementHandler) setUserStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status int8 `json:"status"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if req.Status != 1 && req.Status != 2 {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "status 必须为 1（正常）或 2（禁用）"))
		return
	}
	uid := r.PathValue("uid")
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	if _, err := h.loadUser(r.Context(), uid); err != nil {
		writeAPIError(w, err)
		return
	}
	if err := h.DB.SetUserStatus(r.Context(), sqlcgen.SetUserStatusParams{Uid: uid, Status: req.Status, UpdatedAt: h.now().UnixMilli()}); err != nil {
		writeAPIError(w, err)
		return
	}
	u, err := h.loadUser(r.Context(), uid)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, userView(u))
}

func (h *ManagementHandler) revokeTokens(w http.ResponseWriter, r *http.Request) {
	uid := r.PathValue("uid")
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	if _, err := h.loadUser(r.Context(), uid); err != nil {
		writeAPIError(w, err)
		return
	}
	if err := h.DB.BumpTokenVersion(r.Context(), sqlcgen.BumpTokenVersionParams{Uid: uid, UpdatedAt: h.now().UnixMilli()}); err != nil {
		writeAPIError(w, err)
		return
	}
	u, err := h.loadUser(r.Context(), uid)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, map[string]any{"uid": uid, "token_version": u.TokenVersion})
}

type sendMessageRequest struct {
	FromUID     string          `json:"from_uid"`
	ToUID       string          `json:"to_uid"`
	Cid         string          `json:"cid"`
	Type        json.RawMessage `json:"type"`
	Text        string          `json:"text"`
	Title       string          `json:"title"`
	Content     []byte          `json:"content"`
	ClientMsgID string          `json:"client_msg_id"`
}

func parseMsgType(raw json.RawMessage) (messagev1.MsgType, error) {
	if len(raw) == 0 {
		return messagev1.MsgType_MSG_TYPE_UNSPECIFIED, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch strings.ToLower(s) {
		case "text":
			return messagev1.MsgType_MSG_TEXT, nil
		case "image":
			return messagev1.MsgType_MSG_IMAGE, nil
		case "voice":
			return messagev1.MsgType_MSG_VOICE, nil
		case "video":
			return messagev1.MsgType_MSG_VIDEO, nil
		case "file":
			return messagev1.MsgType_MSG_FILE, nil
		case "command":
			return messagev1.MsgType_MSG_COMMAND, nil
		case "custom":
			return messagev1.MsgType_MSG_CUSTOM, nil
		case "system":
			return messagev1.MsgType_MSG_SYSTEM, nil
		default:
			return 0, errs.New(commonv1.Code_CODE_INVALID_PARAM, "未知的消息 type: "+s)
		}
	}
	var n int32
	if err := json.Unmarshal(raw, &n); err != nil || n < 0 {
		return 0, errs.New(commonv1.Code_CODE_INVALID_PARAM, "type 必须是字符串或整数")
	}
	return messagev1.MsgType(n), nil
}

func (h *ManagementHandler) sendMessage(w http.ResponseWriter, r *http.Request) {
	var req sendMessageRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if h.Logic == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "Logic 调用未配置"))
		return
	}
	cid := req.Cid
	if cid == "" && req.FromUID != "" && req.ToUID != "" {
		var err error
		cid, err = channel.SingleCID(req.FromUID, req.ToUID)
		if err != nil {
			writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法"))
			return
		}
	}
	if cid == "" || req.FromUID == "" {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "from_uid 必填，cid 或 to_uid 至少填一个"))
		return
	}
	mt, err := parseMsgType(req.Type)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	if mt == messagev1.MsgType_MSG_TYPE_UNSPECIFIED {
		mt = messagev1.MsgType_MSG_TEXT
	}
	content := req.Content
	if len(content) == 0 && (mt == messagev1.MsgType_MSG_TEXT || mt == messagev1.MsgType_MSG_SYSTEM) {
		if mt == messagev1.MsgType_MSG_SYSTEM {
			content, _ = proto.Marshal(&messagev1.SystemNoticeContent{Title: req.Title, Text: req.Text})
		} else {
			content, _ = proto.Marshal(&messagev1.TextContent{Text: req.Text})
		}
	}
	cmID := req.ClientMsgID
	if cmID == "" {
		cmID = "rest-" + randomHex(12)
	}
	out := &messagev1.SendMsgResp{}
	if err := h.Logic.Call(r.Context(), req.FromUID, "admin", framev1.Cmd_CMD_SEND_MSG, &messagev1.SendMsgReq{
		Cid: cid, Type: mt, Content: content, ClientMsgId: cmID,
	}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}

func (h *ManagementHandler) createGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerUID    string   `json:"owner_uid"`
		Name        string   `json:"name"`
		Avatar      string   `json:"avatar"`
		Notice      string   `json:"notice"`
		MemberUIDs  []string `json:"member_uids"`
		CreateReqID string   `json:"create_req_id"`
		Extra       []byte   `json:"extra"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	out := &channelv1.Conversation{}
	if err := h.Logic.Call(r.Context(), req.OwnerUID, "admin", framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: req.Name, Avatar: req.Avatar, Notice: req.Notice,
		MemberUids: req.MemberUIDs, CreateReqId: req.CreateReqID, Extra: req.Extra,
	}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}

func queryOperator(r *http.Request) string {
	uid := r.URL.Query().Get("operator_uid")
	if uid == "" {
		return "system"
	}
	return uid
}

func (h *ManagementHandler) getGroup(w http.ResponseWriter, r *http.Request) {
	out := &channelv1.GroupInfo{}
	if err := h.Logic.Call(r.Context(), queryOperator(r), "admin", framev1.Cmd_CMD_GET_GROUP,
		&channelv1.GetGroupReq{Cid: r.PathValue("cid")}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}

func (h *ManagementHandler) getMembers(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.ParseUint(r.URL.Query().Get("limit"), 10, 32)
	out := &channelv1.GetMembersResp{}
	if err := h.Logic.Call(r.Context(), queryOperator(r), "admin", framev1.Cmd_CMD_GET_MEMBERS,
		&channelv1.GetMembersReq{Cid: r.PathValue("cid"), Cursor: r.URL.Query().Get("cursor"), Limit: uint32(limit)}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}

func (h *ManagementHandler) manageMembers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action     string   `json:"action"`
		OperatorID string   `json:"operator_uid"`
		UIDs       []string `json:"uids"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	operator := req.OperatorID
	if operator == "" {
		operator = "system"
	}
	cid := r.PathValue("cid")
	switch req.Action {
	case "", "add":
		out := &channelv1.AddMembersResp{}
		if err := h.Logic.Call(r.Context(), operator, "admin", framev1.Cmd_CMD_ADD_MEMBERS,
			&channelv1.AddMembersReq{Cid: cid, Uids: req.UIDs}, out); err != nil {
			writeAPIError(w, err)
			return
		}
		writeOK(w, out)
	case "remove":
		if err := h.Logic.Call(r.Context(), operator, "admin", framev1.Cmd_CMD_REMOVE_MEMBERS,
			&channelv1.RemoveMembersReq{Cid: cid, Uids: req.UIDs}, nil); err != nil {
			writeAPIError(w, err)
			return
		}
		writeOK(w, map[string]any{"removed": len(req.UIDs)})
	default:
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "action 必须为 add 或 remove"))
	}
}

func (h *ManagementHandler) listConversations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	uid := q.Get("uid")
	if uid == "" {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 查询参数必填"))
		return
	}
	sinceTS, _ := strconv.ParseInt(q.Get("since_ts"), 10, 64)
	limit, _ := strconv.ParseUint(q.Get("limit"), 10, 32)
	out := &syncv1.SyncConversationsResp{}
	if err := h.Logic.Call(r.Context(), uid, "user", framev1.Cmd_CMD_SYNC_CONVERSATIONS, &syncv1.SyncConversationsReq{
		SinceTs: sinceTS, Cursor: q.Get("cursor"), Limit: uint32(limit),
	}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}

func (h *ManagementHandler) getConversation(w http.ResponseWriter, r *http.Request) {
	if h.DB == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "数据库未配置"))
		return
	}
	ch, err := h.DB.GetChannel(r.Context(), r.PathValue("cid"))
	if errors.Is(err, sql.ErrNoRows) {
		writeAPIError(w, errs.ErrConvNotFound)
		return
	}
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, map[string]any{
		"cid": ch.Cid, "type": ch.Type, "name": ch.Name, "avatar": ch.Avatar, "notice": ch.Notice,
		"owner_uid": ch.OwnerUid, "member_count": ch.MemberCount, "status": ch.Status,
		"max_seq": ch.MaxSeq, "min_seq": ch.MinSeq, "msg_count": ch.MsgCount, "mute_all": ch.MuteAll != 0,
		"created_at": ch.CreatedAt, "updated_at": ch.UpdatedAt,
	})
}

func (h *ManagementHandler) getMessages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	anchor, err := strconv.ParseUint(q.Get("anchor_seq"), 10, 64)
	if q.Get("anchor_seq") != "" && err != nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "anchor_seq 非法"))
		return
	}
	limit, _ := strconv.ParseUint(q.Get("limit"), 10, 32)
	dir := syncv1.PageDirection_PAGE_BEFORE
	if q.Get("direction") == "after" {
		dir = syncv1.PageDirection_PAGE_AFTER
	}
	out := &syncv1.GetMessagesResp{}
	if err := h.Logic.Call(r.Context(), queryOperator(r), "admin", framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{
		Cid: r.PathValue("cid"), AnchorSeq: anchor, Direction: dir, Limit: uint32(limit),
	}, out); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, out)
}
