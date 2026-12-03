VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build run install test test-integration lint clean

build: ## Build ./bin/vidlet
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/vidlet ./cmd/vidlet

run: build ## Build and launch the TUI
	./bin/vidlet

install: ## Install into $GOBIN
	go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/vidlet

test: ## Unit tests (offline)
	go test -race ./...

test-integration: ## Hits YouTube; needs yt-dlp + ffmpeg
	go test -tags integration -race ./internal/core -v

lint:
	gofmt -l . | (! grep .)
	go vet ./...

clean:
	rm -rf bin
