package main

import (
	"context"
	"log/slog"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
	"github.com/xiaofeng/im/server/tools/imcli/internal/state"
)

// runner 负责把协议同步接口与实时事件流合并到本地 state，并输出结果。
// 事件处理与同步在调用方保证串行（单 goroutine），因此内部状态无需额外锁。
type runner struct {
	c         *client.Client
	st        *state.State
	out       *printer
	log       *slog.Logger
	selfUID   string
	statePath string
	limit     uint32
}

func (r *runner) save() error {
	if r.statePath == "" {
		return nil
	}
	return r.st.Save(r.statePath)
}

// syncUser 拉取用户事件直到没有更多，返回是否被截断。
func (r *runner) syncUser(ctx context.Context) (truncated bool, err error) {
	since := r.st.UserSeqValue()
	for {
		resp, err := r.c.SyncUserEvents(ctx, since, r.limit)
		if err != nil {
			return truncated, err
		}
		if resp.GetTruncated() {
			truncated = true
			r.log.Warn("用户事件被截断，将全量重拉会话", "since_seq", since, "min_seq", resp.GetMinSeq())
		}
		for _, ev := range resp.GetEvents() {
			if ev == nil || ev.GetUserSeq() == 0 {
				continue
			}
			accepted, gap := r.st.AcceptUserEvent(ev.GetUserSeq())
			if !accepted {
				continue
			}
			if gap {
				r.log.Debug("同步的用户事件存在空洞（已按服务端顺序继续）", "seq", ev.GetUserSeq())
			}
			r.st.ApplyUserEventPayload(ev)
			r.out.Event(ev)
		}
		r.st.AdvanceUserSeq(resp.GetMaxSeq())
		since = r.st.UserSeqValue()
		if err := r.save(); err != nil {
			return truncated, err
		}
		if !resp.GetHasMore() || len(resp.GetEvents()) == 0 {
			break
		}
	}
	return truncated, nil
}

// syncConversations 拉取会话摘要直到没有更多。
func (r *runner) syncConversations(ctx context.Context, sinceTs int64) (int, error) {
	cursor := ""
	total := 0
	var lastSyncTs int64
	for {
		resp, err := r.c.SyncConversations(ctx, sinceTs, cursor, r.limit)
		if err != nil {
			return total, err
		}
		for _, conv := range resp.GetConversations() {
			if conv == nil {
				continue
			}
			r.st.ApplyConversation(conv)
			r.out.Conversation(conv)
			total++
		}
		if resp.GetSyncTs() > 0 {
			lastSyncTs = resp.GetSyncTs()
		}
		cursor = resp.GetNextCursor()
		if cursor == "" || len(resp.GetConversations()) == 0 {
			break
		}
	}
	if lastSyncTs > 0 {
		r.st.SetConvSyncTs(lastSyncTs)
	}
	return total, r.save()
}

// syncChannel 拉取某会话事件直到没有更多；latestMsgSeq 为本次同步到的最新 message.new seq。
func (r *runner) syncChannel(ctx context.Context, cid string, autoRead bool) (uint64, error) {
	if cid == "" {
		return 0, nil
	}
	var latestMsgSeq uint64
	after := r.st.ChannelAfterSeq(cid)
	for {
		resp, err := r.c.SyncChannelEvents(ctx, cid, after, r.limit)
		if err != nil {
			return latestMsgSeq, err
		}
		if resp.GetTruncated() && resp.GetStartSeq() > 0 {
			r.log.Warn("会话事件被截断，从 start_seq 重新对齐", "cid", cid,
				"after_seq", after, "start_seq", resp.GetStartSeq())
			r.st.SetChannelBaseline(cid, resp.GetStartSeq())
			after = r.st.ChannelAfterSeq(cid)
		}
		for _, ev := range resp.GetEvents() {
			if ev == nil || ev.GetChannelSeq() == 0 {
				continue
			}
			accepted, gap := r.st.AcceptChannelEvent(cid, ev.GetChannelSeq())
			if !accepted {
				continue
			}
			if gap {
				r.log.Debug("同步的会话事件存在空洞（已按服务端顺序继续）",
					"cid", cid, "seq", ev.GetChannelSeq())
			}
			r.applyChannelEvent(cid, ev, &latestMsgSeq)
			r.out.Event(ev)
		}
		r.st.AdvanceChannelSynced(cid, resp.GetMaxSeq())
		after = r.st.ChannelAfterSeq(cid)
		if err := r.save(); err != nil {
			return latestMsgSeq, err
		}
		if !resp.GetHasMore() || len(resp.GetEvents()) == 0 {
			break
		}
	}
	if autoRead && latestMsgSeq > 0 {
		r.markRead(ctx, cid, latestMsgSeq)
	}
	return latestMsgSeq, r.save()
}

