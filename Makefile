# Syntropy monorepo — Phase 0
.PHONY: bootstrap up down migrate api web worker hub test test-api test-web test-radius lint lint-api lint-web typecheck-web build build-api build-web build-hub ci demo demo1 demo3 compose-up compose-down compose-logs compose-ps compose-smoke compose-local-up compose-local-down compose-local-logs compose-local-ps compose-saas-local-up compose-saas-local-down compose-saas-local-ps compose-saas-local-logs deploy-single-host

ROOT := $(abspath .)
API  := $(ROOT)/services/api
WEB  := $(ROOT)/apps/web
COMPOSE := docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env
COMPOSE_LOCAL := docker compose -f deploy/compose/docker-compose.local.yml --env-file deploy/compose/.env

export SYNTROPY_DATABASE_URL ?= postgres://syntropy_app:syntropy_app_dev@localhost:5433/syntropy?sslmode=disable
export SYNTROPY_DATABASE_MIGRATE_URL ?= postgres://syntropy_migrate:syntropy_migrate_dev@localhost:5433/syntropy?sslmode=disable
export SYNTROPY_HTTP_ADDR ?= :8080
export SYNTROPY_PUBLIC_API_BASE ?= http://localhost:8080
export SYNTROPY_PUBLIC_PORTAL_BASE ?= http://localhost:3000
export SYNTROPY_PUBLIC_APP_BASE ?= http://localhost:3000
export SYNTROPY_CORS_ORIGINS ?= http://localhost:3000
export SYNTROPY_JWT_ACCESS_SECRET ?= dev-access-secret-change-me-min-32-chars!!
export SYNTROPY_JWT_REFRESH_SECRET ?= dev-refresh-secret-change-me-min-32-chars!
export SYNTROPY_JWT_ACCESS_TTL ?= 1h
export SYNTROPY_JWT_REFRESH_TTL ?= 168h
export SYNTROPY_KMS_MASTER_KEY_B64 ?= 5DHEjDU6SWkZgr/0kfRuxzBTKgfdrPASZKy9dZ0pdFQ=
export SYNTROPY_KMS_KEY_ID ?= local/dev
export SYNTROPY_KMS_KEY_VERSION ?= 1
export SYNTROPY_LOG_LEVEL ?= info
export SYNTROPY_PAYSTACK_MOCK ?= 1
export SYNTROPY_COMMS_MOCK ?= 1
export SYNTROPY_RADIUS_HOST ?= localhost
export SYNTROPY_WG_HUB_ENDPOINT ?= localhost:51820
export SYNTROPY_WG_HUB_PUBLIC_KEY ?= LAB_HUB_PUBLIC_KEY
export SYNTROPY_HUB_AGENT_BASE_URL ?= http://localhost:8090
export SYNTROPY_HUB_AGENT_TOKEN ?= lab-hub-token-change-me
export SYNTROPY_HUB_AGENT_ADDR ?= :8090
export SYNTROPY_HUB_AGENT_INSECURE_LAB ?= 1
export NEXT_PUBLIC_SYNTROPY_API_BASE ?= http://localhost:8080
export SYNTROPY_SEED_ADMIN_EMAIL ?= admin@lab.syntropy.io
export SYNTROPY_SEED_ADMIN_PASSWORD ?= ChangeMe-Lab-Admin-1!
export SYNTROPY_SEED_ADMIN_ORG ?= Lab WISP
export SYNTROPY_SEED_ADMIN_NAME ?= Lab Admin

## bootstrap: install deps, start Postgres, migrate (via API start path), verify builds
bootstrap: up
	@echo "==> Go modules"
	cd $(API) && go mod tidy
	@echo "==> Web deps"
	cd $(WEB) && npm install
	@echo "==> Unit tests"
	$(MAKE) test-api
	@echo "==> Build API"
	$(MAKE) build-api
	@echo "==> Typecheck / lint web"
	$(MAKE) typecheck-web
	@echo "==> Bootstrap complete. Run: make api  (and make web in another terminal)"

