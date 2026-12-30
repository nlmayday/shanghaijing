# 《山海玄劫》构建入口（P0-D01）。`make help` 列出全部目标。
# 还没实现的目标会报错退出并写明由哪条任务实现，不会假装成功。

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
GO_DIR := server
REPORTS := reports

# 设计文档与美术原图：只在主检出目录里，worktree 里用 design-link 链过来。
DESIGN_PATHS := design art

# 只导出 .env 里的变量，不导出本文件的其他变量（避免每行命令都展开 $(shell ...)）。
# 在 git worktree 里先读主检出目录的 .env，再读本目录的 .env（后者覆盖前者）。
MAIN_WT := $(shell git worktree list --porcelain 2>/dev/null | sed -n '1s/^worktree //p')
ifneq ($(MAIN_WT),)
ifneq ($(realpath $(MAIN_WT)),$(realpath $(CURDIR)))
-include $(MAIN_WT)/.env
export $(shell sed -n 's/^\([A-Z_][A-Z0-9_]*\)=.*/\1/p' $(MAIN_WT)/.env 2>/dev/null)
endif
endif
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
# 出覆盖率的包（check-go-norace 不带 -race 跑它们并写 reports/cover.out），与 COVER_DIRS 保持一致。
COVER_PKGS := ./internal/rules/... ./internal/asset/... ./internal/domain/...
# 基准回退门槛：比基线慢超过 30% 即失败，每个基准跑 5 次取最小值（DEC-2026-142，ISS-170）。
# check-bench 在开发机的一次性容器里跑（总指挥 2026-12-30），比 linux-arm64 基线；个别噪声大的基准在
# BENCH_OVERRIDES 里单独放宽（原因见 tools/bench/README.md）。bench-baseline 仍按本机平台写本机基线。
BENCH_BASELINE := tools/bench/baseline-linux-arm64.txt
BENCH_OVERRIDES := tools/bench/overrides.txt
BENCH_CAPS := tools/bench/caps.txt
BENCH_LOCAL_BASELINE := tools/bench/baseline-$(GOOS_ARCH).txt
BENCH_MAX_SLOWDOWN := 30

# 构建产物的版本信息（server/cmd/internal/buildinfo）。
BUILDINFO := github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo
GIT_COMMIT = $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILT_AT = $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
# shj-cfg hash 第一行是 "config_hash <哈希>"；取不到（配置不合法、工具缺失）时写 unknown。
CONFIG_HASH = $(shell h=$$(go -C $(GO_DIR) run ./cmd/shj-cfg hash -config $(CURDIR)/data/config -schema $(CURDIR)/data/schema 2>/dev/null | sed -n 's/^config_hash //p'); echo $${h:-unknown})
LDFLAGS = -X $(BUILDINFO).commit=$(GIT_COMMIT) -X $(BUILDINFO).builtAt=$(BUILT_AT) -X $(BUILDINFO).configHash=$(CONFIG_HASH)

# 集成测试连接开发机（server/internal/persist/README.md §2）。口令文件由 make deploy 生成，不进仓库。
DB_PORT := 18432
REDIS_PORT := 18379
# 口令文件只有一份，放在主检出目录的 deploy/ 下，各 worktree 共用（deploy/deploy.sh 同一规则）。
SECRETS_DIR := $(if $(MAIN_WT),$(MAIN_WT),$(CURDIR))/deploy
DB_PASSWORD = $$(tr -d '[:space:]' < '$(SECRETS_DIR)/.db-password')
REDIS_PASSWORD = $$(tr -d '[:space:]' < '$(SECRETS_DIR)/.redis-password')
# 机器人账号池（P1-D09）：注册按 IP 每小时限次，账号存在主检出目录的 var/bot/（不进 git），各 worktree 共用。
BOT_ACCOUNTS := $(if $(MAIN_WT),$(MAIN_WT),$(CURDIR))/var/bot/accounts.json
E2E_ACCOUNTS := $(if $(MAIN_WT),$(MAIN_WT),$(CURDIR))/var/e2e/accounts.json
STORE_ENV = SHJ_TEST_REQUIRE_STORES=1 SHJ_BOT_ACCOUNTS='$(BOT_ACCOUNTS)' \
	SHJ_TEST_DATABASE_URL="postgres://shj:$(DB_PASSWORD)@$(SHJ_DEV_HOST):$(DB_PORT)/shj?sslmode=disable" \
	SHJ_TEST_REDIS_URL="redis://:$(REDIS_PASSWORD)@$(SHJ_DEV_HOST):$(REDIS_PORT)/1"
OFFLINE_ENV = env -u SHJ_TEST_DATABASE_URL -u SHJ_TEST_REDIS_URL -u SHJ_TEST_REQUIRE_STORES

# P1-D22：离线单测使用 Go 测试缓存。Go 只跟踪 server/ 以内的文件，测试读的 data/、proto/ 等
# 不进缓存键，所以把这些文件的内容哈希作为链接参数传进去（tools/checks/data_stamp.sh），
# 内容一变缓存就失效。连开发机的 make test 仍带 -count=1。
STAMP_LDFLAGS = -ldflags "-X shj.testInputsStamp=$$(tools/checks/data_stamp.sh)"
# 检查里的 go test 都走 tools/checks/go_test.sh：只有 SLOW_GO_PKGS 里的包单独起一次 go test、包超时放宽到
# SLOW_GO_TIMEOUT，其余包仍是 go test 默认的 10 分钟（总指挥 2026-12-27：world 带 -race 单跑约 1000 s，
# sim 约 480 s，cmd/shj-sim 约 498 s，domain/inventory 在负载约 35 时约 653 s，开发机高负载时在完整检查里撞
# 10 分钟超时）。这里已有 4 个包，再加须先专门查清慢在哪里（总指挥 2026-12-27，ISS-361）。
SLOW_GO_PKGS := ./internal/sim ./internal/world ./cmd/shj-sim ./internal/domain/inventory
SLOW_GO_TIMEOUT := 20m
GO_TEST = SLOW_GO_PKGS="$(SLOW_GO_PKGS)" SLOW_GO_TIMEOUT=$(SLOW_GO_TIMEOUT) tools/checks/go_test.sh
# 不带 -race 再跑一遍的包（check-go-norace）：目录相对 server/。
NORACE_DIRS := internal/rules internal/sim cmd/shj-sim internal/gamedata/mapbake internal/world/aoi internal/world/scene
NORACE_PKGS := $(addprefix ./,$(addsuffix /...,$(NORACE_DIRS)))

