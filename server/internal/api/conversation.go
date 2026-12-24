package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/group"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type ConversationCreator interface {
	CreateConversation(ctx context.Context, uid, peerUID string) (*channelv1.Conversation, error)
}

type GroupCreator interface {
	CreateGroup(ctx context.Context, ownerUID string, req *channelv1.CreateGroupReq) (*channelv1.Conversation, error)
}

type ConversationHandler struct {
	Single ConversationCreator
	Group  GroupCreator
}

type createConversationRequest struct {
	Type        string   `json:"type"`
	UIDA        string   `json:"uid_a"`
	UIDB        string   `json:"uid_b"`
	OwnerUID    string   `json:"owner_uid"`
	Name        string   `json:"name"`
	Avatar      string   `json:"avatar"`
	Notice      string   `json:"notice"`
	MemberUIDs  []string `json:"member_uids"`
	CreateReqID string   `json:"create_req_id"`
	Extra       []byte   `json:"extra"`
}

type conversationResponse struct {
	Code int                     `json:"code"`
	Msg  string                  `json:"msg,omitempty"`
	Data *channelv1.Conversation `json:"data,omitempty"`
}

func (h *ConversationHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/conversations", http.HandlerFunc(h.ServeHTTP))
}

func (h *ConversationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()
	var req createConversationRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		h.writeError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求 JSON 非法"))
		return
	}
	if err := dec.Decode(new(interface{})); err != io.EOF {
		h.writeError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求包含多余 JSON"))
		return
	}
	var resp *channelv1.Conversation
	var err error
	switch req.Type {
	case "single":
		if h.Single == nil {
			err = errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "单聊创建未配置")
		} else {
			resp, err = h.Single.CreateConversation(r.Context(), req.UIDA, req.UIDB)
		}
	case "group":
		if h.Group == nil {
			err = errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "建群未配置")
		} else if req.OwnerUID == "" {
			err = errs.New(commonv1.Code_CODE_INVALID_PARAM, "owner_uid 不能为空")
		} else {
			resp, err = h.Group.CreateGroup(r.Context(), req.OwnerUID, &channelv1.CreateGroupReq{
				Name: req.Name, Avatar: req.Avatar, Notice: req.Notice,
				MemberUids: req.MemberUIDs, CreateReqId: req.CreateReqID, Extra: req.Extra,
			})
		}
	default:
		err = errs.New(commonv1.Code_CODE_INVALID_PARAM, "type 必须为 single 或 group")
	}
	if err != nil {
		h.writeError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, &conversationResponse{Code: 0, Data: resp})
}

func (h *ConversationHandler) writeError(w http.ResponseWriter, err error) {
	e := errs.From(err)
	h.writeJSON(w, e.HTTPStatus(), &conversationResponse{Code: int(e.Code()), Msg: e.Message()})
}

func (h *ConversationHandler) writeJSON(w http.ResponseWriter, status int, body *conversationResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var _ GroupCreator = (*group.Service)(nil)
var _ ConversationCreator = (*channel.ConversationService)(nil)
