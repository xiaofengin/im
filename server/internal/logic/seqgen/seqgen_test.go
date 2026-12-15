package seqgen_test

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
	"time"

	"github.com/xiaofeng/im/server/internal/logic/seqgen"
)

// 本文件实现一个极简的内存版 MySQL 驱动，只支持 seqgen 使用的几条 SQL，
// 用来在无外部依赖的情况下验证：
//   - LAST_INSERT_ID(expr) 的连接级语义；
//   - 事务回滚后 max_seq / msg_count 等一起回滚（seq 复用、无空洞）；
//   - WHERE 未命中时 RowsAffected=0 且 LAST_INSERT_ID 保留旧值（调用方不能误读）。
//
// 事务在驱动内全局串行，模拟同一行上的行锁排队，足以覆盖连续性场景。

const fakeDriverName = "seqgen-fake-mysql"

var (
	fakeRegistry = struct {
		sync.Mutex
		dbs map[string]*fakeDB
	}{dbs: make(map[string]*fakeDB)}
	fakeDSNSeq atomic.Uint64
)

func init() {
	sql.Register(fakeDriverName, fakeDriver{})
}

type fakeChannel struct {
	status     int8
	maxSeq     uint64
	msgCount   uint64
	lastMsgSeq uint64
	lastMsgAt  int64
	updatedAt  int64
}

type fakeUserSeq struct {
	maxSeq    uint64
	minSeq    uint64
	updatedAt int64
}

type fakeSnapshot struct {
	channels map[string]fakeChannel
	userSeqs map[string]fakeUserSeq
}

type fakeDB struct {
	mu       sync.Mutex
	txSem    chan struct{} // 容量 1，持有者拥有当前事务（模拟行锁）
	channels map[string]*fakeChannel
	userSeqs map[string]*fakeUserSeq

	// 测试注入的错误路径。
	failLastInsert bool
	forceLastIDSet bool
	forceLastID    int64
}

func newFakeDB() *fakeDB {
	f := &fakeDB{
		txSem:    make(chan struct{}, 1),
		channels: make(map[string]*fakeChannel),
		userSeqs: make(map[string]*fakeUserSeq),
	}
	f.txSem <- struct{}{}
	return f
}

func (f *fakeDB) addChannel(cid string, status int8) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &fakeChannel{status: status}
}

func (f *fakeDB) channel(cid string) fakeChannel {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := f.channels[cid]
	if ch == nil {
		return fakeChannel{}
	}
	return *ch
}

func (f *fakeDB) userSeq(uid string) (fakeUserSeq, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	us := f.userSeqs[uid]
	if us == nil {
		return fakeUserSeq{}, false
	}
	return *us, true
}

func (f *fakeDB) snapshotLocked() fakeSnapshot {
	snap := fakeSnapshot{
		channels: make(map[string]fakeChannel, len(f.channels)),
		userSeqs: make(map[string]fakeUserSeq, len(f.userSeqs)),
	}
	for k, v := range f.channels {
		snap.channels[k] = *v
	}
	for k, v := range f.userSeqs {
		snap.userSeqs[k] = *v
	}
	return snap
}

func (f *fakeDB) restoreLocked(snap fakeSnapshot) {
	f.channels = make(map[string]*fakeChannel, len(snap.channels))
	for k, v := range snap.channels {
		cp := v
		f.channels[k] = &cp
	}
	f.userSeqs = make(map[string]*fakeUserSeq, len(snap.userSeqs))
	for k, v := range snap.userSeqs {
		cp := v
		f.userSeqs[k] = &cp
	}
}

type fakeDriver struct{}

func (fakeDriver) Open(name string) (driver.Conn, error) {
	fakeRegistry.Lock()
	db := fakeRegistry.dbs[name]
	fakeRegistry.Unlock()
	if db == nil {
		return nil, fmt.Errorf("fake mysql: 未知 DSN %q", name)
	}
	return &fakeConn{db: db}, nil
}

type fakeConn struct {
	db       *fakeDB
	lastID   int64
	inTx     bool
	snapshot fakeSnapshot
}

