# GoGenMSSQL (`mssqlgen`)

[![CI](https://github.com/Needabox/GoGenMSSQL/actions/workflows/ci.yml/badge.svg)](https://github.com/Needabox/GoGenMSSQL/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

**Stored-procedure-first Go code generator for Microsoft SQL Server (MSSQL).**

`mssqlgen` bridges the gap for Go teams working with SQL Server Stored Procedures: write clean annotated `EXEC` queries, introspect your SQL Server schema read-only without executing business procedures, and emit deterministic, zero-reflection, type-safe Go code powered by `database/sql` and `go-mssqldb`.

---

## Why GoGenMSSQL?

- **Stored-Procedure-First**: Designed specifically for MSSQL `EXEC dbo.<Procedure>` workflows (`:one`, `:many`, `:exec`, `:execrows`) with named parameter binding (`sql.Named`).
- **Read-Only Introspection**: Uses SQL Server catalog views (`sys.procedures`, `sys.parameters`, `sys.types`, `sys.sql_modules`, and `sys.dm_exec_describe_first_result_set_for_object`) — **never executes your stored procedures** during codegen.
- **MSSQL-Native Type Safety**:
  - Correctly maps `UNIQUEIDENTIFIER` to `mssql.UniqueIdentifier` (preserving SQL Server mixed-endian GUID byte order).
  - Supports `DECIMAL` / `NUMERIC` / `MONEY` via `github.com/shopspring/decimal` (or `float64`).
  - Supports nullable conventions via Go **pointers** (`*string`, `*time.Time`, `*int64`) or **`sql.Null*`** (`sql.NullString`, `mssql.NullUniqueIdentifier`, etc.).
- **Deterministic Offline CI Verification**: Writes `.mssqlgen/metadata.json` so `mssqlgen verify` detects SQL/config/code drift in CI **without needing a live SQL Server instance**.
- **Escape Hatch for Dynamic SQL & `#temp` Tables**: Manual `overrides.procedures` fallback in `mssqlgen.yaml` whenever SQL Server cannot statically infer a procedure's result set.
- **Zero Runtime Lock-In**: Generated files under `internal/db/` do not import `GoGenMSSQL`.

---

## Installation

### Via `go install`

```bash
go install github.com/Needabox/GoGenMSSQL/cmd/mssqlgen@latest
```

Verify installation:

```bash
mssqlgen version
```

### From Source

```bash
git clone https://github.com/Needabox/GoGenMSSQL.git
cd GoGenMSSQL
make build
./bin/mssqlgen version
```

---

## Quick Start

### 1. Initialize in your Go project

```bash
mssqlgen init
```

This creates `mssqlgen.yaml` and `db/queries/`.

### 2. Write annotated Stored Procedure calls in `db/queries/course.sql`

```sql
-- name: GetCourseByID :one
EXEC dbo.GetCourseByID @course_id = @p1;

-- name: ListCourses :many
EXEC dbo.ListCourses @search = @p1, @offset = @p2, @limit = @p3;

-- name: DeleteCourse :execrows
EXEC dbo.DeleteCourse @course_id = @p1;
```

Supported command annotations:
- `:one` — returns a single row struct (`<Name>Row`) or a single scalar value if the procedure returns 1 column.
- `:many` — returns a slice (`[]<Name>Row` or `[]T`).
- `:exec` — executes without returning rows (`error`).
- `:execrows` — executes and returns `(int64, error)` via `result.RowsAffected()` *(note: avoid `SET NOCOUNT ON` inside SPs used with `:execrows`)*.

### 3. Generate Go code

```bash
export MSSQLGEN_DSN="sqlserver://sa:YourStrongPass@localhost:1433?database=my_db&encrypt=disable"
mssqlgen generate
```

Generated output in `internal/db/`:
- `db.go` — `DBTX` interface, `*Queries`, `New(db)`, and `WithTx(tx *sql.Tx)` for transactions.
- `<queryfile>.sql.go` — `*Params`, `*Row`, and typed query methods.
- `.mssqlgen/metadata.json` — deterministic IR + SHA-256 manifest (commit this to Git).

### 4. Verify in CI (Offline — No Database Needed)

```bash
mssqlgen verify
```

---

## Configuration (`mssqlgen.yaml`)

```yaml
version: "1"
sql:
  queries:
    - "db/queries/*.sql"
database:
  driver: sqlserver
  dsn_env: MSSQLGEN_DSN
  default_schema: dbo
generate:
  go:
    package: db
    output: internal/db
    runtime: database/sql
types:
  nullable: pointer                     # "pointer" (default) or "sql_null"
  decimal: github.com/shopspring/decimal # or "float64"
overrides:
  types: {}
  procedures:
    dbo.ReportWithTempTable:
      params:
        "@from_date":
          nullable: true
      columns:
        - name: course_id
          sql_type: bigint
          nullable: false
        - name: total_revenue
          sql_type: decimal
          nullable: false
        - name: notes
          sql_type: nvarchar
          nullable: true
```

---

## SQL Server → Go Type Mapping

| SQL Server Type | Non-Nullable Go Type | Nullable (`pointer`) | Nullable (`sql_null`) |
|---|---|---|---|
| `BIGINT` | `int64` | `*int64` | `sql.NullInt64` |
| `INT` | `int32` | `*int32` | `sql.NullInt32` |
| `SMALLINT` | `int16` | `*int16` | `sql.NullInt16` |
| `TINYINT` | `uint8` | `*uint8` | `sql.NullByte` |
| `BIT` | `bool` | `*bool` | `sql.NullBool` |
| `FLOAT` | `float64` | `*float64` | `sql.NullFloat64` |
| `REAL` | `float32` | `*float32` | `sql.NullFloat64` |
| `DECIMAL` / `NUMERIC` / `MONEY` | `decimal.Decimal` | `*decimal.Decimal` | `decimal.NullDecimal` |
| `NVARCHAR` / `VARCHAR` / `CHAR` / `TEXT` | `string` | `*string` | `sql.NullString` |
| `DATETIME2` / `DATETIME` / `DATE` | `time.Time` | `*time.Time` | `sql.NullTime` |
| `UNIQUEIDENTIFIER` | `mssql.UniqueIdentifier` | `*mssql.UniqueIdentifier` | `mssql.NullUniqueIdentifier` |
| `VARBINARY` / `BINARY` | `[]byte` | `[]byte` | `[]byte` |

---

## CLI Commands

| Command | Description |
|---|---|
| `mssqlgen init` | Scaffold `mssqlgen.yaml` and `db/queries/` |
| `mssqlgen generate` | Introspect SQL Server, emit Go files, and update `.mssqlgen/metadata.json` |
| `mssqlgen verify` | Offline drift check against SQL files, config, manifest, and generated Go files |
| `mssqlgen inspect [-p dbo.Proc] [--json]` | Inspect SQL Server stored procedures (read-only) |
| `mssqlgen version` | Print CLI version, commit, and build date |

Global flags: `-c, --config` (default `mssqlgen.yaml`), `--dsn` (override env var).

---

## Examples

See [examples/basic](examples/basic) for a complete runnable SQL Server schema, stored procedures (including a `#temp` table override), and query definitions.

## Contributing & License

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).
Licensed under the [MIT License](LICENSE).
