package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type memUserRepo struct {
	users    map[string]*sqlcgen.User
	channels map[string]sqlcgen.Channel
	bumps    int
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{users: map[string]*sqlcgen.User{}, channels: map[string]sqlcgen.Channel{}}
}

func (m *memUserRepo) GetUser(_ context.Context, uid string) (sqlcgen.User, error) {
	u, ok := m.users[uid]
	if !ok {
		return sqlcgen.User{}, sql.ErrNoRows
	}
	return *u, nil
}

func (m *memUserRepo) UpsertUser(_ context.Context, arg sqlcgen.UpsertUserParams) error {
	if old, ok := m.users[arg.Uid]; ok {
		old.Nickname, old.Avatar, old.Extra, old.UpdatedAt = arg.Nickname, arg.Avatar, arg.Extra, arg.UpdatedAt
		return nil
	}
	m.users[arg.Uid] = &sqlcgen.User{Uid: arg.Uid, Nickname: arg.Nickname, Avatar: arg.Avatar, Extra: arg.Extra, Status: arg.Status, TokenVersion: 1, CreatedAt: arg.CreatedAt, UpdatedAt: arg.UpdatedAt}
	return nil
}

func (m *memUserRepo) SetUserStatus(_ context.Context, arg sqlcgen.SetUserStatusParams) error {
	if u, ok := m.users[arg.Uid]; ok {
		u.Status = arg.Status
	}
	return nil
}

func (m *memUserRepo) BumpTokenVersion(_ context.Context, arg sqlcgen.BumpTokenVersionParams) error {
	m.bumps++
	if u, ok := m.users[arg.Uid]; ok {
		u.TokenVersion++
	}
	return nil
}

func (m *memUserRepo) GetChannel(_ context.Context, cid string) (sqlcgen.Channel, error) {
	ch, ok := m.channels[cid]
	if !ok {
		return sqlcgen.Channel{}, sql.ErrNoRows
	}
	return ch, nil
}

type fakeIssuer struct {
	lastUID  string
	lastOpts auth.IssueOptions
}

func (f *fakeIssuer) Issue(uid string, opts auth.IssueOptions) (string, time.Time, error) {
	f.lastUID, f.lastOpts = uid, opts
	return "tok-" + uid, time.UnixMilli(100000), nil
}

func newMgmtServer(t *testing.T, repo UserRepository, issuer TokenIssuer, caller LogicCaller) http.Handler {
	t.Helper()
	cfg := testCfg()
	mgmt := &ManagementHandler{DB: repo, Keys: issuer, Logic: caller}
	srv, err := NewServer(ServerOptions{Config: staticConfig{cfg}, ExtraRoutes: mgmt.Register})
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler()
}

func doSigned(h http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := signedRequest(method, path, "k1", "secret-one", "", raw, time.Now())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w, m
}

func TestManagementTokenAndUsers(t *testing.T) {
	repo := newMemUserRepo()
	issuer := &fakeIssuer{}
	h := newMgmtServer(t, repo, issuer, &fakeLogicCaller{})

	w, m := doSigned(h, http.MethodPost, "/api/v1/tokens", map[string]any{"uid": "alice", "ttl_sec": 3600})
	if w.Code != http.StatusOK || issuer.lastOpts.TokenVersion != 1 || issuer.lastUID != "alice" {
		t.Fatalf("签发新用户 token 失败: %d %v (opts=%+v)", w.Code, m, issuer.lastOpts)
	}
	if repo.users["alice"] == nil || repo.users["alice"].TokenVersion != 1 {
		t.Fatal("新用户 token 签发后应自动建档")
	}

	w, m = doSigned(h, http.MethodPost, "/api/v1/users", map[string]any{
		"users": []map[string]any{{"uid": "alice", "nickname": "Alice"}, {"uid": "bob", "nickname": "Bob"}},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("批量导入用户失败: %d %v", w.Code, m)
	}
	if repo.users["alice"].Nickname != "Alice" {
		t.Fatal("Upsert 未更新昵称")
	}

	w, m = doSigned(h, http.MethodPost, "/api/v1/users/alice/revoke-tokens", nil)
	if w.Code != http.StatusOK || repo.users["alice"].TokenVersion != 2 {
		t.Fatalf("吊销 token 版本未增加: %d %v", w.Code, m)
	}

	w, m = doSigned(h, http.MethodPost, "/api/v1/tokens", map[string]any{"uid": "alice"})
	if w.Code != http.StatusOK || issuer.lastOpts.TokenVersion != 2 {
		t.Fatalf("token 应携带最新 token_version: %+v", issuer.lastOpts)
	}

	w, _ = doSigned(h, http.MethodPost, "/api/v1/users/alice/status", map[string]any{"status": 2})
	if w.Code != http.StatusOK || repo.users["alice"].Status != 2 {
		t.Fatal("禁用用户状态未写入")
	}
	w, _ = doSigned(h, http.MethodGet, "/api/v1/users/alice", nil)
	if w.Code != http.StatusOK {
		t.Fatal("查询用户失败")
	}
	w, _ = doSigned(h, http.MethodGet, "/api/v1/users/missing", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("不存在用户应 404, got %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodPost, "/api/v1/tokens", map[string]any{"uid": "alice", "role": "superadmin"})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 role 应 400, got %d", w.Code)
	}
}

func TestManagementMessagesAndGroups(t *testing.T) {
	repo := newMemUserRepo()
	caller := &fakeLogicCaller{}
	h := newMgmtServer(t, repo, &fakeIssuer{}, caller)

	w, m := doSigned(h, http.MethodPost, "/api/v1/messages", map[string]any{
		"from_uid": "a", "to_uid": "b", "text": "hi",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("代发消息参数解析/调用失败: %d %v", w.Code, m)
	}

	w, _ = doSigned(h, http.MethodPost, "/api/v1/groups", map[string]any{"owner_uid": "a", "name": "g"})
	if w.Code != http.StatusOK {
		t.Fatalf("建群调用失败: %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodPost, "/api/v1/groups/g:1/members", map[string]any{"action": "add", "uids": []string{"b"}})
	if w.Code != http.StatusOK {
		t.Fatalf("加群成员调用失败: %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodPost, "/api/v1/groups/g:1/members", map[string]any{"action": "remove", "uids": []string{"b"}})
	if w.Code != http.StatusOK {
		t.Fatalf("移除群成员调用失败: %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodGet, "/api/v1/conversations?uid=a", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("查询会话列表调用失败: %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodGet, "/api/v1/conversations?uid=", nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("缺少 uid 查询参数应 400, got %d", w.Code)
	}
	w, _ = doSigned(h, http.MethodGet, "/api/v1/conversations/g:1/messages", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("查询消息调用失败: %d", w.Code)
	}
}
