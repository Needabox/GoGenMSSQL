package ir

import (
	"testing"

	"github.com/Needabox/GoGenMSSQL/internal/config"
	"github.com/Needabox/GoGenMSSQL/internal/introspect"
	"github.com/Needabox/GoGenMSSQL/internal/parser"
)

func TestMapSQLTypePointerAndSQLNull(t *testing.T) {
	ptrCfg := &config.Config{
		Types: config.TypesConfig{
			Nullable: "pointer",
			Decimal:  "github.com/shopspring/decimal",
		},
	}
	nullCfg := &config.Config{
		Types: config.TypesConfig{
			Nullable: "sql_null",
			Decimal:  "github.com/shopspring/decimal",
		},
	}

	if got := MapSQLType("uniqueidentifier", false, "", ptrCfg); got.Type != "mssql.UniqueIdentifier" || got.ImportAlias != "mssql" {
		t.Fatalf("unexpected non-null uniqueidentifier: %+v", got)
	}
	if got := MapSQLType("uniqueidentifier", true, "", ptrCfg); got.Type != "*mssql.UniqueIdentifier" {
		t.Fatalf("unexpected pointer uniqueidentifier: %+v", got)
	}
	if got := MapSQLType("uniqueidentifier", true, "", nullCfg); got.Type != "mssql.NullUniqueIdentifier" {
		t.Fatalf("unexpected sql_null uniqueidentifier: %+v", got)
	}
	if got := MapSQLType("nvarchar(255)", true, "", nullCfg); got.Type != "sql.NullString" || got.ImportPath != "database/sql" {
		t.Fatalf("unexpected sql_null nvarchar: %+v", got)
	}
	if got := MapSQLType("decimal(18,2)", true, "", ptrCfg); got.Type != "*decimal.Decimal" {
		t.Fatalf("unexpected pointer decimal: %+v", got)
	}
	if got := MapSQLType("decimal(18,2)", true, "", nullCfg); got.Type != "decimal.NullDecimal" {
		t.Fatalf("unexpected sql_null decimal: %+v", got)
	}
}

func TestToPascalAndCamelCase(t *testing.T) {
	if got := ToPascalCase("user_uuid"); got != "UserUUID" {
		t.Fatalf("got %q, want UserUUID", got)
	}
	if got := ToPascalCase("zoom_join_url"); got != "ZoomJoinURL" {
		t.Fatalf("got %q, want ZoomJoinURL", got)
	}
	if got := ToCamelCase("type"); got != "typeVal" {
		t.Fatalf("expected Go keyword escaping, got %q", got)
	}
}

func TestBuildQueryIRWithTempTableOverride(t *testing.T) {
	cfg := &config.Config{
		Types: config.TypesConfig{
			Nullable: "pointer",
			Decimal:  "github.com/shopspring/decimal",
		},
		Overrides: config.OverrideCfg{
			Procedures: map[string]config.ProcedureOverride{
				"dbo.GetReport": {
					Columns: []config.ColumnOverride{
						{Name: "total_courses", SQLType: "bigint", Nullable: false},
						{Name: "avg_price", SQLType: "decimal", Nullable: true},
					},
				},
			},
		},
	}

	spec := parser.QuerySpec{
		Name:       "GetReport",
		Cmd:        parser.CmdOne,
		SourceFile: "db/queries/report.sql",
		RawSQL:     "EXEC dbo.GetReport;",
		Schema:     "dbo",
		Procedure:  "GetReport",
	}
	proc := &introspect.ProcedureMeta{
		Schema:    "dbo",
		Name:      "GetReport",
		ResultErr: "error 11526: metadata could not be determined because statement uses a temp table",
	}

	qir, err := BuildQueryIR(spec, proc, cfg)
	if err != nil {
		t.Fatalf("BuildQueryIR with override failed: %v", err)
	}
	if len(qir.Columns) != 2 || qir.Columns[0].GoType != "int64" || qir.Columns[1].GoType != "*decimal.Decimal" {
		t.Fatalf("unexpected override columns: %+v", qir.Columns)
	}
}
