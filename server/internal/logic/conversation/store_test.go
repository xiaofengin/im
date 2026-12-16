package conversation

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
	"time"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
)

// 内存版 MySQL 驱动，只实现会话设置链路用到的表与查询：
// channels / channel_members / user_conversations / user_events / user_seqs。
// 事务内全局串行并保存快照，回滚时恢复全部表；LAST_INSERT_ID 为连接级变量。

const convFakeDriverName = "conversation-fake-mysql"

var (
	convFakeRegistry = struct {
		sync.Mutex
		dbs map[string]*convFakeDB
	}{dbs: make(map[string]*convFakeDB)}
	convFakeDSN atomic.Uint64
)

func init() {
	sql.Register(convFakeDriverName, convFakeDriver{})
}

type fChannel struct {
	cid         string
	typ         int8
	name        string
	avatar      string
	notice      string
	owner       string
	memberCount int32
	maxMembers  int32
	muteAll     int8
	inviteMode  int8
	status      int8
	maxSeq      uint64
	minSeq      uint64
	msgCount    uint64
	lastMsgSeq  uint64
	lastMsgAt   int64
	createdAt   int64
	updatedAt   int64
}

type fMember struct {
	cid        string
	uid        string
	role       int8
	mutedUntil int64
	inviterUid string
	joinedSeq  uint64
	joinedAt   int64
}

type fConv struct {
	uid          string
	cid          string
	convType     int8
	peerUid      string
	joinedSeq    uint64
	leftSeq      uint64
	clearSeq     uint64
	readSeq      uint64
	readMsgIndex uint64
	pinned       int8
	pinnedAt     int64
	muted        int8
	createdAt    int64
	updatedAt    int64
}

type fUserEvent struct {
	seq       uint64
	typ       int16
	payload   []byte
	createdAt int64
}

type convSnapshot struct {
	channels map[string]fChannel
	members  map[memberKey]fMember
	convs    map[convKey]fConv
	events   map[string][]fUserEvent
	seqs     map[string]uint64
}

type convFakeDB struct {
	mu    sync.Mutex
	txSem chan struct{}

	channels map[string]*fChannel
	members  map[memberKey]*fMember
	convs    map[convKey]*fConv
	events   map[string][]fUserEvent
	seqs     map[string]uint64

	fails map[string]error
}

func newConvFakeDB() *convFakeDB {
	db := &convFakeDB{
		txSem:    make(chan struct{}, 1),
		channels: make(map[string]*fChannel),
		members:  make(map[memberKey]*fMember),
		convs:    make(map[convKey]*fConv),
		events:   make(map[string][]fUserEvent),
		seqs:     make(map[string]uint64),
		fails:    make(map[string]error),
	}
	db.txSem <- struct{}{}
	return db
}

func (f *convFakeDB) snapshotLocked() convSnapshot {
	snap := convSnapshot{
		channels: make(map[string]fChannel, len(f.channels)),
		members:  make(map[memberKey]fMember, len(f.members)),
		convs:    make(map[convKey]fConv, len(f.convs)),
		events:   make(map[string][]fUserEvent, len(f.events)),
		seqs:     make(map[string]uint64, len(f.seqs)),
	}
	for k, v := range f.channels {
		snap.channels[k] = *v
	}
	for k, v := range f.members {
		snap.members[k] = *v
	}
	for k, v := range f.convs {
		snap.convs[k] = *v
	}
	for k, list := range f.events {
		cp := make([]fUserEvent, len(list))
		for i, e := range list {
			e.payload = append([]byte(nil), e.payload...)
			cp[i] = e
		}
		snap.events[k] = cp
	}
	for k, v := range f.seqs {
		snap.seqs[k] = v
	}
	return snap
}

