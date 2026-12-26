package codegen

import (
	"strings"
	"testing"

	"github.com/Needabox/GoGenMSSQL/internal/ir"
)

func TestRenderDeterministic(t *testing.T) {
	m := &ir.Manifest{
		SchemaVersion: "1",
		Package:       "db",
		OutputDir:     "internal/db",
		Queries: []ir.QueryIR{
			{
				Name:       "GetCourseByID",
				Cmd:        "one",
				SourceFile: "db/queries/course.sql",
				RawSQL:     "EXEC dbo.GetCourseByID @id = @p1;",
				Schema:     "dbo",
				Procedure:  "GetCourseByID",
				Params: []ir.ParamIR{
					{
						Placeholder: "p1",
						Position:    1,
						SPParamName: "@id",
						FieldName:   "ID",
						VarName:     "id",
						SQLType:     "bigint",
						GoType:      "int64",
					},
				},
				Columns: []ir.ColumnIR{
					{Ordinal: 1, Name: "id", FieldName: "ID", SQLType: "bigint", GoType: "int64"},
					{Ordinal: 2, Name: "uuid", FieldName: "UUID", SQLType: "uniqueidentifier", GoType: "mssql.UniqueIdentifier", ImportPath: "github.com/microsoft/go-mssqldb", ImportAlias: "mssql"},
					{Ordinal: 3, Name: "deleted_at", FieldName: "DeletedAt", SQLType: "datetime2", GoType: "*time.Time", ImportPath: "time", Nullable: true},
				},
			},
		},
	}

	files, err := Render(m)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	code := string(files[0].Content)
	if !strings.Contains(code, "mssql.UniqueIdentifier") || !strings.Contains(code, `sql.Named("p1", id)`) {
		t.Fatalf("unexpected generated code:\n%s", code)
	}
}
