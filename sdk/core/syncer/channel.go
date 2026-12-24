package syncer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	"github.com/xiaofeng/im/sdk/core/store"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

// SyncChannels 当前打开的会话优先，其余按本地摘要顺序，最多 MaxConcurrent 路并发。
func (s *Syncer) SyncChannels(ctx context.Context, openCIDs []string) error {
	convs, err := s.store.ListConversations(ctx, 0)
	if err != nil {
		return err
	}
	priority := make(map[string]int, len(openCIDs))
	for i, cid := range openCIDs {
		priority[cid] = i
	}
	convs = append([]store.Conversation(nil), convs...)
	for i := range convs {
		for j := i + 1; j < len(convs); j++ {
			pi, iOpen := priority[convs[i].CID]
			pj, jOpen := priority[convs[j].CID]
			if (iOpen && !jOpen) || (iOpen && jOpen && pi > pj) {
				convs[i], convs[j] = convs[j], convs[i]
			}
		}
	}
	seen := make(map[string]bool, len(openCIDs)+len(convs))
	ordered := make([]string, 0, len(openCIDs)+len(convs))
	for _, cid := range openCIDs {
		if cid != "" && !seen[cid] {
			ordered = append(ordered, cid)
			seen[cid] = true
		}
	}
	for _, conv := range convs {
		if !seen[conv.CID] {
			ordered = append(ordered, conv.CID)
			seen[conv.CID] = true
		}
	}
	if len(ordered) == 0 {
		return nil
	}

	workers := s.opts.MaxConcurrent
	if workers > len(ordered) {
		workers = len(ordered)
	}
	jobs := make(chan string)
	errCh := make(chan error, len(ordered))
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for cid := range jobs {
				if err := s.SyncChannel(ctx, cid); err != nil {
					errCh <- fmt.Errorf("%s: %w", cid, err)
				}
			}
		})
	}
	for _, cid := range ordered {
		jobs <- cid
	}
	close(jobs)
	wg.Wait()
	close(errCh)
	return errors.Join(errsFromChannel(errCh)...)
}

func errsFromChannel(ch <-chan error) []error {
	var out []error
	for err := range ch {
		out = append(out, err)
	}
	return out
}

// SyncChannel 同步单个会话的全部可见事件，并按需处理大空洞。
func (s *Syncer) SyncChannel(ctx context.Context, cid string) error {
	unlock := s.lockCID(cid)
	defer unlock()
	return s.syncChannelLocked(ctx, cid)
}

func (s *Syncer) syncChannelLocked(ctx context.Context, cid string) error {
	conv, err := s.store.GetConversation(ctx, cid)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		conv = &store.Conversation{CID: cid, StartSeq: 1}
	}
	if conv.MaxSeq > conv.SyncedSeq && conv.MaxSeq-conv.SyncedSeq > s.opts.LargeGapThreshold {
		if err := s.syncLatestPage(ctx, conv); err != nil {
			return err
		}
		conv, err = s.store.GetConversation(ctx, cid)
		if err != nil {
			return err
		}
		if conv.SyncedSeq >= conv.MaxSeq {
			return nil
		}
	}
	after := conv.SyncedSeq
	for {
		resp := &syncv1.SyncChannelEventsResp{}
		if err := s.requester.Request(ctx, framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS,
			&syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: after, Limit: 500}, resp); err != nil {
			return err
		}
		if resp.Truncated && resp.StartSeq > 0 {
			if conv.StartSeq < resp.StartSeq {
				conv.StartSeq = resp.StartSeq
			}
			if after < resp.StartSeq-1 {
				after = resp.StartSeq - 1
				conv.SyncedSeq = after
			}
			if err := s.store.UpsertConversation(ctx, conv); err != nil {
				return err
			}
		}
		progress := false
		for _, ev := range resp.Events {
			if ev == nil || ev.ChannelSeq <= after {
				continue
			}
			if ev.Cid != cid {
				return fmt.Errorf("syncer: 事件 cid 不匹配 got=%s want=%s", ev.Cid, cid)
			}
			if ev.ChannelSeq > after+1 {
				return fmt.Errorf("syncer: 频道事件空洞 cid=%s seq=%d current=%d", cid, ev.ChannelSeq, after)
			}
			if err := s.applier.ApplyChannelEvent(ctx, ev); err != nil {
				return err
			}
			after = ev.ChannelSeq
			conv.SyncedSeq = after
			progress = true
			if err := s.store.UpsertConversation(ctx, conv); err != nil {
				return err
			}
		}
		if resp.MaxSeq > after && len(resp.Events) > 0 {
			after = resp.MaxSeq
			conv.SyncedSeq = after
			progress = true
			if err := s.store.UpsertConversation(ctx, conv); err != nil {
				return err
			}
		}
		if !resp.HasMore {
			return nil
		}
		if !progress {
			return errors.New("syncer: 频道事件分页未推进")
		}
	}
}