up:
	@test -f deploy/compose/.env || cp deploy/compose/.env.example deploy/compose/.env
	docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env up -d postgres
	@echo "Waiting for Postgres..."
	@for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do \
		docker compose -f deploy/compose/docker-compose.yml exec -T postgres pg_isready -U postgres -d syntropy >/dev/null 2>&1 && break; \
		sleep 1; \
	done
	@docker compose -f deploy/compose/docker-compose.yml exec -T postgres pg_isready -U postgres -d syntropy
	@docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env run --rm --no-deps postgres-roles

down:
	docker compose -f deploy/compose/docker-compose.yml --env-file deploy/compose/.env down

## Full stack: Caddy (TLS/HTTP) → web + api, postgres, radius, hub-agent
compose-up:
	@test -f deploy/compose/.env || cp deploy/compose/.env.example deploy/compose/.env
	# free ports Caddy / hub / radius may need
	-@for p in 80 443 8090; do lsof -tiTCP:$$p -sTCP:LISTEN 2>/dev/null | xargs -r kill 2>/dev/null; done; true
	$(COMPOSE) up -d --build
	@echo "Stack starting…"; sleep 3; $(MAKE) compose-ps
	@echo "App     http://localhost/          (Caddy → web)"
	@echo "API     http://localhost/healthz   (Caddy → api)"
	@echo "Hub     http://127.0.0.1:8090/healthz"
	@echo "Radius  UDP :1812 / :1813"
	@echo "Get started: http://localhost/get-started"

compose-down:
	$(COMPOSE) down

compose-logs:
	$(COMPOSE) logs -f --tail=100

compose-ps:
	$(COMPOSE) ps

## Local dev stack with live UI reload and debug logging
compose-local-up:
	@test -f deploy/compose/.env || cp deploy/compose/.env.example deploy/compose/.env
	$(COMPOSE_LOCAL) up -d --build
	@echo "Stack starting…"; sleep 3; $(COMPOSE_LOCAL) ps
	@echo "App     http://localhost:3000/          (Next.js dev with hot reload)"
	@echo "API     http://localhost:8088/healthz   (Syntropy API in debug)"
	@echo "Hub     http://127.0.0.1:8090/healthz"
	@echo "Radius  UDP :1812 / :1813"

compose-local-down:
	$(COMPOSE_LOCAL) down

compose-local-logs:
	$(COMPOSE_LOCAL) logs -f --tail=100

compose-local-ps:
	$(COMPOSE_LOCAL) ps

api:
	cd $(API) && go run ./cmd/api

worker:
	cd $(API) && go run ./cmd/worker

hub:
	cd $(ROOT)/services/hub-agent && go run ./cmd/hub-agent

web:
	cd $(WEB) && npm run dev

test: test-api test-web test-radius

test-radius:
	sh $(ROOT)/deploy/radius/patch-sql-queries.test.sh
	sh $(ROOT)/deploy/radius/aaa-grant-probe.test.sh
	sh $(ROOT)/deploy/radius/clients.conf.test.sh
	sh $(ROOT)/deploy/radius/site-authz.test.sh
	sh $(ROOT)/deploy/openship/tunnel-radius.test.sh
	grep -q 'read_clients = no' $(ROOT)/deploy/radius/raddb/mods-available/sql
	grep -q 'FROM freeradius/freeradius-server:3.2' $(ROOT)/deploy/radius/Dockerfile
	! grep -q 'freeradius-server:latest' $(ROOT)/deploy/radius/Dockerfile
	! grep -q 'syntropy-.*:local' $(ROOT)/deploy/compose/docker-compose.yml

test-api:
	cd $(API) && go test ./...
	cd $(ROOT)/services/hub-agent && go test ./...

test-web:
	cd $(WEB) && npm run lint

test-pulse:
	cd $(ROOT)/apps/pulse && flutter test

lint: lint-api lint-web

lint-api:
	cd $(API) && go fmt ./... && go vet ./...
	cd $(ROOT)/services/hub-agent && go fmt ./... && go vet ./...

lint-web:
	cd $(WEB) && npm run lint

typecheck-web:
	cd $(WEB) && npx tsc --noEmit

build: build-api build-web build-hub

build-api:
	cd $(API) && go build -o bin/api ./cmd/api && go build -o bin/worker ./cmd/worker

build-hub:
	cd $(ROOT)/services/hub-agent && go build -o bin/hub-agent ./cmd/hub-agent

