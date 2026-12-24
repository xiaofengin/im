package metrics_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/push"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

type alertRule struct {
	Alert       string            `json:"alert"`
	Expr        string            `json:"expr"`
	For         string            `json:"for"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

type alertGroup struct {
	Name  string      `json:"name"`
	Rules []alertRule `json:"rules"`
}

type alertFile struct {
	Groups []alertGroup `json:"groups"`
}

func TestAlertRulesStructureAndMetricNames(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "deploy", "dev", "prometheus", "rules", "im-alerts.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var af alertFile
	if err := json.Unmarshal(raw, &af); err != nil {
		t.Fatalf("alert rules not valid JSON/YAML subset: %v", err)
	}
	if len(af.Groups) == 0 {
		t.Fatal("no alert groups")
	}
	metrics.Init()
	metrics.LogicRequestsTotal.WithLabelValues("101", "error").Add(0)
	metrics.LogicDuration.WithLabelValues("101").Observe(0)
	metrics.KafkaLag.WithLabelValues("t", "g").Set(0)
	push.NewPushMetrics(metrics.Registry())
	rm := retention.NewMetrics(metrics.Registry())
	rm.RunsTotal.WithLabelValues("error").Add(0)
	fams, err := metrics.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	avail := map[string]bool{}
	for _, f := range fams {
		avail[f.GetName()] = true
	}

	metricRe := regexp.MustCompile(`im_[a-z0-9_]+`)
	seen := map[string]bool{}
	wantAlerts := map[string]bool{
		"ImConnectionsDrop":       false,
		"ImMessageLatencyP99High": false,
		"ImKafkaLagGrowing":       false,
		"ImLogicErrorRateHigh":    false,
		"ImPushSuccessRateLow":    false,
	}
	count := 0
	for _, g := range af.Groups {
		if g.Name == "" || len(g.Rules) == 0 {
			t.Fatalf("group with empty name or rules: %+v", g)
		}
		for _, r := range g.Rules {
			count++
			if r.Alert == "" || seen[r.Alert] {
				t.Fatalf("empty or duplicate alert name %q", r.Alert)
			}
			seen[r.Alert] = true
			if _, ok := wantAlerts[r.Alert]; ok {
				wantAlerts[r.Alert] = true
			}
			if strings.TrimSpace(r.Expr) == "" {
				t.Fatalf("%s: empty expr", r.Alert)
			}
			for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
				if strings.Count(r.Expr, pair[0]) != strings.Count(r.Expr, pair[1]) {
					t.Errorf("%s: unbalanced %s%s in expr", r.Alert, pair[0], pair[1])
				}
			}
			if strings.Count(r.Expr, `"`)%2 != 0 {
				t.Errorf("%s: unbalanced quotes in expr", r.Alert)
			}
			if _, err := time.ParseDuration(r.For); err != nil {
				t.Errorf("%s: invalid for duration %q: %v", r.Alert, r.For, err)
			}
			sev := r.Labels["severity"]
			if sev != "critical" && sev != "warning" {
				t.Errorf("%s: severity must be critical or warning, got %q", r.Alert, sev)
			}
			for _, k := range []string{"summary", "description", "runbook"} {
				if strings.TrimSpace(r.Annotations[k]) == "" {
					t.Errorf("%s: missing annotation %s", r.Alert, k)
				}
			}
			for _, m := range metricRe.FindAllString(r.Expr, -1) {
				name := strings.TrimSuffix(m, "_bucket")
				name = strings.TrimSuffix(name, "_count")
				name = strings.TrimSuffix(name, "_sum")
				if !avail[m] && !avail[name] {
					t.Errorf("%s: expr references unknown metric %q", r.Alert, m)
				}
			}
		}
	}
	if count < 8 {
		t.Fatalf("expected at least 8 alert rules, got %d", count)
	}
	for name, ok := range wantAlerts {
		if !ok {
			t.Errorf("required PLAN alert %s missing", name)
		}
	}

	promYML, err := os.ReadFile(filepath.Join(root, "deploy", "dev", "prometheus.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(promYML), "rule_files:") || !strings.Contains(string(promYML), "/etc/prometheus/rules/*.yml") {
		t.Error("prometheus.yml must load rule_files from /etc/prometheus/rules/*.yml")
	}
	compose, err := os.ReadFile(filepath.Join(root, "deploy", "dev", "docker-compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compose), "./prometheus/rules:/etc/prometheus/rules:ro") {
		t.Error("docker-compose.yml prometheus service must mount ./prometheus/rules")
	}
	runbook, err := os.ReadFile(filepath.Join(root, "docs", "runbook.md"))
	if err != nil {
		t.Fatal(err)
	}
	for anchor := range map[string]bool{
		"imserverdown": true, "imconnectionsdrop": true, "immsglatencyhigh": true,
		"imlogiclatencyp99high": true, "imlogicerrorratehigh": true, "imkafkalaggrowing": true,
		"imdbpoolsaturated": true, "imjanitorerrors": true, "imslowconsumerspike": true,
		"imadmitrejectedhigh": true, "impushsuccessratelow": true,
	} {
		if !strings.Contains(string(runbook), `<a id="`+anchor+`"></a>`) {
			t.Errorf("runbook missing anchor %s", anchor)
		}
	}
}
