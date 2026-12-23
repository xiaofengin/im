package read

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

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
)

// 内存版 MySQL 驱动，只实现已读链路用到的表与查询：
// channels / channel_members / user_conversations / messages /
// user_events / user_seqs。
// 事务内全局串行并保存快照，回滚时恢复全部表；LAST_INSERT_ID 为连接级变量。

const readFakeDriverName = "read-fake-mysql"

var (
	readFakeRegistry = struct {
		sync.Mutex
		dbs map[string]*readFakeDB
	}{dbs: make(map[string]*readFakeDB)}
	readFakeDSN atomic.Uint64
)

func init() {
	sql.Register(readFakeDriverName, readFakeDriver{})
}

type fChannel struct {
	cid         string
	typ         int8
	name        string
	avatar      string
	notice      string
	extra       sql.NullString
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
	createReqID sql.NullString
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

type msgKey struct {
	cid string
	seq uint64
}

type readSnapshot struct {
	channels map[string]fChannel
	members  map[memberKey]fMember
	convs    map[convKey]fConv
	messages map[msgKey]uint64
	events   map[string][]fUserEvent
	seqs     map[string]uint64
}

type readFakeDB struct {
	mu    sync.Mutex
	txSem chan struct{}

	channels map[string]*fChannel
	members  map[memberKey]*fMember
	convs    map[convKey]*fConv
	messages map[msgKey]uint64
	events   map[string][]fUserEvent
	seqs     map[string]uint64

	fails       map[string]error
	queryCounts map[string]int
}

func newReadFakeDB() *readFakeDB {
	db := &readFakeDB{
		txSem:       make(chan struct{}, 1),
		channels:    make(map[string]*fChannel),
		members:     make(map[memberKey]*fMember),
		convs:       make(map[convKey]*fConv),
		messages:    make(map[msgKey]uint64),
		events:      make(map[string][]fUserEvent),
		seqs:        make(map[string]uint64),
		fails:       make(map[string]error),
		queryCounts: make(map[string]int),
	}
	db.txSem <- struct{}{}
	return db
}

func (f *readFakeDB) snapshotLocked() readSnapshot {
	snap := readSnapshot{
		channels: make(map[string]fChannel, len(f.channels)),
		members:  make(map[memberKey]fMember, len(f.members)),
		convs:    make(map[convKey]fConv, len(f.convs)),
		messages: make(map[msgKey]uint64, len(f.messages)),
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
	for k, v := range f.messages {
		snap.messages[k] = v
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

func (f *readFakeDB) restoreLocked(snap readSnapshot) {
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
	f.messages = make(map[msgKey]uint64, len(snap.messages))
	for k, v := range snap.messages {
		f.messages[k] = v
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

// seed 辅助。

func (f *readFakeDB) seedChannel(cid string, typ int8, maxSeq, msgCount uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &fChannel{
		cid: cid, typ: typ, status: 1, memberCount: 2, inviteMode: 1,
		maxSeq: maxSeq, minSeq: 1, msgCount: msgCount, createdAt: 100, updatedAt: 100,
	}
}

func (f *readFakeDB) seedMember(cid, uid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[memberKey{cid, uid}] = &fMember{cid: cid, uid: uid, role: 1, joinedSeq: 1, joinedAt: 100}
}

func (f *readFakeDB) seedConv(uid, cid string, typ int8, peer string, readSeq, readMsgIndex, leftSeq uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.convs[convKey{uid, cid}] = &fConv{
		uid: uid, cid: cid, convType: typ, peerUid: peer, joinedSeq: 1, leftSeq: leftSeq,
		readSeq: readSeq, readMsgIndex: readMsgIndex, createdAt: 100, updatedAt: 100,
	}
}

func (f *readFakeDB) seedMessage(cid string, seq, msgIndex uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages[msgKey{cid, seq}] = msgIndex
}

func (f *readFakeDB) convOf(uid, cid string) (fConv, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.convs[convKey{uid, cid}]
	if c == nil {
		return fConv{}, false
	}
	return *c, true
}

func (f *readFakeDB) eventsOf(uid string) []fUserEvent {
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

func (f *readFakeDB) seqOf(uid string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seqs[uid]
}

func (f *readFakeDB) setFail(key string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err == nil {
		delete(f.fails, key)
	} else {
		f.fails[key] = err
	}
}

func (f *readFakeDB) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queryCounts[key]
}

// 驱动实现。

type readFakeDriver struct{}

func (readFakeDriver) Open(name string) (driver.Conn, error) {
	readFakeRegistry.Lock()
	db := readFakeRegistry.dbs[name]
	readFakeRegistry.Unlock()
	if db == nil {
		return nil, fmt.Errorf("fake mysql: 未知 DSN %q", name)
	}
	return &readFakeConn{db: db}, nil
}

type readFakeConn struct {
	db       *readFakeDB
	lastID   int64
	inTx     bool
	snapshot readSnapshot
}

var (
	_ driver.Conn           = (*readFakeConn)(nil)
	_ driver.ConnBeginTx    = (*readFakeConn)(nil)
	_ driver.ExecerContext  = (*readFakeConn)(nil)
	_ driver.QueryerContext = (*readFakeConn)(nil)
)

func (c *readFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake mysql: Prepare 未实现")
}
func (c *readFakeConn) Close() error { return nil }

func (c *readFakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *readFakeConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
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
	return &readFakeTx{conn: c}, nil
}

type readFakeTx struct{ conn *readFakeConn }

func (t *readFakeTx) Commit() error {
	c := t.conn
	if !c.inTx {
		return errors.New("fake mysql: 事务已结束")
	}
	c.inTx = false
	c.snapshot = readSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

func (t *readFakeTx) Rollback() error {
	c := t.conn
	if !c.inTx {
		return sql.ErrTxDone
	}
	c.db.mu.Lock()
	c.db.restoreLocked(c.snapshot)
	c.db.mu.Unlock()
	c.inTx = false
	c.snapshot = readSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

type readFakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *readFakeRows) Columns() []string { return r.cols }
func (r *readFakeRows) Close() error      { return nil }
func (r *readFakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func readNormalizeSQL(q string) string { return strings.Join(strings.Fields(q), " ") }

func readArgStr(args []driver.NamedValue, i int) string {
	s, _ := args[i].Value.(string)
	return s
}

func readArgInt(args []driver.NamedValue, i int) int64 {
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

func readArgBytes(args []driver.NamedValue, i int) []byte {
	switch v := args[i].Value.(type) {
	case []byte:
		return append([]byte(nil), v...)
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func readNullStr(s sql.NullString) driver.Value {
	if !s.Valid {
		return nil
	}
	return s.String
}

func (c *readFakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.inTx {
		return nil, errors.New("fake mysql: 只支持事务内执行")
	}
	q := readNormalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "AdvanceConversationRead"):
		c.db.queryCounts["advance"]++
		if err := c.db.fails["advance"]; err != nil {
			return nil, err
		}
		if len(args) != 5 {
			return nil, fmt.Errorf("AdvanceConversationRead 参数个数 = %d", len(args))
		}
		seq := uint64(readArgInt(args, 0))
		msgIndex := uint64(readArgInt(args, 1))
		updatedAt := readArgInt(args, 2)
		uid, cid := readArgStr(args, 3), readArgStr(args, 4)
		conv := c.db.convs[convKey{uid, cid}]
		if conv == nil {
			return driver.RowsAffected(0), nil
		}
		if seq > conv.readSeq {
			conv.readSeq = seq
		}
		if msgIndex > conv.readMsgIndex {
			conv.readMsgIndex = msgIndex
		}
		conv.updatedAt = updatedAt
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_seqs"):
		c.db.queryCounts["alloc_user_seq"]++
		if err := c.db.fails["alloc_user_seq"]; err != nil {
			return nil, err
		}
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocUserSeq 参数个数 = %d", len(args))
		}
		uid := readArgStr(args, 0)
		if c.db.seqs[uid] == 0 {
			c.db.seqs[uid] = 1
		} else {
			c.db.seqs[uid]++
		}
		c.lastID = int64(c.db.seqs[uid])
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_events"):
		c.db.queryCounts["insert_user_event"]++
		if err := c.db.fails["insert_user_event"]; err != nil {
			return nil, err
		}
		if len(args) != 5 {
			return nil, fmt.Errorf("InsertUserEvent 参数个数 = %d", len(args))
		}
		uid := readArgStr(args, 0)
		ev := fUserEvent{
			seq:       uint64(readArgInt(args, 1)),
			typ:       int16(readArgInt(args, 2)),
			payload:   readArgBytes(args, 3),
			createdAt: readArgInt(args, 4),
		}
		c.db.events[uid] = append(c.db.events[uid], ev)
		return driver.RowsAffected(1), nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Exec 查询: %s", q)
	}
}

func readChannelRow(ch *fChannel) []driver.Value {
	return []driver.Value{
		ch.cid, int64(ch.typ), ch.name, ch.avatar, ch.notice, readNullStr(ch.extra),
		ch.owner, int64(ch.memberCount), int64(ch.maxMembers), int64(ch.muteAll),
		int64(ch.inviteMode), int64(ch.status), int64(ch.maxSeq), int64(ch.minSeq),
		int64(ch.msgCount), int64(ch.lastMsgSeq), ch.lastMsgAt,
		readNullStr(ch.createReqID), ch.createdAt, ch.updatedAt,
	}
}

var readChannelCols = []string{
	"cid", "type", "name", "avatar", "notice", "extra", "owner_uid", "member_count",
	"max_members", "mute_all", "invite_mode", "status", "max_seq", "min_seq",
	"msg_count", "last_msg_seq", "last_msg_at", "create_req_id", "created_at", "updated_at",
}

func readConvRow(c *fConv) []driver.Value {
	return []driver.Value{
		c.uid, c.cid, int64(c.convType), c.peerUid, int64(c.joinedSeq), int64(c.leftSeq),
		int64(c.clearSeq), int64(c.readSeq), int64(c.readMsgIndex), int64(c.pinned),
		c.pinnedAt, int64(c.muted), c.createdAt, c.updatedAt,
	}
}

var readConvCols = []string{
	"uid", "cid", "conv_type", "peer_uid", "joined_seq", "left_seq", "clear_seq",
	"read_seq", "read_msg_index", "pinned", "pinned_at", "muted", "created_at", "updated_at",
}

func (c *readFakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := readNormalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "SELECT LAST_INSERT_ID() AS seq"):
		c.db.queryCounts["last_insert_id"]++
		if err := c.db.fails["last_insert_id"]; err != nil {
			return nil, err
		}
		return &readFakeRows{cols: []string{"seq"}, rows: [][]driver.Value{{c.lastID}}}, nil

	case strings.Contains(q, "FROM channels WHERE cid = ?"):
		c.db.queryCounts["get_channel"]++
		if err := c.db.fails["get_channel"]; err != nil {
			return nil, err
		}
		ch := c.db.channels[readArgStr(args, 0)]
		var rows [][]driver.Value
		if ch != nil {
			rows = append(rows, readChannelRow(ch))
		}
		return &readFakeRows{cols: readChannelCols, rows: rows}, nil

	case strings.Contains(q, "FROM channel_members WHERE cid = ? AND uid = ?"):
		c.db.queryCounts["get_member"]++
		if err := c.db.fails["get_member"]; err != nil {
			return nil, err
		}
		m := c.db.members[memberKey{readArgStr(args, 0), readArgStr(args, 1)}]
		var rows [][]driver.Value
		if m != nil {
			rows = append(rows, []driver.Value{
				m.cid, m.uid, int64(m.role), m.mutedUntil, m.inviterUid, int64(m.joinedSeq), m.joinedAt,
			})
		}
		return &readFakeRows{
			cols: []string{"cid", "uid", "role", "muted_until", "inviter_uid", "joined_seq", "joined_at"},
			rows: rows,
		}, nil

	case strings.Contains(q, "FROM user_conversations") && strings.Contains(q, "FOR UPDATE"):
		c.db.queryCounts["get_conv_for_update"]++
		if err := c.db.fails["get_conv_for_update"]; err != nil {
			return nil, err
		}
		conv := c.db.convs[convKey{readArgStr(args, 0), readArgStr(args, 1)}]
		var rows [][]driver.Value
		if conv != nil {
			rows = append(rows, readConvRow(conv))
		}
		return &readFakeRows{cols: readConvCols, rows: rows}, nil

	case strings.Contains(q, "FROM user_conversations"):
		c.db.queryCounts["get_conv"]++
		if err := c.db.fails["get_conv"]; err != nil {
			return nil, err
		}
		conv := c.db.convs[convKey{readArgStr(args, 0), readArgStr(args, 1)}]
		var rows [][]driver.Value
		if conv != nil {
			rows = append(rows, readConvRow(conv))
		}
		return &readFakeRows{cols: readConvCols, rows: rows}, nil

	case strings.Contains(q, "SELECT msg_index FROM messages WHERE cid = ? AND seq <= ?"):
		c.db.queryCounts["get_msg_index"]++
		if err := c.db.fails["get_msg_index"]; err != nil {
			return nil, err
		}
		cid := readArgStr(args, 0)
		maxSeq := uint64(readArgInt(args, 1))
		var bestSeq uint64
		var bestIdx uint64
		found := false
		for k, idx := range c.db.messages {
			if k.cid != cid || k.seq > maxSeq {
				continue
			}
			if !found || k.seq > bestSeq {
				found = true
				bestSeq = k.seq
				bestIdx = idx
			}
		}
		var rows [][]driver.Value
		if found {
			rows = append(rows, []driver.Value{int64(bestIdx)})
		}
		return &readFakeRows{cols: []string{"msg_index"}, rows: rows}, nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Query: %s", q)
	}
}

func openReadFake(t *testing.T) (*sql.DB, *readFakeDB) {
	t.Helper()
	name := fmt.Sprintf("read-%d", readFakeDSN.Add(1))
	db := newReadFakeDB()
	readFakeRegistry.Lock()
	readFakeRegistry.dbs[name] = db
	readFakeRegistry.Unlock()
	sqlDB, err := sql.Open(readFakeDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		readFakeRegistry.Lock()
		delete(readFakeRegistry.dbs, name)
		readFakeRegistry.Unlock()
	})
	return sqlDB, db
}

func newFakeReadStore(t *testing.T) (*MySQLStore, *sql.DB, *readFakeDB) {
	t.Helper()
	sqlDB, fdb := openReadFake(t)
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
	store, sqlDB, fdb := newFakeReadStore(t)
	// alloc 为 nil 时也能工作。
	storeNilAlloc, err := NewMySQLStore(sqlDB, nil)
	if err != nil {
		t.Fatal(err)
	}
	if storeNilAlloc.alloc == nil {
		t.Error("nil alloc 应使用默认 Allocator")
	}
	ctx := context.Background()

	fdb.seedChannel("s:alice:bob", 1, 10, 3)
	ch, err := store.GetChannel(ctx, "s:alice:bob")
	if err != nil || ch == nil || ch.Cid != "s:alice:bob" || ch.Type != 1 || ch.MaxSeq != 10 || ch.MsgCount != 3 {
		t.Errorf("GetChannel = %+v, %v", ch, err)
	}
	if ch, err := store.GetChannel(ctx, "nope"); err != nil || ch != nil {
		t.Errorf("GetChannel 无行 = %+v, %v", ch, err)
	}

	fdb.seedMember("g:1", "alice")
	m, err := store.GetChannelMember(ctx, "g:1", "alice")
	if err != nil || m == nil || m.Cid != "g:1" || m.Uid != "alice" || m.Role != 1 {
		t.Errorf("GetChannelMember = %+v, %v", m, err)
	}
	if m, err := store.GetChannelMember(ctx, "g:1", "bob"); err != nil || m != nil {
		t.Errorf("GetChannelMember 无行 = %+v, %v", m, err)
	}

	fdb.seedConv("alice", "g:1", 2, "", 4, 2, 0)
	uc, err := store.GetUserConversation(ctx, "alice", "g:1")
	if err != nil || uc == nil || uc.ReadSeq != 4 || uc.ReadMsgIndex != 2 || uc.ConvType != 2 {
		t.Errorf("GetUserConversation = %+v, %v", uc, err)
	}
	if uc, err := store.GetUserConversation(ctx, "bob", "g:1"); err != nil || uc != nil {
		t.Errorf("GetUserConversation 无行 = %+v, %v", uc, err)
	}

	boom := errors.New("boom")
	fdb.setFail("get_channel", boom)
	if _, err := store.GetChannel(ctx, "s:alice:bob"); err == nil || !errors.Is(err, boom) {
		t.Errorf("GetChannel 错误 = %v", err)
	}
	fdb.setFail("get_channel", nil)
	fdb.setFail("get_member", boom)
	if _, err := store.GetChannelMember(ctx, "g:1", "alice"); err == nil || !errors.Is(err, boom) {
		t.Errorf("GetChannelMember 错误 = %v", err)
	}
	fdb.setFail("get_member", nil)
	fdb.setFail("get_conv", boom)
	if _, err := store.GetUserConversation(ctx, "alice", "g:1"); err == nil || !errors.Is(err, boom) {
		t.Errorf("GetUserConversation 错误 = %v", err)
	}
	fdb.setFail("get_conv", nil)
}

func TestMySQLStoreMarkReadBasic(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	fdb.seedChannel(cid, 1, 10, 3)
	fdb.seedConv("alice", cid, 1, "bob", 1, 1, 0)
	fdb.seedMessage(cid, 2, 1)
	fdb.seedMessage(cid, 5, 2)
	fdb.seedMessage(cid, 9, 3)

	const now = int64(123456)
	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 5, Now: now})
	if err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if !res.Applied || res.ConvType != channelv1.ConvType_CONV_TYPE_SINGLE ||
		res.ReadSeq != 5 || res.ReadMsgIndex != 2 {
		t.Errorf("结果 = %+v", res)
	}
	ev := res.Event
	if ev == nil || ev.GetType() != eventv1.EventType_EVENT_CONVERSATION_READ ||
		ev.GetCid() != cid || ev.GetUserSeq() != 1 || ev.GetOperatorUid() != "alice" ||
		ev.GetCreatedAt() != now || ev.GetChannelSeq() != 0 {
		t.Fatalf("事件 = %+v", ev)
	}
	cr := ev.GetConversationRead()
	if cr == nil || cr.GetCid() != cid || cr.GetReadSeq() != 5 || cr.GetReadMsgIndex() != 2 {
		t.Errorf("事件载荷 = %+v", cr)
	}

	conv, ok := fdb.convOf("alice", cid)
	if !ok || conv.readSeq != 5 || conv.readMsgIndex != 2 || conv.updatedAt != now {
		t.Errorf("会话状态 = %+v", conv)
	}
	if got := fdb.seqOf("alice"); got != 1 {
		t.Errorf("user_seq = %d", got)
	}
	events := fdb.eventsOf("alice")
	if len(events) != 1 || events[0].seq != 1 || events[0].typ != int16(eventv1.EventType_EVENT_CONVERSATION_READ) ||
		events[0].createdAt != now {
		t.Fatalf("user_events = %+v", events)
	}
	var stored eventv1.Event
	if err := proto.Unmarshal(events[0].payload, &stored); err != nil {
		t.Fatalf("解析事件载荷: %v", err)
	}
	if !proto.Equal(&stored, ev) {
		t.Errorf("存储事件与返回事件不一致:\nstored=%v\nret=%v", &stored, ev)
	}
}

func TestMySQLStoreMarkReadSameSeqAdvancesMsgIndex(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	fdb.seedChannel(cid, 1, 1, 1)
	fdb.seedConv("alice", cid, 1, "bob", 1, 0, 0)
	fdb.seedMessage(cid, 1, 1)

	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 1, Now: 100})
	if err != nil || !res.Applied || res.ReadSeq != 1 || res.ReadMsgIndex != 1 {
		t.Fatalf("同 seq 推进 msg_index = %+v, %v", res, err)
	}
	conv, _ := fdb.convOf("alice", cid)
	if conv.readSeq != 1 || conv.readMsgIndex != 1 {
		t.Fatalf("落库状态 = %+v", conv)
	}
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 1, Now: 200})
	if err != nil || res.Applied {
		t.Fatalf("完全未推进时应无操作 = %+v, %v", res, err)
	}
	if fdb.seqOf("alice") != 1 || len(fdb.eventsOf("alice")) != 1 {
		t.Fatal("重复上报不应分配 user_seq 或写事件")
	}
}

