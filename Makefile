BINARY  := bin/gocompare
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all build test race fuzz bench bench-large vet fmt lint check golden spike spike-build clean

all: check build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/gocompare

test:
	go test ./...

race:
	go test -race ./...

fuzz:
	go test ./internal/diff -run '^$$' -fuzz FuzzLines -fuzztime 30s

bench:
	go test ./internal/diff -run '^$$' -bench . -benchmem

# Whole pipeline on a 1M-line, 12 MB file (takes about a minute).
bench-large:
	go test ./cmd/gocompare -run '^$$' -bench Large -benchmem -benchtime 3x

vet:
	go vet ./...

fmt:
	gofmt -w .

# Uses golangci-lint if installed, otherwise staticcheck via go run.
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		go run honnef.co/go/tools/cmd/staticcheck@latest ./...; \
	fi

# What CI runs.
check: vet race lint
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)

# Rewrite golden files after an intentional output change; review the diff.
golden:
	go test ./cmd/gocompare -run Golden -update

# Phase 0.5 spike (needs the Wails CLI; see spike/wailsview/README.md).
spike:
	cd spike/wailsview && wails dev

spike-build:
	cd spike/wailsview && wails build

clean:
	rm -rf bin/
