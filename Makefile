.PHONY: doctor dev build build-linux build-mac install-mac release test test-go test-fe lint lint-go lint-fe bench clean

WAILS_TAGS := webkit2_41

doctor:
	@echo "==> Checking toolchain"
	@go version
	@node -v
	@npm -v
	@command -v wails >/dev/null 2>&1 && wails doctor || echo "wails CLI not installed (install via: go install github.com/wailsapp/wails/v2/cmd/wails@latest)"
	@if [ "$$(uname -s)" = "Linux" ]; then \
		pkg-config --modversion gtk+-3.0 webkit2gtk-4.1; \
	fi

dev:
	wails dev -tags $(WAILS_TAGS)

build:
	wails build -tags $(WAILS_TAGS) -clean

build-linux:
	GOOS=linux GOARCH=amd64 go build ./internal/core/... ./internal/platform/...

build-mac:
	bash packaging/macos/build_app.sh

install-mac: build-mac
	rm -rf /Applications/OpenGrid.app
	cp -R build/bin/OpenGrid.app /Applications/OpenGrid.app
	@echo "Installed /Applications/OpenGrid.app"

# Release archives for this OS in dist/: make release VERSION=0.2.0
release:
	VERSION=$(VERSION) bash packaging/build_release.sh

test: test-go test-fe

test-go:
	go test -race -count=1 ./cmd/... ./internal/...

test-fe:
	cd frontend && npm test

lint: lint-go lint-fe

lint-go:
	go vet ./cmd/... ./internal/...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./cmd/... ./internal/...; \
	else \
		echo "golangci-lint not installed; skipped (go vet passed)"; \
	fi

lint-fe:
	cd frontend && npm run typecheck && npm run lint

bench:
	go test -bench=. -benchmem ./internal/core/...

clean:
	rm -rf build/bin frontend/dist packaging/dist dist
