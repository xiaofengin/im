//go:build integration

package integration_test

import (
	"context"
	"encoding/xml"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/storage"
)

func TestMinIOBucketLifecycleRuleAndJanitorRoleSync(t *testing.T) {
	endpoint := os.Getenv("IM_TEST_S3_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:9000"
	}
	cfg := config.Default()
	cfg.Upload.Endpoint = endpoint
	cfg.Upload.PublicEndpoint = endpoint
	cfg.Upload.Bucket = "im-lifecycle-role-test"
	cfg.Retention.AttachmentDays = 45
	cfg.Retention.RunAt = "04:00"
	cfg.MySQL.DSN = "im:im123456@tcp(127.0.0.1:3306)/im?charset=utf8mb4&parseTime=true&loc=Local"
	cfg.JWT.PrivateKey = "jwt_private.pem"
	cfg.JWT.PublicKey = "jwt_public.pem"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("配置校验失败: %v", err)
	}
	if cfg.Retention.EffectiveAttachmentDays() != 45 {
		t.Fatalf("EffectiveAttachmentDays 应返回配置的 45，实际 %d", cfg.Retention.EffectiveAttachmentDays())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	s3c, err := storage.NewS3(cfg.Upload, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s3c.EnsureBucket(ctx); err != nil {
		t.Skipf("MinIO 不可达，跳过真实生命周期集成测试: %v", err)
	}
	defer s3c.DeleteBucketLifecycle(context.Background())

	// 直接 S3 API 验证 PUT/GET 往返
	if err := s3c.PutBucketLifecycle(ctx, 30); err != nil {
		t.Fatalf("PutBucketLifecycle 真实 MinIO 失败: %v", err)
	}
	raw, err := s3c.GetBucketLifecycle(ctx)
	if err != nil {
		t.Fatalf("GetBucketLifecycle 真实 MinIO 失败: %v", err)
	}
	var doc lifecycleDoc
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Rules) != 2 || doc.Rules[0].Days != 30 || doc.Rules[1].Days != 30 {
		t.Fatalf("MinIO 往返 Days 不符: %+v", doc)
	}

	// 启动真实 janitor 角色，验证其自动把生命周期规则设置为 retention 对应的 45 天
	role, err := app.NewJanitorRole(app.Deps{Cfg: cfg, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if err := role.Start(ctx); err != nil {
		t.Fatalf("janitor 角色 Start: %v", err)
	}
	defer func() {
		sctx, scancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer scancel()
		_ = role.Stop(sctx)
	}()

	deadline := time.Now().Add(10 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		b, err := s3c.GetBucketLifecycle(ctx)
		if err == nil {
			var d lifecycleDoc
			if xml.Unmarshal(b, &d) == nil && len(d.Rules) == 2 && d.Rules[0].Days == 45 && d.Rules[1].Days == 45 {
				prefixOK := d.Rules[0].Prefix == "uploads/" && d.Rules[1].Prefix == "thumbs/"
				if prefixOK {
					found = true
					break
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !found {
		t.Fatal("janitor 角色未将 MinIO 生命周期规则同步为 attachment_days=45")
	}
}

type lifecycleDoc struct {
	XMLName xml.Name `xml:"LifecycleConfiguration"`
	Rules   []struct {
		ID     string `xml:"ID"`
		Prefix string `xml:"Filter>Prefix"`
		Days   int    `xml:"Expiration>Days"`
	} `xml:"Rule"`
}