func (f *convFakeDB) restoreLocked(snap convSnapshot) {
	f.channels = make(map[string]*fChannel, len(snap.channels))
	for k, v := range snap.channels {
		cp := v
		f.channels[k] = &cp
	}
	f.members = make(map[memberKey]*fMember, len(snap.members))
	for k, v := range snap.members {
		cp := v
		f.members[k] = &cp
	}
	f.convs = make(map[convKey]*fConv, len(snap.convs))
	for k, v := range snap.convs {
		cp := v
		f.convs[k] = &cp
	}
	f.events = make(map[string][]fUserEvent, len(snap.events))
	for k, list := range snap.events {
		cp := make([]fUserEvent, len(list))
		for i, e := range list {
			e.payload = append([]byte(nil), e.payload...)
			cp[i] = e
		}
		f.events[k] = cp
	}
	f.seqs = make(map[string]uint64, len(snap.seqs))
	for k, v := range snap.seqs {
		f.seqs[k] = v
	}
}

func (f *convFakeDB) seedChannel(cid string, typ int8) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &fChannel{
		cid: cid, typ: typ, status: 1, memberCount: 2, inviteMode: 1,
		minSeq: 1, createdAt: 100, updatedAt: 100,
	}
}

func (f *convFakeDB) seedMember(cid, uid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[memberKey{cid, uid}] = &fMember{cid: cid, uid: uid, role: 1, joinedSeq: 1, joinedAt: 100}
}

func (f *convFakeDB) seedConv(uid, cid string, typ int8, pinned int8, pinnedAt int64, muted int8) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.convs[convKey{uid, cid}] = &fConv{
		uid: uid, cid: cid, convType: typ, joinedSeq: 1, pinned: pinned,
		pinnedAt: pinnedAt, muted: muted, createdAt: 100, updatedAt: 100,
	}
}

func (f *convFakeDB) convOf(uid, cid string) (fConv, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.convs[convKey{uid, cid}]
	if c == nil {
		return fConv{}, false
	}
	return *c, true
}

func (f *convFakeDB) eventsOf(uid string) []fUserEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.events[uid]
	out := make([]fUserEvent, len(list))
	for i, e := range list {
		e.payload = append([]byte(nil), e.payload...)
		out[i] = e
	}
	return out
}

func (f *convFakeDB) seqOf(uid string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seqs[uid]
}

func (f *convFakeDB) setFail(key string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil {
		delete(f.fails, key)
	} else {
		f.fails[key] = err
	}
}

// 驱动实现。

type convFakeDriver struct{}

func (convFakeDriver) Open(name string) (driver.Conn, error) {
	convFakeRegistry.Lock()
	db := convFakeRegistry.dbs[name]
	convFakeRegistry.Unlock()
	if db == nil {
		return nil, fmt.Errorf("fake mysql: 未知 DSN %q", name)
	}
	return &convFakeConn{db: db}, nil
}

type convFakeConn struct {
	db       *convFakeDB
	lastID   int64
	inTx     bool
	snapshot convSnapshot
}

var (
	_ driver.Conn           = (*convFakeConn)(nil)
	_ driver.ConnBeginTx    = (*convFakeConn)(nil)
	_ driver.ExecerContext  = (*convFakeConn)(nil)
	_ driver.QueryerContext = (*convFakeConn)(nil)
)

func (c *convFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake mysql: Prepare 未实现")
}
func (c *convFakeConn) Close() error { return nil }

func (c *convFakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *convFakeConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.db.txSem:
	}
	c.db.mu.Lock()
	c.snapshot = c.db.snapshotLocked()
	c.db.mu.Unlock()
	c.inTx = true
	return &convFakeTx{conn: c}, nil
}

type convFakeTx struct{ conn *convFakeConn }

