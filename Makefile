SHELL := /bin/bash
.DEFAULT_GOAL := build
ENV := test ! -f .tools/env.sh || . .tools/env.sh;
VERSION := $(shell cat VERSION)
SCRIPTS := install.sh tools/setup.sh $(wildcard bench/*.sh internal/handout/*.sh .github/*.sh) tools/clients.sh tools/packages.sh

.PHONY: tools build web generate check bench web-test pictures release

tools: ## project-local tools, nothing system-wide
	tools/setup.sh

web:
	$(ENV) cd web && npm run build

build: web ## the panel, then the rozaneh binary
	$(ENV) CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/kazempour-dev/rozaneh/internal/release.Version=$(VERSION)" -o dist/rozaneh ./cmd/rozaneh

generate: ## API description, TypeScript client and the list of third-party software
	$(ENV) go run ./tools/schema web/src/api/openapi.json web/src/api/codes.json && (cd web && npm run generate) && go run ./tools/notices THIRD_PARTY.md

check: ## formatters, linters, translations, generated files and unit tests
	$(ENV) golangci-lint run ./...
	$(ENV) shellcheck $(SCRIPTS)
	$(ENV) go test -race ./...
	$(ENV) govulncheck ./...
	$(ENV) gitleaks git --no-banner --redact .
	$(ENV) cd web && npm run check
	$(MAKE) generate
	git diff --exit-code -- web/src/api THIRD_PARTY.md

web-test: ## browser tests in both languages, both themes and phone width
	$(ENV) cd web && npm test

pictures: ## the pictures of the guides, taken from the demo
	$(ENV) cd web && npx playwright test --config pictures.config.ts

bench: ## end-to-end tests in a disposable virtual machine
	bench/run.sh

release: web ## archives for both architectures; PACKAGES=dir adds the offline bundles
	$(ENV) for arch in amd64 arm64; do \
		go run ./tools/release build -arch $$arch -out dist && \
		{ test -z "$(PACKAGES)" || go run ./tools/release bundle -arch $$arch -out dist -packages "$(PACKAGES)/packages-$$arch"; } && \
		rm -rf dist/rozaneh-*-$$arch || exit 1; \
	done
	$(ENV) go run ./tools/release sums -out dist
