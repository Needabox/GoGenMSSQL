package introspect

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"

	_ "github.com/microsoft/go-mssqldb"
)

type ParamMeta struct {
	Name            string
	ParameterID     int
	SQLType         string
	MaxLength       int
	Precision       int
	Scale           int
	IsOutput        bool
	HasDefaultValue bool
	DefaultIsNull   bool
}

type ColumnMeta struct {
	Ordinal    int
	Name       string
	SQLType    string
	IsNullable bool
	MaxLength  int
	Precision  int
	Scale      int
}

type ProcedureMeta struct {
	Schema     string
	Name       string
	ObjectID   int64
	Params     []ParamMeta
	Columns    []ColumnMeta
	ResultErr  string
	Definition string
}

type Inspector struct {
	db *sql.DB
}

func Open(ctx context.Context, dsn string) (*Inspector, error) {
	db, err := sql.Open("sqlserver", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mssql connection: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping mssql: %w", err)
	}
	return &Inspector{db: db}, nil
}

func (in *Inspector) Close() error {
	if in == nil || in.db == nil {
		return nil
	}
	return in.db.Close()
}

func (in *Inspector) ListProcedures(ctx context.Context, schema string) ([]string, error) {
	const q = `
SELECT s.name + '.' + p.name
FROM sys.procedures p
INNER JOIN sys.schemas s ON p.schema_id = s.schema_id
WHERE (@p1 = '' OR LOWER(s.name) = LOWER(@p1))
  AND p.is_ms_shipped = 0
ORDER BY s.name, p.name;`

	rows, err := in.db.QueryContext(ctx, q, sql.Named("p1", schema))
	if err != nil {
		return nil, fmt.Errorf("list procedures: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var fullName string
		if err := rows.Scan(&fullName); err != nil {
			return nil, err
		}
		out = append(out, fullName)
	}
	return out, rows.Err()
}

func (in *Inspector) InspectProcedure(ctx context.Context, schema, name string) (*ProcedureMeta, error) {
	const procQ = `
SELECT p.object_id, s.name, p.name, ISNULL(m.definition, N'')
FROM sys.procedures p
INNER JOIN sys.schemas s ON p.schema_id = s.schema_id
LEFT JOIN sys.sql_modules m ON p.object_id = m.object_id
WHERE LOWER(s.name) = LOWER(@p1) AND LOWER(p.name) = LOWER(@p2);`

	meta := &ProcedureMeta{}
	err := in.db.QueryRowContext(ctx, procQ, sql.Named("p1", schema), sql.Named("p2", name)).
		Scan(&meta.ObjectID, &meta.Schema, &meta.Name, &meta.Definition)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("stored procedure %s.%s not found in database", schema, name)
	}
	if err != nil {
		return nil, fmt.Errorf("lookup procedure %s.%s: %w", schema, name, err)
	}

	params, err := in.inspectParams(ctx, meta.ObjectID, meta.Definition)
	if err != nil {
		return nil, err
	}
	meta.Params = params

	cols, resErr, err := in.inspectResultSet(ctx, meta.ObjectID)
	if err != nil {
		return nil, err
	}
	meta.Columns = cols
	meta.ResultErr = resErr

	return meta, nil
}

func (in *Inspector) inspectParams(ctx context.Context, objectID int64, definition string) ([]ParamMeta, error) {
	const paramQ = `
SELECT
    pm.parameter_id,
    pm.name,
    t.name AS type_name,
    pm.max_length,
    pm.precision,
    pm.scale,
    pm.is_output,
    pm.has_default_value
FROM sys.parameters pm
INNER JOIN sys.types t ON pm.user_type_id = t.user_type_id
WHERE pm.object_id = @p1
ORDER BY pm.parameter_id;`

	rows, err := in.db.QueryContext(ctx, paramQ, sql.Named("p1", objectID))
	if err != nil {
		return nil, fmt.Errorf("inspect params for object %d: %w", objectID, err)
	}
	defer rows.Close()

	var out []ParamMeta
	for rows.Next() {
		var p ParamMeta
		if err := rows.Scan(
			&p.ParameterID,
			&p.Name,
			&p.SQLType,
			&p.MaxLength,
			&p.Precision,
			&p.Scale,
			&p.IsOutput,
			&p.HasDefaultValue,
		); err != nil {
			return nil, err
		}
		if hasNullDefault(definition, p.Name) {
			p.DefaultIsNull = true
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func hasNullDefault(definition, paramName string) bool {
	if definition == "" || paramName == "" {
		return false
	}
	// Restrict search to procedure header (before AS\b)
	header := definition
	asRe := regexp.MustCompile(`(?is)\bAS\b`)
	if loc := asRe.FindStringIndex(definition); loc != nil {
		header = definition[:loc[0]]
	}
	escaped := regexp.QuoteMeta(paramName)
	pattern := fmt.Sprintf(`(?i)%s\s+[^,\r\n]*?=\s*NULL\b`, escaped)
	re := regexp.MustCompile(pattern)
	return re.MatchString(header)
}

func (in *Inspector) inspectResultSet(ctx context.Context, objectID int64) ([]ColumnMeta, string, error) {
	const colQ = `
SELECT
    ISNULL(column_ordinal, 0),
    ISNULL(name, N''),
    ISNULL(system_type_name, N''),
    ISNULL(is_nullable, 1),
    ISNULL(max_length, 0),
    ISNULL(precision, 0),
    ISNULL(scale, 0),
    ISNULL(error_number, 0),
    ISNULL(error_message, N'')
FROM sys.dm_exec_describe_first_result_set_for_object(@p1, 0)
WHERE ISNULL(is_hidden, 0) = 0
ORDER BY column_ordinal;`

	rows, err := in.db.QueryContext(ctx, colQ, sql.Named("p1", objectID))
	if err != nil {
		return nil, "", fmt.Errorf("describe first result set for object %d: %w", objectID, err)
	}
	defer rows.Close()

	var cols []ColumnMeta
	var errMsg string
	for rows.Next() {
		var (
			c      ColumnMeta
			errNum int
			eMsg   string
		)
		if err := rows.Scan(
			&c.Ordinal,
			&c.Name,
			&c.SQLType,
			&c.IsNullable,
			&c.MaxLength,
			&c.Precision,
			&c.Scale,
			&errNum,
			&eMsg,
		); err != nil {
			return nil, "", err
		}
		if errNum != 0 {
			errMsg = fmt.Sprintf("error %d: %s", errNum, strings.TrimSpace(eMsg))
			continue
		}
		if c.Name == "" {
			c.Name = fmt.Sprintf("column_%d", c.Ordinal)
		}
		cols = append(cols, c)
	}
	return cols, errMsg, rows.Err()
}