// ApplyRealtime 处理实时事件；发现空洞时先同步缺失部分，再应用当前事件。
func (s *Syncer) ApplyRealtime(ctx context.Context, ev *eventv1.Event) error {
	if ev == nil || ev.Cid == "" || ev.ChannelSeq == 0 {
		return errors.New("syncer: 实时事件缺少 cid 或 channel_seq")
	}
	unlock := s.lockCID(ev.Cid)
	defer unlock()
	conv, err := s.store.GetConversation(ctx, ev.Cid)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		conv = &store.Conversation{CID: ev.Cid, StartSeq: 1}
	}
	if ev.ChannelSeq <= conv.SyncedSeq {
		return nil
	}
	if ev.ChannelSeq > conv.SyncedSeq+1 {
		if err := s.syncChannelLocked(ctx, ev.Cid); err != nil {
			return err
		}
		conv, err = s.store.GetConversation(ctx, ev.Cid)
		if err != nil {
			return err
		}
		if ev.ChannelSeq <= conv.SyncedSeq {
			return nil
		}
	}
	if ev.ChannelSeq != conv.SyncedSeq+1 {
		return fmt.Errorf("syncer: 同步后仍存在空洞 cid=%s seq=%d current=%d", ev.Cid, ev.ChannelSeq, conv.SyncedSeq)
	}
	if err := s.applier.ApplyChannelEvent(ctx, ev); err != nil {
		return err
	}
	conv.SyncedSeq = ev.ChannelSeq
	return s.store.UpsertConversation(ctx, conv)
}

func (s *Syncer) syncLatestPage(ctx context.Context, conv *store.Conversation) error {
	resp := &syncv1.GetMessagesResp{}
	if err := s.requester.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES,
		&syncv1.GetMessagesReq{Cid: conv.CID, AnchorSeq: 0, Direction: syncv1.PageDirection_PAGE_BEFORE, Limit: 100}, resp); err != nil {
		return err
	}
	if len(resp.Messages) == 0 {
		return nil
	}
	if resp.StartSeq > 0 && conv.SyncedSeq < resp.StartSeq-1 {
		conv.SyncedSeq = resp.StartSeq - 1
	}
	if err := s.insertProtoMessages(ctx, resp.Messages); err != nil {
		return err
	}
	latest := maxProtoSeq(resp.Messages)
	old := conv.SyncedSeq
	if latest > old+1 {
		if err := s.store.AddHistoryGaps(ctx, []store.HistoryGap{{CID: conv.CID, FromSeq: old + 1, ToSeq: latest - 1}}); err != nil {
			return err
		}
	}
	if latest > conv.SyncedSeq {
		conv.SyncedSeq = latest
	}
	return s.store.UpsertConversation(ctx, conv)
}

// LoadHistoryGap 按 AFTER 分页补齐指定空洞，成功后删除记录。
func (s *Syncer) LoadHistoryGap(ctx context.Context, gap store.HistoryGap) error {
	if gap.CID == "" || gap.FromSeq == 0 || gap.FromSeq > gap.ToSeq {
		return errors.New("syncer: 非法历史空洞")
	}
	unlock := s.lockCID(gap.CID)
	defer unlock()
	anchor := gap.FromSeq - 1
	for {
		resp := &syncv1.GetMessagesResp{}
		if err := s.requester.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES,
			&syncv1.GetMessagesReq{Cid: gap.CID, AnchorSeq: anchor, Direction: syncv1.PageDirection_PAGE_AFTER, Limit: 100}, resp); err != nil {
			return err
		}
		if len(resp.Messages) == 0 {
			return s.store.DeleteHistoryGap(ctx, gap.CID, gap.FromSeq)
		}
		batch := make([]*messagev1.Message, 0, len(resp.Messages))
		last := anchor
		for _, msg := range resp.Messages {
			if msg == nil || msg.Seq <= anchor {
				continue
			}
			if msg.Seq > gap.ToSeq {
				return s.finishHistoryGap(ctx, gap, last)
			}
			batch = append(batch, msg)
			last = msg.Seq
		}
		if err := s.insertProtoMessages(ctx, batch); err != nil {
			return err
		}
		if !resp.HasMore || last >= gap.ToSeq {
			return s.finishHistoryGap(ctx, gap, last)
		}
		if last == anchor {
			return errors.New("syncer: 历史消息分页未推进")
		}
		anchor = last
	}
}

func (s *Syncer) finishHistoryGap(ctx context.Context, gap store.HistoryGap, last uint64) error {
	conv, err := s.store.GetConversation(ctx, gap.CID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if conv == nil {
		conv = &store.Conversation{CID: gap.CID, StartSeq: 1}
	}
	if last > conv.SyncedSeq {
		conv.SyncedSeq = last
		if err := s.store.UpsertConversation(ctx, conv); err != nil {
			return err
		}
	}
	return s.store.DeleteHistoryGap(ctx, gap.CID, gap.FromSeq)
}

func maxProtoSeq(messages []*messagev1.Message) uint64 {
	var max uint64
	for _, msg := range messages {
		if msg != nil && msg.Seq > max {
			max = msg.Seq
		}
	}
	return max
}

func (s *Syncer) insertProtoMessages(ctx context.Context, messages []*messagev1.Message) error {
	batch := make([]store.Message, 0, len(messages))
	for _, pb := range messages {
		if pb == nil {
			continue
		}
		clientID := pb.ClientMsgId
		if clientID == "" {
			clientID = fmt.Sprintf("server:%d", pb.MsgId)
		}
		batch = append(batch, store.Message{
			CID: pb.Cid, Seq: pb.Seq, MsgID: pb.MsgId, ClientMsgID: clientID,
			SenderUID: pb.SenderUid, Type: int(pb.Type), Content: pb.Content,
			Status: int(pb.Status), SendStatus: 0, Version: int(pb.Version),
			MsgIndex: pb.MsgIndex, EditedAt: pb.EditedAt, CreatedAt: pb.CreatedAt,
		})
	}
	if len(batch) == 0 {
		return nil
	}
	return s.store.InsertMessages(ctx, batch)
}
