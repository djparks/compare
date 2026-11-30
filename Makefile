BINARY  := bin/gocompare
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

WAILS ?= $(shell command -v wails 2>/dev/null || echo $(HOME)/go/bin/wails)

.PHONY: all build test race fuzz bench bench-large vet fmt lint check golden \
	frontend frontend-check gui gui-dev clean

all: check build

# CLI-only binary (no GUI frontend embedded; "gocompare diff" works).
build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/gocompare

# Frontend: install, type-check, unit-test, build into frontend/dist.
frontend:
	cd frontend && npm install && npm run build

frontend-check:
	cd frontend && npm run check && npm test

# Desktop app: build/bin/gocompare(.app) under cmd/gocompare.
gui:
	cd cmd/gocompare && GOTOOLCHAIN=local $(WAILS) build -ldflags "$(LDFLAGS)"

# Desktop app with hot reload; also served at http://localhost:34115.
gui-dev:
	cd cmd/gocompare && GOTOOLCHAIN=local $(WAILS) dev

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
# staticcheck is pinned to 2025.1.1 (v0.6.1) to run on Go 1.24; @latest
# (v0.8.2 on 2026-11-29) needs Go 1.26 and made go run download it.
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.6.1

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		go run $(STATICCHECK) ./...; \
	fi

# What CI runs.
check: vet race lint frontend-check
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)

# Rewrite golden files after an intentional output change; review the diff.
golden:
	go test ./cmd/gocompare -run Golden -update


clean:
	rm -rf bin/ cmd/gocompare/build/bin
