package message_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	mysqlDriver "github.com/go-sql-driver/mysql"
)

// 内存版 MySQL 驱动，只实现消息发送链路用到的表与查询：
// channels / channel_members / messages / channel_events / user_conversations。
//
// 事务在驱动内全局串行并保存快照，回滚时恢复全部表；事务内未提交的写入对
// 其他连接不可见（全局串行保证）。唯一索引冲突返回真实的 *mysql.MySQLError
// (Number=1062)，用于验证并发幂等与回滚。

const msgFakeDriverName = "message-fake-mysql"

var (
	msgFakeRegistry = struct {
		sync.Mutex
		dbs map[string]*msgFakeDB
	}{dbs: make(map[string]*msgFakeDB)}
	msgFakeDSNSeq atomic.Uint64
)

func init() {
	sql.Register(msgFakeDriverName, msgFakeDriver{})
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

type fMessage struct {
	cid         string
	seq         uint64
	msgID       uint64
	clientMsgID string
	senderUid   string
	typ         int16
	content     sql.NullString
	status      int8
	version     int32
	msgIndex    uint64
	editedAt    int64
	createdAt   int64
	updatedAt   int64
}

type fEvent struct {
	cid         string
	seq         uint64
	typ         int16
	operatorUid string
	payload     []byte
	createdAt   int64
}

type fHidden struct {
	createdAt int64
}

type fUserSeq struct {
	maxSeq    uint64
	minSeq    uint64
	updatedAt int64
}

type fUserEvent struct {
	uid       string
	seq       uint64
	typ       int16
	payload   []byte
	createdAt int64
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

type memberKey struct{ cid, uid string }
type msgKey struct {
	cid string
	seq uint64
}
type eventKey struct {
	cid string
	seq uint64
}
type hiddenKey struct {
	uid string
	cid string
	seq uint64
}
type userEventKey struct {
	uid string
	seq uint64
}
type convKey struct{ uid, cid string }

type msgSnapshot struct {
	channels   map[string]fChannel
	members    map[memberKey]fMember
	messages   map[msgKey]fMessage
	events     map[eventKey]fEvent
	convs      map[convKey]fConv
	hidden     map[hiddenKey]fHidden
	userSeqs   map[string]fUserSeq
	userEvents map[userEventKey]fUserEvent
}

type msgFakeDB struct {
	mu    sync.Mutex
	txSem chan struct{}

	channels   map[string]*fChannel
	members    map[memberKey]*fMember
	messages   map[msgKey]*fMessage
	events     map[eventKey]*fEvent
	convs      map[convKey]*fConv
	hidden     map[hiddenKey]*fHidden
	userSeqs   map[string]*fUserSeq
	userEvents map[userEventKey]*fUserEvent
	users      map[string]*fUser

	// 测试注入的错误（在对应步骤返回）。
	failInsertMessage   error
	failInsertEvent     error
	failAdvanceRead     error
	failGetChannel      error
	failGetMember       error
	failGetByClient     error
	failGetMessage      error
	failEditMessage     error
	failRecallMessage   error
	failDeleteMessage   error
	failHideMessage     error
	failInsertUserEvent error
	failClearHistory    error
	failGetUser         error
}

type fUser struct {
	uid          string
	nickname     string
	avatar       string
	extra        sql.NullString
	status       int8
	tokenVersion int32
	createdAt    int64
	updatedAt    int64
}

func (f *msgFakeDB) seedUser(uid string, status int8) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users[uid] = &fUser{uid: uid, status: status, tokenVersion: 1, createdAt: 100, updatedAt: 100}
}

func newMsgFakeDB() *msgFakeDB {
	db := &msgFakeDB{
		txSem:      make(chan struct{}, 1),
		channels:   make(map[string]*fChannel),
		members:    make(map[memberKey]*fMember),
		messages:   make(map[msgKey]*fMessage),
		events:     make(map[eventKey]*fEvent),
		convs:      make(map[convKey]*fConv),
		hidden:     make(map[hiddenKey]*fHidden),
		userSeqs:   make(map[string]*fUserSeq),
		userEvents: make(map[userEventKey]*fUserEvent),
		users:      make(map[string]*fUser),
	}
	db.txSem <- struct{}{}
	return db
}

func (f *msgFakeDB) snapshotLocked() msgSnapshot {
	snap := msgSnapshot{
		channels:   make(map[string]fChannel, len(f.channels)),
		members:    make(map[memberKey]fMember, len(f.members)),
		messages:   make(map[msgKey]fMessage, len(f.messages)),
		events:     make(map[eventKey]fEvent, len(f.events)),
		convs:      make(map[convKey]fConv, len(f.convs)),
		hidden:     make(map[hiddenKey]fHidden, len(f.hidden)),
		userSeqs:   make(map[string]fUserSeq, len(f.userSeqs)),
		userEvents: make(map[userEventKey]fUserEvent, len(f.userEvents)),
	}
	for k, v := range f.channels {
		snap.channels[k] = *v
	}
	for k, v := range f.members {
		snap.members[k] = *v
	}
	for k, v := range f.messages {
		snap.messages[k] = *v
	}
	for k, v := range f.events {
		cp := *v
		cp.payload = append([]byte(nil), v.payload...)
		snap.events[k] = cp
	}
	for k, v := range f.convs {
		snap.convs[k] = *v
	}
	for k, v := range f.hidden {
		snap.hidden[k] = *v
	}
	for k, v := range f.userSeqs {
		snap.userSeqs[k] = *v
	}
	for k, v := range f.userEvents {
		cp := *v
		cp.payload = append([]byte(nil), v.payload...)
		snap.userEvents[k] = cp
	}
	return snap
}

func (f *msgFakeDB) restoreLocked(snap msgSnapshot) {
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
	f.messages = make(map[msgKey]*fMessage, len(snap.messages))
	for k, v := range snap.messages {
		cp := v
		f.messages[k] = &cp
	}
	f.events = make(map[eventKey]*fEvent, len(snap.events))
	for k, v := range snap.events {
		cp := v
		cp.payload = append([]byte(nil), v.payload...)
		f.events[k] = &cp
	}
	f.convs = make(map[convKey]*fConv, len(snap.convs))
	for k, v := range snap.convs {
		cp := v
		f.convs[k] = &cp
	}
	f.hidden = make(map[hiddenKey]*fHidden, len(snap.hidden))
	for k, v := range snap.hidden {
		cp := v
		f.hidden[k] = &cp
	}
	f.userSeqs = make(map[string]*fUserSeq, len(snap.userSeqs))
	for k, v := range snap.userSeqs {
		cp := v
		f.userSeqs[k] = &cp
	}
	f.userEvents = make(map[userEventKey]*fUserEvent, len(snap.userEvents))
	for k, v := range snap.userEvents {
		cp := v
		cp.payload = append([]byte(nil), v.payload...)
		f.userEvents[k] = &cp
	}
}

// seed 辅助。

func (f *msgFakeDB) seedChannel(cid string, typ, status int8, maxSeq, msgCount uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &fChannel{
		cid: cid, typ: typ, status: status, memberCount: 2, inviteMode: 1,
		maxSeq: maxSeq, minSeq: 1, msgCount: msgCount, lastMsgSeq: 0,
		createdAt: 100, updatedAt: 100,
	}
}

func (f *msgFakeDB) addMember(cid, uid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[memberKey{cid, uid}] = &fMember{cid: cid, uid: uid, role: 1, joinedSeq: 1, joinedAt: 100}
}

func (f *msgFakeDB) seedConv(uid, cid, peer string, convType int8, readSeq, readMsgIndex uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.convs[convKey{uid, cid}] = &fConv{
		uid: uid, cid: cid, convType: convType, peerUid: peer,
		joinedSeq: 1, readSeq: readSeq, readMsgIndex: readMsgIndex,
		createdAt: 100, updatedAt: 100,
	}
}

func (f *msgFakeDB) seedMessage(cid string, seq, msgID uint64, clientMsgID, sender string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages[msgKey{cid, seq}] = &fMessage{
		cid: cid, seq: seq, msgID: msgID, clientMsgID: clientMsgID, senderUid: sender,
		typ: 1, content: sql.NullString{String: "seed", Valid: true}, status: 1,
		version: 0, msgIndex: seq, createdAt: 100, updatedAt: 100,
	}
}

func (f *msgFakeDB) channel(cid string) (fChannel, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := f.channels[cid]
	if ch == nil {
		return fChannel{}, false
	}
	return *ch, true
}

func (f *msgFakeDB) conv(uid, cid string) (fConv, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.convs[convKey{uid, cid}]
	if c == nil {
		return fConv{}, false
	}
	return *c, true
}

func (f *msgFakeDB) messagesOf(cid string) []fMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fMessage
	for _, m := range f.messages {
		if m.cid == cid {
			out = append(out, *m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out
}

func (f *msgFakeDB) eventsOf(cid string) []fEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fEvent
	for _, e := range f.events {
		if e.cid == cid {
			cp := *e
			cp.payload = append([]byte(nil), e.payload...)
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out
}

func (f *msgFakeDB) hiddenSeqs(uid, cid string) []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []uint64
	for key := range f.hidden {
		if key.uid == uid && key.cid == cid {
			out = append(out, key.seq)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (f *msgFakeDB) userEventsOf(uid string) []fUserEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fUserEvent
	for _, event := range f.userEvents {
		if event.uid == uid {
			cp := *event
			cp.payload = append([]byte(nil), event.payload...)
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out
}

func (f *msgFakeDB) setFail(fn func(*msgFakeDB)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

// 驱动实现。

type msgFakeDriver struct{}

func (msgFakeDriver) Open(name string) (driver.Conn, error) {
	msgFakeRegistry.Lock()
	db := msgFakeRegistry.dbs[name]
	msgFakeRegistry.Unlock()
	if db == nil {
		return nil, fmt.Errorf("fake mysql: 未知 DSN %q", name)
	}
	return &msgFakeConn{db: db}, nil
}

type msgFakeConn struct {
	db       *msgFakeDB
	lastID   int64
	inTx     bool
	snapshot msgSnapshot
}

var (
	_ driver.Conn           = (*msgFakeConn)(nil)
	_ driver.ConnBeginTx    = (*msgFakeConn)(nil)
	_ driver.ExecerContext  = (*msgFakeConn)(nil)
	_ driver.QueryerContext = (*msgFakeConn)(nil)
)

func (c *msgFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake mysql: Prepare 未实现")
}

func (c *msgFakeConn) Close() error { return nil }

func (c *msgFakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *msgFakeConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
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
	return &msgFakeTx{conn: c}, nil
}

type msgFakeTx struct{ conn *msgFakeConn }

func (t *msgFakeTx) Commit() error {
	c := t.conn
	if !c.inTx {
		return errors.New("fake mysql: 事务已结束")
	}
	c.inTx = false
	c.snapshot = msgSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

func (t *msgFakeTx) Rollback() error {
	c := t.conn
	if !c.inTx {
		return sql.ErrTxDone
	}
	c.db.mu.Lock()
	c.db.restoreLocked(c.snapshot)
	c.db.mu.Unlock()
	c.inTx = false
	c.snapshot = msgSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

type msgFakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *msgFakeRows) Columns() []string { return r.cols }
func (r *msgFakeRows) Close() error      { return nil }
func (r *msgFakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func normalizeSQL(q string) string { return strings.Join(strings.Fields(q), " ") }

func argStr(args []driver.NamedValue, i int) string {
	s, _ := args[i].Value.(string)
	return s
}

func argInt(args []driver.NamedValue, i int) int64 {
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

func argBytes(args []driver.NamedValue, i int) []byte {
	switch v := args[i].Value.(type) {
	case []byte:
		return append([]byte(nil), v...)
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func argNullString(args []driver.NamedValue, i int) sql.NullString {
	switch v := args[i].Value.(type) {
	case nil:
		return sql.NullString{}
	case string:
		return sql.NullString{String: v, Valid: true}
	case []byte:
		return sql.NullString{String: string(v), Valid: true}
	default:
		return sql.NullString{}
	}
}

func nullStrValue(s sql.NullString) driver.Value {
	if !s.Valid {
		return nil
	}
	return s.String
}

func dupEntryErr(what string) error {
	return &mysqlDriver.MySQLError{Number: 1062, Message: "Duplicate entry for " + what}
}

func (c *msgFakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.inTx {
		return nil, errors.New("fake mysql: 只支持事务内执行")
	}
	q := normalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "AllocChannelSeqForMessage"):
		if len(args) != 3 {
			return nil, fmt.Errorf("AllocChannelSeqForMessage 参数个数 = %d", len(args))
		}
		lastMsgAt, updatedAt, cid := argInt(args, 0), argInt(args, 1), argStr(args, 2)
		ch := c.db.channels[cid]
		if ch == nil || ch.status != 1 {
			return driver.RowsAffected(0), nil
		}
		seq := ch.maxSeq + 1
		ch.maxSeq = seq
		ch.msgCount++
		ch.lastMsgSeq = seq
		ch.lastMsgAt = lastMsgAt
		ch.updatedAt = updatedAt
		c.lastID = int64(seq)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_seqs"):
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocUserSeq 参数个数 = %d", len(args))
		}
		uid, updatedAt := argStr(args, 0), argInt(args, 1)
		seq := c.db.userSeqs[uid]
		if seq == nil {
			seq = &fUserSeq{minSeq: 1}
			c.db.userSeqs[uid] = seq
		}
		seq.maxSeq++
		seq.updatedAt = updatedAt
		c.lastID = int64(seq.maxSeq)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT IGNORE INTO user_hidden_messages"):
		if len(args) != 4 {
			return nil, fmt.Errorf("HideMessageForUser 参数个数 = %d", len(args))
		}
		if c.db.failHideMessage != nil {
			return nil, c.db.failHideMessage
		}
		key := hiddenKey{uid: argStr(args, 0), cid: argStr(args, 1), seq: uint64(argInt(args, 2))}
		if _, exists := c.db.hidden[key]; exists {
			return driver.RowsAffected(0), nil
		}
		c.db.hidden[key] = &fHidden{createdAt: argInt(args, 3)}
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "INSERT INTO user_events"):
		if len(args) != 5 {
			return nil, fmt.Errorf("InsertUserEvent 参数个数 = %d", len(args))
		}
		if c.db.failInsertUserEvent != nil {
			return nil, c.db.failInsertUserEvent
		}
		key := userEventKey{uid: argStr(args, 0), seq: uint64(argInt(args, 1))}
		if _, exists := c.db.userEvents[key]; exists {
			return nil, dupEntryErr("user_events.PRIMARY")
		}
		c.db.userEvents[key] = &fUserEvent{
			uid: key.uid, seq: key.seq, typ: int16(argInt(args, 2)),
			payload: argBytes(args, 3), createdAt: argInt(args, 4),
		}
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "AllocChannelSeq"):
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocChannelSeq 参数个数 = %d", len(args))
		}
		updatedAt, cid := argInt(args, 0), argStr(args, 1)
		ch := c.db.channels[cid]
		if ch == nil || ch.status != 1 {
			return driver.RowsAffected(0), nil
		}
		ch.maxSeq++
		ch.updatedAt = updatedAt
		c.lastID = int64(ch.maxSeq)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "InsertChannelEvent"):
		if len(args) != 6 {
			return nil, fmt.Errorf("InsertChannelEvent 参数个数 = %d", len(args))
		}
		if c.db.failInsertEvent != nil {
			return nil, c.db.failInsertEvent
		}
		key := eventKey{cid: argStr(args, 0), seq: uint64(argInt(args, 1))}
		if _, dup := c.db.events[key]; dup {
			return nil, dupEntryErr("channel_events.PRIMARY")
		}
		c.db.events[key] = &fEvent{
			cid: key.cid, seq: key.seq, typ: int16(argInt(args, 2)),
			operatorUid: argStr(args, 3), payload: argBytes(args, 4), createdAt: argInt(args, 5),
		}
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "InsertMessage"):
		if len(args) != 10 {
			return nil, fmt.Errorf("InsertMessage 参数个数 = %d", len(args))
		}
		if c.db.failInsertMessage != nil {
			return nil, c.db.failInsertMessage
		}
		cid := argStr(args, 0)
		seq := uint64(argInt(args, 1))
		msgID := uint64(argInt(args, 2))
		clientMsgID := argStr(args, 3)
		sender := argStr(args, 4)
		// 三个唯一约束：PRIMARY(cid,seq)、uk_msg_id(msg_id)、uk_client(cid,sender,client_msg_id)。
		if _, dup := c.db.messages[msgKey{cid, seq}]; dup {
			return nil, dupEntryErr("messages.PRIMARY")
		}
		for _, existing := range c.db.messages {
			if existing.msgID == msgID {
				return nil, dupEntryErr("messages.uk_msg_id")
			}
			if existing.cid == cid && existing.senderUid == sender && existing.clientMsgID == clientMsgID {
				return nil, dupEntryErr("messages.uk_client")
			}
		}
		c.db.messages[msgKey{cid, seq}] = &fMessage{
			cid: cid, seq: seq, msgID: msgID, clientMsgID: clientMsgID,
			senderUid: sender, typ: int16(argInt(args, 5)), content: argNullString(args, 6),
			status: 1, version: 0, msgIndex: uint64(argInt(args, 7)),
			editedAt: 0, createdAt: argInt(args, 8), updatedAt: argInt(args, 9),
		}
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "SET content = ?, version = version + 1"):
		if len(args) != 6 {
			return nil, fmt.Errorf("EditMessage 参数个数 = %d", len(args))
		}
		if c.db.failEditMessage != nil {
			return nil, c.db.failEditMessage
		}
		key := msgKey{cid: argStr(args, 3), seq: uint64(argInt(args, 4))}
		m := c.db.messages[key]
		if m == nil || m.status != 1 || m.senderUid != argStr(args, 5) {
			return driver.RowsAffected(0), nil
		}
		m.content = argNullString(args, 0)
		m.version++
		m.editedAt = argInt(args, 1)
		m.updatedAt = argInt(args, 2)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "SET status = 2, content = NULL"):
		if len(args) != 3 {
			return nil, fmt.Errorf("RecallMessage 参数个数 = %d", len(args))
		}
		if c.db.failRecallMessage != nil {
			return nil, c.db.failRecallMessage
		}
		key := msgKey{cid: argStr(args, 1), seq: uint64(argInt(args, 2))}
		m := c.db.messages[key]
		if m == nil || m.status != 1 {
			return driver.RowsAffected(0), nil
		}
		m.status = 2
		m.content = sql.NullString{}
		m.updatedAt = argInt(args, 0)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "SET status = 3, content = NULL"):
		if len(args) != 3 {
			return nil, fmt.Errorf("DeleteMessageForAll 参数个数 = %d", len(args))
		}
		if c.db.failDeleteMessage != nil {
			return nil, c.db.failDeleteMessage
		}
		key := msgKey{cid: argStr(args, 1), seq: uint64(argInt(args, 2))}
		m := c.db.messages[key]
		if m == nil || (m.status != 1 && m.status != 2) {
			return driver.RowsAffected(0), nil
		}
		m.status = 3
		m.content = sql.NullString{}
		m.updatedAt = argInt(args, 0)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "SET clear_seq = ?, read_seq = ?, read_msg_index = ?, updated_at = ?"):
		if len(args) != 6 {
			return nil, fmt.Errorf("ClearConversationHistory 参数个数 = %d", len(args))
		}
		if c.db.failClearHistory != nil {
			return nil, c.db.failClearHistory
		}
		conv := c.db.convs[convKey{uid: argStr(args, 4), cid: argStr(args, 5)}]
		if conv == nil {
			return driver.RowsAffected(0), nil
		}
		conv.clearSeq = uint64(argInt(args, 0))
		conv.readSeq = uint64(argInt(args, 1))
		conv.readMsgIndex = uint64(argInt(args, 2))
		conv.updatedAt = argInt(args, 3)
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "AdvanceConversationRead"):
		if len(args) != 5 {
			return nil, fmt.Errorf("AdvanceConversationRead 参数个数 = %d", len(args))
		}
		if c.db.failAdvanceRead != nil {
			return nil, c.db.failAdvanceRead
		}
		seq := uint64(argInt(args, 0))
		msgIndex := uint64(argInt(args, 1))
		updatedAt := argInt(args, 2)
		uid, cid := argStr(args, 3), argStr(args, 4)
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

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Exec 查询: %s", q)
	}
}

