# Mandate. The app's name and compose project live in one place each:
# core/internal/app/app.go (Name, Slug) and COMPOSE_PROJECT_NAME below/.env.
COMPOSE_PROJECT_NAME ?= mandate
TEST_PG_PORT ?= 5543
TEST_PG ?= mandate-testpg
TEST_DSN ?= postgres://postgres:test@127.0.0.1:$(TEST_PG_PORT)/mandate_test?sslmode=disable
PLATFORM_REPO ?= ../longtail-platform
PLATFORM_TAG ?= v0.3
# The keys folder: MANDATE_KEYS_DIR from .env, else ./data/keys.
SCAN_KEYS ?= $(or $(shell sed -n 's/^MANDATE_KEYS_DIR=//p' .env 2>/dev/null),./data/keys)

export COMPOSE_PROJECT_NAME

.PHONY: up down logs build check test test-go test-worker test-proposer test-validator vet words scan platform-pull
.PHONY: test-research test-research-go test-research-worker vet-research

## up: start the app on http://localhost:8803 (the setup screen until its keys are in place)
up:
	@test -f .env || cp .env.example .env
	docker compose up --build

down:
	docker compose down

logs:
	docker compose logs -f core worker proposer

build:
	docker compose build

## check: vet, every test suite and both scans
check: vet words test scan

vet:
	cd core && go vet ./...

test: test-go test-worker test-proposer

# The test database runs as its own container on the test port. One that is
# already running is used and left running; one started here is stopped
# (and, being started with --rm, removed) when the tests end.
test-go:
	@started=0; \
	if ! docker ps --format '{{.Names}}' | grep -qx $(TEST_PG); then \
	  docker run -d --rm --name $(TEST_PG) -p 127.0.0.1:$(TEST_PG_PORT):5432 \
	    -e POSTGRES_PASSWORD=test -e POSTGRES_DB=mandate_test postgres:16-alpine >/dev/null; started=1; \
	  for i in $$(seq 1 30); do docker exec $(TEST_PG) pg_isready -U postgres -q && break; sleep 1; done; \
	fi; \
	cd core && MANDATE_TEST_DSN='$(TEST_DSN)' go test -p 1 -count=1 ./...; rc=$$?; \
	if [ $$started = 1 ]; then docker stop $(TEST_PG) >/dev/null; fi; exit $$rc

## test-validator: the proposal station end to end on a LOCAL Solana test
## validator in Docker (Squads v4 cloned into it; keys made in memory; never
## devnet or mainnet) with the real proposer sidecar and the test Postgres.
## Brings the validator up, runs filing's TestValidatorStation, tears it down.
# Its own compose project: COMPOSE_PROJECT_NAME (exported above) would
# otherwise put it in the app's project, and down would touch the app.
VALIDATOR_COMPOSE ?= -p mandate-spike-validator -f scripts/spikes/validator/compose.yaml
VALIDATOR_URL ?= http://127.0.0.1:18899
test-validator:
	@started=0; \
	docker compose $(VALIDATOR_COMPOSE) up -d || exit 1; \
	if ! docker ps --format '{{.Names}}' | grep -qx $(TEST_PG); then \
	  docker run -d --rm --name $(TEST_PG) -p 127.0.0.1:$(TEST_PG_PORT):5432 \
	    -e POSTGRES_PASSWORD=test -e POSTGRES_DB=mandate_test postgres:16-alpine >/dev/null; started=1; \
	  for i in $$(seq 1 30); do docker exec $(TEST_PG) pg_isready -U postgres -q && break; sleep 1; done; \
	fi; \
	(cd proposer && npx tsc -p tsconfig.json); \
	echo "waiting for the validator (slow under amd64 emulation)..."; \
	for i in $$(seq 1 180); do \
	  curl -s -X POST -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":1,"method":"getHealth"}' $(VALIDATOR_URL) | grep -q '"ok"' && break; sleep 2; \
	done; \
	(cd core && MANDATE_VALIDATOR_URL=$(VALIDATOR_URL) MANDATE_TEST_DSN='$(TEST_DSN)' go test -count=1 -v -run '^TestValidatorStation$$' ./internal/filing/); rc=$$?; \
	docker compose $(VALIDATOR_COMPOSE) down >/dev/null 2>&1; \
	if [ $$started = 1 ]; then docker stop $(TEST_PG) >/dev/null; fi; exit $$rc