func TestMySQLStoreMarkReadTailAndClamp(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	fdb.seedChannel(cid, 1, 10, 3)
	fdb.seedConv("alice", cid, 1, "bob", 0, 0, 0)
	fdb.seedConv("bob", cid, 1, "alice", 0, 0, 0)
	fdb.seedMessage(cid, 2, 1)

	// 读到末尾：直接取 msg_count，不需要查 messages。
	before := fdb.count("get_msg_index")
	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 10, Now: 100})
	if err != nil || !res.Applied || res.ReadSeq != 10 || res.ReadMsgIndex != 3 {
		t.Fatalf("读到末尾 = %+v, %v", res, err)
	}
	if fdb.count("get_msg_index") != before {
		t.Error("读到末尾不应查询 messages")
	}

	// 再次上报更大的 seq：钳制到 max_seq 后未前进，不写事件。
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 99, Now: 200})
	if err != nil || res.Applied || res.ReadSeq != 10 || res.ReadMsgIndex != 3 {
		t.Errorf("未前进 = %+v, %v", res, err)
	}
	if fdb.seqOf("alice") != 1 || len(fdb.eventsOf("alice")) != 1 {
		t.Error("未前进不应分配新 seq 或写事件")
	}
	conv, _ := fdb.convOf("alice", cid)
	if conv.updatedAt != 100 {
		t.Errorf("未前进不应更新 updated_at: %d", conv.updatedAt)
	}

	// bob 独立分配 user_seq，seq 超 max_seq 被钳制。
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "bob", CID: cid, Seq: 20, Now: 300})
	if err != nil || !res.Applied || res.ReadSeq != 10 || res.ReadMsgIndex != 3 {
		t.Fatalf("bob = %+v, %v", res, err)
	}
	if fdb.seqOf("bob") != 1 || len(fdb.eventsOf("bob")) != 1 {
		t.Errorf("bob user_seq=%d events=%d", fdb.seqOf("bob"), len(fdb.eventsOf("bob")))
	}
	if res.Event.GetUserSeq() != 1 {
		t.Errorf("bob 事件 user_seq = %d", res.Event.GetUserSeq())
	}
}