func (t *convFakeTx) Commit() error {
	c := t.conn
	if !c.inTx {
		return errors.New("fake mysql: 事务已结束")
	}
	c.inTx = false
	c.snapshot = convSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

func (t *convFakeTx) Rollback() error {
	c := t.conn
	if !c.inTx {
		return sql.ErrTxDone
	}
	c.db.mu.Lock()
	c.db.restoreLocked(c.snapshot)
	c.db.mu.Unlock()
	c.inTx = false
	c.snapshot = convSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

type convFakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *convFakeRows) Columns() []string { return r.cols }
func (r *convFakeRows) Close() error      { return nil }
func (r *convFakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func convNormalizeSQL(q string) string { return strings.Join(strings.Fields(q), " ") }

func convArgStr(args []driver.NamedValue, i int) string {
	s, _ := args[i].Value.(string)
	return s
}

func convArgInt(args []driver.NamedValue, i int) int64 {
	switch v := args[i].Value.(type) {
	case int64:
		return v
	case int32:
		return int64(v)
	case int:
		return int64(v)
	case uint64:
		return int64(v)
	case uint32:
		return int64(v)
	default:
		return 0
	}
}

func convArgBytes(args []driver.NamedValue, i int) []byte {
	switch v := args[i].Value.(type) {
	case []byte:
		return append([]byte(nil), v...)
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func (c *convFakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.inTx {
		return nil, errors.New("fake mysql: 只支持事务内执行")
	}
	q := convNormalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "UPDATE user_conversations SET pinned"):
		if err := c.db.fails["update_settings"]; err != nil {
			return nil, err
		}
		if len(args) != 6 {
			return nil, fmt.Errorf("UpdateConversationSettings 参数个数 = %d", len(args))
		}
		pinned := int8(convArgInt(args, 0))
		pinnedAt := convArgInt(args, 1)
		muted := int8(convArgInt(args, 2))
		updatedAt := convArgInt(args, 3)
		uid, cid := convArgStr(args, 4), convArgStr(args, 5)
		conv := c.db.convs[convKey{uid, cid}]
		if conv == nil {
			return driver.RowsAffected(0), nil
		}
		conv.pinned, conv.pinnedAt, conv.muted, conv.updatedAt = pinned, pinnedAt, muted, updatedAt
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_seqs"):
		if err := c.db.fails["alloc_user_seq"]; err != nil {
			return nil, err
		}
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocUserSeq 参数个数 = %d", len(args))
		}
		uid := convArgStr(args, 0)
		if c.db.seqs[uid] == 0 {
			c.db.seqs[uid] = 1
		} else {
			c.db.seqs[uid]++
		}
		c.lastID = int64(c.db.seqs[uid])
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_events"):
		if err := c.db.fails["insert_user_event"]; err != nil {
			return nil, err
		}
		if len(args) != 5 {
			return nil, fmt.Errorf("InsertUserEvent 参数个数 = %d", len(args))
		}
		uid := convArgStr(args, 0)
		ev := fUserEvent{
			seq:       uint64(convArgInt(args, 1)),
			typ:       int16(convArgInt(args, 2)),
			payload:   convArgBytes(args, 3),
			createdAt: convArgInt(args, 4),
		}
		c.db.events[uid] = append(c.db.events[uid], ev)
		return driver.RowsAffected(1), nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Exec 查询: %s", q)
	}
}

var convChannelCols = []string{
	"cid", "type", "name", "avatar", "notice", "extra", "owner_uid", "member_count",
	"max_members", "mute_all", "invite_mode", "status", "max_seq", "min_seq",
	"msg_count", "last_msg_seq", "last_msg_at", "create_req_id", "created_at", "updated_at",
}
var convConversationCols = []string{
	"uid", "cid", "conv_type", "peer_uid", "joined_seq", "left_seq", "clear_seq",
	"read_seq", "read_msg_index", "pinned", "pinned_at", "muted", "created_at", "updated_at",
}

func convChannelRow(ch *fChannel) []driver.Value {
	return []driver.Value{
		ch.cid, int64(ch.typ), ch.name, ch.avatar, ch.notice, nil,
		ch.owner, int64(ch.memberCount), int64(ch.maxMembers), int64(ch.muteAll),
		int64(ch.inviteMode), int64(ch.status), int64(ch.maxSeq), int64(ch.minSeq),
		int64(ch.msgCount), int64(ch.lastMsgSeq), ch.lastMsgAt, nil, ch.createdAt, ch.updatedAt,
	}
}

func convConversationRow(c *fConv) []driver.Value {
	return []driver.Value{
		c.uid, c.cid, int64(c.convType), c.peerUid, int64(c.joinedSeq), int64(c.leftSeq),
		int64(c.clearSeq), int64(c.readSeq), int64(c.readMsgIndex), int64(c.pinned),
		c.pinnedAt, int64(c.muted), c.createdAt, c.updatedAt,
	}
}

func (c *convFakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := convNormalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "SELECT LAST_INSERT_ID() AS seq"):
		if err := c.db.fails["last_insert_id"]; err != nil {
			return nil, err
		}
		return &convFakeRows{cols: []string{"seq"}, rows: [][]driver.Value{{c.lastID}}}, nil

	case strings.Contains(q, "FROM channels WHERE cid = ?"):
		if err := c.db.fails["get_channel"]; err != nil {
			return nil, err
		}
		ch := c.db.channels[convArgStr(args, 0)]
		var rows [][]driver.Value
		if ch != nil {
			rows = append(rows, convChannelRow(ch))
		}
		return &convFakeRows{cols: convChannelCols, rows: rows}, nil

	case strings.Contains(q, "FROM channel_members WHERE cid = ? AND uid = ?"):
		if err := c.db.fails["get_member"]; err != nil {
			return nil, err
		}
		m := c.db.members[memberKey{convArgStr(args, 0), convArgStr(args, 1)}]
		var rows [][]driver.Value
		if m != nil {
			rows = append(rows, []driver.Value{
				m.cid, m.uid, int64(m.role), m.mutedUntil, m.inviterUid, int64(m.joinedSeq), m.joinedAt,
			})
		}
		return &convFakeRows{
			cols: []string{"cid", "uid", "role", "muted_until", "inviter_uid", "joined_seq", "joined_at"},
			rows: rows,
		}, nil

	case strings.Contains(q, "FROM user_conversations") && strings.Contains(q, "FOR UPDATE"):
		if err := c.db.fails["get_conv_for_update"]; err != nil {
			return nil, err
		}
		conv := c.db.convs[convKey{convArgStr(args, 0), convArgStr(args, 1)}]
		var rows [][]driver.Value
		if conv != nil {
			rows = append(rows, convConversationRow(conv))
		}
		return &convFakeRows{cols: convConversationCols, rows: rows}, nil

	case strings.Contains(q, "FROM user_conversations"):
		if err := c.db.fails["get_conv"]; err != nil {
			return nil, err
		}
		conv := c.db.convs[convKey{convArgStr(args, 0), convArgStr(args, 1)}]
		var rows [][]driver.Value
		if conv != nil {
			rows = append(rows, convConversationRow(conv))
		}
		return &convFakeRows{cols: convConversationCols, rows: rows}, nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Query: %s", q)
	}
}

