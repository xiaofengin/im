package storage

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/xiaofeng/im/server/internal/config"
)

type lifecycleXML struct {
	XMLName xml.Name `xml:"LifecycleConfiguration"`
	Rules   []struct {
		ID     string `xml:"ID"`
		Status string `xml:"Status"`
		Prefix string `xml:"Filter>Prefix"`
		Days   int    `xml:"Expiration>Days"`
	} `xml:"Rule"`
}

func TestPutAndGetBucketLifecycleXML(t *testing.T) {
	var putBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, _ := url.ParseQuery(r.URL.RawQuery)
		if _, ok := q["lifecycle"]; !ok {
			t.Errorf("缺少 lifecycle query: %s", r.URL.RawQuery)
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("Content-MD5") == "" {
				t.Error("PUT lifecycle 缺少 Content-MD5 头")
			}
			putBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(200)
		case http.MethodGet:
			_, _ = w.Write(putBody)
		}
	}))
	defer srv.Close()

	cfg := config.Default().Upload
	cfg.Endpoint = srv.URL
	s3, err := NewS3(cfg, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s3.PutBucketLifecycle(ctx, 365); err != nil {
		t.Fatalf("PutBucketLifecycle: %v", err)
	}
	raw, err := s3.GetBucketLifecycle(ctx)
	if err != nil {
		t.Fatalf("GetBucketLifecycle: %v", err)
	}
	var parsed lifecycleXML
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("生命周期 XML 解析失败: %v", err)
	}
	if len(parsed.Rules) != 2 || parsed.Rules[0].Prefix != "uploads/" || parsed.Rules[1].Prefix != "thumbs/" ||
		parsed.Rules[0].Days != 365 || parsed.Rules[1].Days != 365 || parsed.Rules[0].Status != "Enabled" {
		t.Fatalf("生命周期规则结构不符: %+v", parsed)
	}
}
