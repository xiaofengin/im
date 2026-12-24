package deploytest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/xiaofeng/im/server/internal/config"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func runCmd(t *testing.T, dir string, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %v failed: %v\n%s", name, args, err, out.String())
	}
	return out.Bytes()
}

func TestSingleScriptsAndComposeConfig(t *testing.T) {
	root := repoRoot(t)
	singleDir := filepath.Join(root, "deploy", "single")

	scripts, err := filepath.Glob(filepath.Join(singleDir, "scripts", "*.sh"))
	if err != nil || len(scripts) != 5 {
		t.Fatalf("expected 5 scripts, got %v (%v)", scripts, err)
	}
	for _, s := range scripts {
		runCmd(t, root, "bash", "-n", s)
	}

	if dockerBin, err := exec.LookPath("docker"); err == nil {
		if err := exec.Command(dockerBin, "compose", "version").Run(); err == nil {
			runCmd(t, root, dockerBin, "compose", "-f", filepath.Join(singleDir, "docker-compose.yml"),
				"--env-file", filepath.Join(singleDir, ".env.example"), "config", "--quiet")
		}
	}

	// 校验 values 风格的静态配置与默认配置可互相兼容（config.json 由服务端配置加载器真实加载）
	cfgPath := filepath.Join(singleDir, "config.json")
	store, err := config.LoadStore(cfgPath, slog.Default())
	if err != nil {
		t.Fatalf("single config.json rejected by LoadStore: %v", err)
	}
	defer store.Close()
	cfg := store.Get()
	if cfg.MySQL.DSN == "" || cfg.Gateway.Listen.WS == "" {
		t.Fatal("single config missing mysql dsn or gateway listen")
	}

	// 校验 Dockerfile 存在且使用非 root 运行与 ENTRYPOINT
	for _, p := range []string{filepath.Join(root, "server", "Dockerfile"), filepath.Join(singleDir, "Dockerfile.runtime")} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		txt := string(b)
		if !strings.Contains(txt, "/app/imserver") || !strings.Contains(txt, "10001") {
			t.Errorf("Dockerfile %s must install /app/imserver and run uid 10001", p)
		}
	}
}

