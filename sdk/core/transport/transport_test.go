package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestNewDialerDefaultsAndValidation(t *testing.T) {
	d, err := NewDialer(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if d.cfg.TCPTimeout != 5*time.Second || d.cfg.TLSTimeout != 5*time.Second ||
		d.cfg.HandshakeTimeout != 5*time.Second || d.AuthTimeout() != 5*time.Second ||
		d.cfg.ReadLimit != 2<<20 {
		t.Fatalf("默认配置 = %+v", d.cfg)
	}
	if (*Dialer)(nil).AuthTimeout() != 5*time.Second {
		t.Fatal("nil Dialer 应返回默认 AUTH 超时")
	}

	header := http.Header{"X-Test": []string{"before"}}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	custom, err := NewDialer(Config{HTTPHeader: header, TLSConfig: tlsConfig})
	if err != nil {
		t.Fatal(err)
	}
	header.Set("X-Test", "after")
	tlsConfig.MinVersion = tls.VersionTLS13
	if custom.cfg.HTTPHeader.Get("X-Test") != "before" || custom.cfg.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("HTTPHeader/TLSConfig 未正确复制")
	}
	if d.cfg.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("默认 TLS 最低版本应为 1.2")
	}

	for name, cfg := range map[string]Config{
		"TCP":  {TCPTimeout: -1},
		"TLS":  {TLSTimeout: -1},
		"HTTP": {HandshakeTimeout: -1},
		"AUTH": {AuthTimeout: -1},
		"读上限":  {ReadLimit: -1},
	} {
		if _, err := NewDialer(cfg); err == nil {
			t.Errorf("%s 非法配置应报错", name)
		}
	}
}

func TestDialValidation(t *testing.T) {
	d, err := NewDialer(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, rawURL := range []string{"", "http://example.com/ws", "ws:///ws", "ws://", "://bad"} {
		if _, err := d.Dial(context.Background(), rawURL); err == nil {
			t.Errorf("地址 %q 应报错", rawURL)
		}
	}
	var nilDialer *Dialer
	if _, err := nilDialer.Dial(context.Background(), "ws://example.com/ws"); err == nil {
		t.Fatal("nil Dialer 应报错")
	}
}

func TestDialReadWriteAndClose(t *testing.T) {
	serverErr := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "header" || r.Header.Get("Sec-Websocket-Protocol") != Subprotocol {
			serverErr <- errors.New("握手参数不正确")
			return
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Subprotocol}})
		if err != nil {
			serverErr <- err
			return
		}
		defer ws.CloseNow()
		typ, data, err := ws.Read(context.Background())
		if err != nil {
			serverErr <- err
			return
		}
		if typ != websocket.MessageBinary {
			serverErr <- errors.New("客户端发送了非二进制帧")
			return
		}
		if err := ws.Write(context.Background(), websocket.MessageBinary, append([]byte("echo:"), data...)); err != nil {
			serverErr <- err
			return
		}
		if err := ws.Close(4001, "refresh"); err != nil {
			serverErr <- err
		}
	}))
	defer srv.Close()

	d, err := NewDialer(Config{HTTPHeader: http.Header{"X-Test": []string{"header"}}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := d.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, []byte("ping")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	data, err := conn.Read(ctx)
	if err != nil || string(data) != "echo:ping" {
		t.Fatalf("Read = %q, %v", data, err)
	}
	_, err = conn.Read(ctx)
	var closeErr *CloseError
	if !errors.As(err, &closeErr) || closeErr.Code != CloseTokenExpired || closeErr.Reason != "refresh" {
		t.Fatalf("关闭错误 = %#v", err)
	}
	select {
	case err := <-serverErr:
		t.Errorf("服务端: %v", err)
	default:
	}
}

func TestDialTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Subprotocol}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		_ = ws.Write(context.Background(), websocket.MessageBinary, []byte("tls"))
	}))
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	d, err := NewDialer(Config{TLSConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := d.Dial(ctx, "wss"+strings.TrimPrefix(srv.URL, "https")+"/ws")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	data, err := conn.Read(ctx)
	if err != nil || string(data) != "tls" {
		t.Fatalf("TLS Read = %q, %v", data, err)
	}
}

func TestReadRejectsTextAndOversize(t *testing.T) {
	for name, tc := range map[string]struct {
		typ       websocket.MessageType
		payload   []byte
		readLimit int64
	}{
		"Text 帧": {typ: websocket.MessageText, payload: []byte("text"), readLimit: 1024},
		"超大帧":    {typ: websocket.MessageBinary, payload: []byte("12345"), readLimit: 4},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Subprotocol}})
				if err != nil {
					return
				}
				defer ws.CloseNow()
				_ = ws.Write(context.Background(), tc.typ, tc.payload)
			}))
			defer srv.Close()
			d, err := NewDialer(Config{ReadLimit: tc.readLimit})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn, err := d.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws")
			if err != nil {
				t.Fatal(err)
			}
			defer conn.CloseNow()
			_, err = conn.Read(ctx)
			var closeErr *CloseError
			if !errors.As(err, &closeErr) || closeErr.Code != CloseProtocolError {
				t.Fatalf("Read err = %#v, want 4007", err)
			}
		})
	}
}

func TestHandshakeTimeouts(t *testing.T) {
	t.Run("HTTP 握手", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
		}))
		defer srv.Close()
		d, err := NewDialer(Config{HandshakeTimeout: 20 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws"); err == nil {
			t.Fatal("HTTP 握手超时应报错")
		}
	})

	t.Run("TLS 握手", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		done := make(chan struct{})
		defer close(done)
		go func() {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				<-done
				_ = conn.Close()
			}()
		}()
		d, err := NewDialer(Config{TLSTimeout: 20 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := d.Dial(context.Background(), "wss://"+ln.Addr().String()+"/ws"); err == nil {
			t.Fatal("TLS 握手超时应报错")
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("TLS 超时未生效: %v", elapsed)
		}
	})
}

func TestNilConnAndCloseNow(t *testing.T) {
	var conn *WSConn
	if _, err := conn.Read(nil); err == nil {
		t.Fatal("nil Read 应报错")
	}
	if err := conn.Write(nil, nil); err == nil {
		t.Fatal("nil Write 应报错")
	}
	if err := conn.Close(CloseNormal, ""); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseNow(); err != nil {
		t.Fatal(err)
	}
}
