# 《山海玄劫》构建入口。目标名由 P0-S01 定下；目标体由 P0-D01 填写。
# 还没实现的目标会报错退出，不会假装成功。

SHELL := /bin/bash
GO_DIR := server

# 设计文档与美术原图：只在主检出目录里，worktree 里用 design-link 链过来。
DESIGN_PATHS := 00_governance 01_product 02_requirements 03_content 04_ux \
	05_technology 06_data 07_qa 08_operations archive reviews DESIGN_INDEX.md art

-include .env
export

.PHONY: check test test-offline gen data-check design-check design-link \
	assets assets-report deploy e2e help

help: ## 列出全部目标
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | sed 's/:.*## /\t/'

check: ## 格式、静态检查、单元测试（P0-D01 补齐静态检查、覆盖率、包体积预算）
	@cd $(GO_DIR) && unformatted="$$(gofmt -l .)" && \
		if [ -n "$$unformatted" ]; then echo "gofmt 未通过:"; echo "$$unformatted"; exit 1; fi
	cd $(GO_DIR) && go vet ./...
	cd $(GO_DIR) && go test -race -count=1 ./...

test: ## 全部测试，含连接开发机的集成测试
	@echo "make test 由 P0-D01 实现"; exit 1

test-offline: ## 不连开发机的测试
	cd $(GO_DIR) && go test -race -count=1 ./...

gen: ## 由 proto 生成 Go 与 TypeScript 代码
	@echo "make gen 由 P0-D01 实现"; exit 1

data-check: ## 校验 data/config
	@echo "make data-check 由 P0-D01 实现"; exit 1

design-check: ## 设计文档、公式库期望文件、配置三方核对
	@echo "make design-check 由 P0-D01 实现"; exit 1

design-link: ## 在 git worktree 里把设计文档和 art/ 链到主检出目录
	@main="$${SHJ_DESIGN_DIR:-$$(git worktree list --porcelain | sed -n '1s/^worktree //p')}"; \
	if [ "$$main" = "$$(pwd -P)" ]; then echo "这里就是主检出目录，不需要链接"; exit 0; fi; \
	for p in $(DESIGN_PATHS); do \
		if [ -e "$$p" ] || [ -L "$$p" ]; then continue; fi; \
		if [ -e "$$main/$$p" ]; then ln -s "$$main/$$p" "$$p" && echo "链接 $$p -> $$main/$$p"; fi; \
	done

assets: ## 从上游 Flare 素材生成资源包
	@echo "make assets 由 P0-D01 实现"; exit 1

assets-report: ## 列出还是占位的资源
	@echo "make assets-report 由 P0-D01 实现"; exit 1

deploy: ## 部署到开发机
	@echo "make deploy 由 P0-D01 实现"; exit 1

e2e: ## 浏览器端到端测试
	@echo "make e2e 由 P0-D01 实现"; exit 1
