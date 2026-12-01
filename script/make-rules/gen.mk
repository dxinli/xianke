# 生成物与契约门禁。生成顺序固定：脚手架校验 → proto → sqlc → wire。
.PHONY: gen.run gen.kratos gen.buf gen.sqlc gen.wire buf.breaking

gen.run: toolchain
	@$(GO) run ./tools/kratos-kit gen --repo

gen.kratos gen.buf gen.sqlc gen.wire: toolchain

gen.kratos:
	@echo "===========> kratos-kit gen --check-all"
	@$(GO) run ./tools/kratos-kit gen --check-all

gen.buf:
	@echo "===========> buf generate"
	@buf generate
	@echo "===========> buf generate --template buf.gen.openapi.yaml"
	@buf generate --template buf.gen.openapi.yaml

gen.sqlc:
	@set -e; for d in $(APP_DIRS); do \
		if [ -f $$d/sqlc.yaml ]; then \
			echo "===========> sqlc generate $$d"; \
			(cd $$d && sqlc generate); \
		fi; \
	done

gen.wire:
	@set -e; for d in $(APP_DIRS); do \
		if [ -f $$d/internal/wire/wire.go ]; then \
			echo "===========> wire $$d"; \
			(cd $$d && wire ./internal/wire); \
		fi; \
	done

buf.breaking: toolchain
	@echo "===========> buf breaking against main"
	@buf breaking --against '.git#branch=main'