func TestMySQLStoreMarkReadBeforeFirstMessage(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "g:1"
	fdb.seedChannel(cid, 2, 10, 2)
	fdb.seedConv("alice", cid, 2, "", 0, 0, 0)
	fdb.seedMessage(cid, 5, 1)
	fdb.seedMessage(cid, 8, 2)

	// seq 落在首条消息之前：msg_index 保持 0，但 read_seq 前进。
	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 3, Now: 10})
	if err != nil || !res.Applied || res.ReadSeq != 3 || res.ReadMsgIndex != 0 {
		t.Fatalf("首条消息前 = %+v, %v", res, err)
	}
	if res.Event.GetConversationRead().GetReadMsgIndex() != 0 {
		t.Errorf("载荷 msg_index = %d", res.Event.GetConversationRead().GetReadMsgIndex())
	}
	// 再读到 seq 6（对应 seq=5 的 msg_index=1）。
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 6, Now: 20})
	if err != nil || !res.Applied || res.ReadSeq != 6 || res.ReadMsgIndex != 1 {
		t.Fatalf("读到首条消息 = %+v, %v", res, err)
	}
	if fdb.seqOf("alice") != 2 || len(fdb.eventsOf("alice")) != 2 {
		t.Errorf("user_seq=%d events=%d", fdb.seqOf("alice"), len(fdb.eventsOf("alice")))
	}
}

