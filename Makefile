SHELL := /bin/sh

PNPM ?= pnpm
GO ?= go
GOLANGCI_LINT ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
GITLEAKS ?= $(GO) run github.com/zricethezav/gitleaks/v8@v8.30.1
GOVULNCHECK ?= $(GO) run golang.org/x/vuln/cmd/govulncheck@v1.10.0
GOSEC ?= $(GO) run github.com/securego/gosec/v2/cmd/gosec@v2.30.0
GREMLINS ?= $(GO) run github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0
TEST_DATABASE_URL ?= postgres://born@127.0.0.1:5432/lunyu_test?sslmode=disable
LUNYU_E2E_DATABASE_URL ?= postgres://born@127.0.0.1:5432/lunyu_e2e?sslmode=disable
LUNYU_DEV_DATABASE_URL ?= postgres://born@127.0.0.1:5432/lunyu_dev?sslmode=disable

export TEST_DATABASE_URL
export LUNYU_E2E_DATABASE_URL
export GREMLINS

.PHONY: ci dev gate web web-security api api-lint api-security api-integration api-mutation e2e-smoke db-up test coverage lint build

ci: gate web web-security api api-lint api-security api-integration api-mutation e2e-smoke

# 本机演示：起库、起服务端（假模型）、起客户端，一条命令。
dev: db-up
	@cd services/api && LUNYU_HTTP_ADDR=127.0.0.1:18080 LUNYU_DATABASE_URL='$(LUNYU_DEV_DATABASE_URL)' LUNYU_AUTO_MIGRATE=true $(GO) run ./cmd/lunyu-api &
	@echo "服务端在 http://127.0.0.1:18080，客户端在 http://127.0.0.1:5173"
	@$(PNPM) dev

gate:
	node tools/gate.mjs

web:
	$(PNPM) --filter @lunyu/web typecheck
	$(PNPM) --filter @lunyu/web typecheck:node
	$(PNPM) --filter @lunyu/web typecheck:e2e
	$(PNPM) --filter @lunyu/web lint
	$(PNPM) --filter @lunyu/web format
	$(PNPM) --filter @lunyu/web test:coverage
	$(PNPM) --filter @lunyu/web build
	$(PNPM) --filter @lunyu/web size

web-security:
	$(GITLEAKS) dir apps/web --no-banner --redact --exit-code 1
	$(PNPM) audit --prod --audit-level high

api:
	cd services/api && test -z "$$(gofmt -l .)"
	cd services/api && $(GO) vet ./...
	sh tools/test-go-unit.sh
	cd services/api && $(GO) build -o lunyu-api ./cmd/lunyu-api

api-lint:
	cd services/api && $(GOLANGCI_LINT) run --timeout=5m

api-security:
	$(GITLEAKS) dir . --no-banner --redact --exit-code 1
	cd services/api && $(GOVULNCHECK) ./...
	cd services/api && $(GOSEC) -fmt=sarif -out=gosec.sarif ./...

db-up:
	docker compose up -d --wait

api-integration: db-up
	sh tools/check-go-coverage.sh

api-mutation:
	sh tools/check-go-mutation.sh

e2e-smoke: db-up
	$(PNPM) --filter @lunyu/web e2e:smoke

test:
	$(PNPM) --filter @lunyu/web test
	sh tools/test-go-unit.sh

coverage: db-up
	$(PNPM) --filter @lunyu/web test:coverage
	sh tools/check-go-coverage.sh

lint:
	$(PNPM) --filter @lunyu/web lint
	cd services/api && test -z "$$(gofmt -l .)"
	cd services/api && $(GO) vet ./...

build:
	$(PNPM) --filter @lunyu/web build
	cd services/api && $(GO) build -o lunyu-api ./cmd/lunyu-api
