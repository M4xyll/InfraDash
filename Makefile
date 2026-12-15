# InfraDash build entry points. Run `make help` for the list of targets.
#
# Paths are kept relative on purpose: the checkout may live in a directory
# whose absolute path contains spaces.

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GO      ?= go
PNPM    ?= pnpm
DOCKER  ?= docker

LDFLAGS      := -X main.version=$(VERSION)
DIST_LDFLAGS := -s -w $(LDFLAGS)

BINARIES   := infradash-server infradash-agent infradash-installer
# Binaries served to monitored hosts (INFRADASH_DIST_DIR), named after
# protocol.ArtifactName: <os>-<arch>-<binary>.
DIST_OS     := linux
DIST_ARCHES := amd64 arm64
DIST_BINS   := infradash-agent infradash-installer

WEBUI_DIST := internal/server/webui/dist

# Throwaway PostgreSQL for `make test-db` (override to run several at once).
TEST_DB_NAME  ?= infradash-test-pg
TEST_DB_PORT  ?= 55432
TEST_DB_IMAGE ?= postgres:17-alpine

# Persistent PostgreSQL and settings for `make dev-db` / `make dev-server`.
DEV_DB_NAME ?= infradash-dev-pg
DEV_DB_PORT ?= 55431
DEV_DIR     := .dev

.PHONY: help all web build dist release docker docker-multi test test-db lint fmt dev-db dev-db-stop dev-server dev-web clean

help: ## List the targets
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

all: web build ## Build the web UI, then the binaries embedding it

web: ## Build the SPA and copy it into the server's embedded webui/dist
	$(PNPM) --dir web install --frozen-lockfile
	$(PNPM) --dir web build
	find $(WEBUI_DIST) -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
	cp -R web/dist/. $(WEBUI_DIST)/

build: ## Build server, agent and installer for this machine into bin/
	@mkdir -p bin
	for b in $(BINARIES); do \
		$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$$b ./cmd/$$b; \
	done

dist: ## Cross-build the agent and installer (static, linux amd64/arm64) into dist/ + checksums.txt
	rm -rf dist && mkdir -p dist
	for arch in $(DIST_ARCHES); do \
		for b in $(DIST_BINS); do \
			CGO_ENABLED=0 GOOS=$(DIST_OS) GOARCH=$$arch \
				$(GO) build -trimpath -ldflags "$(DIST_LDFLAGS)" -o dist/$(DIST_OS)-$$arch-$$b ./cmd/$$b; \
		done; \
	done
	cd dist && if command -v sha256sum >/dev/null; then sha256sum $(DIST_OS)-*; else shasum -a 256 $(DIST_OS)-*; fi > checksums.txt
	@cat dist/checksums.txt

# Release artefacts (GitHub release): agent + installer from `dist`, plus the
# server with the embedded web UI, for every DIST_ARCHES; checksums.txt is
# regenerated over all of them (the server ignores names it does not serve).
release: web dist ## Build the web UI, then every linux release binary + checksums.txt into dist/
	for arch in $(DIST_ARCHES); do \
		CGO_ENABLED=0 GOOS=$(DIST_OS) GOARCH=$$arch \
			$(GO) build -trimpath -ldflags "$(DIST_LDFLAGS)" -o dist/$(DIST_OS)-$$arch-infradash-server ./cmd/infradash-server; \
	done
	cd dist && if command -v sha256sum >/dev/null; then sha256sum $(DIST_OS)-*; else shasum -a 256 $(DIST_OS)-*; fi > checksums.txt
	@cat dist/checksums.txt

# Container image (see Dockerfile). Override IMAGE to tag for a registry.
IMAGE     ?= infradash:$(VERSION)
PLATFORMS ?= linux/amd64,linux/arm64
REVISION  := $(shell git rev-parse --verify -q HEAD 2>/dev/null || echo unknown)

docker: ## Build the container image for this machine (IMAGE=infradash:<version>)
	$(DOCKER) build --build-arg VERSION=$(VERSION) --build-arg REVISION=$(REVISION) \
		--build-arg CREATED=$$(date -u +%Y-%m-%dT%H:%M:%SZ) -t $(IMAGE) .

