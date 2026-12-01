# 文档与架构边界门禁（纯 bash，不依赖 Go/mise）。
.PHONY: docs.check boundary.check

docs.check:
	@bash $(ROOT_DIR)/script/docs-check.sh

boundary.check:
	@bash $(ROOT_DIR)/script/boundary-check.sh
