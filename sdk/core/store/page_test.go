package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestUpdateMessage(t *testing.T) {
	s := openTestStore(t, "alice")
	original := Message{CID: "g:1", Seq: 0, ClientMsgID: "c1", SenderUID: "u1", Type: 1,
		Content: textPB(t, "pending"), Status: 1, SendStatus: 1}
	if err := s.InsertMessages(context.Background(), []Message{original}); err != nil {
		t.Fatal(err)
	}
	updated := original
	updated.Seq = 10
	updated.MsgID = 100
	updated.Content = textPB(t, "acked")
	updated.SendStatus = 0
	updated.CreatedAt = 12345
	if err := s.UpdateMessage(context.Background(), &updated); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMessage(context.Background(), "g:1", 10)
	if err != nil || got.MsgID != 100 || got.SendStatus != 0 || got.CreatedAt != 12345 {
		t.Fatalf("更新后消息 = %+v, %v", got, err)
	}
	if err := s.UpdateMessage(context.Background(), nil); err == nil {
		t.Fatal("nil 更新应报错")
	}
	missing := updated
	missing.ClientMsgID = "missing"
	if err := s.UpdateMessage(context.Background(), &missing); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("不存在更新 = %v", err)
	}
}

func TestPageMessagesEdgeCases(t *testing.T) {
	s := openTestStore(t, "alice")
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:1", ClearSeq: 1}); err != nil {
		t.Fatal(err)
	}
	messages := []Message{
		{CID: "g:1", Seq: 1, ClientMsgID: "m1", SenderUID: "u1", Type: 1, Content: textPB(t, "one"), Status: 1},
		{CID: "g:1", Seq: 2, ClientMsgID: "m2", SenderUID: "u1", Type: 1, Content: textPB(t, "two"), Status: 1},
		{CID: "g:1", Seq: 0, ClientMsgID: "pending", SenderUID: "u1", Type: 1, Content: textPB(t, "pending"), Status: 1},
	}
	if err := s.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	got, err := s.PageMessages(context.Background(), "g:1", 0, "BEFORE", 1000)
	if err != nil || len(got) != 2 || got[0].Seq != 2 || got[1].Seq != 0 {
		t.Fatalf("BEFORE = %+v, %v", got, err)
	}
	got, err = s.PageMessages(context.Background(), "g:1", 2, "AFTER", 1)
	if err != nil || len(got) != 0 {
		t.Fatalf("AFTER = %+v, %v", got, err)
	}
	if _, err := s.PageMessages(context.Background(), "g:1", 0, "BAD", 1); err == nil {
		t.Fatal("非法 direction 应报错")
	}
	var nilStore *Store
	if _, err := nilStore.PageMessages(nil, "g:1", 0, "BEFORE", 1); err == nil {
		t.Fatal("nil Store 应报错")
	}
}

func TestPageMessagesLifecycleRules(t *testing.T) {
	s := openTestStore(t, "alice")
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:1"}); err != nil {
		t.Fatal(err)
	}
	messages := []Message{
		{CID: "g:1", Seq: 1, ClientMsgID: "normal", SenderUID: "u1", Type: 1, Content: textPB(t, "normal"), Status: 1},
		{CID: "g:1", Seq: 2, ClientMsgID: "edited", SenderUID: "u1", Type: 1, Content: textPB(t, "edited"), Status: 1, Version: 2, EditedAt: 200},
		{CID: "g:1", Seq: 3, ClientMsgID: "recalled", SenderUID: "u1", Type: 1, Status: 2},
		{CID: "g:1", Seq: 4, ClientMsgID: "deleted", SenderUID: "u1", Type: 1, Status: 3},
		{CID: "g:1", Seq: 5, ClientMsgID: "hidden", SenderUID: "u1", Type: 1, Content: textPB(t, "hidden"), Status: 1, Hidden: true},
		{CID: "g:1", Seq: 0, ClientMsgID: "pending", SenderUID: "u1", Type: 1, Content: textPB(t, "pending"), Status: 1},
	}
	if err := s.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	got, err := s.PageMessages(context.Background(), "g:1", 0, "BEFORE", 20)
	if err != nil || len(got) != 4 {
		t.Fatalf("生命周期分页 = %+v, %v", got, err)
	}
	want := []uint64{3, 2, 1, 0}
	for i, seq := range want {
		if got[i].Seq != seq {
			t.Fatalf("第 %d 条 seq = %d, want %d", i, got[i].Seq, seq)
		}
	}
	if got[0].Status != 2 || got[1].Version != 2 || got[1].EditedAt != 200 {
		t.Fatalf("撤回/编辑展示状态错误: recalled=%+v edited=%+v", got[0], got[1])
	}
	if err := s.ClearHistory(context.Background(), "g:1", 2); err != nil {
		t.Fatal(err)
	}
	got, err = s.PageMessages(context.Background(), "g:1", 0, "BEFORE", 20)
	if err != nil || len(got) != 2 || got[0].Seq != 3 || got[1].Seq != 0 {
		t.Fatalf("清空后的生命周期分页 = %+v, %v", got, err)
	}
}
