SHELL := /bin/bash
.DEFAULT_GOAL := help

ROOT        := $(shell pwd)
SERVER_DIR  := $(ROOT)/server
SDK_DIR     := $(ROOT)/sdk/core
BIN_DIR     := $(ROOT)/bin
COMPOSE     := docker compose -f $(ROOT)/deploy/dev/docker-compose.yml

VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_TIME  ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -s -w \
	-X github.com/xiaofeng/im/server/pkg/version.Version=$(VERSION) \
	-X github.com/xiaofeng/im/server/pkg/version.Commit=$(COMMIT) \
	-X github.com/xiaofeng/im/server/pkg/version.BuildTime=$(BUILD_TIME)

# 本地环境依赖的容器。默认启动业务必需依赖；observability 组的
# Prometheus / Grafana / Jaeger 用 --profile observability 额外拉起。
DEV_SERVICES := mysql redis kafka etcd minio

.PHONY: help
help: ## 显示全部可用目标
	@echo "IM 服务端构建命令："
	@echo ""
	@grep -E '^[a-zA-Z0-9_.-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "版本: $(VERSION) 提交: $(COMMIT)"

# ---------- 本地环境 ----------

.PHONY: dev-up
dev-up: ## 启动本地依赖（MySQL/Redis/Kafka/etcd/MinIO）
	$(COMPOSE) up -d --wait $(DEV_SERVICES)

.PHONY: dev-weak-up
dev-weak-up: ## 启动弱网验收基础依赖（MySQL/Redis/Kafka/etcd）
	$(COMPOSE) up -d --wait mysql redis kafka etcd

.PHONY: dev-up-obs
dev-up-obs: dev-up ## 启动全部依赖，含 Prometheus/Grafana/Jaeger
	$(COMPOSE) up -d --wait --profile observability

.PHONY: dev-down
dev-down: ## 停止本地依赖
	$(COMPOSE) down

.PHONY: dev-clean
dev-clean: ## 停止本地依赖并删除数据卷（危险）
	$(COMPOSE) down -v

.PHONY: dev-logs
dev-logs: ## 跟踪本地依赖日志
	$(COMPOSE) logs -f --tail=100

.PHONY: dev-ps
dev-ps: ## 查看本地依赖状态
	$(COMPOSE) ps

# ---------- 构建与测试 ----------

.PHONY: build
build: ## 编译 imserver 到 bin/
	@mkdir -p $(BIN_DIR)
	cd $(SERVER_DIR) && CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN_DIR)/imserver ./cmd/imserver
	@echo "已生成 $(BIN_DIR)/imserver"

.PHONY: run
run: build ## 单机形态运行（全部角色）
	$(BIN_DIR)/imserver --config=$(SERVER_DIR)/configs/config.example.json --roles=all

.PHONY: build-imcli
build-imcli: ## 编译临时命令行调试客户端 imcli 到 bin/
	@mkdir -p $(BIN_DIR)
	cd $(ROOT)/tools/imcli && CGO_ENABLED=0 go build -trimpath -o $(BIN_DIR)/imcli .
	@echo "已生成 $(BIN_DIR)/imcli"

.PHONY: build-mobile
build-mobile: ## 构建 iOS/Android SDK 并检查逐架构包体（每架构 ≤12MiB）
	bash $(ROOT)/scripts/build-mobile.sh

.PHONY: test
test: ## 单元测试（含 -race）
	cd $(SERVER_DIR) && go test -race -count=1 ./...
	cd $(SDK_DIR) && go test -race -count=1 ./...

.PHONY: test-integration
test-integration: ## 集成测试（需要先 make dev-up）
	cd $(SERVER_DIR) && IM_TEST_INTEGRATION=1 go test -race -count=1 -tags=integration ./test/integration/...
	cd $(ROOT)/tools/imcli && IM_TEST_INTEGRATION=1 go test -race -count=1 -tags=integration ./...

.PHONY: cover
cover: ## 生成覆盖率报告
	cd $(SERVER_DIR) && go test -race -coverprofile=$(BIN_DIR)/coverage.out ./... && go tool cover -func=$(BIN_DIR)/coverage.out | tail -1