var (
	_ driver.Conn           = (*fakeConn)(nil)
	_ driver.ConnBeginTx    = (*fakeConn)(nil)
	_ driver.ExecerContext  = (*fakeConn)(nil)
	_ driver.QueryerContext = (*fakeConn)(nil)
	_ driver.Tx             = (*fakeTx)(nil)
	_ driver.Rows           = (*fakeRows)(nil)
	_ driver.Result         = driver.RowsAffected(0)
)

func (c *fakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("fake mysql: Prepare 未实现（应走 ExecerContext/QueryerContext）")
}

func (c *fakeConn) Close() error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *fakeConn) BeginTx(ctx context.Context, _ driver.TxOptions) (driver.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.db.txSem:
	}
	if err := ctx.Err(); err != nil {
		c.db.txSem <- struct{}{}
		return nil, err
	}
	c.db.mu.Lock()
	c.snapshot = c.db.snapshotLocked()
	c.db.mu.Unlock()
	c.inTx = true
	return &fakeTx{conn: c}, nil
}

type fakeTx struct {
	conn *fakeConn
}

func (t *fakeTx) Commit() error {
	c := t.conn
	if !c.inTx {
		return errors.New("fake mysql: 事务已结束")
	}
	c.inTx = false
	c.snapshot = fakeSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

func (t *fakeTx) Rollback() error {
	c := t.conn
	if !c.inTx {
		return errors.New("fake mysql: 事务已结束")
	}
	c.db.mu.Lock()
	c.db.restoreLocked(c.snapshot)
	c.db.mu.Unlock()
	c.inTx = false
	c.snapshot = fakeSnapshot{}
	c.db.txSem <- struct{}{}
	return nil
}

func (c *fakeConn) setLastID(id int64) {
	if c.db.forceLastIDSet {
		id = c.db.forceLastID
	}
	c.lastID = id
}

func normSQL(q string) string { return strings.Join(strings.Fields(q), " ") }

func argString(nv driver.NamedValue) string {
	s, _ := nv.Value.(string)
	return s
}

func argInt64(nv driver.NamedValue) int64 {
	switch v := nv.Value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case uint64:
		return int64(v)
	default:
		return 0
	}
}

func (c *fakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.inTx {
		return nil, errors.New("fake mysql: 只支持事务内执行")
	}
	q := normSQL(query)
	c.db.mu.Lock()
	defer c.db.mu.Unlock()

	switch {
	case strings.Contains(q, "AllocChannelSeqForMessage"):
		if len(args) != 3 {
			return nil, fmt.Errorf("AllocChannelSeqForMessage 参数个数 = %d", len(args))
		}
		lastMsgAt := argInt64(args[0])
		updatedAt := argInt64(args[1])
		cid := argString(args[2])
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
		c.setLastID(int64(seq))
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "AllocChannelSeq"):
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocChannelSeq 参数个数 = %d", len(args))
		}
		updatedAt := argInt64(args[0])
		cid := argString(args[1])
		ch := c.db.channels[cid]
		if ch == nil || ch.status != 1 {
			return driver.RowsAffected(0), nil
		}
		seq := ch.maxSeq + 1
		ch.maxSeq = seq
		ch.updatedAt = updatedAt
		c.setLastID(int64(seq))
		return driver.RowsAffected(1), nil

	case strings.Contains(q, "AllocUserSeq"):
		if len(args) != 2 {
			return nil, fmt.Errorf("AllocUserSeq 参数个数 = %d", len(args))
		}
		uid := argString(args[0])
		updatedAt := argInt64(args[1])
		us := c.db.userSeqs[uid]
		if us == nil {
			us = &fakeUserSeq{maxSeq: 1, minSeq: 1, updatedAt: updatedAt}
			c.db.userSeqs[uid] = us
			c.setLastID(1)
			return driver.RowsAffected(1), nil
		}
		us.maxSeq++
		us.updatedAt = updatedAt
		c.setLastID(int64(us.maxSeq))
		return driver.RowsAffected(2), nil

	default:
		return nil, fmt.Errorf("fake mysql: 未支持的 Exec 查询: %s", q)
	}
}