func (c *msgFakeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	q := normalizeSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "SELECT LAST_INSERT_ID() AS seq"):
		return &msgFakeRows{cols: []string{"seq"}, rows: [][]driver.Value{{c.lastID}}}, nil

	case strings.Contains(q, "FROM users WHERE uid = ?"):
		if c.db.failGetUser != nil {
			return nil, c.db.failGetUser
		}
		u := c.db.users[argStr(args, 0)]
		var rows [][]driver.Value
		if u != nil {
			var extra any
			if u.extra.Valid {
				extra = u.extra.String
			}
			rows = append(rows, []driver.Value{u.uid, u.nickname, u.avatar, extra, int64(u.status), int64(u.tokenVersion), u.createdAt, u.updatedAt})
		}
		return &msgFakeRows{
			cols: []string{"uid", "nickname", "avatar", "extra", "status", "token_version", "created_at", "updated_at"},
			rows: rows,
		}, nil

	case strings.Contains(q, "FROM channel_members WHERE cid = ? ORDER BY uid"):
		cid := argStr(args, 0)
		var uids []string
		for k := range c.db.members {
			if k.cid == cid {
				uids = append(uids, k.uid)
			}
		}
		sort.Strings(uids)
		rows := make([][]driver.Value, 0, len(uids))
		for _, uid := range uids {
			rows = append(rows, []driver.Value{uid})
		}
		return &msgFakeRows{cols: []string{"uid"}, rows: rows}, nil

	case strings.Contains(q, "FROM channel_members WHERE cid = ? AND uid = ?"):
		if c.db.failGetMember != nil {
			return nil, c.db.failGetMember
		}
		m := c.db.members[memberKey{argStr(args, 0), argStr(args, 1)}]
		var rows [][]driver.Value
		if m != nil {
			rows = append(rows, []driver.Value{
				m.cid, m.uid, int64(m.role), m.mutedUntil, m.inviterUid, int64(m.joinedSeq), m.joinedAt,
			})
		}
		return &msgFakeRows{
			cols: []string{"cid", "uid", "role", "muted_until", "inviter_uid", "joined_seq", "joined_at"},
			rows: rows,
		}, nil

	case strings.Contains(q, "FROM messages WHERE cid = ? AND seq = ?"):
		if c.db.failGetMessage != nil {
			return nil, c.db.failGetMessage
		}
		m := c.db.messages[msgKey{cid: argStr(args, 0), seq: uint64(argInt(args, 1))}]
		var rows [][]driver.Value
		if m != nil {
			rows = append(rows, fMessageRow(m))
		}
		return &msgFakeRows{cols: fMessageCols(), rows: rows}, nil

	case strings.Contains(q, "FROM messages WHERE cid = ? AND sender_uid = ? AND client_msg_id = ?"):
		if c.db.failGetByClient != nil {
			return nil, c.db.failGetByClient
		}
		cid, sender, client := argStr(args, 0), argStr(args, 1), argStr(args, 2)
		var rows [][]driver.Value
		for _, m := range c.db.messages {
			if m.cid == cid && m.senderUid == sender && m.clientMsgID == client {
				rows = append(rows, fMessageRow(m))
				break
			}
		}
		return &msgFakeRows{cols: fMessageCols(), rows: rows}, nil

	case strings.Contains(q, "FROM user_conversations WHERE uid = ? AND cid = ?"):
		conv := c.db.convs[convKey{uid: argStr(args, 0), cid: argStr(args, 1)}]
		var rows [][]driver.Value
		if conv != nil {
			rows = append(rows, []driver.Value{
				conv.uid, conv.cid, int64(conv.convType), conv.peerUid, int64(conv.joinedSeq), int64(conv.leftSeq),
				int64(conv.clearSeq), int64(conv.readSeq), int64(conv.readMsgIndex), int64(conv.pinned),
				conv.pinnedAt, int64(conv.muted), conv.createdAt, conv.updatedAt,
			})
		}
		return &msgFakeRows{cols: fConvCols(), rows: rows}, nil

	case strings.Contains(q, "FROM channels WHERE cid = ?"):
		if c.db.failGetChannel != nil {
			return nil, c.db.failGetChannel
		}
		ch := c.db.channels[argStr(args, 0)]
		var rows [][]driver.Value
		if ch != nil {
			rows = append(rows, []driver.Value{
				ch.cid, int64(ch.typ), ch.name, ch.avatar, ch.notice, nullStrValue(ch.extra),
				ch.owner, int64(ch.memberCount), int64(ch.maxMembers), int64(ch.muteAll),
				int64(ch.inviteMode), int64(ch.status), int64(ch.maxSeq), int64(ch.minSeq),
				int64(ch.msgCount), int64(ch.lastMsgSeq), ch.lastMsgAt,
				nullStrValue(ch.createReqID), ch.createdAt, ch.updatedAt,
			})
		}
		return &msgFakeRows{cols: fChannelCols(), rows: rows}, nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Query 查询: %s", q)
	}
}