test-worker:
	cd worker && PYTHONPATH=.:../platform/py .venv/bin/pytest -q

test-proposer:
	cd proposer && npx tsc -p tsconfig.json && node --test 'dist/test/*.test.js'

## test-research: the research engine's suites (research/): its Go packages
## on their own test Postgres (a superuser, port RESEARCH_TEST_PG_PORT),
## then its worker and platform Python tests in research/worker/.venv (made
## with: uv venv -p 3.12 research/worker/.venv, then the hashed
## requirements.txt and pytest). Each skipped test prints its reason (-rs).
RESEARCH_TEST_PG ?= mandate-research-testpg
RESEARCH_TEST_PG_PORT ?= 5547
RESEARCH_TEST_DSN ?= postgres://postgres:test@127.0.0.1:$(RESEARCH_TEST_PG_PORT)/research_test?sslmode=disable
# Placeholders some worker tests need present; never real keys.
RESEARCH_TEST_KEYS = ANTHROPIC_API_KEY=test-not-a-real-key GEMINI_API_KEY=test-not-a-real-key DEEPSEEK_API_KEY=test-not-a-real-key
RESEARCH_PG_UP = started=0; \
	if ! docker ps --format '{{.Names}}' | grep -qx $(RESEARCH_TEST_PG); then \
	  docker run -d --rm --name $(RESEARCH_TEST_PG) -p 127.0.0.1:$(RESEARCH_TEST_PG_PORT):5432 \
	    -e POSTGRES_PASSWORD=test -e POSTGRES_DB=research_test postgres:16-alpine >/dev/null; started=1; \
	  for i in $$(seq 1 30); do docker exec $(RESEARCH_TEST_PG) pg_isready -U postgres -q && break; sleep 1; done; sleep 2; \
	fi
RESEARCH_PG_DOWN = if [ $$started = 1 ]; then docker stop $(RESEARCH_TEST_PG) >/dev/null; fi; exit $$rc

test-research: test-research-go test-research-worker

vet-research:
	cd research/platform && go vet ./...
	cd research/core && go vet ./...

test-research-go:
	@$(RESEARCH_PG_UP); \
	(cd research/platform && MANDATE_RESEARCH_TEST_DSN='$(RESEARCH_TEST_DSN)' go test -p 1 -count=1 ./...) && \
	(cd research/core && MANDATE_RESEARCH_TEST_DSN='$(RESEARCH_TEST_DSN)' go test -p 1 -count=1 ./...); rc=$$?; \
	$(RESEARCH_PG_DOWN)

test-research-worker:
	@$(RESEARCH_PG_UP); \
	(cd research/worker && MANDATE_RESEARCH_TEST_DSN='$(RESEARCH_TEST_DSN)' $(RESEARCH_TEST_KEYS) PYTHONPATH=.:../platform/py .venv/bin/pytest -q -rs -p no:cacheprovider) && \
	(cd research/platform/py && PYTHONPATH=.:../../worker ../../worker/.venv/bin/pytest -q -p no:cacheprovider tests); rc=$$?; \
	$(RESEARCH_PG_DOWN)

## scan: no keys and no unreviewed wallet addresses in anything git would publish
# Words a person should never read on a screen (samples, budgets, the AI
# provider...): scripts/check-words.py, allow list scripts/check-words-allow.txt
words:
	python3 -I scripts/check-words.py

scan:
	MANDATE_KEYS_DIR=$(SCAN_KEYS) scripts/check-scan.sh

## platform-pull: take a tagged platform release (PLATFORM_TAG=v0.x)
platform-pull:
	git subtree pull --prefix platform $(PLATFORM_REPO) $(PLATFORM_TAG) --squash
	git -C $(PLATFORM_REPO) rev-parse '$(PLATFORM_TAG)^{commit}' > platform.lock

# Plain-words check (platform v0.16): make copy-lint COPY_LINT_PATHS='web/src core/internal'
include platform/copy-lint.mk