func openConvFake(t *testing.T) (*sql.DB, *convFakeDB) {
	t.Helper()
	name := fmt.Sprintf("conv-%d", convFakeDSN.Add(1))
	db := newConvFakeDB()
	convFakeRegistry.Lock()
	convFakeRegistry.dbs[name] = db
	convFakeRegistry.Unlock()
	sqlDB, err := sql.Open(convFakeDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		convFakeRegistry.Lock()
		delete(convFakeRegistry.dbs, name)
		convFakeRegistry.Unlock()
	})
	return sqlDB, db
}

func newFakeConvStore(t *testing.T) (*MySQLStore, *sql.DB, *convFakeDB) {
	t.Helper()
	sqlDB, fdb := openConvFake(t)
	store, err := NewMySQLStore(sqlDB, seqgen.New(seqgen.WithClock(func() time.Time { return testNow })))
	if err != nil {
		t.Fatalf("NewMySQLStore: %v", err)
	}
	return store, sqlDB, fdb
}

func TestMySQLStoreConstructorAndReadQueries(t *testing.T) {
	if _, err := NewMySQLStore(nil, nil); err == nil {
		t.Error("nil db 应报错")
	}
	store, sqlDB, fdb := newFakeConvStore(t)
	s, err := NewMySQLStore(sqlDB, nil)
	if err != nil || s.alloc == nil {
		t.Errorf("nil alloc 应使用默认 Allocator: %v", err)
	}
	ctx := context.Background()

	fdb.seedChannel("s:alice:bob", 1)
	ch, err := store.GetChannel(ctx, "s:alice:bob")
	if err != nil || ch == nil || ch.Cid != "s:alice:bob" || ch.Type != 1 {
		t.Errorf("GetChannel = %+v, %v", ch, err)
	}
	if ch, err := store.GetChannel(ctx, "nope"); err != nil || ch != nil {
		t.Errorf("GetChannel 无行 = %+v, %v", ch, err)
	}

	fdb.seedMember("g:1", "alice")
	m, err := store.GetChannelMember(ctx, "g:1", "alice")
	if err != nil || m == nil || m.Uid != "alice" || m.Role != 1 {
		t.Errorf("GetChannelMember = %+v, %v", m, err)
	}
	if m, err := store.GetChannelMember(ctx, "g:1", "bob"); err != nil || m != nil {
		t.Errorf("GetChannelMember 无行 = %+v, %v", m, err)
	}

	fdb.seedConv("alice", "g:1", 2, 1, 50, 1)
	uc, err := store.GetUserConversation(ctx, "alice", "g:1")
	if err != nil || uc == nil || uc.Pinned != 1 || uc.PinnedAt != 50 || uc.Muted != 1 || uc.ConvType != 2 {
		t.Errorf("GetUserConversation = %+v, %v", uc, err)
	}
	if uc, err := store.GetUserConversation(ctx, "bob", "g:1"); err != nil || uc != nil {
		t.Errorf("GetUserConversation 无行 = %+v, %v", uc, err)
	}

	boom := errors.New("boom")
	cases := []struct {
		key  string
		call func() error
	}{
		{"get_channel", func() error { _, err := store.GetChannel(ctx, "s:alice:bob"); return err }},
		{"get_member", func() error { _, err := store.GetChannelMember(ctx, "g:1", "alice"); return err }},
		{"get_conv", func() error { _, err := store.GetUserConversation(ctx, "alice", "g:1"); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			fdb.setFail(tc.key, boom)
			defer fdb.setFail(tc.key, nil)
			if err := tc.call(); err == nil || !errors.Is(err, boom) {
				t.Errorf("err = %v，期望包装 boom", err)
			}
		})
	}
}

