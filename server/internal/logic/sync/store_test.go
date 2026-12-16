package sync

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// 极简脚本化 MySQL 驱动，用来覆盖 MySQLStore 各方法的扫描与错误路径。
// 按 SQL 关键字返回测试预设的行或错误。

const syncFakeDriverName = "sync-fake-mysql"

var (
	syncFakeRegistry = struct {
		sync.Mutex
		dbs map[string]*scriptedDB
	}{dbs: make(map[string]*scriptedDB)}
	syncFakeDSN atomic.Uint64
)

func init() {
	sql.Register(syncFakeDriverName, scriptedDriver{})
}

type scriptedDB struct {
	mu      sync.Mutex
	rows    map[string][][]driver.Value
	errs    map[string]error
	args    map[string][][]driver.Value
	queries map[string]int
}

func newScriptedDB() *scriptedDB {
	return &scriptedDB{
		rows:    make(map[string][][]driver.Value),
		errs:    make(map[string]error),
		args:    make(map[string][][]driver.Value),
		queries: make(map[string]int),
	}
}

func (s *scriptedDB) setRows(key string, rows ...[]driver.Value) {
	s.mu.Lock()
	s.rows[key] = rows
	s.mu.Unlock()
}

func (s *scriptedDB) clearRows() {
	s.mu.Lock()
	s.rows = make(map[string][][]driver.Value)
	s.mu.Unlock()
}

func (s *scriptedDB) setErr(key string, err error) {
	s.mu.Lock()
	s.errs[key] = err
	s.mu.Unlock()
}

func (s *scriptedDB) clearErr(key string) {
	s.mu.Lock()
	delete(s.errs, key)
	s.mu.Unlock()
}

func (s *scriptedDB) callCount(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queries[key]
}

type scriptedDriver struct{}

func (scriptedDriver) Open(name string) (driver.Conn, error) {
	syncFakeRegistry.Lock()
	db := syncFakeRegistry.dbs[name]
	syncFakeRegistry.Unlock()
	if db == nil {
		return nil, fmt.Errorf("fake mysql: 未知 DSN %q", name)
	}
	return &scriptedConn{db: db}, nil
}

type scriptedConn struct{ db *scriptedDB }

var (
	_ driver.Conn           = (*scriptedConn)(nil)
	_ driver.QueryerContext = (*scriptedConn)(nil)
)

func (c *scriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake mysql: Prepare 未实现")
}
func (c *scriptedConn) Close() error { return nil }
func (c *scriptedConn) Begin() (driver.Tx, error) {
	return nil, errors.New("fake mysql: 不支持事务")
}

var scriptedCols = map[string]int{
	"get_user_seq":        4,
	"list_user_events":    5,
	"get_channel":         20,
	"get_user_conv":       14,
	"list_channel_events": 6,
	"list_convs":          30,
	"get_message":         13,
	"peer_read":           1,
	"get_member":          7,
}

func scriptedQueryKey(q string) string {
	n := strings.Join(strings.Fields(q), " ")
	switch {
	case strings.Contains(n, "SELECT read_seq FROM user_conversations"):
		return "peer_read"
	case strings.Contains(n, "FROM user_conversations uc"):
		return "list_convs"
	case strings.Contains(n, "FROM user_conversations WHERE uid = ? AND cid = ?"):
		return "get_user_conv"
	case strings.Contains(n, "FROM user_seqs WHERE uid = ?"):
		return "get_user_seq"
	case strings.Contains(n, "FROM user_events WHERE uid = ?"):
		return "list_user_events"
	case strings.Contains(n, "FROM channels WHERE cid = ?"):
		return "get_channel"
	case strings.Contains(n, "FROM channel_events WHERE cid = ?"):
		return "list_channel_events"
	case strings.Contains(n, "FROM messages WHERE cid = ? AND seq = ?"):
		return "get_message"
	case strings.Contains(n, "FROM channel_members WHERE cid = ? AND uid = ?"):
		return "get_member"
	default:
		return "unknown"
	}
}

