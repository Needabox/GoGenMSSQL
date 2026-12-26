# Security Policy

## Introspection Safety Model

`mssqlgen` is designed to inspect SQL Server metadata in **read-only mode** using system catalog views (`sys.procedures`, `sys.schemas`, `sys.parameters`, `sys.types`, `sys.sql_modules`) and `sys.dm_exec_describe_first_result_set_for_object`. It never executes user-defined stored procedures during `generate` or `inspect`.

Best practices when running `mssqlgen`:
- Supply database credentials via environment variables (`MSSQLGEN_DSN`) rather than hardcoding them in `mssqlgen.yaml`.
- Use a least-privilege SQL Server account with `VIEW DEFINITION` permissions for introspection in shared environments.
- Run `mssqlgen verify` offline in CI so CI runners do not require database credentials.

## Reporting a Vulnerability

If you discover a security vulnerability, please report it privately via GitHub Security Advisories on `https://github.com/Needabox/GoGenMSSQL/security/advisories/new` rather than opening a public issue.
