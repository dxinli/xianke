# 单单元规则：每个 app 的 Makefile 只 include 本文件；目录名就是服务名。
# 用法（app/<layer>/<svc>/Makefile）：
#   include ../../../script/make-rules/unit.mk
#
# 这里只放「单个单元能独立跑」的目标：build/test/fmt/vet/run/env。
# clean 与 migrate 不在这里：它们分属 go.clean（golang.mk，含按单元清）与
# deploy.migrate（deploy.mk，goose + DSN 守卫），统一由主题文件提供
# 「可注入具体 app」的形态（go.clean.% / deploy.migrate.%），根 Makefile
# 再转发 clean-<svc> / migrate-<svc>。命令定义因此只留一份。

ROOT_DIR := $(abspath $(CURDIR)/../../..)
include $(ROOT_DIR)/script/make-rules/common.mk

SVC   := $(notdir $(CURDIR))
LAYER := $(notdir $(abspath $(CURDIR)/..))

.PHONY: build test fmt vet run env help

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

run:
	$(GO) run ./cmd -conf configs/config.yaml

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
	@echo "Targets: build test fmt vet run env help"
