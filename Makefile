SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c

GO_PACKAGES := ./...
FRONTEND_DIR := frontend
COVERAGE_PROFILE := coverage.out
COVERAGE_GOAL ?= 80
COMPOSE_FILE ?= compose.yaml
PODMAN_COMPOSE ?= podman compose

.PHONY: build test test-race coverage-report lint frontend-build frontend-lint ci-backend ci-frontend ci podman-up podman-down podman-logs

build:
	go build $(GO_PACKAGES)

test:
	go test $(GO_PACKAGES)

test-race:
	go test -race -count=1 $(GO_PACKAGES)

coverage-report:
	go test -coverprofile=$(COVERAGE_PROFILE) -cover $(GO_PACKAGES)
	@go tool cover -func=$(COVERAGE_PROFILE) \
		| awk '/^total:/ {print "backend coverage: " $$3 " (goal >= $(COVERAGE_GOAL)%, report only)"}'

lint:
	golangci-lint run $(GO_PACKAGES)

frontend-build:
	npm --prefix $(FRONTEND_DIR) run build

frontend-lint:
	npm --prefix $(FRONTEND_DIR) run lint

ci-backend:
	$(MAKE) test
	$(MAKE) test-race
	$(MAKE) lint

ci-frontend:
	$(MAKE) frontend-build
	$(MAKE) frontend-lint

ci: ci-backend ci-frontend
	-$(MAKE) coverage-report

podman-up:
	@if [ ! -f .env ]; then \
		cp .env.example .env; \
		printf '%s\n' 'Created .env from .env.example'; \
	fi
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) build wiki
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) up -d mongo minio
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm minio-init
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm migrate
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm import
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) up -d wiki
	@monitor_port="$$(sed -n 's/^APP_MONITOR_PORT=//p' .env | tail -n 1)"; \
	http_port="$$(sed -n 's/^APP_HTTP_PORT=//p' .env | tail -n 1)"; \
	monitor_port="$${monitor_port:-8011}"; \
	http_port="$${http_port:-8080}"; \
	printf '%s\n' "Waiting for http://localhost:$${monitor_port}/healthz ..."; \
	for _ in {1..60}; do \
		if curl -fsS "http://localhost:$${monitor_port}/healthz" >/dev/null; then \
			printf '%s\n' "Wiki is ready: http://localhost:$${http_port}"; \
			exit 0; \
		fi; \
		sleep 2; \
	done; \
	printf '%s\n' 'Timed out waiting for /healthz. Run: make podman-logs' >&2; \
	exit 1

podman-down:
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) down

podman-logs:
	$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) logs -f