func TestMySQLStoreUpdateSettingsTransitions(t *testing.T) {
	store, _, fdb := newFakeConvStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	fdb.seedChannel(cid, 1)
	fdb.seedConv("alice", cid, 1, 0, 0, 0)
	fdb.seedConv("bob", cid, 1, 0, 0, 0)

	// 置顶：pinned_at=now，user_seq=1，事件 202。
	res, err := store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Muted: false, Now: 1000})
	if err != nil || !res.Applied || !res.Pinned || res.PinnedAt != 1000 || res.Muted {
		t.Fatalf("置顶结果 = %+v, %v", res, err)
	}
	ev := res.Event
	if ev == nil || ev.GetType() != eventv1.EventType_EVENT_CONVERSATION_SETTINGS || ev.GetCid() != cid ||
		ev.GetUserSeq() != 1 || ev.GetOperatorUid() != "alice" || ev.GetCreatedAt() != 1000 {
		t.Fatalf("置顶事件 = %+v", ev)
	}
	cs := ev.GetConversationSettings()
	if cs == nil || cs.GetCid() != cid || !cs.GetPinned() || cs.GetPinnedAt() != 1000 || cs.GetMuted() {
		t.Errorf("置顶载荷 = %+v", cs)
	}
	conv, _ := fdb.convOf("alice", cid)
	if conv.pinned != 1 || conv.pinnedAt != 1000 || conv.muted != 0 || conv.updatedAt != 1000 {
		t.Errorf("置顶后会话 = %+v", conv)
	}
	events := fdb.eventsOf("alice")
	if len(events) != 1 || events[0].seq != 1 || events[0].typ != int16(eventv1.EventType_EVENT_CONVERSATION_SETTINGS) ||
		events[0].createdAt != 1000 {
		t.Fatalf("user_events = %+v", events)
	}
	var stored eventv1.Event
	if err := proto.Unmarshal(events[0].payload, &stored); err != nil {
		t.Fatalf("解析事件载荷: %v", err)
	}
	if !proto.Equal(&stored, ev) {
		t.Errorf("存储事件与返回事件不一致")
	}
	if fdb.seqOf("alice") != 1 {
		t.Errorf("user_seq = %d", fdb.seqOf("alice"))
	}

	// 幂等重复：不改 pinned_at/updated_at，不写事件。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Muted: false, Now: 2000})
	if err != nil || res.Applied || !res.Pinned || res.PinnedAt != 1000 || res.Muted {
		t.Fatalf("重复置顶 = %+v, %v", res, err)
	}
	conv, _ = fdb.convOf("alice", cid)
	if conv.pinnedAt != 1000 || conv.updatedAt != 1000 {
		t.Errorf("重复置顶不应修改行: %+v", conv)
	}
	if fdb.seqOf("alice") != 1 || len(fdb.eventsOf("alice")) != 1 {
		t.Error("重复置顶不应分配 seq 或写事件")
	}

	// 已置顶时开启免打扰：pinned_at 保持，muted=1，user_seq=2。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Muted: true, Now: 3000})
	if err != nil || !res.Applied || res.PinnedAt != 1000 || !res.Muted || res.Event.GetUserSeq() != 2 {
		t.Fatalf("开启免打扰 = %+v, %v", res, err)
	}
	conv, _ = fdb.convOf("alice", cid)
	if conv.muted != 1 || conv.pinnedAt != 1000 || conv.updatedAt != 3000 {
		t.Errorf("开启免打扰后会话 = %+v", conv)
	}

	// 取消置顶：pinned_at 归零，user_seq=3。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: false, Muted: true, Now: 4000})
	if err != nil || !res.Applied || res.Pinned || res.PinnedAt != 0 || !res.Muted || res.Event.GetUserSeq() != 3 {
		t.Fatalf("取消置顶 = %+v, %v", res, err)
	}
	conv, _ = fdb.convOf("alice", cid)
	if conv.pinned != 0 || conv.pinnedAt != 0 || conv.muted != 1 || conv.updatedAt != 4000 {
		t.Errorf("取消置顶后会话 = %+v", conv)
	}

	// 同状态幂等。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: false, Muted: true, Now: 5000})
	if err != nil || res.Applied || res.Pinned || res.PinnedAt != 0 || !res.Muted {
		t.Errorf("幂等取消置顶 = %+v, %v", res, err)
	}
	if fdb.seqOf("alice") != 3 || len(fdb.eventsOf("alice")) != 3 {
		t.Error("幂等不应写事件")
	}

	// 再次置顶：使用新的 pinned_at，user_seq=4。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Muted: true, Now: 6000})
	if err != nil || !res.Applied || res.PinnedAt != 6000 || res.Event.GetUserSeq() != 4 {
		t.Fatalf("再次置顶 = %+v, %v", res, err)
	}

	// 另一用户独立分配 user_seq。
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "bob", CID: cid, Pinned: false, Muted: true, Now: 7000})
	if err != nil || !res.Applied || !res.Muted || res.Event.GetUserSeq() != 1 {
		t.Fatalf("bob 设置 = %+v, %v", res, err)
	}
	if fdb.seqOf("bob") != 1 {
		t.Errorf("bob user_seq = %d", fdb.seqOf("bob"))
	}
}

