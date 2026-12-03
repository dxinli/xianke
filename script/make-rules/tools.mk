# 工具链安装/校验。版本唯一事实源：mise.toml（Go 侧工具）、go.mod（Go）、
# clients/packages/types/package.json + pnpm-lock.yaml（Node/pnpm 与 protoc-gen-es）。
# 这里只放「怎么装、怎么验证、怎么在规则里依赖某个命令」。
.PHONY: tools tools.install tools.verify tools.install.% tools.verify.%

tools: tools.install

# 一条命令装 mise（缺失时）+ mise.toml 里的全部工具；Go 必须已可用。
tools.install:
	@bash $(ROOT_DIR)/script/install-tools.sh

# 只校验，不安装；缺任何一项非零退出。
tools.verify:
	@bash $(ROOT_DIR)/script/install-tools.sh --check

# make tools.install.buf：已装则不动，缺则装整套（不在这里重复版本映射）。
tools.install.%:
	@command -v $* >/dev/null 2>&1 || { \
		echo "===========> 缺少 $*，安装 mise.toml 中的全部工具"; \
		$(MAKE) tools.install; \
	}

# 规则需要某个命令时用它做依赖：缺失会给出可执行的下一步，而不是 command not found。
tools.verify.%:
	@command -v $* >/dev/null 2>&1 || { \
		echo "工具链缺少 $*：先跑 make setup" >&2; \
		exit 1; \
	}
