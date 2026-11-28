# 《山海玄劫》构建入口（P0-D01）。`make help` 列出全部目标。
# 还没实现的目标会报错退出并写明由哪条任务实现，不会假装成功。

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
GO_DIR := server
REPORTS := reports

# 设计文档与美术原图：只在主检出目录里，worktree 里用 design-link 链过来。
DESIGN_PATHS := design art

# 只导出 .env 里的变量，不导出本文件的其他变量（避免每行命令都展开 $(shell ...)）。
-include .env
export $(shell sed -n 's/^\([A-Z_][A-Z0-9_]*\)=.*/\1/p' .env 2>/dev/null)

GOOS_ARCH := $(shell go env GOOS)-$(shell go env GOARCH)
CHECK := go -C $(GO_DIR) run ./cmd/shj-check
# 临时排除 SA9004：rules/realm/realm.go 的常量组只有第一个带类型（B 线代码，已在 B.md 他方请求登记）。
# B 线修好后删掉 -checks 这一段。
STATICCHECK := go -C $(GO_DIR) tool staticcheck -checks 'inherit,-SA9004'
# 覆盖率门槛：这三类包每个包的行覆盖率不低于 80%（docs/tasks/README.md §5）。
COVER_DIRS := internal/rules,internal/asset,internal/domain
COVER_MIN := 80
# 基准回退门槛：比基线慢超过 20% 即失败（docs/tasks/README.md §5）。基线按平台分文件。
BENCH_BASELINE := tools/bench/baseline-$(GOOS_ARCH).txt
BENCH_MAX_SLOWDOWN := 20

# 构建产物的版本信息（server/cmd/internal/buildinfo）。
BUILDINFO := github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo
GIT_COMMIT = $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILT_AT = $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
CONFIG_HASH = $(shell if [ -d $(GO_DIR)/cmd/shj-cfg ]; then go -C $(GO_DIR) run ./cmd/shj-cfg hash -dir ../data/config 2>/dev/null || echo unknown; else echo unknown; fi)
LDFLAGS = -X $(BUILDINFO).commit=$(GIT_COMMIT) -X $(BUILDINFO).builtAt=$(BUILT_AT) -X $(BUILDINFO).configHash=$(CONFIG_HASH)

# 集成测试连接开发机（server/internal/persist/README.md §2）。口令文件由 make deploy 生成，不进仓库。
DB_PORT := 18432
REDIS_PORT := 18379
DB_PASSWORD = $$(tr -d '[:space:]' < '$(CURDIR)/deploy/.db-password')
REDIS_PASSWORD = $$(tr -d '[:space:]' < '$(CURDIR)/deploy/.redis-password')
STORE_ENV = SHJ_TEST_REQUIRE_STORES=1 \
	SHJ_TEST_DATABASE_URL="postgres://shj:$(DB_PASSWORD)@$(SHJ_DEV_HOST):$(DB_PORT)/shj?sslmode=disable" \
	SHJ_TEST_REDIS_URL="redis://:$(REDIS_PASSWORD)@$(SHJ_DEV_HOST):$(REDIS_PORT)/1"
OFFLINE_ENV = env -u SHJ_TEST_DATABASE_URL -u SHJ_TEST_REDIS_URL -u SHJ_TEST_REQUIRE_STORES

.PHONY: help check check-fmt check-vet check-staticcheck check-go-test check-cover \
	check-imports check-forbid check-ts check-size check-bench check-selftest \
	test test-offline gen gen-ensure build bench bench-baseline \
	data-check design-check design-link assets assets-report \
	sim-combat sim-loot sim-growth sim-graduation sim-economy \
	deploy status logs down e2e

help: ## 列出全部目标
	@grep -E '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | sed 's/:.*## /\t/' | sort

# ---------------------------------------------------------------- 检查

check: gen-ensure check-fmt check-vet check-staticcheck check-go-test check-cover check-imports check-forbid check-ts check-size check-bench ## 合入前的全部检查：格式、vet、staticcheck、-race 单测、覆盖率、导入方向、禁用调用、TS 类型与 vitest、包体积、基准回退
	@echo "make check: 全部通过"

