# 单单元规则：每个 app 的 Makefile 只 include 本文件；目录名就是服务名。
# 用法（app/<layer>/<svc>/Makefile）：
#   include ../../../script/make-rules/unit.mk
#
# 这里只放「单个单元能独立跑」的目标：build/test/fmt/vet/run/env/clean/migrate。
# clean 与 migrate 不定义命令，只转发到主题文件的可注入形态（go.clean.% /
# deploy.migrate.%）——命令定义在 golang.mk / deploy.mk，只留一份。
# 跨单元的编排（gen、全量 build/test、lint、迁移全部）仍由根 Makefile 负责。

ROOT_DIR := $(abspath $(CURDIR)/../../..)
include $(ROOT_DIR)/script/make-rules/common.mk

SVC   := $(notdir $(CURDIR))
LAYER := $(notdir $(abspath $(CURDIR)/..))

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

run:
	$(GO) run ./cmd -conf configs/config.yaml

# 转发到根的可注入形态（SVC 即单元名）；守卫与命令逻辑都在 go.clean.% / deploy.migrate.%。
clean:
	@$(MAKE) -C $(ROOT_DIR) go.clean.$(SVC)

migrate:
	@$(MAKE) -C $(ROOT_DIR) deploy.migrate.$(SVC)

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
