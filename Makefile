.PHONY: build install test vet lint

VERSION ?= 0.1.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/Needabox/GoGenMSSQL/internal/cli.Version=$(VERSION) \
	-X github.com/Needabox/GoGenMSSQL/internal/cli.Commit=$(COMMIT) \
	-X github.com/Needabox/GoGenMSSQL/internal/cli.BuildDate=$(DATE)

build:
	go build -ldflags "$(LDFLAGS)" -o bin/mssqlgen ./cmd/mssqlgen

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/mssqlgen

test:
	go test -race -v ./...

vet:
	go vet ./...