check-fmt: ## gofmt 格式检查
	@unformatted="$$(cd $(GO_DIR) && gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt 未通过:"; echo "$$unformatted"; exit 1; fi

check-vet: ## go vet
	go -C $(GO_DIR) vet ./...

check-staticcheck: ## staticcheck（版本固定在 server/go.mod 的 tool 段）
	$(STATICCHECK) ./...

check-go-test: ## Go 单元测试，带 -race，不连开发机；覆盖率写到 reports/cover.out
	@mkdir -p $(REPORTS)
	$(OFFLINE_ENV) go -C $(GO_DIR) test -race -count=1 -coverprofile=../$(REPORTS)/cover.out ./...

check-cover: ## 覆盖率门槛：rules、asset、domain 每个包不低于 80%（读 reports/cover.out）
	$(CHECK) cover -profile ../$(REPORTS)/cover.out -min $(COVER_MIN) -dirs $(COVER_DIRS)

check-imports: ## 导入方向：公式库只依赖标准库、platform 与公式库；谁也不依赖 gateway、api、gmapi
	$(CHECK) imports -root .

check-forbid: ## 禁用调用：rules、world、domain 不直接调用 time.Now、不导入 math/rand
	$(CHECK) forbid -root .

check-ts: ## TypeScript：web 走 pnpm -C web check；其余工作区有脚本时跑类型检查、lint、vitest
	@if [ ! -d node_modules ]; then echo "缺 node_modules：先执行 pnpm install"; exit 1; fi
	@# web 的统一入口：检查规则、两套 tsconfig 的类型检查、vitest、正式构建（C 线他方请求）
	pnpm -C web check
	pnpm -r --filter '!@shj/web' --if-present run typecheck
	pnpm -r --filter '!@shj/web' --if-present run lint
	pnpm -r --filter '!@shj/web' --if-present run test

check-size: ## 客户端包体积预算（P0-C02 的 budget 脚本，读 check-ts 刚构建的 web/dist）
	@if grep -q '"budget"' web/package.json 2>/dev/null; then pnpm -C web run budget; \
	else echo "包体积预算：web 还没有 budget 脚本（P0-C02 提供），本步跳过"; fi

check-bench: ## 基准回退：与 tools/bench/ 下本平台的基线比较，慢超过 20% 失败
	@if ! grep -rqs --include='*_test.go' '^func Benchmark' $(GO_DIR); then echo "基准回退：仓库里还没有基准测试，本步跳过"; exit 0; fi; \
	if [ ! -f $(BENCH_BASELINE) ]; then echo "基准回退：没有 $(BENCH_BASELINE)，本步跳过（make bench-baseline 生成）"; exit 0; fi; \
	$(MAKE) -s bench && $(CHECK) bench -old ../$(BENCH_BASELINE) -new ../$(REPORTS)/bench.txt -max-slowdown $(BENCH_MAX_SLOWDOWN)

check-selftest: ## make check 的自检：未格式化的 Go 文件、有类型错误的 TS 文件各使检查失败
	tools/checks/selftest.sh

bench: ## 跑全部 Go 基准测试，结果写到 reports/bench.txt
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) test -run '^$$' -bench . -benchmem -count 6 ./... > $(REPORTS)/bench.txt

bench-baseline: bench ## 把本次基准结果存成本平台的基线（提交前确认机器空闲）
	@mkdir -p tools/bench
	cp $(REPORTS)/bench.txt $(BENCH_BASELINE)
	@echo "基线已写入 $(BENCH_BASELINE)"

# ---------------------------------------------------------------- 测试

test: ## 全部测试，含连接开发机 PostgreSQL 与 Redis 的集成测试
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）；离线请用 make test-offline"; exit 1; }
	@test -s '$(CURDIR)/deploy/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy，或用 make test-offline"; exit 1; }
	@$(MAKE) -s gen-ensure
	@$(STORE_ENV) go -C $(GO_DIR) test -race -count=1 ./...
	pnpm -r --if-present run test

test-offline: gen-ensure ## 不连开发机的测试：集成测试跳过并说明原因
	$(OFFLINE_ENV) go -C $(GO_DIR) test -race -count=1 ./...
	pnpm -r --if-present run test

# ---------------------------------------------------------------- 协议与构建