func TestHelmChartStructureAndRender(t *testing.T) {
	root := repoRoot(t)
	chartDir := filepath.Join(root, "deploy", "helm", "imserver")

	// 纯静态校验（CI 无 helm 也可跑）：values.yaml 角色拆分与优雅期数值检查
	valRaw, err := os.ReadFile(filepath.Join(chartDir, "values.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		Roles map[string]struct {
			Enabled                bool `yaml:"enabled"`
			ReplicaCount           int  `yaml:"replicaCount"`
			TerminationGracePeriod int  `yaml:"terminationGracePeriodSeconds"`
			PDB                    *struct {
				Enabled bool `yaml:"enabled"`
			} `yaml:"pdb"`
			HPA *struct {
				Enabled bool `yaml:"enabled"`
			} `yaml:"hpa"`
		} `yaml:"roles"`
	}
	if err := yaml.Unmarshal(valRaw, &values); err != nil {
		t.Fatal(err)
	}
	wantRoles := []string{"gateway", "logic", "push", "webhook", "api", "janitor"}
	for _, r := range wantRoles {
		rc, ok := values.Roles[r]
		if !ok || !rc.Enabled {
			t.Fatalf("role %s missing or disabled in values.yaml", r)
		}
		if rc.TerminationGracePeriod < 60 {
			t.Errorf("role %s terminationGracePeriodSeconds=%d too short", r, rc.TerminationGracePeriod)
		}
	}
	if values.Roles["gateway"].TerminationGracePeriod < 150 {
		t.Errorf("gateway grace period %d must exceed shutdown_timeout 120s + margin", values.Roles["gateway"].TerminationGracePeriod)
	}

	helmBin := os.Getenv("HELM_BIN")
	if helmBin == "" {
		helmBin, err = exec.LookPath("helm")
	}
	if err != nil || helmBin == "" {
		t.Skip("helm binary not in PATH; static values.yaml checks passed")
	}

	priv := filepath.Join(root, "deploy", "dev", "keys", "jwt_private.pem")
	pub := filepath.Join(root, "deploy", "dev", "keys", "jwt_public.pem")
	runCmd(t, root, helmBin, "lint", chartDir, "--set-file", "jwt.privateKey="+priv, "--set-file", "jwt.publicKey="+pub)

	extraVals := filepath.Join(t.TempDir(), "extra-values.yaml")
	extraYAML := []byte(`extraEnv:
  - name: IM_MYSQL_DSN
    valueFrom:
      secretKeyRef:
        name: im-db
        key: dsn
`)
	if err := os.WriteFile(extraVals, extraYAML, 0644); err != nil {
		t.Fatal(err)
	}
	rendered := runCmd(t, root, helmBin, "template", "im", chartDir, "--namespace", "im",
		"--set-file", "jwt.privateKey="+priv, "--set-file", "jwt.publicKey="+pub,
		"--set", "ingress.enabled=true", "-f", extraVals)

	dec := yaml.NewDecoder(bytes.NewReader(rendered))
	type res map[string]any
	kinds := map[string]int{}
	depRoles := map[string]res{}
	var cfgJSON string
	for {
		var doc res
		err := dec.Decode(&doc)
		if len(doc) == 0 && err != nil {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		kind := doc["kind"].(string)
		kinds[kind]++
		switch kind {
		case "Deployment":
			meta := doc["metadata"].(res)
			role := meta["labels"].(res)["app.kubernetes.io/component"].(string)
			depRoles[role] = doc
		case "ConfigMap":
			data := doc["data"].(res)
			cfgJSON = data["config.json"].(string)
		}
	}
	if kinds["Deployment"] != 6 || len(depRoles) != 6 {
		t.Fatalf("expected 6 role deployments, got %v", kinds)
	}
	for _, k := range []string{"Service", "HorizontalPodAutoscaler", "Ingress", "Job", "ConfigMap", "Secret"} {
		if kinds[k] == 0 {
			t.Errorf("missing rendered kind %s in %v", k, kinds)
		}
	}
	if kinds["HorizontalPodAutoscaler"] != 3 {
		t.Errorf("expected 3 HPAs (gateway/logic/api), got %d", kinds["HorizontalPodAutoscaler"])
	}

	for role, dep := range depRoles {
		spec := dep["spec"].(res)
		tmpl := spec["template"].(res)
		podSpec := tmpl["spec"].(res)
		cont := podSpec["containers"].([]any)[0].(res)
		argsStr, _ := json.Marshal(cont["args"])
		if !strings.Contains(string(argsStr), "--roles="+role) {
			t.Errorf("deployment %s args=%s missing --roles", role, argsStr)
		}
		grace := int(podSpec["terminationGracePeriodSeconds"].(int))
		if role == "gateway" {
			if grace < 150 {
				t.Errorf("gateway grace=%d too short", grace)
			}
			probe := cont["readinessProbe"].(res)["httpGet"].(res)
			if probe["path"] != "/healthz" || probe["port"].(string) != "ws" {
				t.Errorf("gateway readiness probe mismatch: %v", probe)
			}
		}
		// 校验 extraEnv 从 secretKeyRef 正确渲染
		envs := cont["env"].([]any)
		foundEnv := false
		for _, e := range envs {
			if e.(res)["name"] == "IM_MYSQL_DSN" {
				foundEnv = true
			}
		}
		if !foundEnv {
			t.Errorf("deployment %s missing IM_MYSQL_DSN extraEnv", role)
		}
	}

	// 渲染出的 config.json 必须能被服务端 config.LoadStore + Validate 接受
	cfgFile := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgFile, []byte(cfgJSON), 0644); err != nil {
		t.Fatal(err)
	}
	store, err := config.LoadStore(cfgFile, slog.Default())
	if err != nil {
		t.Fatalf("helm rendered config.json failed LoadStore: %v", err)
	}
	defer store.Close()
	if err := store.Get().Validate(); err != nil {
		t.Fatalf("helm rendered config.json failed Validate: %v", err)
	}

	// helm package 输出 .tgz
	outDir := t.TempDir()
	runCmd(t, root, helmBin, "package", chartDir, "-d", outDir)
	pkgs, _ := filepath.Glob(filepath.Join(outDir, "imserver-*.tgz"))
	if len(pkgs) != 1 {
		t.Fatalf("helm package did not produce tgz: %v", pkgs)
	}
}

