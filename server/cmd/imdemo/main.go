// imdemo 是聊天示例配套的本地开发辅助服务：预置演示用户、按 uid 签发真实 JWT、确保 MinIO bucket 存在，
// 并代理演示业务方 HMAC 调用管理接口发送消息。仅供本地演示，禁止直接暴露到公网。
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/storage"
)

type demoUser struct {
	UID      string `json:"uid"`
	Nickname string `json:"nickname"`
}

var builtinUsers = []demoUser{
	{UID: "demoalice", Nickname: "Alice（阿狸）"},
	{UID: "demobob", Nickname: "Bob（小博）"},
	{UID: "democarol", Nickname: "Carol（卡萝）"},
	{UID: "demodave", Nickname: "Dave（大伟）"},
}

func main() {
	listen := flag.String("listen", "127.0.0.1:18090", "imdemo 监听地址")
	dsn := flag.String("mysql-dsn", "im:im123456@tcp(127.0.0.1:3306)/im?parseTime=true&charset=utf8mb4&loc=Local&interpolateParams=true", "MySQL DSN")
	jwtPriv := flag.String("jwt-private", "deploy/dev/keys/jwt_private.pem", "JWT 私钥 PEM 路径")
	jwtPub := flag.String("jwt-public", "deploy/dev/keys/jwt_public.pem", "JWT 公钥 PEM 路径")
	apiURL := flag.String("api-url", "http://127.0.0.1:8081", "imserver REST API 根地址")
	apiKey := flag.String("api-key", "dev-business", "业务 HMAC API Key")
	apiSecret := flag.String("api-secret", "dev-hmac-secret-change-in-production", "业务 HMAC Secret")
	s3Endpoint := flag.String("s3-endpoint", "http://127.0.0.1:9000", "S3/MinIO 内网地址")
	s3Key := flag.String("s3-key", "minioadmin", "S3 AccessKey")
	s3Secret := flag.String("s3-secret", "minioadmin", "S3 SecretKey")
	s3Bucket := flag.String("s3-bucket", "im-attachments", "S3 bucket 名")
	flag.Parse()

	keys, err := auth.New(auth.FromConfig(config.JWTConfig{
		Issuer: "im", PrivateKey: *jwtPriv, PublicKey: *jwtPub, AccessTTL: config.Duration(24 * time.Hour),
	}))
	if err != nil {
		log.Fatalf("加载 JWT 密钥失败: %v", err)
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		log.Fatalf("打开 MySQL 失败: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("连接 MySQL 失败（请先启动 MySQL 与迁移）: %v", err)
	}

	nowMs := time.Now().UnixMilli()
	for _, u := range builtinUsers {
		_, err := db.ExecContext(ctx, `INSERT INTO users (uid, nickname, avatar, status, token_version, created_at, updated_at)
			VALUES (?, ?, '', 1, 1, ?, ?) ON DUPLICATE KEY UPDATE nickname = VALUES(nickname), status = 1`, u.UID, u.Nickname, nowMs, nowMs)
		if err != nil {
			log.Fatalf("预置演示用户失败: %v", err)
		}
	}
	log.Printf("已预置 %d 个演示用户（demoalice/demobob/democarol/demodave）", len(builtinUsers))

	// 确保 MinIO bucket 存在（不存在则创建）
	s3c, serr := storage.NewS3(config.UploadConfig{
		Endpoint: *s3Endpoint, AccessKey: *s3Key, SecretKey: *s3Secret, Bucket: *s3Bucket, Region: "us-east-1",
	}, &http.Client{Timeout: 15 * time.Second})
	if serr == nil {
		bctx, bcancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := s3c.EnsureBucket(bctx); err != nil {
			log.Printf("提示：MinIO EnsureBucket 未成功（附件上传可能不可用）：%v", err)
		} else {
			log.Printf("S3 bucket %s 已就绪", *s3Bucket)
		}
		bcancel()
	}

	httpClient := &http.Client{Timeout: 15 * time.Second}
	sendAdminMsg := func(fromUID, toUID, cid, msgType, text, clientMsgID string) (map[string]any, error) {
		payload, _ := json.Marshal(map[string]any{
			"from_uid": fromUID, "to_uid": toUID, "cid": cid, "type": msgType, "text": text, "client_msg_id": clientMsgID,
		})
		uri := "/api/v1/messages"
		ts := fmt.Sprintf("%d", time.Now().Unix())
		nonce := randomHex(8)
		sig := api.Sign(*apiSecret, http.MethodPost, uri, ts, nonce, payload)
		req, err := http.NewRequest(http.MethodPost, *apiURL+uri, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", *apiKey)
		req.Header.Set("X-Timestamp", ts)
		req.Header.Set("X-Nonce", nonce)
		req.Header.Set("X-Signature", sig)
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		out := map[string]any{"upstreamStatus": resp.StatusCode}
		var parsed any
		if json.Unmarshal(raw, &parsed) == nil {
			out["response"] = parsed
		} else {
			out["raw"] = string(raw)
		}
		if resp.StatusCode >= 300 {
			return out, fmt.Errorf("上游返回 HTTP %d", resp.StatusCode)
		}
		return out, nil
	}

	// 后台幂等写入欢迎消息（仅当库里还没有种子消息时）
	go func() {
		time.Sleep(1 * time.Second)
		var cnt int
		if err := db.QueryRow(`SELECT COUNT(*) FROM messages WHERE client_msg_id IN (?, ?)`,
			"demo-welcome-bob-alice", "demo-welcome-carol-alice").Scan(&cnt); err != nil || cnt >= 2 {
			return
		}
		for i := 0; i < 30; i++ {
			_, e1 := sendAdminMsg("demobob", "demoalice", "", "text", "你好 Alice！我是 Bob，这是 IM Demo 的欢迎消息 👋", "demo-welcome-bob-alice")
			_, e2 := sendAdminMsg("democarol", "demoalice", "", "text", "Alice 快看我俩也能聊天，试试建群或发附件吧～", "demo-welcome-carol-alice")
			if e1 == nil && e2 == nil {
				log.Println("已写入演示欢迎消息")
				return
			}
			time.Sleep(2 * time.Second)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "users": builtinUsers})
	})
	mux.HandleFunc("/demo/users", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"users": builtinUsers})
	})
	mux.HandleFunc("/demo/token", func(w http.ResponseWriter, r *http.Request) {
		uid := r.URL.Query().Get("uid")
		if uid == "" || len(uid) > 64 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "uid 必填且不超过 64 字符"})
			return
		}
		nick := r.URL.Query().Get("nickname")
		if nick == "" {
			nick = uid
		}
		nowMs := time.Now().UnixMilli()
		if _, err := db.ExecContext(r.Context(), `INSERT IGNORE INTO users (uid, nickname, avatar, status, token_version, created_at, updated_at)
			VALUES (?, ?, '', 1, 1, ?, ?)`, uid, nick, nowMs, nowMs); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "写入用户失败: " + err.Error()})
			return
		}
		var tv int64
		if err := db.QueryRowContext(r.Context(), "SELECT token_version FROM users WHERE uid = ?", uid).Scan(&tv); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "读取 token_version 失败: " + err.Error()})
			return
		}
		token, exp, err := keys.Issue(uid, auth.IssueOptions{TokenVersion: tv})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"uid": uid, "token": token, "expiresAt": exp.Format(time.RFC3339)})
	})
	mux.HandleFunc("/demo/admin/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "仅支持 POST"})
			return
		}
		var body struct {
			FromUID     string `json:"from_uid"`
			ToUID       string `json:"to_uid"`
			Cid         string `json:"cid"`
			Type        string `json:"type"`
			Text        string `json:"text"`
			ClientMsgID string `json:"client_msg_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.FromUID == "" || body.Text == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "JSON 需含 from_uid 与 text"})
			return
		}
		if body.Type == "" {
			body.Type = "text"
		}
		if body.ClientMsgID == "" {
			body.ClientMsgID = "demo-hmac-" + randomHex(10)
		}
		out, err := sendAdminMsg(body.FromUID, body.ToUID, body.Cid, body.Type, body.Text, body.ClientMsgID)
		status := http.StatusOK
		if err != nil {
			status = http.StatusBadGateway
			out["error"] = err.Error()
		}
		writeJSON(w, status, out)
	})

	muxWithCORS := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})

	log.Printf("imdemo 辅助服务已启动: http://%s （JWT 签发 /demo/token，用户列表 /demo/users）", *listen)
	srv := &http.Server{Addr: *listen, Handler: muxWithCORS, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("imdemo 服务退出: %v", err)
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
