package api

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
)

//go:embed openapi.json
var openAPIJSON []byte

// ServerOptions 组装 REST API 骨架。
type ServerOptions struct {
	Config        configProvider
	Logic         LogicCaller
	Single        ConversationCreator
	Group         GroupCreator
	TokenVerifier TokenVerifier
	ExtraRoutes   func(mux *http.ServeMux)
}

// Server 是 REST API 路由器与中间件容器。
type Server struct {
	provider configProvider
	mux      *http.ServeMux
	handler  http.Handler
}

func NewServer(opts ServerOptions) (*Server, error) {
	if opts.Config == nil {
		return nil, errors.New("api: Config 不能为 nil")
	}
	provider := opts.Config
	s := &Server{provider: provider, mux: http.NewServeMux()}

	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(openAPIJSON)
	})

	single, group := opts.Single, opts.Group
	if opts.Logic != nil {
		if single == nil {
			single = &RemoteConversationCreator{Caller: opts.Logic}
		}
		if group == nil {
			group = &RemoteGroupCreator{Caller: opts.Logic}
		}
	}
	if single != nil || group != nil {
		(&ConversationHandler{Single: single, Group: group}).Register(s.mux)
	}
	if opts.ExtraRoutes != nil {
		opts.ExtraRoutes(s.mux)
	}

	// 公开端点不需要 HMAC；/api/ 下全部走鉴权 + 限流 + 超时链。
	authHandler := newHMACAuth(provider, opts.TokenVerifier).wrap(newKeyLimiter(provider).wrap(
		timeoutMiddleware(provider, s.mux)))
	s.handler = recoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz", "/openapi.json":
			s.mux.ServeHTTP(w, r)
		default:
			authHandler.ServeHTTP(w, r)
		}
	}))
	return s, nil
}

func (s *Server) Handler() http.Handler { return s.handler }

// RegisterAuthed 注册受 HMAC 与限流保护的额外 REST 路由。
func (s *Server) RegisterAuthed(pattern string, h http.Handler) {
	s.mux.Handle(pattern, h)
}

var _ configProvider = staticConfig{}