func TestHelmProdExampleRender(t *testing.T) {
	root := repoRoot(t)
	chartDir := filepath.Join(root, "deploy", "helm", "imserver")
	helmBin := os.Getenv("HELM_BIN")
	if helmBin == "" {
		helmBin, _ = exec.LookPath("helm")
	}
	if helmBin == "" {
		t.Skip("helm binary not in PATH")
	}

	priv := filepath.Join(root, "deploy", "dev", "keys", "jwt_private.pem")
	pub := filepath.Join(root, "deploy", "dev", "keys", "jwt_public.pem")
	prodVals := filepath.Join(chartDir, "values-prod.example.yaml")

	runCmd(t, root, helmBin, "lint", chartDir, "-f", prodVals,
		"--set-file", "jwt.privateKey="+priv, "--set-file", "jwt.publicKey="+pub)

	rendered := runCmd(t, root, helmBin, "template", "im", chartDir, "--namespace", "im-prod",
		"-f", prodVals, "--set", "canary.enabled=false")

	dec := yaml.NewDecoder(bytes.NewReader(rendered))
	sawGatewayPDBMin := false
	var cfgJSON string
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if err != nil {
			break
		}
		if doc == nil || doc["kind"] == nil {
			continue
		}
		meta := doc["metadata"].(map[string]any)
		switch doc["kind"].(string) {
		case "ConfigMap":
			cfgJSON = doc["data"].(map[string]any)["config.json"].(string)
		case "PodDisruptionBudget":
			if meta["name"].(string) == "im-imserver-gateway" {
				spec := doc["spec"].(map[string]any)
				if spec["minAvailable"] != nil {
					sawGatewayPDBMin = true
				}
			}
		}
	}
	if !sawGatewayPDBMin {
		t.Error("prod example gateway PDB should render minAvailable")
	}
	cfgFile := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgFile, []byte(cfgJSON), 0644); err != nil {
		t.Fatal(err)
	}
	store, err := config.LoadStore(cfgFile, slog.Default())
	if err != nil {
		t.Fatalf("prod example config.json failed LoadStore: %v", err)
	}
	defer store.Close()
	if err := store.Get().Validate(); err != nil {
		t.Fatalf("prod example config.json failed Validate: %v", err)
	}
}

func TestHelmCanaryRender(t *testing.T) {
	root := repoRoot(t)
	chartDir := filepath.Join(root, "deploy", "helm", "imserver")
	helmBin := os.Getenv("HELM_BIN")
	if helmBin == "" {
		helmBin, _ = exec.LookPath("helm")
	}
	if helmBin == "" {
		t.Skip("helm binary not in PATH")
	}
	priv := filepath.Join(root, "deploy", "dev", "keys", "jwt_private.pem")
	pub := filepath.Join(root, "deploy", "dev", "keys", "jwt_public.pem")

	rendered := runCmd(t, root, helmBin, "template", "im", chartDir, "--namespace", "im",
		"--set-file", "jwt.privateKey="+priv, "--set-file", "jwt.publicKey="+pub,
		"--set", "ingress.enabled=true", "--set", "canary.enabled=true",
		"--set", "canary.weight=10", "--set", "canary.imageTag=v1.2.3-canary")

	dec := yaml.NewDecoder(bytes.NewReader(rendered))
	seenDep, seenSvc, seenIng := false, false, false
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if err != nil {
			break
		}
		if doc == nil || doc["kind"] == nil {
			continue
		}
		meta := doc["metadata"].(map[string]any)
		name := meta["name"].(string)
		switch doc["kind"].(string) {
		case "Deployment":
			if name == "im-imserver-gateway-canary" {
				seenDep = true
				spec := doc["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)
				cont := spec["containers"].([]any)[0].(map[string]any)
				if cont["image"].(string) != "im/imserver:v1.2.3-canary" {
					t.Errorf("canary image tag wrong: %v", cont["image"])
				}
			}
		case "Service":
			if name == "im-imserver-gateway-canary" {
				seenSvc = true
				sel := doc["spec"].(map[string]any)["selector"].(map[string]any)
				if sel["app.kubernetes.io/component"] != "gateway-canary" {
					t.Errorf("canary service selector must isolate gateway-canary: %v", sel)
				}
			}
		case "Ingress":
			if name == "im-imserver-gateway-canary" {
				seenIng = true
				ann := meta["annotations"].(map[string]any)
				if fmt.Sprint(ann["nginx.ingress.kubernetes.io/canary"]) != "true" || fmt.Sprint(ann["nginx.ingress.kubernetes.io/canary-weight"]) != "10" {
					t.Errorf("canary annotations wrong: %v", ann)
				}
			}
		}
	}
	if !seenDep || !seenSvc || !seenIng {
		t.Fatalf("canary resources incomplete: dep=%v svc=%v ing=%v", seenDep, seenSvc, seenIng)
	}
}
