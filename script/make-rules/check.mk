# 门禁类命令：不生成任何东西，只做校验——文档一致性、服务边界、契约破坏检测。
# check.ci 是例外，编排生成物漂移（gen → git diff --exit-code）。
.PHONY: check.docs check.boundary check.buf-breaking check.ci

check.docs:
	@bash $(ROOT_DIR)/script/docs-check.sh

check.boundary:
	@bash $(ROOT_DIR)/script/boundary-check.sh

# buf breaking against main；--exclude-imports：依赖里的选项 proto 不是本仓库契约，换依赖不算破坏。
check.buf-breaking:
	@echo "===========> buf breaking against main"
	@buf breaking --against '.git#branch=main' --exclude-imports

check.sh:
	@echo "===========> shellcheck"
	@shellcheck -x $$(git ls-files '*.sh')

# CI 八项门禁：ci.yml 的 gates job 唯一入口，命令只在 Makefile 一处维护。
check.ci: go.build go.vet go.lint check.sh go.test gen.run check.buf-breaking deploy.compose-config check.docs
	@git diff --exit-code
