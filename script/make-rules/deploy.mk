# 本地依赖层、集成测试与迁移。
COMPOSE_FILE ?= deploy/compose/docker-compose.dev.yml
COMPOSE := docker compose -f $(COMPOSE_FILE)

.PHONY: deploy.up deploy.down deploy.test-it deploy.migrate migrate.% deploy.compose-config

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
			echo "===========> migrate $$d"; \
			XIANKE_DATA_DATABASE_SOURCE="$$XIANKE_TEST_DATABASE_SOURCE" $(MAKE) -C $$d migrate; \
		fi; \
	done
	@$(GO) test -tags=integration ./app/... -count=1

deploy.migrate: tools.verify
	@set -e; for d in $(APP_DIRS); do \
		if [ -d $$d/migrations ]; then $(MAKE) -C $$d migrate; fi; \
	done

# 供根 Makefile 的 migrate-<svc> 调用；只迁移一个单元。
migrate.%: tools.verify
	@set -e; d=$$(for x in $(APP_DIRS); do if [ "$$(basename $$x)" = "$*" ]; then echo $$x; break; fi; done); \
	if [ -z "$$d" ]; then echo "未知 app: $*（可用：$(SERVICES)）" >&2; exit 1; fi; \
	$(MAKE) -C $$d migrate