# 检查的并行与日志（tools/checks/step.sh）：每个步骤的输出单独写到 CHECK_LOG_DIR/<步骤>.log。
CHECK_LOG_DIR := $(REPORTS)/check-logs
STEP := tools/checks/step.sh $(CHECK_LOG_DIR)

.PHONY: help check check-quick check-main check-gate gen-enums check-go-lint check-go-tests check-web check-misc \
	check-quick-go check-quick-web check-quick-fast check-cache-safety check-fmt check-vet check-staticcheck check-go-test check-go-norace check-cover \
	check-imports check-forbid check-ts check-size check-bench check-persist check-selftest check-data \
	test test-persist test-reconcile reconcile test-offline gen gen-ensure build bench bench-baseline \
	data-check design-check design-link maps assets asset-catalog assets-report \
	sim-combat sim-extreme sim-loot loot-check sim-growth sim-graduation sim-economy sim-ledger sim-repair-cap \
	deploy deploy-dry-run status logs down e2e hooks check-guard check-scripts ci workbench \
	telemetry-tail run bot bot-provision load-p1 load-p2 bot-assets range range-restart check-range check-cases

help: ## 列出全部目标
	@grep -E '^[a-z][a-z-]*:.*## ' $(MAKEFILE_LIST) | sed 's/:.*## /\t/' | sort

# ---------------------------------------------------------------- 检查

check: gen-ensure ## 推送前的全部检查：格式、vet、staticcheck、-race 单测、rules、sim、shj-sim 非 race 大样本检验、覆盖率、导入方向、禁用调用、TS 类型与 vitest、包体积、基准回退、公开仓库检查、脚本测试、data-check、试验场用例执行（check-cases）。Go 静态检查、Go 测试、前端、其余脚本四组并行，日志在 reports/check-logs/，基准在并行组之后单独跑（不被抢 CPU）。本机同一时间只跑一套（tools/checks/lock.sh），后来的排队
	@tools/checks/lock.sh $(MAKE) -s check-body

