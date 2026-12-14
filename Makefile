# Go's — common development tasks.  Run `make` or `make help` to list them.

SHELL := /bin/bash
.DEFAULT_GOAL := help

# Version embedded in the binary (shown in About). Defaults to the latest tag,
# e.g. "0.2.0", "0.2.0-3-gabc1234" after it, plus "-dirty" with uncommitted changes.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
LDFLAGS := -X gos/internal/core.Version=$(VERSION)

# WebKit2GTK 4.1 is the only version on Ubuntu 24.04+; Wails needs the tag.
TAGS ?= webkit2_41

WAILS ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)
DIST := dist
PKG_LINUX := gos-v$(VERSION)-linux-amd64

GO_PKGS := ./internal/... ./assets/...

.PHONY: help
help: ## Show this help
	@echo "Go's make targets (version $(VERSION))"; echo
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[35m%-15s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# ---------------------------------------------------------------- setup

.PHONY: deps
deps: ## Install frontend dependencies and check the toolchain
	cd frontend && npm ci
	@command -v go >/dev/null || { echo "Go is not installed: https://go.dev/dl/"; exit 1; }
	@test -x "$(WAILS)" || { echo "Wails CLI missing: go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1"; exit 1; }
	@command -v gopls >/dev/null || test -x $(HOME)/go/bin/gopls || echo "Optional: go install golang.org/x/tools/gopls@latest (completion and diagnostics)"
	@echo "Toolchain OK. Run 'make doctor' if the desktop build fails."

.PHONY: doctor
doctor: ## Check system dependencies for the desktop build (wails doctor)
	$(WAILS) doctor

# ---------------------------------------------------------------- develop

.PHONY: dev
dev: ## Run the app with hot reload (data in /tmp/gos-dev, not your real data)
	GOS_DATA_DIR=/tmp/gos-dev $(WAILS) dev -tags $(TAGS)

.PHONY: dev-real
dev-real: ## Run the app with hot reload using your real snippets and history
	$(WAILS) dev -tags $(TAGS)

.PHONY: run
run: build ## Build and start the app
	./build/bin/gos

# ---------------------------------------------------------------- quality

.PHONY: vet
vet: ## go vet the core
	go vet $(GO_PKGS)

.PHONY: test
test: ## Go tests with the race detector
	go test -race -count=1 $(GO_PKGS)

.PHONY: test-short
test-short: ## Go tests, skipping the slow "run every example" test
	go test -short -count=1 $(GO_PKGS)

.PHONY: typecheck
typecheck: ## TypeScript type-check of the frontend
	cd frontend && npx tsc --noEmit

.PHONY: fmt
fmt: ## Format Go code with gofmt
	gofmt -w internal assets main.go

.PHONY: check
check: vet test typecheck ## Everything CI checks (run before pushing)
	@test -z "$$(gofmt -l internal assets main.go)" || { echo "Not gofmt-formatted:"; gofmt -l internal assets main.go; exit 1; }
	@echo "All checks passed."

.PHONY: examples
examples: ## Regenerate the learning examples and verify every one runs as documented
	python3 scripts/gen_examples.py
	go test -count=1 ./internal/learning/

# ---------------------------------------------------------------- build

.PHONY: build
build: ## Build the desktop app for Linux → build/bin/gos
	$(WAILS) build -tags $(TAGS) -ldflags "$(LDFLAGS)"
	@echo "Built build/bin/gos (version $(VERSION))"

.PHONY: build-windows
build-windows: ## Cross-compile for Windows → build/bin/gos.exe
	$(WAILS) build -platform windows/amd64 -ldflags "$(LDFLAGS)"
	@echo "Built build/bin/gos.exe (version $(VERSION))"

.PHONY: package
package: build ## Linux release package → dist/gos-v<version>-linux-amd64.tar.gz
	rm -rf "$(DIST)/$(PKG_LINUX)" && mkdir -p "$(DIST)/$(PKG_LINUX)"
	cp build/bin/gos build/appicon.png README.md LICENSE packaging/linux/install.sh packaging/linux/uninstall.sh "$(DIST)/$(PKG_LINUX)/"
	cp -r LICENSES "$(DIST)/$(PKG_LINUX)/"
	tar -C "$(DIST)" -czf "$(DIST)/$(PKG_LINUX).tar.gz" "$(PKG_LINUX)"
	rm -rf "$(DIST)/$(PKG_LINUX)"
	@echo "Created $(DIST)/$(PKG_LINUX).tar.gz"

.PHONY: install
install: package ## Install the build into ~/.local with an app-menu entry
	cd "$(DIST)" && tar -xzf "$(PKG_LINUX).tar.gz" && "./$(PKG_LINUX)/install.sh" && rm -rf "$(PKG_LINUX)"

.PHONY: uninstall
uninstall: ## Remove the ~/.local installation (keeps your data)
	./packaging/linux/uninstall.sh

.PHONY: clean
clean: ## Remove build output
	rm -rf build/bin "$(DIST)" frontend/dist

# ---------------------------------------------------------------- release

# make release V=0.2.0  → checks, then tags v0.2.0 and pushes it; GitHub Actions
# builds Linux, Windows and macOS packages and publishes the release.
.PHONY: release
release: ## Tag and publish a release: make release V=0.2.0
	@test -n "$(V)" || { echo "Usage: make release V=0.2.0"; exit 1; }
	@echo "$(V)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo "V must look like 0.2.0 (no leading v)"; exit 1; }
	@test "$$(git rev-parse --abbrev-ref HEAD)" = main || { echo "Switch to main first."; exit 1; }
	@test -z "$$(git status --porcelain)" || { echo "Commit or stash your changes first."; git status --short; exit 1; }
	git fetch --quiet origin
	@test "$$(git rev-parse HEAD)" = "$$(git rev-parse origin/main)" || { echo "main is not in sync with origin/main: pull or push first."; exit 1; }
	@! git rev-parse -q --verify "refs/tags/v$(V)" >/dev/null || { echo "Tag v$(V) already exists."; exit 1; }
	$(MAKE) check
	git tag -a "v$(V)" -m "Go's v$(V)"
	git push origin "v$(V)"
	@echo "Pushed v$(V). Follow the build at https://github.com/JuD4Mo/gos/actions"