func (c *fakeConn) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.inTx {
		return nil, errors.New("fake mysql: 只支持事务内查询")
	}
	q := normSQL(query)
	if strings.Contains(q, "SELECT LAST_INSERT_ID() AS seq") {
		c.db.mu.Lock()
		fail := c.db.failLastInsert
		lastID := c.lastID
		c.db.mu.Unlock()
		if fail {
			return nil, errors.New("fake mysql: 注入 LAST_INSERT_ID 错误")
		}
		return &fakeRows{
			cols: []string{"seq"},
			rows: [][]driver.Value{{lastID}},
		}, nil
	}
	return nil, fmt.Errorf("fake mysql: 未支持的 Query 查询: %s", q)
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openFake(t *testing.T) (*sql.DB, *fakeDB) {
	t.Helper()
	name := fmt.Sprintf("dsn-%d", fakeDSNSeq.Add(1))
	fdb := newFakeDB()
	fakeRegistry.Lock()
	fakeRegistry.dbs[name] = fdb
	fakeRegistry.Unlock()

	db, err := sql.Open(fakeDriverName, name)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		fakeRegistry.Lock()
		delete(fakeRegistry.dbs, name)
		fakeRegistry.Unlock()
	})
	return db, fdb
}

func beginTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	return tx
}

func mustCommit(t *testing.T, tx *sql.Tx) {
	t.Helper()
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
}

func mustRollback(t *testing.T, tx *sql.Tx) {
	t.Helper()
	if err := tx.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
}

// message.new 连续分配 200 次：seq 严格为 1..200，msg_count / last_msg_seq /
// last_msg_at / updated_at 同步推进。
func TestAllocChannelSeqForMessageContinuity(t *testing.T) {
	db, fdb := openFake(t)
	fdb.addChannel("s:a:b", 1)
	fixed := time.UnixMilli(1_700_000_000_123)
	alloc := seqgen.New(seqgen.WithClock(func() time.Time { return fixed }))
	ctx := context.Background()

	const n = 200
	for want := uint64(1); want <= n; want++ {
		tx := beginTx(t, db)
		got, err := alloc.AllocChannelSeqForMessage(ctx, tx, "s:a:b")
		if err != nil {
			t.Fatalf("第 %d 次分配: %v", want, err)
		}
		if got != want {
			t.Fatalf("第 %d 次分配 seq = %d, want %d", want, got, want)
		}
		mustCommit(t, tx)
	}

	ch := fdb.channel("s:a:b")
	if ch.maxSeq != n || ch.msgCount != n || ch.lastMsgSeq != n {
		t.Errorf("最终状态 = %+v, want max/msg/lastMsgSeq 均为 %d", ch, n)
	}
	if ch.lastMsgAt != fixed.UnixMilli() || ch.updatedAt != fixed.UnixMilli() {
		t.Errorf("时间字段 = last_msg_at:%d updated_at:%d, want %d", ch.lastMsgAt, ch.updatedAt, fixed.UnixMilli())
	}
}

