# 构建入口：根 Makefile 负责全仓动作，makefile.svc 提供每服务目标。
# 工具链在 .tools/（gitignored）：CI 与本地用同一套 pin 版本。
SHELL := /bin/bash
TOOLS := $(CURDIR)/.tools
export PATH := $(TOOLS)/bin:$(TOOLS)/go/bin:$(PATH)
export GOPATH := $(TOOLS)/gopath
export GOMODCACHE := $(TOOLS)/gomodcache
export GOCACHE := $(TOOLS)/gocache
export XDG_CACHE_HOME := $(TOOLS)/cache
export BUF_CACHE_DIR := $(TOOLS)/cache/buf
export GOPROXY ?= https://goproxy.cn,direct

SERVICES := $(notdir $(wildcard app/*))

.PHONY: help gen build test test-it lint docs-check migrate up down check

help:
	@echo "gen build test test-it lint docs-check migrate up down check"

# 生成物入库，CI 用 `make gen && git diff --exit-code` 守漂移（ADR-0002/ADR-0023）。
gen:
	@set -e; go run ./tools/kratos-gen --check-all
	buf generate
	@set -e; for s in $(SERVICES); do \
		if [ -f app/$$s/sqlc.yaml ]; then (cd app/$$s && sqlc generate); fi; \
		if [ -f app/$$s/internal/wire/wire.go ]; then (cd app/$$s && wire ./internal/wire); fi; \
	done

build:
	go build ./...

test:
	go test ./... -race

# 真 PG 集成测试：起 compose → 跑迁移 → 跑 -tags=integration。
test-it:
	docker compose -f deploy/compose/docker-compose.dev.yml up -d --wait postgres
	@set -e; for s in $(SERVICES); do \
		if [ -d app/$$s/migrations ]; then \
			(cd app/$$s && goose -dir migrations postgres "$$XIANKE_TEST_DATABASE_SOURCE" up); \
		fi; \
	done
	go test -tags=integration ./app/... -count=1

lint:
	golangci-lint run ./...
	bash tools/boundary-check.sh

docs-check:
	bash tools/docs-check.sh

migrate:
	@set -e; for s in $(SERVICES); do \
		if [ -f app/$$s/Makefile ]; then $(MAKE) -C app/$$s migrate; fi; \
	done

up:
	docker compose -f deploy/compose/docker-compose.dev.yml up -d

down:
	docker compose -f deploy/compose/docker-compose.dev.yml down -v

check: gen docs-check lint test
	git diff --exit-code
