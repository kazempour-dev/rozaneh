SHELL := /bin/bash
.DEFAULT_GOAL := build
ENV := test ! -f .tools/env.sh || . .tools/env.sh;
VERSION := $(shell cat VERSION)
SCRIPTS := install.sh tools/setup.sh $(wildcard bench/*.sh internal/handout/*.sh)

.PHONY: tools build web generate check bench web-test release

tools: ## project-local tools, nothing system-wide
	tools/setup.sh

web:
	$(ENV) cd web && npm run build

build: web ## the panel, then the rozaneh binary
	$(ENV) CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/kazempour-dev/rozaneh/internal/release.Version=$(VERSION)" -o dist/rozaneh ./cmd/rozaneh

generate: ## API description and TypeScript client
	$(ENV) go run ./tools/schema web/src/api/openapi.json web/src/api/codes.json && cd web && npm run generate

check: ## formatters, linters, translations, generated files and unit tests
	$(ENV) golangci-lint run ./...
	$(ENV) shellcheck $(SCRIPTS)
	$(ENV) go test -race ./...
	$(ENV) govulncheck ./...
	$(ENV) gitleaks git --no-banner --redact .
	$(ENV) cd web && npm run check
	$(MAKE) generate
	git diff --exit-code -- web/src/api

web-test: ## browser tests in both languages, both themes and phone width
	$(ENV) cd web && npm test

bench: ## end-to-end tests in a disposable virtual machine
	bench/run.sh

release: web ## archives for both architectures
	$(ENV) for arch in amd64 arm64; do go run ./tools/release build -arch $$arch -out dist || exit 1; done
	$(ENV) go run ./tools/release sums -out dist
