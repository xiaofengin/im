package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// SearchRequest 是本地消息搜索条件，时间均为毫秒时间戳。
type SearchRequest struct {
	Keyword   string
	CID       string
	SenderUID string
	MsgType   int
	Before    int64
	After     int64
	Limit     int
}

const messageSelectColumns = `m.cid,m.seq,m.local_id,m.msg_id,m.client_msg_id,m.sender_uid,m.type,m.content,m.status,
m.send_status,m.version,m.msg_index,m.hidden,m.local_extra,m.edited_at,m.created_at`

// SearchLocal 搜索文本消息与文件名，>=3 字符走 FTS5 trigram，短关键词走 LIKE。
func (s *Store) SearchLocal(ctx context.Context, req SearchRequest) ([]Message, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	keyword := strings.TrimSpace(req.Keyword)
	if keyword == "" {
		return nil, errors.New("store: 搜索关键词不能为空")
	}
	if req.Limit <= 0 {
		req.Limit = 50
	}
	if req.Limit > 50 {
		req.Limit = 50
	}

	useFTS := utf8.RuneCountInString(keyword) >= 3
	var query strings.Builder
	var args []any
	if useFTS {
		query.WriteString(`SELECT ` + messageSelectColumns + ` FROM messages_fts AS f
			JOIN messages AS m ON m.local_id=f.local_id AND m.cid=f.cid
			LEFT JOIN conversations AS c ON c.cid=m.cid
			WHERE messages_fts MATCH ?`)
		args = append(args, ftsLiteral(keyword))
	} else {
		query.WriteString(`SELECT ` + messageSelectColumns + ` FROM messages AS m
			LEFT JOIN conversations AS c ON c.cid=m.cid
			WHERE CAST(m.content AS TEXT) LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(keyword)+"%")
	}
	query.WriteString(` AND m.status=1 AND m.hidden=0 AND (m.seq=0 OR m.seq>COALESCE(c.clear_seq,0))`)

	if req.CID != "" {
		query.WriteString(` AND m.cid=?`)
		args = append(args, req.CID)
	}
	query.WriteString(` AND m.type IN (1,5)`)
	if req.SenderUID != "" {
		query.WriteString(` AND m.sender_uid=?`)
		args = append(args, req.SenderUID)
	}
	if req.MsgType != 0 {
		query.WriteString(` AND m.type=?`)
		args = append(args, req.MsgType)
	}
	if req.Before > 0 {
		query.WriteString(` AND m.created_at<?`)
		args = append(args, req.Before)
	}
	if req.After > 0 {
		query.WriteString(` AND m.created_at>?`)
		args = append(args, req.After)
	}
	query.WriteString(` ORDER BY m.created_at DESC,m.local_id DESC LIMIT ?`)
	args = append(args, req.Limit)

	rows, err := s.db.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("store: 搜索本地消息: %w", err)
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("store: 扫描搜索结果: %w", err)
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func syncMessageTextIndex(ctx context.Context, tx *sql.Tx, m Message) error {
	var localID int64
	var status, hidden, msgType int
	var content []byte
	if err := tx.QueryRowContext(ctx, `SELECT local_id,status,hidden,type,content FROM messages WHERE cid=? AND client_msg_id=? AND sender_uid=?`,
		m.CID, m.ClientMsgID, m.SenderUID).Scan(&localID, &status, &hidden, &msgType, &content); err != nil {
		return err
	}
	if status != 1 || hidden != 0 {
		_, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE local_id=?`, localID)
		return err
	}
	text, err := messageIndexText(msgType, content)
	if err != nil {
		return err
	}
	if text == "" {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO messages_fts(rowid,text,cid,local_id) VALUES(?,?,?,?)`, localID, text, m.CID, localID)
	return err
}

func messageIndexText(msgType int, content []byte) (string, error) {
	switch messagev1.MsgType(msgType) {
	case messagev1.MsgType_MSG_TEXT:
		var pb messagev1.TextContent
		if err := proto.Unmarshal(content, &pb); err != nil {
			return "", fmt.Errorf("解码文本内容: %w", err)
		}
		return pb.Text, nil
	case messagev1.MsgType_MSG_FILE:
		var pb messagev1.FileContent
		if err := proto.Unmarshal(content, &pb); err != nil {
			return "", fmt.Errorf("解码文件内容: %w", err)
		}
		return pb.Name, nil
	default:
		return "", nil
	}
}

func ftsLiteral(keyword string) string {
	return `"` + strings.ReplaceAll(keyword, `"`, `""`) + `"`
}

func escapeLike(keyword string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(keyword)
}

// HideMessage 设置仅自己隐藏，并同步删除全文索引。
func (s *Store) HideMessage(ctx context.Context, cid string, seq uint64) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE messages SET hidden=1 WHERE cid=? AND seq=?`, cid, seq); err != nil {
			return fmt.Errorf("store: 隐藏消息: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE local_id IN
			(SELECT local_id FROM messages WHERE cid=? AND seq=?)`, cid, seq); err != nil {
			return fmt.Errorf("store: 清理隐藏消息索引: %w", err)
		}
		return nil
	})
}

// ClearHistory 推进会话 clear_seq，并清理不可见历史的全文索引。
func (s *Store) ClearHistory(ctx context.Context, cid string, clearSeq uint64) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE conversations SET clear_seq=MAX(clear_seq,?),updated_at=? WHERE cid=?`, clearSeq, nowMillis(), cid); err != nil {
			return fmt.Errorf("store: 清空会话历史: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE local_id IN
			(SELECT local_id FROM messages WHERE cid=? AND seq>0 AND seq<=?)`, cid, clearSeq); err != nil {
			return fmt.Errorf("store: 清理历史索引: %w", err)
		}
		return nil
	})
}
