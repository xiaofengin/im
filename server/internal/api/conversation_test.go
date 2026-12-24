package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type fakeSingleCreator struct {
	resp  *channelv1.Conversation
	err   error
	calls int
}

func (f *fakeSingleCreator) CreateConversation(context.Context, string, string) (*channelv1.Conversation, error) {
	f.calls++
	return f.resp, f.err
}

type fakeGroupCreator struct {
	resp *channelv1.Conversation
	err  error
}

func (f *fakeGroupCreator) CreateGroup(context.Context, string, *channelv1.CreateGroupReq) (*channelv1.Conversation, error) {
	return f.resp, f.err
}

func TestConversationRESTHandler(t *testing.T) {
	single := &fakeSingleCreator{resp: &channelv1.Conversation{Cid: "s:a:b", Type: channelv1.ConvType_CONV_TYPE_SINGLE}}
	group := &fakeGroupCreator{resp: &channelv1.Conversation{Cid: "g:1", Type: channelv1.ConvType_CONV_TYPE_GROUP}}
	h := &ConversationHandler{Single: single, Group: group}
	mux := http.NewServeMux()
	h.Register(mux)

	tests := []struct {
		name   string
		method string
		body   string
		status int
		code   int
	}{
		{"single", http.MethodPost, `{"type":"single","uid_a":"a","uid_b":"b"}`, http.StatusOK, 0},
		{"group", http.MethodPost, `{"type":"group","owner_uid":"a","name":"g","member_uids":["b"]}`, http.StatusOK, 0},
		{"非法类型", http.MethodPost, `{"type":"x"}`, http.StatusBadRequest, int(commonv1.Code_CODE_INVALID_PARAM)},
		{"self 错误映射", http.MethodPost, `{"type":"self"}`, http.StatusBadRequest, int(commonv1.Code_CODE_INVALID_PARAM)},
		{"GET 405", http.MethodGet, `{}`, http.StatusMethodNotAllowed, 0},
		{"坏 JSON", http.MethodPost, `{`, http.StatusBadRequest, int(commonv1.Code_CODE_INVALID_PARAM)},
		{"多余 JSON", http.MethodPost, `{"type":"single"} {}`, http.StatusBadRequest, int(commonv1.Code_CODE_INVALID_PARAM)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/v1/conversations", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("HTTP status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if tc.method == http.MethodPost && tc.code != 0 || tc.code != 0 {
				var body conversationResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Code != tc.code {
					t.Fatalf("code = %d, want %d", body.Code, tc.code)
				}
			}
		})
	}
	single.err = errs.ErrCannotSelf
	req := httptest.NewRequest(http.MethodPost, "/api/v1/conversations", bytes.NewBufferString(`{"type":"single","uid_a":"a","uid_b":"a"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("CODE_CANNOT_SELF HTTP status = %d", rec.Code)
	}
}
