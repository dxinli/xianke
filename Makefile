# 全仓唯一构建入口：常用目标留在这里，分类实现放 script/make-rules/*.mk。
# 工具链：mise.toml 固定生成器/linter 版本；Go 不在 mise 里，由 go.mod 的 toolchain 行决定。
SHELL := /bin/bash

# 默认动作先规划再执行：tidy → gen → format → lint → test → docs → build。
.DEFAULT_GOAL := all

include script/make-rules/common.mk
include script/make-rules/tools.mk
include script/make-rules/golang.mk
include script/make-rules/gen.mk
include script/make-rules/check.mk
include script/make-rules/deploy.mk

define USAGE_OPTIONS

Options:
  V                Set to 1 to keep `make -C` directory chatter. Default is 0.
  APPS             Apps to build. Default is all discovered under app/{service,interface}.
                   Example: make build APPS="staff fulfillment"
  COMPOSE_FILE     Compose file used by up/down/test-it.
                   Default is deploy/compose/docker-compose.dev.yml.
endef
export USAGE_OPTIONS

## all: tidy + gen + format + lint + test + docs-check + build.
.PHONY: all
all: tidy gen format lint test docs-check build

## setup: Install mise tools + pnpm deps; Go/Node/pnpm must be on PATH (not managed by mise).
.PHONY: setup
setup:
	@$(MAKE) tools.install

## setup-check: Verify Go and every mise tool without installing anything.
.PHONY: setup-check
setup-check:
	@$(MAKE) tools.verify

## tools: Install the toolchain (same as setup).
.PHONY: tools
tools:
	@$(MAKE) tools.install

## tidy: go mod tidy.
.PHONY: tidy
tidy:
	@$(MAKE) go.tidy

## format: gofmt -s -w over all Go files + go mod edit -fmt.
.PHONY: format
format:
	@$(MAKE) go.fmt

## gen: Generate everything (proto → sqlc → wire).
.PHONY: gen
gen:
	@$(MAKE) gen.run

## build: Build every app into _output/bin (see APPS option).
.PHONY: build
build:
	@$(MAKE) go.build

## vet: Static analysis (per unit + repo packages).
.PHONY: vet
vet:
	@$(MAKE) go.vet

## test: Unit tests with -race.
.PHONY: test
test:
	@$(MAKE) go.test

## cover: Unit tests with coverage in _output/coverage.out.
.PHONY: cover
cover:
	@$(MAKE) go.test.cover

## test-it: Integration tests against real PostgreSQL (compose + goose migrations).
.PHONY: test-it
test-it:
	@$(MAKE) deploy.test-it

## lint: golangci-lint + cross-service boundary check.
.PHONY: lint
lint:
	@$(MAKE) go.lint

## docs-check: ADR numbering/index/refs/stub/retired-term and spec authority checks.
.PHONY: docs-check
docs-check:
	@$(MAKE) docs.check

## boundary-check: Reject imports of a sibling app's internal packages.
.PHONY: boundary-check
boundary-check:
	@$(MAKE) boundary.check

## buf-breaking: Contract breaking check against main.
.PHONY: buf-breaking
buf-breaking:
	@$(MAKE) buf.breaking

## migrate: Run goose migrations for every app that has migrations.
.PHONY: migrate
migrate:
	@$(MAKE) deploy.migrate

## migrate-<svc>: Run migrations for one app, e.g. make migrate-fulfillment.
.PHONY: migrate-%
migrate-%:
	@$(MAKE) deploy.migrate.$*

## up: Start local dependencies (postgres/redis).
.PHONY: up
up:
	@$(MAKE) deploy.up

## down: Stop local dependencies and drop their volumes.
.PHONY: down
down:
	@$(MAKE) deploy.down

## compose-config: Validate the dev compose file.
.PHONY: compose-config
compose-config:
	@$(MAKE) deploy.compose-config

## check: CI gate — tidy, gen, docs, lint, test, then assert no diff.
.PHONY: check
check: tidy gen docs-check lint test
	@git diff --exit-code

## clean: Remove _output.
.PHONY: clean
clean:
	@$(MAKE) go.clean

## clean-<svc>: Remove one app's binary from _output, e.g. make clean-fulfillment.
.PHONY: clean-%
clean-%:
	@$(MAKE) go.clean.$*

## help: Show this help.
.PHONY: help
help: Makefile
	@printf "\nUsage: make <TARGETS> <OPTIONS> ...\n\nTargets:\n"
	@sed -n 's/^##//p' $< | column -t -s ':' | sed -e 's/^/ /'
	@echo "$$USAGE_OPTIONS"