gen: ## buf lint 后由 proto 生成 Go（server/internal/gen）与 TypeScript（web/src/gen、ops/src/gen）；只用本地插件
	@test -x ops/node_modules/.bin/protoc-gen-es || { echo "缺 protoc-gen-es：先执行 pnpm install"; exit 1; }
	buf lint
	rm -rf $(GO_DIR)/internal/gen/pb web/src/gen/shj ops/src/gen/shj
	buf generate
	@# web 还没声明生成代码的运行时依赖时先不放生成物，免得 web 的类型检查失败（C 线他方请求）。
	@if ! grep -q '"@bufbuild/protobuf"' web/package.json; then rm -rf web/src/gen/shj; \
		echo "web/package.json 还没有 @bufbuild/protobuf 依赖，暂不生成 web/src/gen"; fi

gen-ensure:
	@if [ ! -d $(GO_DIR)/internal/gen/pb ] || [ ! -d ops/src/gen/shj ]; then $(MAKE) -s gen; fi

build: gen-ensure ## 构建 server/cmd 下全部程序到 server/bin，带提交哈希、构建时间、配置哈希
	@mkdir -p $(GO_DIR)/bin
	go -C $(GO_DIR) build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

# ---------------------------------------------------------------- 配置与设计核对

data-check: ## 校验 data/config（shj-cfg check，P0-D06）
	@echo "make data-check 由 P0-D06 实现"; exit 1

design-check: ## 设计文档、公式库期望文件、配置三方核对（P0-D13）
	@echo "make design-check 由 P0-D13 实现"; exit 1

design-link: ## 在 git worktree 里把 design/ 和 art/ 链到主检出目录
	@main="$${SHJ_DESIGN_DIR:-$$(git worktree list --porcelain | sed -n '1s/^worktree //p')}"; \
	if [ "$$main" = "$$(pwd -P)" ]; then echo "这里就是主检出目录，不需要链接"; exit 0; fi; \
	for p in $(DESIGN_PATHS); do \
		if [ -e "$$p" ] || [ -L "$$p" ]; then continue; fi; \
		if [ -e "$$main/$$p" ]; then ln -s "$$main/$$p" "$$p" && echo "链接 $$p -> $$main/$$p"; fi; \
	done

# ---------------------------------------------------------------- 素材

assets: ## 从上游 Flare 素材生成资源包并生成占位图（P0-D03）
	@echo "make assets 由 P0-D03 实现"; exit 1

assets-report: ## 列出还是占位的资源（P0-D03）
	@echo "make assets-report 由 P0-D03 实现"; exit 1

# ---------------------------------------------------------------- 仿真

sim-combat: ## 战斗矩阵、PVP 对局时长、八功法输出比报告（P0-D11）
	@echo "make sim-combat 由 P0-D11 实现"; exit 1

sim-loot: ## 掉落蒙特卡洛与来源可达性报告（P0-D12）
	@echo "make sim-loot 由 P0-D12 实现"; exit 1

sim-growth: ## 成长时间报告（P0-D12）
	@echo "make sim-growth 由 P0-D12 实现"; exit 1

sim-graduation: ## 毕业周期报告（P0-D14）
	@echo "make sim-graduation 由 P0-D14 实现"; exit 1

sim-economy: ## 365 日经济模拟骨架报告（P0-D14）
	@echo "make sim-economy 由 P0-D14 实现"; exit 1

# ---------------------------------------------------------------- 开发机

deploy: ## 部署到开发机（P0-D02）
	@echo "make deploy 由 P0-D02 实现"; exit 1

status: ## 开发机上的容器状态（P0-D02）
	@echo "make status 由 P0-D02 实现"; exit 1

logs: ## 跟踪开发机上的服务日志（P0-D02）
	@echo "make logs 由 P0-D02 实现"; exit 1

down: ## 停掉开发机上的栈（P0-D02）
	@echo "make down 由 P0-D02 实现"; exit 1

e2e: ## 浏览器端到端测试（脚本由 P0-C12 编写）
	@if grep -q '"test"' e2e/package.json 2>/dev/null; then pnpm -C e2e test; \
	else echo "e2e 还没有测试脚本（P0-C12 编写）"; exit 1; fi