// 非消息事件与 message.new 混用：seq 仍然连续；只有 message.new 推进
// msg_count / last_msg_seq / last_msg_at；回滚后 seq 被复用，不留空洞。
func TestSeqContinuityWithRollbackAndMixedEvents(t *testing.T) {
	db, fdb := openFake(t)
	fdb.addChannel("g:1", 1)
	db.SetMaxOpenConns(1)
	alloc := seqgen.New()
	ctx := context.Background()

	// 1) message -> seq 1，提交。
	tx := beginTx(t, db)
	seq, err := alloc.AllocChannelSeqForMessage(ctx, tx, "g:1")
	if err != nil || seq != 1 {
		t.Fatalf("message#1 = %d, %v; want 1", seq, err)
	}
	mustCommit(t, tx)

	// 2) 非消息事件 -> seq 2，回滚（seq 2 不应被占用）。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeq(ctx, tx, "g:1")
	if err != nil || seq != 2 {
		t.Fatalf("rolled-back event = %d, %v; want 2", seq, err)
	}
	mustRollback(t, tx)

	// 3) message 重新拿到 seq 2，提交。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeqForMessage(ctx, tx, "g:1")
	if err != nil || seq != 2 {
		t.Fatalf("message#2 = %d, %v; want 2（回滚后复用）", seq, err)
	}
	mustCommit(t, tx)

	// 4) 非消息事件 -> seq 3，提交。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeq(ctx, tx, "g:1")
	if err != nil || seq != 3 {
		t.Fatalf("event#3 = %d, %v; want 3", seq, err)
	}
	mustCommit(t, tx)

	// 5) message -> seq 4，回滚。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeqForMessage(ctx, tx, "g:1")
	if err != nil || seq != 4 {
		t.Fatalf("rolled-back message = %d, %v; want 4", seq, err)
	}
	mustRollback(t, tx)

	// 6) message 重新拿到 seq 4，提交。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeqForMessage(ctx, tx, "g:1")
	if err != nil || seq != 4 {
		t.Fatalf("message#4 = %d, %v; want 4（回滚后复用）", seq, err)
	}
	mustCommit(t, tx)

	ch := fdb.channel("g:1")
	if ch.maxSeq != 4 {
		t.Errorf("max_seq = %d, want 4（连续无空洞）", ch.maxSeq)
	}
	if ch.msgCount != 3 {
		t.Errorf("msg_count = %d, want 3（只有 3 条提交的 message.new）", ch.msgCount)
	}
	if ch.lastMsgSeq != 4 {
		t.Errorf("last_msg_seq = %d, want 4", ch.lastMsgSeq)
	}
	if ch.lastMsgAt <= 0 || ch.updatedAt <= 0 {
		t.Errorf("时间字段未更新: %+v", ch)
	}
}

// 会话不存在或已解散时返回 ErrChannelNotFound，绝不能把连接上残留的
// LAST_INSERT_ID 当成新 seq 返回。
func TestChannelNotFoundDoesNotReadStaleLastInsertID(t *testing.T) {
	db, fdb := openFake(t)
	fdb.addChannel("s:a:b", 1)
	fdb.addChannel("g:dismissed", 2)
	db.SetMaxOpenConns(1) // 强制复用同一条连接，确保 lastID 有残留值
	alloc := seqgen.New()
	ctx := context.Background()

	// 先在正常会话上分配 seq 1，给连接留下 LAST_INSERT_ID=1。
	tx := beginTx(t, db)
	seq, err := alloc.AllocChannelSeqForMessage(ctx, tx, "s:a:b")
	if err != nil || seq != 1 {
		t.Fatalf("首次分配 = %d, %v; want 1", seq, err)
	}
	mustCommit(t, tx)

	// 不存在的会话：两个分配方法都要失败，且不读出残留的 1。
	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(ctx, tx, "s:a:missing"); !errors.Is(err, seqgen.ErrChannelNotFound) {
		t.Errorf("不存在的会话 AllocChannelSeq err = %v, want ErrChannelNotFound", err)
	}
	mustRollback(t, tx)

	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeqForMessage(ctx, tx, "s:a:missing"); !errors.Is(err, seqgen.ErrChannelNotFound) {
		t.Errorf("不存在的会话 AllocChannelSeqForMessage err = %v, want ErrChannelNotFound", err)
	}
	mustRollback(t, tx)

	// 已解散（status=2）的会话同样失败。
	for _, allocFn := range []func(context.Context, *sql.Tx, string) (uint64, error){
		alloc.AllocChannelSeq, alloc.AllocChannelSeqForMessage,
	} {
		tx = beginTx(t, db)
		if _, err := allocFn(ctx, tx, "g:dismissed"); !errors.Is(err, seqgen.ErrChannelNotFound) {
			t.Errorf("已解散会话 err = %v, want ErrChannelNotFound", err)
		}
		mustRollback(t, tx)
	}

	// 失败不应改动任何会话状态。
	if ch := fdb.channel("g:dismissed"); ch != (fakeChannel{status: 2}) {
		t.Errorf("已解散会话被修改: %+v", ch)
	}
	if ch := fdb.channel("s:a:b"); ch.maxSeq != 1 || ch.msgCount != 1 {
		t.Errorf("正常会话状态被失败调用影响: %+v", ch)
	}

	// 下一次正常分配必须接着 1 得到 2，而不是残留值或跳到 3。
	tx = beginTx(t, db)
	seq, err = alloc.AllocChannelSeqForMessage(ctx, tx, "s:a:b")
	if err != nil || seq != 2 {
		t.Fatalf("失败后的下一次分配 = %d, %v; want 2", seq, err)
	}
	mustCommit(t, tx)
}