docker-multi: ## Build the image for PLATFORMS with buildx (PUSH=1 pushes IMAGE)
	$(DOCKER) buildx build --platform $(PLATFORMS) --build-arg VERSION=$(VERSION) \
		--build-arg REVISION=$(REVISION) --build-arg CREATED=$$(date -u +%Y-%m-%dT%H:%M:%SZ) \
		-t $(IMAGE) $(if $(PUSH),--push,) .

test: ## Run the Go and web unit tests (database tests are skipped)
	$(GO) test ./...
	$(PNPM) --dir web test

test-db: ## Run every Go test with -race against a throwaway PostgreSQL container
	$(DOCKER) run -d --rm --name $(TEST_DB_NAME) -e POSTGRES_PASSWORD=test \
		-p 127.0.0.1:$(TEST_DB_PORT):5432 $(TEST_DB_IMAGE) -c max_connections=400 >/dev/null
	trap '$(DOCKER) stop $(TEST_DB_NAME) >/dev/null' EXIT; \
	for i in $$(seq 1 60); do \
		$(DOCKER) exec $(TEST_DB_NAME) pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1 && break; sleep 1; \
	done; \
	INFRADASH_TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:$(TEST_DB_PORT)/postgres?sslmode=disable" \
		$(GO) test -race -count=1 ./...

lint: ## gofmt check, go vet, ESLint, TypeScript and Prettier checks
	@out=$$(gofmt -l cmd internal pkg deploy); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	$(PNPM) --dir web lint
	$(PNPM) --dir web typecheck
	$(PNPM) --dir web format:check

fmt: ## Format Go (gofmt) and web (prettier) sources
	gofmt -w cmd internal pkg deploy
	$(PNPM) --dir web format

dev-db: ## Start (or reuse) a persistent development PostgreSQL container
	@if [ -z "$$($(DOCKER) ps -q -f name=^$(DEV_DB_NAME)$$)" ]; then \
		$(DOCKER) start $(DEV_DB_NAME) >/dev/null 2>&1 || \
		$(DOCKER) run -d --name $(DEV_DB_NAME) -e POSTGRES_PASSWORD=infradash -e POSTGRES_DB=infradash \
			-v $(DEV_DB_NAME):/var/lib/postgresql/data -p 127.0.0.1:$(DEV_DB_PORT):5432 $(TEST_DB_IMAGE) >/dev/null; \
	fi
	@for i in $$(seq 1 60); do \
		$(DOCKER) exec $(DEV_DB_NAME) pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1 && exit 0; sleep 1; \
	done; echo "PostgreSQL did not become ready" >&2; exit 1

dev-db-stop: ## Stop the development PostgreSQL container (data is kept in a volume)
	-$(DOCKER) stop $(DEV_DB_NAME)

# The dev secret key is generated once and kept in .dev/ (git-ignored): the
# stored secrets of the dev database stay readable across runs.
dev-server: dev-db ## Run the server in dev mode (CORS for Vite, text logs) on :8080
	@mkdir -p $(DEV_DIR)
	@[ -s $(DEV_DIR)/secret.key ] || (umask 077; head -c 32 /dev/urandom | base64 > $(DEV_DIR)/secret.key)
	INFRADASH_DATABASE_URL="$${INFRADASH_DATABASE_URL:-postgres://postgres:infradash@127.0.0.1:$(DEV_DB_PORT)/infradash?sslmode=disable}" \
	INFRADASH_SECRET_KEY="$${INFRADASH_SECRET_KEY:-$$(cat $(DEV_DIR)/secret.key)}" \
	INFRADASH_DEV=true INFRADASH_INSECURE_COOKIES=true \
	INFRADASH_DIST_DIR="$${INFRADASH_DIST_DIR:-dist}" \
		$(GO) run -ldflags "$(LDFLAGS)" ./cmd/infradash-server

dev-web: ## Run the Vite dev server (proxies /api to the dev server on :8080)
	$(PNPM) --dir web dev

clean: ## Remove build outputs (bin/, dist/, web/dist and the embedded SPA copy)
	rm -rf bin dist web/dist
	find $(WEBUI_DIST) -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
