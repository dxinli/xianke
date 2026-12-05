# 生成物与契约门禁。生成顺序固定：proto（api → app 配置）→ sqlc → wire。
# 只编排各生成器自己的命令；插件配置在 buf.*.yaml，sqlc 配置在各服务 sqlc.yaml。
.PHONY: gen.run gen.buf gen.sqlc gen.wire buf.breaking

# 顺序执行：wire 要读刚生成的 pb.go，不能与 buf 并行。
gen.run: tools.verify
	@$(MAKE) gen.buf
	@$(MAKE) gen.sqlc
	@$(MAKE) gen.wire

# 两份模板按模块分工（ADR-0023）：api → Go/gRPC/HTTP/TS/OpenAPI，app → 启动配置 conf.pb.go。
gen.buf: tools.verify
	@echo "===========> buf generate (api)"
	@buf generate
	@echo "===========> buf generate (app conf)"
	@buf generate --template buf.gen.config.yaml

gen.sqlc: tools.verify
	@set -e; for d in $(APP_DIRS); do \
		d=$${d%/}; \
		if [ -f $$d/sqlc.yaml ]; then \
			echo "===========> sqlc generate $$d"; \
			(cd $$d && sqlc generate); \
		fi; \
	done

# wire 的注入图有两代布局：试点单元在 cmd/wire.go，其余在 internal/wire/wire.go。
gen.wire: tools.verify
	@set -e; for d in $(APP_DIRS); do \
		d=$${d%/}; \
		if [ -f $$d/cmd/wire.go ]; then \
			echo "===========> wire $$d/cmd"; \
			(cd $$d && $(WIRE) ./cmd); \
		elif [ -f $$d/internal/wire/wire.go ]; then \
			echo "===========> wire $$d/internal/wire"; \
			(cd $$d && $(WIRE) ./internal/wire); \
		fi; \
	done

buf.breaking: tools.verify
	@echo "===========> buf breaking against main"
	# --exclude-imports：依赖里的选项 proto 不是本仓库契约，换依赖不算破坏。
	@buf breaking --against '.git#branch=main' --exclude-imports
