package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiaofeng/im/server/internal/auth"
)

type stubVerifier struct{}

func (stubVerifier) Verify(token string) (*auth.Claims, error) {
	if token != "valid-jwt" {
		return nil, errors.New("bad token")
	}
	return &auth.Claims{UID: "user-from-jwt"}, nil
}

func TestBearerJWTOnlyAllowedOnFileRoutes(t *testing.T) {
	cfg := testCfg()
	up := newFakeObjectUploader()
	fh := &FileHandler{Store: up, Config: staticConfig{cfg}}
	srv, err := NewServer(ServerOptions{
		Config:        staticConfig{cfg},
		TokenVerifier: stubVerifier{},
		ExtraRoutes:   fh.Register,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 有效 JWT 可访问文件端点（302 跳转预签名下载地址）
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/download?key=uploads/a.png", nil)
	req.Header.Set("Authorization", "Bearer valid-jwt")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusFound || w.Header().Get("Location") == "" {
		t.Fatalf("Bearer 下载跳转失败: code=%d loc=%s", w.Code, w.Header().Get("Location"))
	}

	// 无效 JWT 401
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/files/uploads", nil)
	reqBad.Header.Set("Authorization", "Bearer invalid-jwt")
	wBad := httptest.NewRecorder()
	h.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusUnauthorized {
		t.Fatalf("无效 Bearer 状态码 = %d, want 401", wBad.Code)
	}

	// 管理端点不开放给 Bearer 用户 JWT（仍要求业务 HMAC）
	mgmtReq := httptest.NewRequest(http.MethodPost, "/api/v1/users", nil)
	mgmtReq.Header.Set("Authorization", "Bearer valid-jwt")
	wm := httptest.NewRecorder()
	h.ServeHTTP(wm, mgmtReq)
	if wm.Code != http.StatusUnauthorized {
		t.Fatalf("用户 JWT 访问管理端点状态码 = %d, want 401", wm.Code)
	}
}