.PHONY: lint
lint: ## 静态检查（golangci-lint）
	cd $(SERVER_DIR) && golangci-lint run ./...

.PHONY: vet
vet: ## go vet
	cd $(SERVER_DIR) && go vet ./...
	cd $(SDK_DIR) && go vet ./...

.PHONY: fmt
fmt: ## 格式化代码
	cd $(SERVER_DIR) && gofmt -w ./cmd ./internal ./pkg
	cd $(SDK_DIR) && gofmt -w .

.PHONY: tidy
tidy: ## 整理依赖（server 与 sdk/core）
	cd $(SERVER_DIR) && go mod tidy
	cd $(SDK_DIR) && go mod tidy

.PHONY: clean
clean: ## 清理构建产物
	rm -rf $(BIN_DIR) $(ROOT)/dist $(ROOT)/sdk/bin

.PHONY: test-weak-network
test-weak-network: ## Toxiproxy 弱网下运行 M1 集成测试
	bash $(ROOT)/scripts/test-weak-network.sh

.PHONY: test-stress-2000
test-stress-2000: ## 2000 人群发送与 Kafka 合并扩散压测
	cd $(ROOT)/tools/imcli && IM_TEST_INTEGRATION=1 IM_STRESS_2000=1 go test -race -count=1 -v -tags=integration -run '^TestStressGroup2000Fanout$$' .

# ---------- 协议与数据 ----------

.PHONY: proto
proto: ## proto 检查与 Go 代码生成
	@command -v buf >/dev/null || { echo "缺少 buf：brew install bufbuild/buf/buf，或从 GitHub Releases 下载"; exit 1; }
	@command -v protoc-gen-go >/dev/null || { echo "缺少 protoc-gen-go：go install google.golang.org/protobuf/cmd/protoc-gen-go@latest"; exit 1; }
	cd $(ROOT)/api/proto && buf lint && buf generate
	cd $(SERVER_DIR) && go build ./gen/...
	@echo "proto 生成完成：server/gen/proto"

.PHONY: proto-check
proto-check: ## 校验生成代码已提交（CI 用）
	cd $(ROOT)/api/proto && buf lint && buf generate
	@cd $(ROOT) && git diff --quiet -- server/gen || { echo "生成代码与仓库不一致，请运行 make proto 并提交"; git status --short server/gen; exit 1; }
	@echo "生成代码与仓库一致"

.PHONY: proto-breaking
proto-breaking: ## 检查 proto 是否有破坏性变更（对比 main 分支）
	cd $(ROOT)/api/proto && buf breaking --against '../../.git#branch=main'

.PHONY: sqlc
sqlc: ## 生成数据访问代码（server/queries → server/internal/store/sqlcgen）
	@command -v sqlc >/dev/null || { echo "缺少 sqlc：go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest"; exit 1; }
	cd $(SERVER_DIR) && sqlc generate
	@echo "生成完成：server/internal/store/sqlcgen"

.PHONY: sqlc-check
sqlc-check: ## 校验生成代码已提交（CI 用）
	@command -v sqlc >/dev/null || { echo "缺少 sqlc"; exit 1; }
	cd $(SERVER_DIR) && sqlc generate
	@cd $(ROOT) && git diff --quiet -- server/internal/store/sqlcgen || { echo "sqlc 生成代码与仓库不一致，请运行 make sqlc 并提交"; git status --short server/internal/store/sqlcgen; exit 1; }
	@echo "sqlc 生成代码与仓库一致"

# 迁移用的配置（默认示例配置，可用 CONFIG=... 覆盖）
CONFIG ?= $(SERVER_DIR)/configs/config.example.json

.PHONY: migrate-up
migrate-up: build ## 执行数据库迁移（需要先 make dev-up）
	$(BIN_DIR)/imserver --config=$(CONFIG) --migrate=up

.PHONY: migrate-down
migrate-down: build ## 回滚全部迁移（危险，仅开发环境）
	$(BIN_DIR)/imserver --config=$(CONFIG) --migrate=down

