# 门禁类命令：不生成任何东西，只做校验——文档一致性、服务边界、契约破坏检测。
# 从 gen.mk 挪来：buf.breaking 不生成代码，与 docs/boundary 同属门禁（ADR-0035）。
.PHONY: docs.check boundary.check buf.breaking

docs.check:
	@bash $(ROOT_DIR)/script/docs-check.sh

boundary.check:
	@bash $(ROOT_DIR)/script/boundary-check.sh

# buf breaking against main；--exclude-imports：依赖里的选项 proto 不是本仓库契约，换依赖不算破坏。
buf.breaking: tools.verify
	@echo "===========> buf breaking against main"
	@buf breaking --against '.git#branch=main' --exclude-imports