func TestMySQLStoreUpdateSettingsNoOps(t *testing.T) {
	store, _, fdb := newFakeConvStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	fdb.seedChannel(cid, 1)

	// 没有 user_conversations 行。
	res, err := store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Now: 10})
	if err != nil || res.Applied {
		t.Errorf("无会话行 = %+v, %v", res, err)
	}

	// 已退出会话：返回当前设置，不更新。
	fdb.seedConv("carol", cid, 1, 1, 99, 1)
	fdb.mu.Lock()
	fdb.convs[convKey{"carol", cid}].leftSeq = 5
	fdb.mu.Unlock()
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "carol", CID: cid, Pinned: false, Muted: false, Now: 10})
	if err != nil || res.Applied || !res.Pinned || res.PinnedAt != 99 || !res.Muted {
		t.Errorf("已退出会话 = %+v, %v", res, err)
	}
	conv, _ := fdb.convOf("carol", cid)
	if conv.pinned != 1 || conv.pinnedAt != 99 || conv.muted != 1 || conv.updatedAt != 100 {
		t.Errorf("已退出会话不应更新: %+v", conv)
	}
	if fdb.seqOf("carol") != 0 || len(fdb.eventsOf("carol")) != 0 {
		t.Error("no-op 不应分配 seq 或写事件")
	}

	// 异常数据修复：pinned=1 但 pinned_at=0 时重新置顶补齐 pinned_at。
	fdb.seedConv("dave", cid, 1, 1, 0, 0)
	res, err = store.UpdateSettings(ctx, SettingsInput{UID: "dave", CID: cid, Pinned: true, Now: 500})
	if err != nil || !res.Applied || res.PinnedAt != 500 || res.Event.GetUserSeq() != 1 {
		t.Errorf("修复 pinned_at = %+v, %v", res, err)
	}
}

