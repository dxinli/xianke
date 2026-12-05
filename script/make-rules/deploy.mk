# 本地依赖层、集成测试与迁移。
GOOSE ?= goose
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml
COMPOSE := docker compose -f $(COMPOSE_FILE)

.PHONY: deploy.up deploy.down deploy.test-it deploy.migrate deploy.migrate.% deploy.compose-config

deploy.up:
	@$(COMPOSE) up -d

deploy.down:
	@$(COMPOSE) down -v

deploy.compose-config:
	@$(COMPOSE) config >/dev/null

# 真 PG 集成测试：起 compose → 跑各服务迁移 → 跑 -tags=integration。
deploy.test-it: tools.verify
	@$(COMPOSE) up -d --wait postgres
	@set -e; for d in $(APP_DIRS); do \
		if [ -d $$d/migrations ]; then \
			app=$$(basename $$d); \
			XIANKE_DATA_DATABASE_SOURCE="$$XIANKE_TEST_DATABASE_SOURCE" $(MAKE) deploy.migrate.$$app; \
		fi; \
	done
	@$(GO) test -tags=integration ./app/... -count=1

deploy.migrate: tools.verify
	@set -e; for d in $(APP_DIRS); do \
		if [ -d $$d/migrations ]; then \
			app=$$(basename $$d); \
			$(MAKE) deploy.migrate.$$app; \
		fi; \
	done

# 迁移需要 goose 与真实 DSN；两者缺失时给出可执行的下一步，而不是让 goose 报难懂的错。
# 供根 Makefile 的 migrate-<svc> 调用；只迁移一个单元。
deploy.migrate.%: tools.verify
	@set -e; \
	d=$(call APP_DIR_FOR,$*); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(SERVICES)）" >&2; exit 1; fi; \
	command -v $(GOOSE) >/dev/null 2>&1 || { echo "工具链缺少 goose：先跑 make setup" >&2; exit 1; }; \
	test -d $$d/migrations || { echo "$* 没有 migrations 目录" >&2; exit 1; }; \
	test -n "$$XIANKE_DATA_DATABASE_SOURCE" || { echo "未设置 XIANKE_DATA_DATABASE_SOURCE" >&2; exit 1; }; \
	cd $$d && $(GOOSE) -dir migrations postgres "$$XIANKE_DATA_DATABASE_SOURCE" up