func TestMySQLStoreMarkReadPreservesAndClampsMsgIndex(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "g:1"
	fdb.seedChannel(cid, 2, 10, 3)
	// 已有 read_msg_index=2，但按 seq 查到的较旧消息映射只有 1：不能回退。
	fdb.seedConv("alice", cid, 2, "", 5, 2, 0)
	fdb.seedMessage(cid, 6, 1)
	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 7, Now: 10})
	if err != nil || !res.Applied || res.ReadSeq != 7 || res.ReadMsgIndex != 2 {
		t.Fatalf("保持已有 msg_index = %+v, %v", res, err)
	}
	conv, _ := fdb.convOf("alice", cid)
	if conv.readSeq != 7 || conv.readMsgIndex != 2 {
		t.Errorf("conv = %+v", conv)
	}

	// 映射出的 msg_index 超过 channels.msg_count 时钳制到 msg_count。
	fdb.seedChannel("g:2", 2, 10, 1)
	fdb.seedConv("bob", "g:2", 2, "", 0, 0, 0)
	fdb.seedMessage("g:2", 5, 99)
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "bob", CID: "g:2", Seq: 6, Now: 20})
	if err != nil || !res.Applied || res.ReadMsgIndex != 1 {
		t.Fatalf("钳制 msg_index = %+v, %v", res, err)
	}
}

