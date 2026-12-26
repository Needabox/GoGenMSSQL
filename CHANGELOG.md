# Changelog

All notable changes to **GoGenMSSQL (`mssqlgen`)** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-26

### Added
- Initial open-source release of `mssqlgen` (`github.com/Needabox/GoGenMSSQL`).
- CLI subcommands: `init`, `generate`, `verify`, `inspect`, and `version` (with ldflags commit/date metadata).
- SQL query parser supporting `:one`, `:many`, `:exec`, and `:execrows` with positional (`@p1`, `@p2`) and named SP bindings (`@param = @p1`).
- Read-only SQL Server introspection via `sys.procedures`, `sys.parameters`, `sys.types`, `sys.sql_modules`, and `sys.dm_exec_describe_first_result_set_for_object`.
- Explicit `UNIQUEIDENTIFIER` mapping to `mssql.UniqueIdentifier` and `DECIMAL`/`NUMERIC` mapping to `github.com/shopspring/decimal`.
- Nullable type modes: `pointer` (default) and `sql_null`.
- Manual `overrides.procedures` and `overrides.types` fallback in `mssqlgen.yaml` for `#temp` tables and dynamic SQL.
- Deterministic `.mssqlgen/metadata.json` manifest and offline `mssqlgen verify` command for CI pipelines.
- Runnable `examples/basic`, GitHub Actions CI (with MSSQL 2022 container), and GoReleaser configuration.