// applyChannelEvent 把会话事件应用到本地状态，并记录最新消息 seq。
func (r *runner) applyChannelEvent(cid string, ev *eventv1.Event, latestMsgSeq *uint64) {
	switch ev.GetType() {
	case eventv1.EventType_EVENT_MESSAGE_NEW:
		seq := ev.GetChannelSeq()
		if seq > *latestMsgSeq {
			*latestMsgSeq = seq
		}
		r.st.SetLastMsgSeq(cid, seq)
	}
}

// markRead 上报已读并打印结果。
func (r *runner) markRead(ctx context.Context, cid string, seq uint64) {
	resp, err := r.c.MarkRead(ctx, cid, seq)
	if err != nil {
		r.log.Warn("MARK_READ 失败", "cid", cid, "seq", seq, "err", err)
		return
	}
	r.st.RecordRead(cid, resp.GetReadSeq(), 0)
	r.out.MarkReadAck(resp)
	_ = r.save()
}

// syncAll 按协议恢复顺序执行：300 用户事件 → 302 会话增量 → 301 指定会话事件。
func (r *runner) syncAll(ctx context.Context, cid string, full bool, autoRead bool) error {
	if full {
		r.st.Reset()
	}
	truncated, err := r.syncUser(ctx)
	if err != nil {
		return err
	}
	sinceTs := r.st.ConvSyncTsValue()
	if full || truncated {
		sinceTs = 0
	}
	if _, err := r.syncConversations(ctx, sinceTs); err != nil {
		return err
	}
	if cid != "" {
		if _, err := r.syncChannel(ctx, cid, autoRead); err != nil {
			return err
		}
	}
	return r.save()
}

// handleEvent 处理一条实时推送事件（含幂等去重、空洞补齐与自动已读）。
func (r *runner) handleEvent(ctx context.Context, ev *eventv1.Event, targetCID string, autoRead bool) error {
	if ev == nil {
		return nil
	}
	if ev.GetChannelSeq() > 0 {
		cid := ev.GetCid()
		cur := r.st.ChannelAfterSeq(cid)
		if ev.GetChannelSeq() > cur+1 {
			r.log.Warn("检测到会话事件空洞，触发同步补齐", "cid", cid, "have", cur, "got", ev.GetChannelSeq())
			auto := autoRead && targetCID != "" && cid == targetCID
			if _, err := r.syncChannel(ctx, cid, auto); err != nil {
				r.log.Warn("空洞补齐失败", "cid", cid, "err", err)
			}
		}
		accepted, _ := r.st.AcceptChannelEvent(cid, ev.GetChannelSeq())
		if !accepted {
			return nil
		}
		var latest uint64
		r.applyChannelEvent(cid, ev, &latest)
		r.out.Event(ev)
		if err := r.save(); err != nil {
			return err
		}
		if autoRead && targetCID != "" && cid == targetCID &&
			ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW {
			r.markRead(ctx, cid, ev.GetChannelSeq())
		}
		return nil
	}
	if ev.GetUserSeq() > 0 {
		if ev.GetUserSeq() > r.st.UserSeqValue()+1 {
			r.log.Warn("检测到用户事件空洞，触发同步补齐", "have", r.st.UserSeqValue(), "got", ev.GetUserSeq())
			if _, err := r.syncUser(ctx); err != nil {
				r.log.Warn("用户事件空洞补齐失败", "err", err)
			}
		}
		accepted, _ := r.st.AcceptUserEvent(ev.GetUserSeq())
		if !accepted {
			return nil
		}
		r.st.ApplyUserEventPayload(ev)
		r.out.Event(ev)
		return r.save()
	}
	// 瞬时事件（peer.read / channel.notify / custom.signal）不存储、不推进游标。
	r.out.Event(ev)
	return nil
}

// consumeEvents 持续处理实时事件直到连接关闭或 ctx 取消。
func (r *runner) consumeEvents(ctx context.Context, targetCID string, autoRead bool, onDisconnect func(error)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-r.c.Events():
			if !ok {
				err := r.c.Err()
				if onDisconnect != nil {
					onDisconnect(err)
				}
				return err
			}
			if err := r.handleEvent(ctx, ev, targetCID, autoRead); err != nil {
				return err
			}
		case kick, ok := <-r.c.Kicks():
			if !ok {
				// 通道关闭由 Events 分支处理。
				continue
			}
			r.out.Kick(kick)
		}
	}
}