# 完整检查的正文，由 check 在拿到本机锁后调用；check-quick 不经过锁。
check-body:
	@mkdir -p $(CHECK_LOG_DIR) && rm -f $(CHECK_LOG_DIR)/*.log $(CHECK_LOG_DIR)/summary.tsv
	@rc=0; \
	$(MAKE) -s -k -j4 check-go-lint check-go-tests check-web check-misc || rc=1; \
	$(STEP) check-bench $(MAKE) -s check-bench || rc=1; \
	$(STEP) check-persist $(MAKE) -s check-persist || rc=1; \
	tools/checks/summary.sh $(CHECK_LOG_DIR) || rc=1; \
	if [ $$rc -ne 0 ]; then echo "make check: 失败"; exit 1; fi
	@echo "make check: 全部通过"

# 并行的四组（每组内顺序执行，一步失败不挡同组其余步骤；cover 依赖 go-norace 写的 cover.out，go 测试有失败就跳过）。
check-go-lint:
	@rc=0; for t in fmt vet staticcheck imports forbid; do $(STEP) check-$$t $(MAKE) -s check-$$t || rc=1; done; exit $$rc

check-go-tests:
	@rc=0; $(STEP) check-go-test $(MAKE) -s check-go-test || rc=1; \
	$(STEP) check-go-norace $(MAKE) -s check-go-norace || rc=1; \
	$(STEP) check-range $(MAKE) -s check-range || rc=1; \
	if [ $$rc -eq 0 ]; then $(STEP) check-cover $(MAKE) -s check-cover || rc=1; fi; exit $$rc

check-web:
	@rc=0; for t in ts size; do $(STEP) check-$$t $(MAKE) -s check-$$t || rc=1; done; exit $$rc

check-misc:
	@rc=0; for t in guard scripts cases data; do $(STEP) check-$$t $(MAKE) -s check-$$t || rc=1; done; exit $$rc

# data-check 作为检查步骤（DEC-2026-153③）：完整 make check 总跑，check-quick 在 data/ 有改动时跑。
check-data:
	@$(MAKE) -s data-check

# ---- 日常检查：只查改动涉及的部分（DEC-2026-134）。范围由 shj-check scope 算（server/cmd/shj-check/scope.go）。
# SINCE：上一次完整检查通过时的提交（变基后填变基前的 origin/main），范围＝自己的改动＋新进来的改动；
# 自己的改动或新进来的提交动了 proto/、server/internal/platform/、server/internal/rules/、server/go.mod、Makefile、
# web/budget.config.json 时，check-quick 自动改跑完整 make check。
check-quick: gen-ensure ## 日常检查：相对 origin/main 改动的 Go 包及依赖它们的包，web/proto 有改动才跑前端，data/ 有改动才跑 data-check，导入方向、禁用调用、gofmt、guard 总跑；Go 测试带 -short（sim 长仿真用例跳过），改 sim、rules 或战斗、掉落、经济配置时跑完整仿真；SINCE=<提交> 指定起点
	@tools/checks/quick.sh

check-main: gen-ensure ## 兜底：在 main 上跑全量检查，不带 -short，含 sim 长仿真用例（主持人约每合入 5 个提交跑一次，失败立即停合入先修）
	@branch="$$(git rev-parse --abbrev-ref HEAD)"; \
	if [ "$$branch" != "main" ] && [ -z "$${CHECK_MAIN_ANY_BRANCH:-}" ]; then \
		echo "check-main 只在 main 上跑，当前分支是 $$branch（确要在别处跑：CHECK_MAIN_ANY_BRANCH=1）"; exit 1; fi
	@$(MAKE) check

# quick 的三组并行目标，范围由 quick.sh 通过变量传进来：GO_ALL（1＝全部包）、GO_PKGS、GO_NORACE。
GO_TARGET = $(if $(filter 1,$(GO_ALL)),./...,$(GO_PKGS))
# check-quick 不加锁，与别的工作叠在一起时把机器负载顶到 150 上下（总指挥 2026-12-15）：
# 它的 go test 限制同时测试的包数，默认 2，可用 QUICK_GO_P=<n> 覆盖。完整检查不受影响。
QUICK_GO_P ?= 2
# 总指挥 2026-12-25：check-quick 的 Go 测试带 -short，sim 包的长仿真用例（testing.Short() 跳过）留给
# check-main（完整 make check 不带 -short）。本分支自己的改动动了 server/internal/sim、rules 或战斗、掉落、
# 经济配置（data/config 下 combat skill class monster loot item affix set soul realm eco prod commerce，
# 及 npc/shops.yaml、npc/offers.yaml、常驻奖励 quest/ activity/ achieve/；清单在 server/cmd/shj-check/scope.go 的 simFullPaths）时，
# quick.sh 传 SIM_FULL=1，去掉 -short 跑完整仿真。
QUICK_SHORT = $(if $(filter 1,$(SIM_FULL)),,-short)

check-quick-fast:
	@rc=0; for t in fmt imports forbid guard; do $(STEP) check-$$t $(MAKE) -s check-$$t || rc=1; done; exit $$rc

check-quick-go:
	@rc=0; \
	$(STEP) check-vet go -C $(GO_DIR) vet $(GO_TARGET) || rc=1; \
	$(STEP) check-staticcheck $(STATICCHECK) $(GO_TARGET) || rc=1; \
	$(STEP) check-go-test $(OFFLINE_ENV) $(GO_TEST) -race $(QUICK_SHORT) -p $(QUICK_GO_P) $(STAMP_LDFLAGS) -- $(GO_TARGET) || rc=1; \
	norace="$(if $(filter 1,$(GO_ALL)),$(NORACE_PKGS),$(GO_NORACE))"; \
	if [ -n "$$norace" ]; then $(STEP) check-go-norace $(OFFLINE_ENV) $(GO_TEST) $(QUICK_SHORT) -p $(QUICK_GO_P) $(STAMP_LDFLAGS) -- $$norace || rc=1; fi; \
	case " $(GO_TARGET) " in *shj-gameserver*|*memstore*|*" ./... "*) $(STEP) check-range $(MAKE) -s check-range || rc=1;; esac; exit $$rc

check-quick-web:
	@rc=0; for t in ts size; do $(STEP) check-$$t $(MAKE) -s check-$$t || rc=1; done; exit $$rc

check-cache-safety: ## 缓存安全检查：Go 测试缓存对读取的文件与环境变量是否失效，数据戳是否覆盖测试读的 server/ 以外的文件（P1-D22）
	tools/checks/cache_safety.sh

check-fmt: ## gofmt 格式检查
	@unformatted="$$(cd $(GO_DIR) && gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt 未通过:"; echo "$$unformatted"; exit 1; fi

check-vet: ## go vet
	go -C $(GO_DIR) vet ./...

check-staticcheck: ## staticcheck（版本固定在 server/go.mod 的 tool 段）
	$(STATICCHECK) ./...

check-go-test: ## Go 单元测试，带 -race，只查竞态、不出覆盖率（覆盖率由 check-go-norace 出，见 ISS-361），不连开发机，用 Go 测试缓存（外部输入由数据戳进缓存键，见 STAMP_LDFLAGS）
	$(OFFLINE_ENV) $(GO_TEST) -race $(STAMP_LDFLAGS) -- ./...

check-go-norace: ## 覆盖率（reports/cover.out，set 模式）在这一轮出：COVER_DIRS 的包不带 -race 跑并写覆盖率（总指挥 2026-12-27，ISS-361：-race 下覆盖率只能用 atomic 模式，热循环慢 30 倍以上）；rules、sim、shj-sim、mapbake、world/aoi、world/scene 包不带 -race 再跑一遍：只在非 race 构建下运行的大样本检验（//go:build !race；-race 下 sim、shj-sim、world 只跑冒烟样本；world/aoi 网格对照 1000 tick、world/scene 弱网 8 种子）
	@mkdir -p $(REPORTS)
	$(OFFLINE_ENV) $(GO_TEST) $(STAMP_LDFLAGS) -coverprofile=../$(REPORTS)/cover.out -- $(NORACE_PKGS) $(COVER_PKGS)

# 覆盖率（DEC-2026-172，用户决定）：日常 check、check-quick、check-main 只报告、不改退出码；
# 阶段门禁、大版本与正式上线前跑 make check-gate（COVER_STRICT=1），不达标就失败。
COVER_STRICT ?=
check-cover: ## 覆盖率报告：rules、asset、domain 每个包对照 80%（读 reports/cover.out）；日常只报告，COVER_STRICT=1 时不达标即失败
	@if [ "$(COVER_STRICT)" = 1 ]; then \
		$(CHECK) cover -profile ../$(REPORTS)/cover.out -min $(COVER_MIN) -dirs $(COVER_DIRS); \
	else \
		$(CHECK) cover -profile ../$(REPORTS)/cover.out -min $(COVER_MIN) -dirs $(COVER_DIRS) || \
			echo "覆盖率未达 $(COVER_MIN)%：日常只报告、不挡合入（DEC-2026-172）；门禁与上线前 make check-gate 强制"; \
	fi

check-gate: ## 门禁检查：完整 make check，并强制覆盖率 80%（DEC-2026-172：阶段门禁、大版本、正式上线前跑）
	@COVER_STRICT=1 $(MAKE) check

check-cases: ## 执行仓库里全部试验场用例（*.testcase.yaml，P1-D17、TR-25）：经 combattest 无头跑，逐条报 PASS/WARN/FAIL，失败写明用例 ID 与文件；配置哈希不一致只提示（data-check 只做 Schema 校验）
	go -C $(GO_DIR) run ./cmd/shj-cases -root $(CURDIR)

check-range: ## 本机试验场构建（-tags shjrange，P1-D15）：vet、staticcheck 与 TestRange* 测试（内存存储只在这个构建里，见 server/cmd/shj-gameserver/storage.go）
	go -C $(GO_DIR) vet -tags shjrange ./cmd/shj-gameserver/ ./internal/persist/memstore/
	$(STATICCHECK) -tags shjrange ./cmd/shj-gameserver/
	$(OFFLINE_ENV) go -C $(GO_DIR) test -race -count=1 -tags shjrange -run '^TestRange' ./cmd/shj-gameserver/

check-imports: ## 导入方向：公式库只依赖标准库、platform 与公式库；content 只依赖 combat/api、rules、platform，只有 cmd 导入 content；谁也不依赖 gateway、api、gmapi
	$(CHECK) imports -root .

check-forbid: ## 禁用调用：rules、world、domain、content 不直接调用 time.Now、不导入 math/rand
	$(CHECK) forbid -root .

check-ts: ## TypeScript：web 走 pnpm -C web check；其余工作区有脚本时跑类型检查、lint、vitest
	@if [ ! -d node_modules ]; then echo "缺 node_modules：先执行 pnpm install"; exit 1; fi
	@# web 的统一入口：检查规则、两套 tsconfig 的类型检查、vitest、正式构建（C 线他方请求）
	pnpm -C web check
	pnpm -r --filter '!@shj/web' --if-present run typecheck
	pnpm -r --filter '!@shj/web' --if-present run lint
	@# e2e 的 test 打开发机上部署的工作台，只由 make e2e 运行，不进 make check
	pnpm -r --filter '!@shj/web' --filter '!@shj/e2e' --if-present run test

check-size: ## 客户端包体积预算（P0-C02 的 budget 脚本，读 check-ts 刚构建的 web/dist）
	@if grep -q '"budget"' web/package.json 2>/dev/null; then pnpm -C web run budget; \
	else echo "包体积预算：web 还没有 budget 脚本（P0-C02 提供），本步跳过"; fi

check-bench: gen-ensure ## 基准回退：在开发机一次性容器里跑基准，与 tools/bench/baseline-linux-arm64.txt 比较（默认慢超过 30%，个别项见 tools/bench/overrides.txt）；开发机连不上则跳过、不失败；check-main（完整 make check）才跑，check-quick 不跑
	@if ! grep -rqs --include='*_test.go' '^func Benchmark' $(GO_DIR); then echo "基准回退：仓库里还没有基准测试，本步跳过"; exit 0; fi; \
	if [ ! -f $(BENCH_BASELINE) ]; then echo "基准回退：没有 $(BENCH_BASELINE)，本步跳过"; exit 0; fi; \
	mkdir -p $(REPORTS); rc=0; \
	if [ -n "$(SHJ_DEV_HOST)" ] && [ -s '$(SECRETS_DIR)/.db-password' ]; then $(STORE_ENV) tools/checks/bench_remote.sh $(REPORTS)/bench.txt || rc=$$?; \
	else tools/checks/bench_remote.sh $(REPORTS)/bench.txt || rc=$$?; fi; \
	if [ $$rc -eq 10 ]; then exit 0; fi; if [ $$rc -ne 0 ]; then exit $$rc; fi; \
	$(CHECK) bench -old ../$(BENCH_BASELINE) -new ../$(REPORTS)/bench.txt -max-slowdown $(BENCH_MAX_SLOWDOWN) -overrides ../$(BENCH_OVERRIDES) -caps ../$(BENCH_CAPS)

# P2-B04：故障注入的持续集成入口。开发机库连不上（没设 SHJ_DEV_HOST、没有口令文件、端口不通）时记“跳过”，不算失败。
check-persist: ## make test-persist 作为检查步骤（check-main 跑）；开发机库连不上则跳过、不失败
	@if [ -z "$(SHJ_DEV_HOST)" ] || [ ! -s '$(SECRETS_DIR)/.db-password' ]; then echo "test-persist：跳过（没有 SHJ_DEV_HOST 或口令文件）"; exit 0; fi; \
	if ! nc -z -w 5 $(SHJ_DEV_HOST) $(DB_PORT) >/dev/null 2>&1; then echo "test-persist：跳过（开发机库连不上）"; exit 0; fi; \
	$(MAKE) -s test-persist

check-guard: ## 公开仓库检查：跟踪的文件与全部历史里没有设计文档、美术原图；当前文件里没有不在白名单的图片（tools/checks/image_allowlist.txt）、内网地址、口令、令牌
	tools/checks/guard.sh tracked

check-scripts: ## 脚本测试：生成代码与依赖过期检测、提交前检查与密钥扫描、design-link、部署脚本演练端口、design-check 与交叉核对、测试缓存安全
	tools/checks/cache_safety.sh
	tools/checks/guard_test.sh
	tools/crosscheck/design_check_test.sh
	deploy/deploy_test.sh
	tools/checks/data_step_test.sh
	tools/checks/exit_code_test.sh
	tools/checks/lock_test.sh
	tools/checks/ensure_test.sh
	tools/checks/bench_remote_test.sh

hooks: ## 安装提交前检查（设计文档、美术原图、内网地址、口令不进 git）
	git config core.hooksPath tools/hooks
	@echo "已安装：git 提交前执行 tools/hooks/pre-commit"

ci: ## 持续集成执行的全部步骤：生成后无差异、离线测试、其余检查、设计核对（无设计文档时跳过）
	$(MAKE) gen
	@if [ -n "$$(git status --porcelain)" ]; then echo "make gen 之后工作区有差异："; git status --porcelain; exit 1; fi
	$(MAKE) test-offline
	$(MAKE) check
	@if [ -d design ]; then $(MAKE) design-check; else echo "design-check 跳过：持续集成里没有设计文档目录（只在开发机上，AGENTS.md §9）"; fi

check-selftest: ## make check 的自检：未格式化的 Go 文件、有类型错误的 TS 文件各使检查失败
	tools/checks/selftest.sh

bench: ## 跑全部 Go 基准测试，结果写到 reports/bench.txt
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) test -run '^$$' -bench . -benchmem -count 5 ./... > $(REPORTS)/bench.txt

bench-baseline: bench ## 把本次基准结果存成本平台的基线（提交前确认机器空闲）
	@mkdir -p tools/bench
	cp $(REPORTS)/bench.txt $(BENCH_LOCAL_BASELINE)
	@echo "基线已写入 $(BENCH_LOCAL_BASELINE)（check-bench 比的是 $(BENCH_BASELINE)）"

# ---------------------------------------------------------------- 测试

test: ## 全部测试，含连接开发机 PostgreSQL 与 Redis 的集成测试
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）；离线请用 make test-offline"; exit 1; }
	@test -s '$(SECRETS_DIR)/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy，或用 make test-offline"; exit 1; }
	@$(MAKE) -s gen-ensure
	@# shj-bot 的连开发机套件（P1-D09）几个包并行合计数分钟，放宽 go test 默认的 10 分钟包超时
	@$(STORE_ENV) go -C $(GO_DIR) test -race -count=1 -timeout 20m ./...
	pnpm -r --if-present run test

test-persist: ## 只跑 server/internal/persist 全部子包的连开发机测试（默认并发，-count=1）
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@test -s '$(SECRETS_DIR)/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy"; exit 1; }
	@$(MAKE) -s gen-ensure
	@$(STORE_ENV) go -C $(GO_DIR) test -count=1 $(GOTESTFLAGS) ./internal/persist/...

test-reconcile: ## 只跑资产对账工具（P2-D12）的测试，含连开发机临时 schema 的夹具库测试（-count=1）
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@test -s '$(SECRETS_DIR)/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy"; exit 1; }
	@$(MAKE) -s gen-ensure
	@$(STORE_ENV) go -C $(GO_DIR) test -count=1 $(GOTESTFLAGS) ./cmd/shj-reconcile/...

test-offline: gen-ensure ## 不连开发机的测试：集成测试跳过并说明原因
	$(OFFLINE_ENV) go -C $(GO_DIR) test -race -count=1 ./...
	pnpm -r --if-present run test

# ---------------------------------------------------------------- 协议与构建

golden-update: gen-ensure ## 重新生成全部金样例与协议台账（timeline formal_manuals、账号金样例、published.txt）；改了协议或绑定后跑，再核对 git diff
	go -C $(GO_DIR) test ./internal/gamedata/bind/ -run TestFormalManualsGolden -update
	go -C $(GO_DIR) test ./internal/gen/protogolden/ -update
	go -C $(GO_DIR) test ./internal/gen/protocontract/ -run TestPublishedLedger -update
	@$(MAKE) -s gen-enums

# web 的枚举表（web/src/protocol/enums.ts）由账号金样例的 enums 段生成；加了错误码后 golden-update 与 gen 都会顺带重生成。
gen-enums: ## 由 proto/shj/v1/testdata/account_golden.json 重新生成 web/src/protocol/enums.ts
	@if grep -q '"@bufbuild/protobuf"' web/package.json; then (cd web && node scripts/gen-proto-enums.ts); fi

gen: ## buf lint 后由 proto 生成 Go（server/internal/gen）与 TypeScript（web/src/gen、ops/src/gen）；只用本地插件
	@test -x ops/node_modules/.bin/protoc-gen-es || { echo "缺 protoc-gen-es：先执行 pnpm install"; exit 1; }
	buf lint
	rm -rf $(GO_DIR)/internal/gen/pb web/src/gen/shj ops/src/gen/shj
	buf generate
	@# web 还没声明生成代码的运行时依赖时先不放生成物，免得 web 的类型检查失败（C 线他方请求）。
	@if ! grep -q '"@bufbuild/protobuf"' web/package.json; then rm -rf web/src/gen/shj; \
		echo "web/package.json 还没有 @bufbuild/protobuf 依赖，暂不生成 web/src/gen"; fi
	@tools/checks/ensure.sh stamp-gen
	@$(MAKE) -s gen-enums

# 检查与构建前自动检测依赖与生成代码是否过期（tools/checks/ensure.sh）：pnpm-lock.yaml 的哈希与
# node_modules 里的戳不同、node_modules 缺失时 pnpm install --frozen-lockfile；proto 与 buf 配置的哈希
# 与生成目录里的戳不同、戳或生成目录缺失时 make gen。check、check-quick、check-main 都经由它。
gen-ensure:
	@tools/checks/ensure.sh

build: gen-ensure ## 构建 server/cmd 下全部程序到 server/bin，带提交哈希、构建时间、配置哈希
	@mkdir -p $(GO_DIR)/bin
	go -C $(GO_DIR) build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

# 本机游戏服（P1-D11）的运行目录：GM 口令与埋点密钥没写在 .env 时生成在这里（/var/ 不进 git）。
RUN_DIR := var/run

run: build ## 本机起游戏服（P1-D11）：连开发机的 PostgreSQL 与 Redis，先执行迁移；玩家端口 127.0.0.1:18030（账号接口、/ws、埋点上报、/healthz），GM 端口 127.0.0.1:18040；Ctrl-C 让在线角色离开并存档后退出
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@test -s '$(SECRETS_DIR)/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy"; exit 1; }
	@mkdir -p $(RUN_DIR) && umask 077 && for f in gm-key anon-key; do \
		[ -s $(RUN_DIR)/$$f ] || openssl rand -hex 24 > $(RUN_DIR)/$$f; done
	@export SHJ_ENV="$${SHJ_ENV:-dev}" \
		SHJ_DATABASE_URL="$${SHJ_DATABASE_URL:-postgres://shj:$(DB_PASSWORD)@$(SHJ_DEV_HOST):$(DB_PORT)/shj?sslmode=disable}" \
		SHJ_REDIS_URL="$${SHJ_REDIS_URL:-redis://:$(REDIS_PASSWORD)@$(SHJ_DEV_HOST):$(REDIS_PORT)/0}" \
		SHJ_ALLOWED_ORIGINS="$${SHJ_ALLOWED_ORIGINS:-http://localhost:5173,http://127.0.0.1:5173}" \
		SHJ_GM_KEY="$${SHJ_GM_KEY:-$$(cat $(RUN_DIR)/gm-key)}" \
		SHJ_TELEMETRY_ANON_KEY="$${SHJ_TELEMETRY_ANON_KEY:-$$(cat $(RUN_DIR)/anon-key)}" \
		SHJ_TELEMETRY_DIR="$${SHJ_TELEMETRY_DIR:-var/telemetry}" \
		SHJ_GAME_ADDR="$${SHJ_GAME_ADDR:-127.0.0.1:18030}" SHJ_GM_ADDR="$${SHJ_GM_ADDR:-127.0.0.1:18040}" \
		SHJ_CONFIG_DIR="$(CURDIR)/data/config" SHJ_NODE_ID="$${SHJ_NODE_ID:-local}" SHJ_ID_NODE="$${SHJ_ID_NODE:-2}"; \
		$(GO_DIR)/bin/shj-gameserver migrate && exec $(GO_DIR)/bin/shj-gameserver serve

range: gen-ensure ## 本机试验场（P1-D15）：单进程游戏服（内存存储，不连数据库与 Redis，只听 127.0.0.1:18030 / 18040）、web（127.0.0.1:5173）与 ops（127.0.0.1:5174）开发服务；自动建测试角色进私有试验场并放一个木桩，免登录入口 POST /range/v1/enter，重新加载配置 POST /range/v1/reload-config；改了代码 make range-restart 重编重启；Ctrl-C 全部退出
	@tools/range/run.sh

range-restart: ## 让 make range 里的游戏服重新编译并重启（改了行为模块等代码后用）
	@test -s var/range/server.pid || { echo "make range 没有在运行（var/range/server.pid 不存在）"; exit 1; }
	@kill -TERM "$$(cat var/range/server.pid)" && echo "已通知重启：make range 的窗口里重新编译并启动"

# ---------------------------------------------------------------- 配置与设计核对

data-check: ## 校验 data/config（shj-cfg check：26 项 CFG-CHK、试验场用例与装配方案；阻塞级失败时退出码非零）
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) run ./cmd/shj-cfg check -config $(CURDIR)/data/config -schema $(CURDIR)/data/schema -root $(CURDIR) -json $(CURDIR)/$(REPORTS)/data-check.json

design-check: ## 设计文档校验脚本与三方交叉核对（设计文档表格、公式库期望文件、配置生成值；P0-D13），报表写到 reports/design-check.md
	tools/crosscheck/design_check.sh

design-link: ## 在 git worktree 里把 design/ 和 art/ 链到 SHJ_DESIGN_DIR（没写在本目录 .env 时读主检出目录的 .env）
	@main_wt="$$(git worktree list --porcelain | sed -n '1s/^worktree //p')"; \
	dir="$${SHJ_DESIGN_DIR:-}"; \
	if [ -z "$$dir" ] && [ -f "$$main_wt/.env" ]; then dir="$$(sed -n 's/^SHJ_DESIGN_DIR=//p' "$$main_wt/.env" | tail -1)"; fi; \
	if [ -z "$$dir" ]; then echo "没有设置 SHJ_DESIGN_DIR（设计文档所在的主检出目录），写进 .env 后再执行"; exit 1; fi; \
	if [ ! -d "$$dir" ]; then echo "SHJ_DESIGN_DIR=$$dir 不是目录"; exit 1; fi; \
	if [ "$$(cd "$$dir" && pwd -P)" = "$$(pwd -P)" ]; then echo "这里就是主检出目录，不需要链接"; exit 0; fi; \
	for p in $(DESIGN_PATHS); do \
		if [ -e "$$p" ] || [ -L "$$p" ]; then continue; fi; \
		if [ -e "$$dir/$$p" ]; then ln -s "$$dir/$$p" "$$p" && echo "链接 $$p -> $$dir/$$p"; fi; \
	done

maps: ## 烘焙全部地图（shj-mapbake）：data/maps/<id>/map.yaml → dist/maps/<id>/ 的 map.bake.json、map.probes.json、map.debug.svg（不进 git）；test_ 样例地图不跑距离类规则（map_type: TEST_RANGE 的试验场场地照跑）
	go -C $(GO_DIR) run ./cmd/shj-mapbake -maps $(CURDIR)/data/maps -out $(CURDIR)/dist/maps -config $(CURDIR)/data/config -schema $(CURDIR)/data/schema

bot: ## 机器人（P1-D09）：连开发机（SHJ_DEV_HOST:18020）跑 N 个机器人 DURATION 时长，BEHAVIOR=hunt|route，结果写到 reports/bot-run.json；账号取 var/bot/accounts.json，不够先 make bot-provision
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) run ./cmd/shj-bot run -accounts '$(BOT_ACCOUNTS)' -n $${N:-10} -duration $${DURATION:-2m} -behavior $${BEHAVIOR:-hunt} -out ../$(REPORTS)/bot-run.json

load-p1: ## 负载观察（P1-D13）：开发机上跑 N（默认 100）个机器人 DURATION（默认 10m），再用 shj-bot report 出 reports/load-p1.md；服务端循环指标给 LOAD_SERVER_METRICS（JSON），被测机硬件给 SHJ_LOAD_HARDWARE，缺任一必填字段报告失败
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@mkdir -p $(REPORTS)
	rc=0; go -C $(GO_DIR) run ./cmd/shj-bot run -accounts '$(BOT_ACCOUNTS)' -n $${N:-100} -duration $${DURATION:-10m} -behavior hunt -out ../$(REPORTS)/load-p1-run.json || rc=$$?; \
	go -C $(GO_DIR) run ./cmd/shj-bot report -run ../$(REPORTS)/load-p1-run.json \
		$${LOAD_SERVER_METRICS:+-server $$LOAD_SERVER_METRICS} $$(test -f $(REPORTS)/bench.txt && echo -bench ../$(REPORTS)/bench.txt) \
		-out ../$(REPORTS)/load-p1.md -json ../$(REPORTS)/load-p1.json && exit $$rc

load-p2: ## 负载（P2-D11）：开发机上跑 N（默认 100）个机器人 DURATION（默认 2h）刷怪捡装脚本（loot：打怪、拾取、背包满回营地卖凡品与存仓），再用 shj-bot report-p2 出 reports/load-p2.md 与 load-p2.json（异常退出、错误码分布、资产命令延迟分位、卡死次数）；STALL=卡死判定窗口（默认 60s）
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@mkdir -p $(REPORTS)
	rc=0; go -C $(GO_DIR) run ./cmd/shj-bot run -accounts '$(BOT_ACCOUNTS)' -n $${N:-100} -duration $${DURATION:-2h} -behavior loot -stall $${STALL:-60s} -out ../$(REPORTS)/load-p2-run.json || rc=$$?; \
	go -C $(GO_DIR) run ./cmd/shj-bot report-p2 -run ../$(REPORTS)/load-p2-run.json -out ../$(REPORTS)/load-p2.md -json ../$(REPORTS)/load-p2.json && exit $$rc

bot-assets: ## 资产套件（P2-D11）：开发机上跑 SUITE=dup|race|reconnect|all（默认 all）：同一 request_id 重放只生效一次（TX-001）、两人抢拾取只一人得（ITEM-001）、资产命令后立即断线重连能查到确定结果；结果写 reports/bot-assets.json，任一套件不通过退出码非零
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) run ./cmd/shj-bot assets -accounts '$(BOT_ACCOUNTS)' -suite $${SUITE:-all} -out ../$(REPORTS)/bot-assets.json

bot-provision: ## 机器人账号池补到 N 个（默认 100）：只走 GM 批量建号（需环境变量 SHJ_GM_KEY，不回退到玩家注册，P2-B17），每个账号建好角色
	@test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DEV_HOST（写在 .env）"; exit 1; }
	go -C $(GO_DIR) run ./cmd/shj-bot provision -accounts '$(BOT_ACCOUNTS)' -n $${N:-100}

telemetry-tail: ## 查看最近的埋点事件（P1-D10）：读 SHJ_TELEMETRY_DIR（默认 var/telemetry）最新一天的落盘文件，按发生时间排序；N=条数（默认 20），EVENT=只看某个事件名
	@dir="$${SHJ_TELEMETRY_DIR:-var/telemetry}"; \
	day=$$(ls -1 "$$dir" 2>/dev/null | grep -E '^[0-9]{4}-[0-9]{2}-[0-9]{2}$$' | sort | tail -n 1); \
	if [ -z "$$day" ]; then echo "没有落盘文件：$$dir"; exit 0; fi; \
	cat "$$dir/$$day/"$${EVENT:-*}.jsonl 2>/dev/null | sort | tail -n "$${N:-20}"

# ---------------------------------------------------------------- 素材

assets: ## 转换 Flare 素材、生成占位图与资源清单到 web/public/packs（不进 git）；未登记许可的美术图默认跳过并警告，ASSETS_STRICT=1 时报错
	@if [ -n "$${SHJ_FLARE_DIR:-}$${SHJ_REF_DIR:-}" ]; then pnpm -C tools/assetpack run build:flare; \
	else echo "没有设置 SHJ_FLARE_DIR 或 SHJ_REF_DIR：跳过 Flare 转换，只生成占位图"; fi
	pnpm -C tools/placeholder run build
	pnpm -s -C tools/placeholder run catalog

asset-catalog: ## 资源总表 art/CATALOG.csv（只在本机，不进 git）：每个资源 ID 的中文名、用在哪、状态、运行文件、定稿源文件、工作目录、许可行、皮肤；读 make assets 产出的资源清单
	pnpm -s -C tools/placeholder run catalog

assets-report: ## 列出资源清单里还是占位的资源
	pnpm -s -C tools/placeholder run report

# ---------------------------------------------------------------- 仿真

sim-combat: ## 战斗矩阵、PVP 对局时长、八功法输出比报告（P0-D11），普通怪击杀时长与出生武器（ISS-305①），CBT-B05 开局×地形×策略、跨档与 5v5 报告（P1-D18）与连续指标（P2-F01，ISS-182，越界只报告）
	@mkdir -p $(REPORTS)/sim
	cd server && go build -o ../$(REPORTS)/sim/shj-sim ./cmd/shj-sim
	@for c in matrix duel rotation ttk; do \
		$(REPORTS)/sim/shj-sim $$c -config data/config -seed $${SEED:-1} -out $(REPORTS)/sim/$$c.md -json $(REPORTS)/sim/$$c.json || exit 1; \
		echo "$(REPORTS)/sim/$$c.md"; \
	done
	$(REPORTS)/sim/shj-sim duel -b05 -config data/config -seed $${SEED:-1} -seeds $${B05_SEEDS:-200} -out $(REPORTS)/sim/b05.md -json $(REPORTS)/sim/b05.json
	@echo "$(REPORTS)/sim/b05.md"
	$(REPORTS)/sim/shj-sim b05-continuous -config data/config -seed $${SEED:-1} -out $(REPORTS)/sim/b05-continuous.md -json $(REPORTS)/sim/b05-continuous.json
	@echo "$(REPORTS)/sim/b05-continuous.md"

sim-extreme: ## CBT-B03 八功法极端合法构筑 G3/G1 扫描（P1-D19），写到 reports/sim/extreme.md、.json
	@mkdir -p $(REPORTS)/sim
	cd server && go build -o ../$(REPORTS)/sim/shj-sim ./cmd/shj-sim
	$(REPORTS)/sim/shj-sim extreme -config data/config -seed $${SEED:-1} -out $(REPORTS)/sim/extreme.md -json $(REPORTS)/sim/extreme.json
	@echo "$(REPORTS)/sim/extreme.md"

SHJ_SIM = go -C $(GO_DIR) run ./cmd/shj-sim

sim-loot: ## 掉落蒙特卡洛、尾部池、生成合法性、来源可达性与碎片供需报告（P0-D12），写到 reports/sim-loot.md、.json
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) loot -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/sim-loot.md -json $(CURDIR)/$(REPORTS)/sim-loot.json

LOOT_CHECK ?= offline

loot-check: ## 掉落抽样核对（P2-D10）：默认离线 100 万次固定种子（含区域妖王归属），LOOT_CHECK=db 读 $$SHJ_DATABASE_URL 的掉落审计；报告写到 reports/loot-check.md
	@mkdir -p $(REPORTS)
	go -C $(GO_DIR) run ./cmd/shj-lootcheck $(LOOT_CHECK) -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/loot-check.md

RECONCILE_ARGS ?=

reconcile: gen-ensure ## 资产对账报告（P2-D12）：只读事务读 $$SHJ_DATABASE_URL（未设置时连开发机 PostgreSQL），核对实例位置唯一、钱包总账、生成根事件、堆叠账本与到期清理，按来源与业务类型汇总产出；报告写到 reports/reconcile.md，有差异时退出码 3；RECONCILE_ARGS 传 -since 24h、-alert-log 等
	@mkdir -p $(REPORTS)
	@url="$${SHJ_DATABASE_URL:-}"; \
	if [ -z "$$url" ]; then \
		test -n "$(SHJ_DEV_HOST)" || { echo "没有设置 SHJ_DATABASE_URL 或 SHJ_DEV_HOST（写在 .env）"; exit 1; }; \
		test -s '$(SECRETS_DIR)/.db-password' || { echo "缺 deploy/.db-password：先执行 make deploy"; exit 1; }; \
		url="postgres://shj:$(DB_PASSWORD)@$(SHJ_DEV_HOST):$(DB_PORT)/shj?sslmode=disable"; \
	fi; \
	SHJ_DATABASE_URL="$$url" go -C $(GO_DIR) run -ldflags "$(LDFLAGS)" ./cmd/shj-reconcile \
		-config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/reconcile.md $(RECONCILE_ARGS)

sim-growth: ## 成长时间报告（P0-D12），写到 reports/sim-growth.md、.json
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) growth -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/sim-growth.md -json $(CURDIR)/$(REPORTS)/sim-growth.json

sim-ledger: ## 奖励总账报告（P0-D13），写到 reports/sim-ledger.md、.json
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) ledger -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/sim-ledger.md -json $(CURDIR)/$(REPORTS)/sim-ledger.json

sim-repair-cap: ## 兽魂维修上限核对报告（P0-D13，P0-G08 待核项），写到 reports/sim-repair-cap.md、.json
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) repair-cap -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/sim-repair-cap.md -json $(CURDIR)/$(REPORTS)/sim-repair-cap.json

SIM_SAMPLES ?= 0

sim-graduation: ## 毕业周期与 G2/G3 待核项报告（P0-D14），写到 reports/sim-graduation.md、.json；门禁全量：make sim-graduation SIM_SAMPLES=1000000
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) graduation -config $(CURDIR)/data/config -samples $(SIM_SAMPLES) -out $(CURDIR)/$(REPORTS)/sim-graduation.md -json $(CURDIR)/$(REPORTS)/sim-graduation.json

sim-economy: ## 365 日经济模拟骨架基准场景与每日账本（P0-D14），写到 reports/sim-economy.md、.json
	@mkdir -p $(REPORTS)
	$(SHJ_SIM) economy -config $(CURDIR)/data/config -out $(CURDIR)/$(REPORTS)/sim-economy.md -json $(CURDIR)/$(REPORTS)/sim-economy.json

# ---------------------------------------------------------------- 数值工作台

workbench: gen-ensure ## 本机起数值工作台计算接口（P0-D15），只监听 127.0.0.1:18000（端口见 deploy/PORTS.md）
	SHJ_WORKBENCH_ADDR=127.0.0.1:18000 go -C $(GO_DIR) run ./cmd/shj-workbench -config ../data/config

# ---------------------------------------------------------------- 开发机

deploy: ## 构建并部署到开发机：PostgreSQL、Redis、游戏服（先迁移，失败不切换版本）、玩家网页与样张页、工作台与 GM 页面，最后跑 deploy/smoke.sh（端口见 deploy/PORTS.md）
	deploy/deploy.sh up

deploy-dry-run: ## 只打印部署计划与端口，不连开发机
	deploy/deploy.sh --dry-run

status: ## 开发机上的容器状态
	deploy/deploy.sh status

logs: ## 跟踪开发机上的服务日志
	deploy/deploy.sh logs

down: ## 停掉开发机上的栈
	deploy/deploy.sh down

e2e: ## 浏览器端到端测试（脚本由 P0-C12 编写）
	@# 选角与建角用例的固定账号存在主检出目录的 var/e2e/（不进 git），各 worktree 共用，避免每次注册撞上按 IP 限次
	@if grep -q '"e2e"' e2e/package.json 2>/dev/null; then SHJ_E2E_ACCOUNTS='$(E2E_ACCOUNTS)' pnpm -C e2e run e2e; \
	else echo "e2e 还没有测试脚本（P0-C12 编写）"; exit 1; fi
