package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
)

func openTestStore(t *testing.T, uid string) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir(), uid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMigrationAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(context.Background(), dir, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.Path(), "alice") || !strings.HasSuffix(s.Path(), "im.db") {
		t.Fatalf("数据库路径 = %q", s.Path())
	}
	if err := s.Ping(nil); err != nil {
		t.Fatal(err)
	}
	var mode string
	if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v", mode, err)
	}
	version, err := s.Meta(context.Background(), "schema_version")
	if err != nil || version != "1" {
		t.Fatalf("schema_version = %q, %v", version, err)
	}
	for _, table := range []string{"conversations", "messages", "messages_fts", "history_gaps", "users", "group_members"} {
		var count int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name=?`, table).Scan(&count); err != nil || count != 1 {
			t.Fatalf("表 %s 不存在: count=%d err=%v", table, count, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(context.Background(), dir, "alice")
	if err != nil {
		t.Fatalf("重开数据库: %v", err)
	}
	defer s.Close()
	version, _ = s.Meta(context.Background(), "schema_version")
	if version != "1" {
		t.Fatalf("重开后版本 = %q", version)
	}
}

func TestOpenWithSpecialDataDir(t *testing.T) {
	dir := t.TempDir() + "/space ?#"
	s, err := Open(context.Background(), dir, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationRejectsFutureAndCorruptVersion(t *testing.T) {
	for name, version := range map[string]string{"未来版本": "99", "损坏版本": "bad"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(context.Background(), dir, "alice")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SetMeta(context.Background(), "schema_version", version); err != nil {
				t.Fatal(err)
			}
			_ = s.Close()
			if _, err := Open(context.Background(), dir, "alice"); err == nil {
				t.Fatal("非法版本应拒绝打开")
			}
		})
	}
}

func TestUIDIsolation(t *testing.T) {
	dir := t.TempDir()
	alice, err := Open(context.Background(), dir, "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer alice.Close()
	bob, err := Open(context.Background(), dir, "bob")
	if err != nil {
		t.Fatal(err)
	}
	defer bob.Close()
	if alice.Path() == bob.Path() {
		t.Fatal("不同 UID 共用了数据库")
	}
	_ = alice.SetMeta(context.Background(), "device_id", "alice-device")
	_ = bob.SetMeta(context.Background(), "device_id", "bob-device")
	if got, _ := alice.Meta(context.Background(), "device_id"); got != "alice-device" {
		t.Fatalf("Alice device = %q", got)
	}
	if got, _ := bob.Meta(context.Background(), "device_id"); got != "bob-device" {
		t.Fatalf("Bob device = %q", got)
	}
}

func TestMetaBatchTransactionAndConcurrency(t *testing.T) {
	s := openTestStore(t, "alice")
	if err := s.SetMetaBatch(context.Background(), map[string]string{"user_seq": "10", "conv_sync_ts": "20"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Meta(context.Background(), "user_seq"); got != "10" {
		t.Fatalf("user_seq = %q", got)
	}
	boom := errors.New("rollback")
	if err := s.WithTx(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO meta(key,value) VALUES('rollback','yes')`); err != nil {
			return err
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("事务错误 = %v", err)
	}
	if _, err := s.Meta(context.Background(), "rollback"); err == nil {
		t.Fatal("回滚数据不应存在")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.SetMeta(ctx, "canceled", "yes"); err == nil {
		t.Fatal("取消事务应报错")
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for i := range 32 {
		key := string(rune('a' + i))
		wg.Go(func() { errCh <- s.SetMeta(context.Background(), key, key) })
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestConversationCRUDAndOrdering(t *testing.T) {
	s := openTestStore(t, "alice")
	c := &Conversation{CID: "g:1", Type: 2, Name: "group", MuteAll: true, Left: true,
		SyncedSeq: 10, StartSeq: 1, Pinned: true, PinnedAt: 100, LastMsgAt: 100, UpdatedAt: 100}
	if err := s.UpsertConversation(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	c.SyncedSeq = 5
	c.Name = "updated"
	if err := s.UpsertConversation(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetConversation(nil, "g:1")
	if err != nil || got.Name != "updated" || got.SyncedSeq != 10 || !got.MuteAll || !got.Left || !got.Pinned {
		t.Fatalf("会话 = %+v, %v", got, err)
	}
	if err := s.UpsertConversation(context.Background(), &Conversation{CID: "g:2", LastMsgAt: 200, UpdatedAt: 200}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListConversations(nil, 0)
	if err != nil || len(list) != 2 || list[0].CID != "g:1" || list[1].CID != "g:2" {
		t.Fatalf("会话排序 = %+v, %v", list, err)
	}
	if err := s.UpsertConversation(context.Background(), nil); err == nil {
		t.Fatal("nil 会话应报错")
	}
}

func TestMessageBatchIdempotencyAndStatus(t *testing.T) {
	s := openTestStore(t, "alice")
	messages := []Message{
		{CID: "g:1", Seq: 1, MsgID: 100, ClientMsgID: "c1", SenderUID: "u1", Type: 1, Content: textPB(t, "one"), Status: 1},
		{CID: "g:1", Seq: 2, MsgID: 101, ClientMsgID: "c2", SenderUID: "u1", Type: 1, Content: textPB(t, "two"), Status: 1},
		{CID: "g:1", Seq: 0, ClientMsgID: "local", SenderUID: "u1", Type: 1, Content: textPB(t, "pending"), Status: 1, SendStatus: 1},
	}
	if err := s.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertMessages(context.Background(), messages[:1]); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListMessages(nil, "g:1", 0)
	if err != nil || len(list) != 3 || list[0].Seq != 1 || list[1].Seq != 2 || list[2].Seq != 0 {
		t.Fatalf("消息排序 = %+v, %v", list, err)
	}
	got, err := s.GetMessage(nil, "g:1", 1)
	text, _ := messageIndexText(got.Type, got.Content)
	if err != nil || text != "one" || got.LocalID == 0 {
		t.Fatalf("消息 = %+v, %v", got, err)
	}
	if err := s.SetMessageStatus(context.Background(), "g:1", 1, 2); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetMessage(context.Background(), "g:1", 1)
	if got.Status != 2 || got.Content != nil {
		t.Fatalf("撤回后的消息 = %+v", got)
	}
}

func TestMessageBatchRollback(t *testing.T) {
	s := openTestStore(t, "alice")
	messages := []Message{
		{CID: "g:1", Seq: 1, ClientMsgID: "ok", SenderUID: "u1", Status: 1},
		{CID: "g:1", Seq: 2, ClientMsgID: "bad", Status: 1},
	}
	if err := s.InsertMessages(context.Background(), messages); err == nil {
		t.Fatal("非法消息应使整个批次失败")
	}
	list, err := s.ListMessages(context.Background(), "g:1", 0)
	if err != nil || len(list) != 0 {
		t.Fatalf("批次未回滚: %+v, %v", list, err)
	}
}

func TestHistoryUsersAndMembers(t *testing.T) {
	s := openTestStore(t, "alice")
	gaps := []HistoryGap{{CID: "g:1", FromSeq: 10, ToSeq: 20}, {CID: "g:1", FromSeq: 30, ToSeq: 40}}
	if err := s.AddHistoryGaps(context.Background(), gaps); err != nil {
		t.Fatal(err)
	}
	gaps[0].ToSeq = 25
	if err := s.AddHistoryGaps(context.Background(), gaps[:1]); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListHistoryGaps(nil, "g:1")
	if err != nil || len(list) != 2 || list[0].ToSeq != 25 {
		t.Fatalf("空洞 = %+v, %v", list, err)
	}
	if err := s.DeleteHistoryGap(context.Background(), "g:1", 10); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListHistoryGaps(context.Background(), "g:1")
	if len(list) != 1 || list[0].FromSeq != 30 {
		t.Fatalf("删除后空洞 = %+v", list)
	}
	if err := s.AddHistoryGaps(context.Background(), []HistoryGap{{CID: "g:1", FromSeq: 5, ToSeq: 4}}); err == nil {
		t.Fatal("非法空洞应报错")
	}

	users := []User{{UID: "u1", Nickname: "one", UpdatedAt: 1, FetchedAt: 2}}
	if err := s.UpsertUsers(context.Background(), users); err != nil {
		t.Fatal(err)
	}
	users[0].Nickname = "updated"
	if err := s.UpsertUsers(context.Background(), users); err != nil {
		t.Fatal(err)
	}
	u, err := s.GetUser(nil, "u1")
	if err != nil || u.Nickname != "updated" {
		t.Fatalf("用户 = %+v, %v", u, err)
	}

	members := []GroupMember{{CID: "g:1", UID: "u2", Role: 1}, {CID: "g:1", UID: "u1", Role: 3}}
	if err := s.UpsertGroupMembers(context.Background(), members); err != nil {
		t.Fatal(err)
	}
	members[1].Role = 2
	if err := s.UpsertGroupMembers(context.Background(), members[1:]); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListGroupMembers(nil, "g:1")
	if err != nil || len(got) != 2 || got[0].UID != "u1" || got[0].Role != 2 {
		t.Fatalf("群成员 = %+v, %v", got, err)
	}
	if err := s.DeleteGroupMember(context.Background(), "g:1", "u2"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.ListGroupMembers(context.Background(), "g:1")
	if len(got) != 1 {
		t.Fatalf("删除后群成员 = %+v", got)
	}
}

func TestValidationAndClosedStore(t *testing.T) {
	if _, err := Open(nil, "", "alice"); err == nil {
		t.Fatal("空 dataDir 应报错")
	}
	if _, err := Open(nil, t.TempDir(), ""); err == nil {
		t.Fatal("空 uid 应报错")
	}
	var nilStore *Store
	if nilStore.Path() != "" {
		t.Fatal("nil Path 应为空")
	}
	if err := nilStore.Close(); err != nil {
		t.Fatal(err)
	}
	if err := nilStore.Ping(nil); err == nil {
		t.Fatal("nil Ping 应报错")
	}
	if err := nilStore.WithTx(nil, nil); err == nil {
		t.Fatal("nil WithTx 应报错")
	}

	s := openTestStore(t, "alice")
	_ = s.Close()
	if _, err := s.GetConversation(context.Background(), "g:1"); err == nil {
		t.Fatal("关闭后查询应报错")
	}
}
