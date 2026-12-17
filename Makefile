SHELL := /bin/bash
LOCAL_ORIGINS ?= http://localhost:8081,http://127.0.0.1:8081
WEB_PORT ?= 3000
GOBIN := bin

.PHONY: dev demo test test-go test-web lint build build-go bench e2e up down clean

web/node_modules:
	cd web && npm ci

dev: build-go web/node_modules
	@trap 'kill $$fixture_pid $$api_pid $$web_pid 2>/dev/null || true' INT TERM EXIT; \
		./$(GOBIN)/gobench-fixture >/tmp/gobench-fixture.log 2>&1 & fixture_pid=$$!; \
		GOBENCH_ALLOW_LOCAL=true GOBENCH_LOCAL_ORIGINS="$(LOCAL_ORIGINS)" GOBENCH_ALLOWED_ORIGINS="http://localhost:$(WEB_PORT),http://127.0.0.1:$(WEB_PORT),http://localhost:8080,http://127.0.0.1:8080" ./$(GOBIN)/gobench-api & api_pid=$$!; \
		(cd web && GOBENCH_API_URL=http://127.0.0.1:8080 GOBENCH_DEMO_URL=http://localhost:8081/demo/ok npm run dev -- --port $(WEB_PORT)) & web_pid=$$!; \
		wait

demo:
	@mkdir -p $(GOBIN)
	go build -o $(GOBIN)/gobench-fixture ./cmd/gobench-fixture
	go build -o $(GOBIN)/gobench ./cmd/gobench
	@trap 'kill $$pid 2>/dev/null || true' EXIT; \
		./$(GOBIN)/gobench-fixture >/tmp/gobench-fixture.log 2>&1 & \
		pid=$$!; \
		for i in $$(seq 1 50); do curl -fsS http://127.0.0.1:8081/healthz >/dev/null 2>&1 && break; sleep 0.1; done; \
		./$(GOBIN)/gobench --url http://127.0.0.1:8081/demo/ok \
			--requests 100 --concurrency 10 --timeout 5s --max-rps 20 --authorized --allow-local

test: test-go test-web

test-go:
	go test -race -cover ./cmd/... ./internal/...

test-web: web/node_modules
	cd web && npm test

lint: web/node_modules
	@test -z "$$(gofmt -l cmd internal)" || (echo "gofmt needed:"; gofmt -l cmd internal; exit 1)
	go vet ./cmd/... ./internal/...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./cmd/... ./internal/...; else echo "golangci-lint not installed locally; CI runs it."; fi
	cd web && npm run lint && npm run typecheck

build-go:
	@mkdir -p $(GOBIN)
	go build -o $(GOBIN)/gobench ./cmd/gobench
	go build -o $(GOBIN)/gobench-api ./cmd/gobench-api
	go build -o $(GOBIN)/gobench-fixture ./cmd/gobench-fixture

build: build-go web/node_modules
	cd web && npm run build

bench:
	go test -bench=. -benchmem ./cmd/... ./internal/...

e2e: web/node_modules
	cd web && npx playwright test

up:
	docker compose up --build

down:
	docker compose down --remove-orphans

clean:
	rm -rf $(GOBIN) web/.next web/out web/playwright-report web/test-results
