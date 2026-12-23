package store

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

func textPB(t *testing.T, text string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func filePB(t *testing.T, name string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.FileContent{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func prepareSearchStore(t *testing.T) *Store {
	t.Helper()
	s := openTestStore(t, "alice")
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:2"}); err != nil {
		t.Fatal(err)
	}
	messages := []Message{
		{CID: "g:1", Seq: 1, ClientMsgID: "cn", SenderUID: "u1", Type: 1, Content: textPB(t, "今天天气很好"), Status: 1, CreatedAt: 100},
		{CID: "g:1", Seq: 2, ClientMsgID: "en", SenderUID: "u1", Type: 1, Content: textPB(t, "hello world"), Status: 1, CreatedAt: 200},
		{CID: "g:1", Seq: 3, ClientMsgID: "file", SenderUID: "u2", Type: 5, Content: filePB(t, "年度报告.pdf"), Status: 1, CreatedAt: 300},
		{CID: "g:2", Seq: 4, ClientMsgID: "percent", SenderUID: "u2", Type: 1, Content: textPB(t, "100% 完成"), Status: 1, CreatedAt: 400},
		{CID: "g:2", Seq: 5, ClientMsgID: "other", SenderUID: "u2", Type: 2, Content: textPB(t, "天气"), Status: 1, CreatedAt: 500},
	}
	if err := s.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSearchChineseAndEnglish(t *testing.T) {
	s := prepareSearchStore(t)
	for name, tc := range map[string]struct {
		keyword string
		cid     string
		want    int
	}{
		"中文 LIKE":  {keyword: "天气", cid: "g:1", want: 1},
		"中文 FTS":   {keyword: "气很好", cid: "g:1", want: 1},
		"英文 LIKE":  {keyword: "he", cid: "g:1", want: 1},
		"英文 FTS":   {keyword: "ell", cid: "g:1", want: 1},
		"文件名 LIKE": {keyword: "报告", cid: "g:1", want: 1},
		"文件名 FTS":  {keyword: "度报", cid: "g:1", want: 1},
		"全部会话":     {keyword: "天气", cid: "", want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: tc.keyword, CID: tc.cid})
			if err != nil || len(got) != tc.want {
				t.Fatalf("结果 = %d, %v, want %d", len(got), err, tc.want)
			}
		})
	}
}

func TestSearchFiltersAndOrdering(t *testing.T) {
	s := prepareSearchStore(t)
	got, err := s.SearchLocal(context.Background(), SearchRequest{
		Keyword: "年", SenderUID: "u2", MsgType: 5, CID: "g:1", Before: 400, After: 100,
	})
	if err != nil || len(got) != 1 || got[0].ClientMsgID != "file" {
		t.Fatalf("过滤结果 = %+v, %v", got, err)
	}
	got, err = s.SearchLocal(context.Background(), SearchRequest{Keyword: "完成", CID: "g:2"})
	if err != nil || len(got) != 1 || got[0].ClientMsgID != "percent" {
		t.Fatalf("百分号搜索 = %+v, %v", got, err)
	}
	got, err = s.SearchLocal(context.Background(), SearchRequest{Keyword: "%", CID: "g:2"})
	if err != nil || len(got) != 1 {
		t.Fatalf("LIKE 转义搜索 = %+v, %v", got, err)
	}
	if _, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: `"hello"`}); err != nil {
		t.Fatalf("FTS 特殊字符不应报错: %v", err)
	}
}

func TestSearchStatusHiddenAndClear(t *testing.T) {
	s := prepareSearchStore(t)
	if err := s.SetMessageStatus(context.Background(), "g:1", 1, 2); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "天气", CID: "g:1"}); err != nil || len(got) != 0 {
		t.Fatalf("撤回后搜索 = %d, %v", len(got), err)
	}
	if err := s.InsertMessages(context.Background(), []Message{{
		CID: "g:1", Seq: 1, ClientMsgID: "cn", SenderUID: "u1", Type: 1,
		Content: textPB(t, "今天天气很好"), Status: 1, CreatedAt: 100,
	}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "天气", CID: "g:1"}); err != nil || len(got) != 0 {
		t.Fatalf("幂等重插不应恢复撤回索引 = %d, %v", len(got), err)
	}
	if err := s.HideMessage(context.Background(), "g:1", 2); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "hello", CID: "g:1"}); err != nil || len(got) != 0 {
		t.Fatalf("隐藏后搜索 = %d, %v", len(got), err)
	}
	if err := s.ClearHistory(context.Background(), "g:1", 3); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "年度", CID: "g:1"}); err != nil || len(got) != 0 {
		t.Fatalf("清空后搜索 = %d, %v", len(got), err)
	}
	conv, _ := s.GetConversation(context.Background(), "g:1")
	if conv.ClearSeq != 3 {
		t.Fatalf("clear_seq = %d", conv.ClearSeq)
	}
}

func TestSearchDuplicateAndBatchRollback(t *testing.T) {
	s := prepareSearchStore(t)
	duplicate := Message{CID: "g:1", Seq: 1, ClientMsgID: "different", SenderUID: "u1", Type: 1,
		Content: textPB(t, "今天天气很好"), Status: 1, CreatedAt: 100}
	if err := s.InsertMessages(context.Background(), []Message{duplicate}); err != nil {
		t.Fatal(err)
	}
	got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "天气", CID: "g:1"})
	if err != nil || len(got) != 1 {
		t.Fatalf("重复插入后的搜索 = %d, %v", len(got), err)
	}

	bad := []Message{
		{CID: "g:1", Seq: 6, ClientMsgID: "new", SenderUID: "u1", Type: 1, Content: textPB(t, "新的天气"), Status: 1},
		{CID: "g:1", Seq: 7, ClientMsgID: "bad", SenderUID: "u1", Type: 1, Content: []byte{0xff, 0xfe}, Status: 1},
	}
	if err := s.InsertMessages(context.Background(), bad); err == nil {
		t.Fatal("非法 protobuf 应使整个批次回滚")
	}
	if _, err := s.GetMessage(context.Background(), "g:1", 6); err == nil {
		t.Fatal("索引失败的消息不应写入")
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages_fts WHERE cid='g:1' AND text LIKE '%新的%'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("回滚后仍有索引: %d", count)
	}
}

func TestSearchLimitAndValidation(t *testing.T) {
	s := openTestStore(t, "alice")
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:1"}); err != nil {
		t.Fatal(err)
	}
	messages := make([]Message, 60)
	for i := range messages {
		messages[i] = Message{CID: "g:1", Seq: uint64(i + 1), ClientMsgID: string(rune(i + 1)),
			SenderUID: "u1", Type: 1, Content: textPB(t, "共同关键词"), Status: 1}
	}
	if err := s.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	got, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: "共同", Limit: 1000})
	if err != nil || len(got) != 50 {
		t.Fatalf("搜索上限 = %d, %v", len(got), err)
	}
	if _, err := s.SearchLocal(context.Background(), SearchRequest{Keyword: " "}); err == nil {
		t.Fatal("空关键词应报错")
	}
	var nilStore *Store
	if _, err := nilStore.SearchLocal(nil, SearchRequest{Keyword: "a"}); err == nil {
		t.Fatal("nil Store 应报错")
	}
}
