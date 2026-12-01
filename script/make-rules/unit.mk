# 单单元规则：每个 app 的 Makefile 只 include 本文件；目录名就是服务名。
# 用法（app/<layer>/<svc>/Makefile）：
#   include ../../../script/make-rules/unit.mk
#
# 这里只放「单个单元能独立跑」的目标：build/test/fmt/vet/run/env/clean/migrate。
# 跨单元的编排（gen、全量 build/test、lint、docs、迁移全部）仍由根 Makefile 负责，
# 所以根 Makefile 的 go.build/go.test/go.fmt/go.vet 与迁移编排会进入各单元调用这里的
# 对应目标；命令定义只在 common.mk / unit.mk 各留一份。

ROOT_DIR := $(abspath $(CURDIR)/../../..)
include $(ROOT_DIR)/script/make-rules/common.mk

SVC   := $(notdir $(CURDIR))
LAYER := $(notdir $(abspath $(CURDIR)/..))
GOOSE ?= goose

.PHONY: build test fmt vet run env clean migrate help

# 产物统一跟根 Makefile 一样落 _output/bin，不往 app 目录里写 bin。
build:
	@mkdir -p $(OUTPUT_DIR)/bin
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(OUTPUT_DIR)/bin/$(SVC) ./cmd

test:
	$(GOTEST) ./...

fmt:
	$(GOFMT) .

vet:
	$(GOVET) ./...

# 只删本单元在 _output 里的产物；app/*/bin 是历史上入库的骨架产物，不在这里动。
clean:
	rm -f $(OUTPUT_DIR)/bin/$(SVC)

run:
	$(GO) run ./cmd -conf configs/config.yaml

# 迁移需要 goose 与真实 DSN；两者缺失时给出可执行的下一步，而不是让 goose 报难懂的错。
migrate:
	@command -v $(GOOSE) >/dev/null 2>&1 || { echo "工具链缺少 goose：先跑 make setup" >&2; exit 1; }
	@test -d migrations || { echo "$(SVC) 没有 migrations 目录" >&2; exit 1; }
	@test -n "$$XIANKE_DATA_DATABASE_SOURCE" || { echo "未设置 XIANKE_DATA_DATABASE_SOURCE" >&2; exit 1; }
	cd $(CURDIR) && $(GOOSE) -dir migrations postgres "$$XIANKE_DATA_DATABASE_SOURCE" up

env:
	@echo "SVC:        $(SVC)"
	@echo "LAYER:      $(LAYER)"
	@echo "ROOT_DIR:   $(ROOT_DIR)"
	@echo "OUTPUT_DIR: $(OUTPUT_DIR)"
	@echo "GO:         $(GO)"
	@echo "GOOSE:      $(GOOSE)"

help:
	@echo "Usage: make -C $(CURDIR) <target>"
	@echo ""
	@echo "Targets: build test fmt vet run env clean migrate help"