// 用户事件 seq：首次分配为 1；回滚复用；不同 uid 互不影响。
func TestAllocUserSeqContinuityAndRollback(t *testing.T) {
	db, fdb := openFake(t)
	db.SetMaxOpenConns(1)
	fixed := time.UnixMilli(1_700_000_111_222)
	alloc := seqgen.New(seqgen.WithClock(func() time.Time { return fixed }))
	ctx := context.Background()

	tx := beginTx(t, db)
	seq, err := alloc.AllocUserSeq(ctx, tx, "u1")
	if err != nil || seq != 1 {
		t.Fatalf("u1 首次分配 = %d, %v; want 1", seq, err)
	}
	mustCommit(t, tx)

	// 分配 2 后回滚，下一次应复用 2。
	tx = beginTx(t, db)
	seq, err = alloc.AllocUserSeq(ctx, tx, "u1")
	if err != nil || seq != 2 {
		t.Fatalf("u1 分配 = %d, %v; want 2", seq, err)
	}
	mustRollback(t, tx)

	tx = beginTx(t, db)
	seq, err = alloc.AllocUserSeq(ctx, tx, "u1")
	if err != nil || seq != 2 {
		t.Fatalf("回滚后分配 = %d, %v; want 2", seq, err)
	}
	mustCommit(t, tx)

	tx = beginTx(t, db)
	seq, err = alloc.AllocUserSeq(ctx, tx, "u1")
	if err != nil || seq != 3 {
		t.Fatalf("u1 分配 = %d, %v; want 3", seq, err)
	}
	// 同事务里为用户 u2 分配，不影响 u1 的计数。
	seq2, err := alloc.AllocUserSeq(ctx, tx, "u2")
	if err != nil || seq2 != 1 {
		t.Fatalf("u2 首次分配 = %d, %v; want 1", seq2, err)
	}
	mustCommit(t, tx)

	us1, ok := fdb.userSeq("u1")
	if !ok || us1.maxSeq != 3 || us1.minSeq != 1 {
		t.Errorf("u1 user_seqs = %+v, ok=%v; want max=3 min=1", us1, ok)
	}
	if us1.updatedAt != fixed.UnixMilli() {
		t.Errorf("u1 updated_at = %d, want %d", us1.updatedAt, fixed.UnixMilli())
	}
	us2, ok := fdb.userSeq("u2")
	if !ok || us2.maxSeq != 1 {
		t.Errorf("u2 user_seqs = %+v, ok=%v; want max=1", us2, ok)
	}
}