.PHONY: migrate-status
migrate-status: build ## 查看迁移状态
	$(BIN_DIR)/imserver --config=$(CONFIG) --migrate=status

.PHONY: migrate-version
migrate-version: build ## 查看当前 schema 版本
	$(BIN_DIR)/imserver --config=$(CONFIG) --migrate=version

# ---------- SDK ----------

.PHONY: sdk-ios
sdk-ios: ## 编译 iOS .xcframework（arm64 真机 + arm64/x86_64 模拟器，逐架构 ≤12MiB）
	bash $(ROOT)/scripts/sdk-ios.sh

.PHONY: sdk-android
sdk-android: ## 编译 Android .aar（arm64-v8a、armeabi-v7a、x86_64，逐 ABI ≤12MiB）
	bash $(ROOT)/scripts/sdk-android.sh

.PHONY: sdk-android-maven-local
sdk-android-maven-local: sdk-android ## 将 imcore 与原生 imcore-go 发布到本地 Maven 仓库（~/.m2）
	cd $(ROOT)/sdk/android && ./gradlew :imcore:publishToMavenLocal :imcore-go:publishToMavenLocal

.PHONY: sdk-flutter
sdk-flutter: ## 生成 Flutter protobuf 与 pigeon 代码（P11-10）
	bash $(ROOT)/sdk/flutter/scripts/generate.sh

# ---------- 部署与压测 ----------

.PHONY: deploy-single
deploy-single: ## 构建单机部署包（含静态二进制、compose、脚本、配置与文档）
	@rm -rf $(ROOT)/dist/single
	@mkdir -p $(ROOT)/dist/single/scripts $(ROOT)/dist/single/nginx
	cd $(SERVER_DIR) && CGO_ENABLED=0 GOOS=linux GOARCH=$(or $(LINUX_GOARCH),$(shell go env GOARCH)) go build -trimpath -ldflags="-s -w" -o $(ROOT)/dist/single/imserver ./cmd/imserver
	cp $(ROOT)/deploy/single/docker-compose.yml $(ROOT)/deploy/single/Dockerfile.runtime $(ROOT)/deploy/single/config.json $(ROOT)/dist/single/
	cp $(ROOT)/deploy/single/.env.example $(ROOT)/dist/single/
	cp $(ROOT)/deploy/single/scripts/*.sh $(ROOT)/dist/single/scripts/
	chmod 0755 $(ROOT)/dist/single/scripts/*.sh
	cp -R $(ROOT)/deploy/single/nginx $(ROOT)/dist/single/
	cp $(ROOT)/deploy/single/README.md $(ROOT)/dist/single/
	@echo "单机部署包已输出到 $(ROOT)/dist/single（可执行 make deploy-single-tar 生成 tar.gz）"

.PHONY: deploy-single-tar
deploy-single-tar: deploy-single ## 打包单机部署包 tar.gz
	tar czf $(ROOT)/dist/im-single-deploy-$(VERSION).tar.gz -C $(ROOT)/dist single
	@echo "已生成 $(ROOT)/dist/im-single-deploy-$(VERSION).tar.gz"

.PHONY: helm-package
helm-package: ## 打包 Helm Chart 到 dist/
	@command -v helm >/dev/null || { echo "缺少 helm：https://helm.sh/docs/intro/install/"; exit 1; }
	@mkdir -p $(ROOT)/dist
	helm lint $(ROOT)/deploy/helm/imserver
	helm package $(ROOT)/deploy/helm/imserver -d $(ROOT)/dist
	@echo "Helm Chart 已打包到 $(ROOT)/dist"

.PHONY: stress
stress: ## 运行压测客户端（P13-1），通过 STRESS_ARGS 传递参数
	cd $(ROOT)/tools/stress && go run . $(STRESS_ARGS)

# ---------- 辅助 ----------

.PHONY: keys-dev
keys-dev: ## 生成开发用 JWT 密钥对（ES256）
	@bash $(ROOT)/scripts/gen-dev-keys.sh

.PHONY: ci
ci: lint test proto sqlc-check ## 本地执行 CI 全部检查