func TestMySQLStoreUpdateSettingsErrorsRollback(t *testing.T) {
	store, _, fdb := newFakeConvStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	seed := func() {
		fdb.mu.Lock()
		fdb.channels = map[string]*fChannel{}
		fdb.convs = map[convKey]*fConv{}
		fdb.events = map[string][]fUserEvent{}
		fdb.seqs = map[string]uint64{}
		fdb.mu.Unlock()
		fdb.seedChannel(cid, 1)
		fdb.seedConv("alice", cid, 1, 0, 0, 0)
	}
	boom := errors.New("boom")
	for _, key := range []string{"get_conv_for_update", "update_settings", "alloc_user_seq", "last_insert_id", "insert_user_event"} {
		t.Run(key, func(t *testing.T) {
			seed()
			fdb.setFail(key, boom)
			defer fdb.setFail(key, nil)
			_, err := store.UpdateSettings(ctx, SettingsInput{UID: "alice", CID: cid, Pinned: true, Muted: true, Now: 999})
			if err == nil || !errors.Is(err, boom) {
				t.Fatalf("err = %v，期望包装 boom", err)
			}
			conv, _ := fdb.convOf("alice", cid)
			if conv.pinned != 0 || conv.pinnedAt != 0 || conv.muted != 0 || conv.updatedAt != 100 {
				t.Errorf("失败后会话状态未回滚: %+v", conv)
			}
			if len(fdb.eventsOf("alice")) != 0 || fdb.seqOf("alice") != 0 {
				t.Error("失败后不应留下事件或 seq")
			}
		})
	}
}

func TestMySQLStoreUpdateSettingsBeginError(t *testing.T) {
	sqlDB, _ := openConvFake(t)
	store, err := NewMySQLStore(sqlDB, seqgen.New())
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	_, err = store.UpdateSettings(context.Background(), SettingsInput{UID: "a", CID: "c", Pinned: true, Now: 1})
	if err == nil {
		t.Fatal("关闭 db 后 UpdateSettings 应报错")
	}
}