func TestMySQLStoreMarkReadNoOps(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"

	// 会话不存在。
	res, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 5, Now: 1})
	if err != nil || res.Applied || res.ReadSeq != 0 {
		t.Errorf("会话不存在 = %+v, %v", res, err)
	}

	fdb.seedChannel(cid, 1, 10, 3)
	// 用户会话行不存在。
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "bob", CID: cid, Seq: 5, Now: 1})
	if err != nil || res.Applied || res.ConvType != channelv1.ConvType_CONV_TYPE_SINGLE {
		t.Errorf("无会话行 = %+v, %v", res, err)
	}

	// 已退出会话：返回当前值，不更新。
	fdb.seedConv("carol", cid, 1, "bob", 4, 2, 6)
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "carol", CID: cid, Seq: 8, Now: 1})
	if err != nil || res.Applied || res.ReadSeq != 4 || res.ReadMsgIndex != 2 {
		t.Errorf("已退出 = %+v, %v", res, err)
	}
	conv, _ := fdb.convOf("carol", cid)
	if conv.readSeq != 4 || conv.updatedAt != 100 {
		t.Errorf("已退出不应更新: %+v", conv)
	}

	// seq=0 或不超过当前已读：不前进。
	fdb.seedConv("alice", cid, 1, "bob", 6, 2, 0)
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 0, Now: 1})
	if err != nil || res.Applied || res.ReadSeq != 6 || res.ReadMsgIndex != 2 {
		t.Errorf("seq=0 = %+v, %v", res, err)
	}
	res, err = store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 6, Now: 1})
	if err != nil || res.Applied || res.ReadSeq != 6 || res.ReadMsgIndex != 2 {
		t.Errorf("seq=当前 = %+v, %v", res, err)
	}
	if fdb.count("get_conv_for_update") == 0 {
		t.Error("应使用 FOR UPDATE 锁定会话行")
	}
	if fdb.seqOf("alice") != 0 || len(fdb.eventsOf("alice")) != 0 {
		t.Error("无操作不应分配 seq 或写事件")
	}
}