func (c *scriptedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := scriptedQueryKey(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()
	c.db.queries[key]++
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	c.db.args[key] = append(c.db.args[key], vals)
	if err := c.db.errs[key]; err != nil {
		return nil, err
	}
	rows := c.db.rows[key]
	cols := make([]string, scriptedCols[key])
	for i := range cols {
		cols[i] = fmt.Sprintf("c%d", i)
	}
	return &scriptedRows{cols: cols, rows: rows}, nil
}

type scriptedRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *scriptedRows) Columns() []string { return r.cols }
func (r *scriptedRows) Close() error      { return nil }
func (r *scriptedRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openScriptedDB(t *testing.T) (*sql.DB, *scriptedDB) {
	t.Helper()
	name := fmt.Sprintf("sync-%d", syncFakeDSN.Add(1))
	db := newScriptedDB()
	syncFakeRegistry.Lock()
	syncFakeRegistry.dbs[name] = db
	syncFakeRegistry.Unlock()
	sqlDB, err := sql.Open(syncFakeDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		syncFakeRegistry.Lock()
		delete(syncFakeRegistry.dbs, name)
		syncFakeRegistry.Unlock()
	})
	return sqlDB, db
}

func TestMySQLStoreSuccessPaths(t *testing.T) {
	sqlDB, fake := openScriptedDB(t)
	store, err := NewMySQLStore(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	fake.setRows("get_user_seq", []driver.Value{"u1", int64(9), int64(2), int64(123)})
	seq, err := store.UserSeq(ctx, "u1")
	if err != nil || seq == nil || seq.Uid != "u1" || seq.MaxSeq != 9 || seq.MinSeq != 2 || seq.UpdatedAt != 123 {
		t.Errorf("UserSeq = %+v, %v", seq, err)
	}

	fake.setRows("list_user_events", []driver.Value{
		"u1", int64(5), int64(201), []byte("payload"), int64(999),
	})
	events, err := store.ListUserEvents(ctx, "u1", 5, 10, 20)
	if err != nil || len(events) != 1 || events[0].Seq != 5 || events[0].Type != 201 ||
		string(events[0].Payload) != "payload" || events[0].CreatedAt != 999 {
		t.Errorf("ListUserEvents = %+v, %v", events, err)
	}

	fake.setRows("get_channel", []driver.Value{
		"s:alice:bob", int64(1), "name", "avatar", "notice", nil, "owner",
		int64(2), int64(500), int64(0), int64(1), int64(1),
		int64(10), int64(1), int64(5), int64(10), int64(555), nil, int64(100), int64(200),
	})
	ch, err := store.Channel(ctx, "s:alice:bob")
	if err != nil || ch == nil || ch.Cid != "s:alice:bob" || ch.Type != 1 ||
		ch.MemberCount != 2 || ch.MaxSeq != 10 || ch.MsgCount != 5 || ch.LastMsgSeq != 10 ||
		ch.LastMsgAt != 555 || ch.UpdatedAt != 200 {
		t.Errorf("Channel = %+v, %v", ch, err)
	}

	fake.setRows("get_user_conv", []driver.Value{
		"alice", "s:alice:bob", int64(1), "bob", int64(1), int64(0), int64(0),
		int64(3), int64(2), int64(1), int64(111), int64(1), int64(100), int64(200),
	})
	uc, err := store.UserConversation(ctx, "alice", "s:alice:bob")
	if err != nil || uc == nil || uc.Uid != "alice" || uc.PeerUid != "bob" || uc.ReadSeq != 3 || uc.Pinned != 1 || uc.Muted != 1 {
		t.Errorf("UserConversation = %+v, %v", uc, err)
	}

	fake.setRows("list_channel_events", []driver.Value{
		"s:alice:bob", int64(5), int64(101), "alice", []byte("ev"), int64(1000),
	})
	ce, err := store.ListChannelEvents(ctx, "s:alice:bob", 1, 10, 20)
	if err != nil || len(ce) != 1 || ce[0].Seq != 5 || ce[0].Type != 101 || string(ce[0].Payload) != "ev" {
		t.Errorf("ListChannelEvents = %+v, %v", ce, err)
	}

	fake.setRows("list_convs", []driver.Value{
		"s:alice:bob", int64(1), "bob", int64(1), int64(0), int64(0),
		int64(3), int64(2), int64(1), int64(111), int64(1), int64(100), int64(200),
		int64(1), "name", "avatar", "notice", "extra", "owner", int64(2),
		int64(0), int64(1), int64(1), int64(10), int64(1), int64(5),
		int64(10), int64(555), int64(300), int64(400),
	})
	rows, err := store.ListConversations(ctx, "alice", -1, nil, 10)
	if err != nil || len(rows) != 1 || rows[0].Cid != "s:alice:bob" || rows[0].PeerUid != "bob" ||
		rows[0].ReadSeq != 3 || rows[0].Extra.String != "extra" || rows[0].LastMsgSeq != 10 ||
		rows[0].ChannelUpdatedAt != 300 || rows[0].ChannelCreatedAt != 400 {
		t.Errorf("ListConversations = %+v, %v", rows, err)
	}
	// 第一页：HasCursor=0，threshold 同时用于两个时间比较，limit 正确。
	args := fake.args["list_convs"][0]
	if len(args) != 15 || args[0] != "alice" || args[1] != int64(-1) || args[2] != int64(-1) ||
		args[3] != int64(0) || args[13] != "" || args[14] != int64(10) {
		t.Errorf("ListConversations 首页参数 = %v", args)
	}
	// 带游标：HasCursor=1，四元组各位置绑定正确。
	cur := &ConvCursor{Pinned: 1, PinnedAt: 111, SortAt: 555, Cid: "s:alice:bob"}
	if _, err := store.ListConversations(ctx, "alice", 500, cur, 20); err != nil {
		t.Fatalf("ListConversations cursor: %v", err)
	}
	args = fake.args["list_convs"][1]
	wantArgs := []driver.Value{
		"alice", int64(500), int64(500), int64(1),
		int64(1), int64(1), int64(111), int64(1), int64(111), int64(555),
		int64(1), int64(111), int64(555), "s:alice:bob", int64(20),
	}
	if len(args) != len(wantArgs) {
		t.Fatalf("ListConversations 游标参数长度 = %d, want %d", len(args), len(wantArgs))
	}
	for i := range wantArgs {
		if args[i] != wantArgs[i] {
			t.Errorf("ListConversations 游标参数[%d] = %v, want %v", i, args[i], wantArgs[i])
		}
	}

	fake.setRows("get_message", []driver.Value{
		"s:alice:bob", int64(10), int64(99), "c10", "alice", int64(1), "content",
		int64(1), int64(2), int64(5), int64(444), int64(500), int64(501),
	})
	msg, err := store.MessageBySeq(ctx, "s:alice:bob", 10)
	if err != nil || msg == nil || msg.MsgID != 99 || msg.Content.String != "content" ||
		msg.Status != 1 || msg.Version != 2 || msg.MsgIndex != 5 {
		t.Errorf("MessageBySeq = %+v, %v", msg, err)
	}

	fake.setRows("peer_read", []driver.Value{int64(7)})
	pr, err := store.PeerReadSeq(ctx, "bob", "s:alice:bob")
	if err != nil || pr != 7 {
		t.Errorf("PeerReadSeq = %d, %v", pr, err)
	}

	fake.setRows("get_member", []driver.Value{
		"g:1", "alice", int64(2), int64(999), "inviter", int64(1), int64(100),
	})
	m, err := store.ChannelMember(ctx, "g:1", "alice")
	if err != nil || m == nil || m.Role != 2 || m.MutedUntil != 999 || m.JoinedSeq != 1 {
		t.Errorf("ChannelMember = %+v, %v", m, err)
	}

	// limit <= 0 的列表查询直接返回 nil，不访问数据库。
	before := fake.callCount("list_user_events")
	if got, err := store.ListUserEvents(ctx, "u1", 1, 2, 0); err != nil || got != nil {
		t.Errorf("limit<=0 ListUserEvents = %v, %v", got, err)
	}
	if fake.callCount("list_user_events") != before {
		t.Error("limit<=0 不应访问数据库")
	}
	if got, err := store.ListChannelEvents(ctx, "c", 1, 2, -1); err != nil || got != nil {
		t.Errorf("limit<=0 ListChannelEvents = %v, %v", got, err)
	}
	if got, err := store.ListConversations(ctx, "u1", 0, nil, 0); err != nil || got != nil {
		t.Errorf("limit<=0 ListConversations = %v, %v", got, err)
	}
}

func TestMySQLStoreNoRowsAndErrors(t *testing.T) {
	sqlDB, fake := openScriptedDB(t)
	store, err := NewMySQLStore(sqlDB)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// 空结果。
	if v, err := store.UserSeq(ctx, "none"); v != nil || err != nil {
		t.Errorf("UserSeq 无行 = %+v, %v", v, err)
	}
	if v, err := store.Channel(ctx, "none"); v != nil || err != nil {
		t.Errorf("Channel 无行 = %+v, %v", v, err)
	}
	if v, err := store.UserConversation(ctx, "u", "c"); v != nil || err != nil {
		t.Errorf("UserConversation 无行 = %+v, %v", v, err)
	}
	if v, err := store.MessageBySeq(ctx, "c", 1); v != nil || err != nil {
		t.Errorf("MessageBySeq 无行 = %+v, %v", v, err)
	}
	if v, err := store.ChannelMember(ctx, "c", "u"); v != nil || err != nil {
		t.Errorf("ChannelMember 无行 = %+v, %v", v, err)
	}
	if v, err := store.PeerReadSeq(ctx, "u", "c"); v != 0 || err != nil {
		t.Errorf("PeerReadSeq 无行 = %d, %v", v, err)
	}
	if v, err := store.ListUserEvents(ctx, "u", 1, 2, 10); err != nil || len(v) != 0 {
		t.Errorf("ListUserEvents 无行 = %+v, %v", v, err)
	}
	if v, err := store.ListChannelEvents(ctx, "c", 1, 2, 10); err != nil || len(v) != 0 {
		t.Errorf("ListChannelEvents 无行 = %+v, %v", v, err)
	}
	if v, err := store.ListConversations(ctx, "u", -1, nil, 10); err != nil || len(v) != 0 {
		t.Errorf("ListConversations 无行 = %+v, %v", v, err)
	}

	// 驱动错误：每个方法都要包装返回错误。
	boom := errors.New("boom")
	cases := []struct {
		key  string
		call func() error
	}{
		{"get_user_seq", func() error { _, err := store.UserSeq(ctx, "u"); return err }},
		{"list_user_events", func() error { _, err := store.ListUserEvents(ctx, "u", 1, 2, 10); return err }},
		{"get_channel", func() error { _, err := store.Channel(ctx, "c"); return err }},
		{"get_user_conv", func() error { _, err := store.UserConversation(ctx, "u", "c"); return err }},
		{"list_channel_events", func() error { _, err := store.ListChannelEvents(ctx, "c", 1, 2, 10); return err }},
		{"list_convs", func() error { _, err := store.ListConversations(ctx, "u", -1, nil, 10); return err }},
		{"get_message", func() error { _, err := store.MessageBySeq(ctx, "c", 1); return err }},
		{"peer_read", func() error { _, err := store.PeerReadSeq(ctx, "u", "c"); return err }},
		{"get_member", func() error { _, err := store.ChannelMember(ctx, "c", "u"); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			fake.setErr(tc.key, boom)
			defer fake.clearErr(tc.key)
			err := tc.call()
			if err == nil || !errors.Is(err, boom) {
				t.Errorf("err = %v, want 包装 boom", err)
			}
		})
	}
}
