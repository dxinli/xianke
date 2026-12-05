# 全仓 Makefile 的公共变量。所有分类规则都 include 本文件。
SHELL := /bin/bash

# script/make-rules/common.mk → 仓库根目录。
COMMON_SELF_DIR := $(dir $(lastword $(MAKEFILE_LIST)))
ROOT_DIR ?= $(abspath $(COMMON_SELF_DIR)/../..)

# 构建/测试产物只落 _output，清理只需要删一个目录。
OUTPUT_DIR ?= $(ROOT_DIR)/_output
TMP_DIR ?= $(OUTPUT_DIR)/tmp
$(shell mkdir -p $(OUTPUT_DIR) $(TMP_DIR))

# 应用单元按 Kratos 惯例分两层：app/service（领域服务）与 app/interface（BFF/接入层）。
# 路径锚定 ROOT_DIR（绝对路径）：单元子 make（make -C app/<svc>）在单元目录里重读本文件时，
# 相对通配会落空，绝对路径从任何 cwd 调用都成立。
APP_DIRS := $(wildcard $(ROOT_DIR)/app/service/*/) $(wildcard $(ROOT_DIR)/app/interface/*/)
SERVICES := $(notdir $(patsubst %/,%,$(APP_DIRS)))
# 默认构建全部单元；make build APPS="staff fulfillment" 可只构建指定单元。
APPS ?= $(SERVICES)
# APPS 里的未知名字在解析期直接报错，不等到 recipe 里才发现（或被静默跳过）。
ifneq ($(filter-out $(SERVICES),$(APPS)),)
$(error 未知 app（APPS）: $(filter-out $(SERVICES),$(APPS))；可用：$(SERVICES))
endif

# 按单元名在 APP_DIRS 中查目录（$1 为单元名，如 staff）；未知名返回空串。
# 纯 make 实现（filter 模式 %/名字/），不经过 shell，避免 $$ 转义陷阱。
# 用法：d=$(call APP_DIR_FOR,staff)
APP_DIR_FOR = $(filter %/$(1)/,$(APP_DIRS))

GO ?= go
# wire 与 proto 插件在 go.mod 的 tool 指令里，版本与库同源（ADR-0099）。
WIRE ?= $(GO) tool wire
# 只扫仓库源码；.tmp（本地 Go 缓存/工具链）与 _output（构建产物）里的 .go 不算源码。
GO_FILES := $(shell find $(ROOT_DIR) -type f -name '*.go' \
	-not -path '*/vendor/*' -not -path '*/.git/*' \
	-not -path '$(ROOT_DIR)/.tmp/*' -not -path '$(OUTPUT_DIR)/*')
# 单单元规则与根规则共用同一份命令定义，避免 gofmt/go test/go vet 写两遍。
GOFMT ?= gofmt -s -w
GOTEST ?= $(GO) test -race
GOVET ?= $(GO) vet
# 根格式化的非 app 部分（pkg/tools 等），app 目录由单元 fmt 处理。
NON_APP_GO_FILES := $(filter-out $(ROOT_DIR)/app/%,$(GO_FILES))
# app 之外的包：根 test/vet 继续覆盖它们，保持与原先 go test ./... 的语义一致。
REPO_PKGS := ./api/... ./pkg/...

# mise 可能只装在 ~/.local/bin；把 mise 管理的工具目录拼进 PATH。
MISE ?= $(shell command -v mise 2>/dev/null || { [ -x "$(HOME)/.local/bin/mise" ] && echo "$(HOME)/.local/bin/mise"; })
ifneq ($(MISE),)
export PATH := $(shell $(MISE) env --paths 2>/dev/null | paste -sd: -):$(PATH)
endif
# TS 生成器 protoc-gen-es 由 pnpm 装在 types 包内；Node/pnpm 不走 mise，
# 但 buf generate 需要它和 Go 插件一样在 PATH 上。
export PATH := $(ROOT_DIR)/clients/packages/types/node_modules/.bin:$(PATH)
export GOPROXY ?= https://goproxy.cn,direct

ifndef V
MAKEFLAGS += --no-print-directory
endif

FIND := find . ! -path './vendor/*' ! -path './.git/*' ! -path './.tmp/*' ! -path './_output/*'
XARGS := xargs -r