// 并发事务分配同一会话：所有 seq 恰好覆盖 1..N，无重复无空洞。
func TestConcurrentChannelAllocationsContiguous(t *testing.T) {
	db, fdb := openFake(t)
	fdb.addChannel("g:hot", 1)
	db.SetMaxOpenConns(8)
	alloc := seqgen.New()
	ctx := context.Background()

	const (
		workers       = 16
		perWorker     = 25
		totalExpected = workers * perWorker
	)
	result := make([][]uint64, workers)
	errCh := make(chan error, workers)

	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			seqs := make([]uint64, 0, perWorker)
			for range perWorker {
				tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
				if err != nil {
					errCh <- fmt.Errorf("worker %d BeginTx: %w", w, err)
					return
				}
				seq, err := alloc.AllocChannelSeqForMessage(ctx, tx, "g:hot")
				if err != nil {
					_ = tx.Rollback()
					errCh <- fmt.Errorf("worker %d alloc: %w", w, err)
					return
				}
				if err := tx.Commit(); err != nil {
					errCh <- fmt.Errorf("worker %d commit: %w", w, err)
					return
				}
				seqs = append(seqs, seq)
			}
			result[w] = seqs
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	all := make([]uint64, 0, totalExpected)
	for _, seqs := range result {
		if len(seqs) != perWorker {
			t.Fatalf("某个 worker 只分配了 %d 个", len(seqs))
		}
		all = append(all, seqs...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	for i, seq := range all {
		if seq != uint64(i+1) {
			t.Fatalf("排序后第 %d 个 seq = %d, want %d（存在重复或空洞）", i, seq, i+1)
		}
	}
	ch := fdb.channel("g:hot")
	if ch.maxSeq != totalExpected || ch.msgCount != totalExpected || ch.lastMsgSeq != totalExpected {
		t.Errorf("最终状态 = %+v, want max/msg/lastMsgSeq 均为 %d", ch, totalExpected)
	}
}

// 并发事务分配用户事件：首次插入与后续自增竞争下仍严格连续 1..N。
func TestConcurrentUserAllocationsContiguous(t *testing.T) {
	db, fdb := openFake(t)
	db.SetMaxOpenConns(8)
	alloc := seqgen.New()
	ctx := context.Background()

	const (
		workers       = 12
		perWorker     = 20
		totalExpected = workers * perWorker
	)
	result := make([][]uint64, workers)
	errCh := make(chan error, workers)

	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			seqs := make([]uint64, 0, perWorker)
			for range perWorker {
				tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
				if err != nil {
					errCh <- fmt.Errorf("worker %d BeginTx: %w", w, err)
					return
				}
				seq, err := alloc.AllocUserSeq(ctx, tx, "u-hot")
				if err != nil {
					_ = tx.Rollback()
					errCh <- fmt.Errorf("worker %d alloc: %w", w, err)
					return
				}
				if err := tx.Commit(); err != nil {
					errCh <- fmt.Errorf("worker %d commit: %w", w, err)
					return
				}
				seqs = append(seqs, seq)
			}
			result[w] = seqs
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	all := make([]uint64, 0, totalExpected)
	for _, seqs := range result {
		all = append(all, seqs...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	for i, seq := range all {
		if seq != uint64(i+1) {
			t.Fatalf("排序后第 %d 个 seq = %d, want %d", i, seq, i+1)
		}
	}
	us, ok := fdb.userSeq("u-hot")
	if !ok || us.maxSeq != totalExpected {
		t.Errorf("user_seqs = %+v, ok=%v; want max=%d", us, ok, totalExpected)
	}
}

// 参数校验、已结束事务、上下文取消、数据库异常等错误路径。
func TestArgumentsAndErrorPaths(t *testing.T) {
	db, fdb := openFake(t)
	fdb.addChannel("s:a:b", 1)
	db.SetMaxOpenConns(1)
	ctx := context.Background()

	// 零值 Allocator 可用（默认 time.Now）；WithClock(nil) 与 nil Option 被忽略。
	var zero seqgen.Allocator
	alloc := seqgen.New(seqgen.WithClock(nil), nil)

	// nil tx。
	for name, fn := range map[string]func(*sql.Tx) (uint64, error){
		"channel":        func(tx *sql.Tx) (uint64, error) { return alloc.AllocChannelSeq(ctx, tx, "s:a:b") },
		"channelMessage": func(tx *sql.Tx) (uint64, error) { return alloc.AllocChannelSeqForMessage(ctx, tx, "s:a:b") },
		"user":           func(tx *sql.Tx) (uint64, error) { return alloc.AllocUserSeq(ctx, tx, "u") },
	} {
		if _, err := fn(nil); !errors.Is(err, seqgen.ErrInvalidArgument) {
			t.Errorf("%s nil tx err = %v, want ErrInvalidArgument", name, err)
		}
	}

	// 空 cid / uid。
	tx := beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(ctx, tx, ""); !errors.Is(err, seqgen.ErrInvalidArgument) {
		t.Errorf("空 cid AllocChannelSeq err = %v", err)
	}
	if _, err := alloc.AllocChannelSeqForMessage(ctx, tx, ""); !errors.Is(err, seqgen.ErrInvalidArgument) {
		t.Errorf("空 cid AllocChannelSeqForMessage err = %v", err)
	}
	if _, err := alloc.AllocUserSeq(ctx, tx, ""); !errors.Is(err, seqgen.ErrInvalidArgument) {
		t.Errorf("空 uid err = %v", err)
	}
	mustRollback(t, tx)

	// 已结束的事务：底层返回 sql.ErrTxDone，错误被包装但可识别。
	tx = beginTx(t, db)
	mustRollback(t, tx)
	if _, err := alloc.AllocChannelSeq(ctx, tx, "s:a:b"); !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("已结束事务 err = %v, want 包装 sql.ErrTxDone", err)
	}
	if _, err := alloc.AllocUserSeq(ctx, tx, "u"); !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("已结束事务 AllocUserSeq err = %v, want 包装 sql.ErrTxDone", err)
	}

	// 上下文已取消。
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(ctx, tx, "s:a:b"); err != nil {
		// 占位：上面的 ctx 未取消，应当成功；真正的取消断言如下。
		t.Fatalf("未取消 ctx 不应失败: %v", err)
	}
	// 回滚以恢复状态，再测试取消路径。
	mustRollback(t, tx)
	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(cctx, tx, "s:a:b"); !errors.Is(err, context.Canceled) {
		t.Errorf("取消的 ctx err = %v, want context.Canceled", err)
	}
	mustRollback(t, tx)

	// LAST_INSERT_ID 查询失败。
	fdb.mu.Lock()
	fdb.failLastInsert = true
	fdb.mu.Unlock()
	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(ctx, tx, "s:a:b"); err == nil || !strings.Contains(err.Error(), "LAST_INSERT_ID") {
		t.Errorf("LAST_INSERT_ID 失败 err = %v", err)
	}
	mustRollback(t, tx)
	fdb.mu.Lock()
	fdb.failLastInsert = false
	fdb.mu.Unlock()

	// LAST_INSERT_ID 返回非正数（数据异常）。
	fdb.mu.Lock()
	fdb.forceLastIDSet = true
	fdb.forceLastID = 0
	fdb.mu.Unlock()
	tx = beginTx(t, db)
	if _, err := alloc.AllocChannelSeq(ctx, tx, "s:a:b"); !errors.Is(err, seqgen.ErrInvalidSeq) {
		t.Errorf("非法 seq err = %v, want ErrInvalidSeq", err)
	}
	mustRollback(t, tx)
	fdb.mu.Lock()
	fdb.forceLastID = -3
	fdb.mu.Unlock()
	tx = beginTx(t, db)
	if _, err := alloc.AllocUserSeq(ctx, tx, "u-bad"); !errors.Is(err, seqgen.ErrInvalidSeq) {
		t.Errorf("负数 seq err = %v, want ErrInvalidSeq", err)
	}
	mustRollback(t, tx)
	fdb.mu.Lock()
	fdb.forceLastIDSet = false
	fdb.forceLastID = 0
	fdb.mu.Unlock()

	// 异常回滚后状态未被污染：正常分配从 1 开始；零值 Allocator 也可用。
	tx = beginTx(t, db)
	seq, err := zero.AllocChannelSeqForMessage(ctx, tx, "s:a:b")
	if err != nil || seq != 1 {
		t.Fatalf("零值 Allocator 分配 = %d, %v; want 1", seq, err)
	}
	mustCommit(t, tx)
	if ch := fdb.channel("s:a:b"); ch.updatedAt <= 0 || ch.lastMsgAt <= 0 {
		t.Errorf("默认时钟未写入时间戳: %+v", ch)
	}
}
