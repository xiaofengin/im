package metrics_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiaofeng/im/server/internal/push"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

type dashTarget struct {
	Expr string `json:"expr"`
}

type dashPanel struct {
	ID      int          `json:"id"`
	Title   string       `json:"title"`
	Type    string       `json:"type"`
	Targets []dashTarget `json:"targets"`
}

type dashDoc struct {
	UID    string      `json:"uid"`
	Title  string      `json:"title"`
	Panels []dashPanel `json:"panels"`
}

func TestGrafanaDashboardStructureAndMetrics(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "grafana", "im-overview.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc dashDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.UID != "im-overview" || doc.Title == "" {
		t.Fatalf("unexpected dashboard uid/title: %q %q", doc.UID, doc.Title)
	}
	seenID := map[int]bool{}
	dataPanels := 0
	for _, p := range doc.Panels {
		if p.ID == 0 || seenID[p.ID] {
			t.Fatalf("duplicate or zero panel id: %d", p.ID)
		}
		seenID[p.ID] = true
		if p.Type != "row" {
			dataPanels++
			if len(p.Targets) == 0 {
				t.Fatalf("panel %s has no targets", p.Title)
			}
			for _, tg := range p.Targets {
				if strings.TrimSpace(tg.Expr) == "" {
					t.Fatalf("panel %s has empty expr", p.Title)
				}
			}
		}
	}
	if dataPanels < 25 {
		t.Fatalf("data panels = %d, want >= 25", dataPanels)
	}

	metrics.Init()
	db, err := sql.Open("mysql", "u:p@tcp(127.0.0.1:3306)/db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	metrics.RegisterDBPool("test", db)
	push.NewPushMetrics(metrics.Registry())
	rm := retention.NewMetrics(metrics.Registry())

	metrics.LogicDuration.WithLabelValues("101").Observe(0.01)
	metrics.FrameLatency.WithLabelValues("101").Observe(0.01)
	metrics.FramesTotal.WithLabelValues("in", "101").Inc()
	metrics.AuthTotal.WithLabelValues("ok").Inc()
	metrics.ConnCloseTotal.WithLabelValues("1000").Inc()
	metrics.SendMsgTotal.WithLabelValues("preset").Inc()
	metrics.LogicRequestsTotal.WithLabelValues("101", "ok").Inc()
	metrics.KafkaLag.WithLabelValues("t", "g").Set(0)
	rm.DeletedRows.WithLabelValues("messages").Inc()
	rm.RunsTotal.WithLabelValues("ok").Inc()
	rm.RunDurationSec.WithLabelValues().Observe(0.1)

	fams, err := metrics.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	available := map[string]bool{}
	for _, f := range fams {
		name := f.GetName()
		available[name] = true
		if strings.HasSuffix(name, "_total") {
			available[strings.TrimSuffix(name, "_total")] = true
		}
	}

	re := regexp.MustCompile(`im_[a-z0-9_]+`)
	used := map[string]bool{}
	for _, p := range doc.Panels {
		for _, tg := range p.Targets {
			for _, m := range re.FindAllString(tg.Expr, -1) {
				used[m] = true
				name := strings.TrimSuffix(m, "_bucket")
				name = strings.TrimSuffix(name, "_sum")
				name = strings.TrimSuffix(name, "_count")
				if !available[m] && !available[name] {
					t.Errorf("panel %q references unknown metric %q", p.Title, m)
				}
			}
		}
	}
	if len(used) < 25 {
		t.Fatalf("distinct im_ metrics referenced = %d, want >= 25", len(used))
	}
}
