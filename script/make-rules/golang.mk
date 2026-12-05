# Go 编译、测试、覆盖率、格式化、静态检查与清理。
.PHONY: go.build.verify go.build go.build.% go.clean go.clean.% go.test go.test.cover go.lint go.fmt go.tidy go.vet

# 先全量编译，保证 _output 里没有漏掉某个包。
go.build.verify:
	@$(GO) build ./...

# 构建命令只有一份：在单元目录里由 unit.mk 的 build 执行，根这里只负责遍历。
# APPS 解析出的目录列表（make 侧预解析，recipe 不再做名字→目录查找）。
APPS_DIRS := $(strip $(foreach app,$(APPS),$(call APP_DIR_FOR,$(app))))

go.build: go.build.verify
	@set -e; for d in $(APPS_DIRS); do \
		echo "===========> Building $$(basename $$d)"; \
		$(MAKE) -C $$d build; \
	done

# make go.build.fulfillment：只构建一个单元，仍然走单元自己的 build。
go.build.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(SERVICES)）" >&2; exit 1; fi; \
	$(MAKE) -C $$d build

go.test:
	@set -e; for d in $(APP_DIRS); do \
		echo "===========> Testing $$(basename $$d)"; \
		$(MAKE) -C $$d test; \
	done
	@$(GOTEST) $(REPO_PKGS)

go.test.cover:
	@mkdir -p $(OUTPUT_DIR)
	@$(GO) test -coverprofile=$(OUTPUT_DIR)/coverage.out ./...
	@$(GO) tool cover -func=$(OUTPUT_DIR)/coverage.out | tail -1

go.lint: tools.verify boundary.check
	@echo "===========> golangci-lint"
	@golangci-lint run ./...

go.fmt:
	@set -e; for d in $(APP_DIRS); do $(MAKE) -C $$d fmt; done
	@$(GOFMT) $(NON_APP_GO_FILES)
	@$(GO) mod edit -fmt

go.tidy:
	@$(GO) mod tidy

go.vet:
	@set -e; for d in $(APP_DIRS); do $(MAKE) -C $$d vet; done
	@$(GOVET) $(REPO_PKGS)

# app/*/bin 是历史上入库的骨架产物，不能在这里删；构建产物已统一到 _output。
go.clean:
	@echo "===========> Cleaning build output"
	@-rm -rf $(OUTPUT_DIR)

# make go.clean.fulfillment：只清一个单元的产物（与 go.clean 全量清相对）。
go.clean.%:
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(SERVICES)）" >&2; exit 1; fi; \
	rm -f $(OUTPUT_DIR)/bin/$*
