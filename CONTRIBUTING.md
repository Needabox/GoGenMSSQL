# Contributing to GoGenMSSQL (`mssqlgen`)

Thank you for your interest in contributing to GoGenMSSQL!

## Local Development Setup

Requirements:
- Go `1.24+`
- Docker (optional, for SQL Server 2022 integration tests)

Run tests and linter checks:

```bash
make vet
make test
make build
```

## Project Layout

- `cmd/mssqlgen/` — CLI binary entrypoint.
- `internal/cli/` — Cobra subcommands (`init`, `generate`, `verify`, `inspect`, `version`).
- `internal/config/` — `mssqlgen.yaml` schema, defaults, and SHA-256 hashing.
- `internal/parser/` — SQL query annotation parser (`-- name: <Name> :<cmd>` + `EXEC` bindings).
- `internal/introspect/` — Read-only SQL Server system catalog introspection.
- `internal/ir/` — Intermediate Representation, SQL-to-Go type mapping, and `.mssqlgen/metadata.json` manifest.
- `internal/codegen/` — Deterministic `go/format`-verified Go source emission.

## Guidelines

1. Keep `internal/introspect` strictly **read-only** — never execute user stored procedures during introspection.
2. Preserve deterministic output ordering so `mssqlgen verify` stays reproducible across operating systems.
3. Include unit tests for any parser, type mapping, or codegen changes.
4. Ensure `go vet ./...` and `go test -race ./...` pass before opening a pull request.