func TestMySQLStoreMarkReadErrorsRollback(t *testing.T) {
	store, _, fdb := newFakeReadStore(t)
	ctx := context.Background()
	cid := "s:alice:bob"
	seed := func() {
		fdb.mu.Lock()
		fdb.channels = map[string]*fChannel{}
		fdb.convs = map[convKey]*fConv{}
		fdb.events = map[string][]fUserEvent{}
		fdb.seqs = map[string]uint64{}
		fdb.messages = map[msgKey]uint64{}
		fdb.mu.Unlock()
		fdb.seedChannel(cid, 1, 10, 3)
		fdb.seedConv("alice", cid, 1, "bob", 1, 1, 0)
		fdb.seedMessage(cid, 5, 2)
	}
	boom := errors.New("boom")
	keys := []string{
		"get_channel", "get_conv_for_update", "get_msg_index",
		"advance", "alloc_user_seq", "last_insert_id", "insert_user_event",
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			seed()
			fdb.setFail(key, boom)
			defer fdb.setFail(key, nil)
			_, err := store.MarkRead(ctx, MarkReadInput{UID: "alice", CID: cid, Seq: 5, Now: 999})
			if err == nil || !errors.Is(err, boom) {
				t.Fatalf("err = %v，期望包装 boom", err)
			}
			conv, _ := fdb.convOf("alice", cid)
			if conv.readSeq != 1 || conv.readMsgIndex != 1 || conv.updatedAt != 100 {
				t.Errorf("失败后会话状态未回滚: %+v", conv)
			}
			if len(fdb.eventsOf("alice")) != 0 {
				t.Error("失败后不应留下 user_event")
			}
			if fdb.seqOf("alice") != 0 {
				t.Errorf("失败后 user_seq 未回滚: %d", fdb.seqOf("alice"))
			}
		})
	}
}

func TestMySQLStoreMarkReadBeginError(t *testing.T) {
	sqlDB, _ := openReadFake(t)
	store, err := NewMySQLStore(sqlDB, seqgen.New())
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	_, err = store.MarkRead(context.Background(), MarkReadInput{UID: "a", CID: "c", Seq: 1, Now: 1})
	if err == nil {
		t.Fatal("关闭 db 后 MarkRead 应报错")
	}
}