func fChannelCols() []string {
	return []string{
		"cid", "type", "name", "avatar", "notice", "extra", "owner_uid", "member_count",
		"max_members", "mute_all", "invite_mode", "status", "max_seq", "min_seq",
		"msg_count", "last_msg_seq", "last_msg_at", "create_req_id", "created_at", "updated_at",
	}
}

func fConvCols() []string {
	return []string{
		"uid", "cid", "conv_type", "peer_uid", "joined_seq", "left_seq", "clear_seq",
		"read_seq", "read_msg_index", "pinned", "pinned_at", "muted", "created_at", "updated_at",
	}
}

func fMessageCols() []string {
	return []string{
		"cid", "seq", "msg_id", "client_msg_id", "sender_uid", "type", "content",
		"status", "version", "msg_index", "edited_at", "created_at", "updated_at",
	}
}

func fMessageRow(m *fMessage) []driver.Value {
	return []driver.Value{
		m.cid, int64(m.seq), int64(m.msgID), m.clientMsgID, m.senderUid, int64(m.typ),
		nullStrValue(m.content), int64(m.status), int64(m.version), int64(m.msgIndex),
		m.editedAt, m.createdAt, m.updatedAt,
	}
}

func openMsgFake(t *testing.T) (*sql.DB, *msgFakeDB) {
	t.Helper()
	name := fmt.Sprintf("msg-%d", msgFakeDSNSeq.Add(1))
	fdb := newMsgFakeDB()
	msgFakeRegistry.Lock()
	msgFakeRegistry.dbs[name] = fdb
	msgFakeRegistry.Unlock()

	db, err := sql.Open(msgFakeDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		msgFakeRegistry.Lock()
		delete(msgFakeRegistry.dbs, name)
		msgFakeRegistry.Unlock()
	})
	return db, fdb
}