build-web:
	cd $(WEB) && npm run build

ci: lint-api test-api test-radius typecheck-web lint-web build-api build-hub

## demo: Phase 0 exit criteria — org create, login, encrypted paystack store
demo:
	@./scripts/phase0-demo.sh

## demo1: Phase 0.5/1 — site/router/package/intent/webhook/provision
demo1:
	@./scripts/phase1-demo.sh

## demo3: Phase 3 — agents, vouchers, expenses, P&L
demo3:
	@./scripts/phase3-demo.sh

compose-smoke:
	@./scripts/compose-smoke.sh


## Isolated two-host local stack (syntropy-local2). Secrets: ~/.syntropy-audit/local2/.env
COMPOSE_SAAS_LOCAL_ENV := $(HOME)/.syntropy-audit/local2/.env
COMPOSE_SAAS_LOCAL := docker compose -p syntropy-local2 -f deploy/compose/docker-compose.saas-local.yml --env-file $(COMPOSE_SAAS_LOCAL_ENV)

# `make` exports native-lab defaults (including a placeholder hub token) for
# `make api` / `make hub`. Those leak into `docker compose` interpolation and
# override --env-file. Unset them so ~/.syntropy-audit/local2/.env wins.
SAAS_LOCAL_UNSET = unset \
	SYNTROPY_DATABASE_URL SYNTROPY_DATABASE_MIGRATE_URL SYNTROPY_HTTP_ADDR \
	SYNTROPY_PUBLIC_API_BASE SYNTROPY_PUBLIC_PORTAL_BASE SYNTROPY_PUBLIC_APP_BASE \
	SYNTROPY_CORS_ORIGINS SYNTROPY_JWT_ACCESS_SECRET SYNTROPY_JWT_REFRESH_SECRET \
	SYNTROPY_JWT_ACCESS_TTL SYNTROPY_JWT_REFRESH_TTL SYNTROPY_KMS_MASTER_KEY_B64 \
	SYNTROPY_KMS_KEY_ID SYNTROPY_KMS_KEY_VERSION SYNTROPY_LOG_LEVEL \
	SYNTROPY_PAYSTACK_MOCK SYNTROPY_COMMS_MOCK SYNTROPY_RADIUS_HOST \
	SYNTROPY_WG_HUB_ENDPOINT SYNTROPY_WG_HUB_PUBLIC_KEY SYNTROPY_HUB_AGENT_BASE_URL \
	SYNTROPY_HUB_AGENT_TOKEN SYNTROPY_HUB_AGENT_ADDR SYNTROPY_HUB_AGENT_INSECURE_LAB \
	NEXT_PUBLIC_SYNTROPY_API_BASE SYNTROPY_SEED_ADMIN_EMAIL SYNTROPY_SEED_ADMIN_PASSWORD \
	SYNTROPY_SEED_ADMIN_ORG SYNTROPY_SEED_ADMIN_NAME

compose-saas-local-up:
	@test -f $(COMPOSE_SAAS_LOCAL_ENV) || (echo "Missing $(COMPOSE_SAAS_LOCAL_ENV) (mode 600). Generate it before starting."; exit 1)
	@$(SAAS_LOCAL_UNSET); $(COMPOSE_SAAS_LOCAL) up -d --build
	@echo "Tenant  http://app.localhost"
	@echo "Admin   http://admin.localhost"
	@echo "Health  http://app.localhost/healthz"
	@$(SAAS_LOCAL_UNSET); $(COMPOSE_SAAS_LOCAL) ps

compose-saas-local-down:
	@$(SAAS_LOCAL_UNSET); $(COMPOSE_SAAS_LOCAL) down --remove-orphans

compose-saas-local-ps:
	@$(SAAS_LOCAL_UNSET); $(COMPOSE_SAAS_LOCAL) ps

compose-saas-local-logs:
	@$(SAAS_LOCAL_UNSET); $(COMPOSE_SAAS_LOCAL) logs -f --tail=100

# Ship committed HEAD to a single-host VPS (deploy/single-host/README.md).
#   make deploy-single-host HOST=deploy@173.212.201.114 [ARGS=--install-units]
deploy-single-host:
	deploy/single-host/deploy.sh $(or $(HOST),deploy@173.212.201.114) $(ARGS)
