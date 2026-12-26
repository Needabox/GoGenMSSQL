# Basic Example

Demonstrates standard SQL Server stored procedure introspection (`GetCourseByID`, `ListCourses`, `DeleteCourse`) alongside manual `overrides.procedures` for a stored procedure that returns rows from a `#temp` table (`GetCourseSummaryReport`).

## Run Locally

```bash
# 1. Apply schema.sql to your SQL Server database
# 2. Generate Go code and .mssqlgen/metadata.json
export MSSQLGEN_DSN="sqlserver://sa:YourPassword@localhost:1433?database=example_db&encrypt=disable"
mssqlgen generate

# 3. Verify offline (no database connection required)
unset MSSQLGEN_DSN
mssqlgen verify
```
