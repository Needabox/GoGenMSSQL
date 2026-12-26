package ir

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/Needabox/GoGenMSSQL/internal/config"
	"github.com/Needabox/GoGenMSSQL/internal/introspect"
	"github.com/Needabox/GoGenMSSQL/internal/parser"
)

const SchemaVersion = "1"

type Manifest struct {
	SchemaVersion  string            `json:"schema_version"`
	ConfigHash     string            `json:"config_hash"`
	Package        string            `json:"package"`
	OutputDir      string            `json:"output_dir"`
	NullableMode   string            `json:"nullable_mode"`
	DecimalPkg     string            `json:"decimal_pkg"`
	Queries        []QueryIR         `json:"queries"`
	GeneratedFiles map[string]string `json:"generated_files"`
}

type QueryIR struct {
	Name       string     `json:"name"`
	Cmd        string     `json:"cmd"`
	SourceFile string     `json:"source_file"`
	RawSQL     string     `json:"raw_sql"`
	SQLHash    string     `json:"sql_hash"`
	Schema     string     `json:"schema"`
	Procedure  string     `json:"procedure"`
	Params     []ParamIR  `json:"params"`
	Columns    []ColumnIR `json:"columns"`
}

type ParamIR struct {
	Placeholder string `json:"placeholder"`
	Position    int    `json:"position"`
	SPParamName string `json:"sp_param_name"`
	FieldName   string `json:"field_name"`
	VarName     string `json:"var_name"`
	SQLType     string `json:"sql_type"`
	GoType      string `json:"go_type"`
	ImportPath  string `json:"import_path,omitempty"`
	ImportAlias string `json:"import_alias,omitempty"`
	Nullable    bool   `json:"nullable"`
	IsOutput    bool   `json:"is_output,omitempty"`
}

type ColumnIR struct {
	Ordinal     int    `json:"ordinal"`
	Name        string `json:"name"`
	FieldName   string `json:"field_name"`
	SQLType     string `json:"sql_type"`
	GoType      string `json:"go_type"`
	ImportPath  string `json:"import_path,omitempty"`
	ImportAlias string `json:"import_alias,omitempty"`
	Nullable    bool   `json:"nullable"`
}

type GoTypeInfo struct {
	Type        string
	ImportPath  string
	ImportAlias string
}

func BuildQueryIR(spec parser.QuerySpec, proc *introspect.ProcedureMeta, cfg *config.Config) (QueryIR, error) {
	procKey := fmt.Sprintf("%s.%s", proc.Schema, proc.Name)
	procOverride, hasProcOverride := lookupProcOverride(cfg.Overrides.Procedures, procKey)

	// Index SP params by lower-case name and 1-based position
	paramByName := map[string]introspect.ParamMeta{}
	for _, p := range proc.Params {
		paramByName[strings.ToLower(p.Name)] = p
	}

	params := make([]ParamIR, 0, len(spec.Bindings))
	for _, b := range spec.Bindings {
		var pm introspect.ParamMeta
		var found bool

		if b.SPParamName != "" {
			pm, found = paramByName[strings.ToLower(b.SPParamName)]
		} else if b.Position >= 1 && b.Position <= len(proc.Params) {
			pm = proc.Params[b.Position-1]
			found = true
		}

		if !found {
			return QueryIR{}, fmt.Errorf("query %q: cannot match placeholder @%s (sp param %q) in %s", spec.Name, b.Placeholder, b.SPParamName, procKey)
		}

		cleanName := strings.TrimPrefix(pm.Name, "@")
		nullable := pm.DefaultIsNull
		customGoType := ""

		if hasProcOverride {
			if po, ok := lookupParamOverride(procOverride.Params, pm.Name); ok {
				if po.Nullable != nil {
					nullable = *po.Nullable
				}
				if po.GoType != "" {
					customGoType = po.GoType
				}
			}
		}

		ti := MapSQLType(pm.SQLType, nullable, customGoType, cfg)
		fieldName := ToPascalCase(cleanName)
		params = append(params, ParamIR{
			Placeholder: b.Placeholder,
			Position:    b.Position,
			SPParamName: pm.Name,
			FieldName:   fieldName,
			VarName:     ToCamelCase(cleanName),
			SQLType:     pm.SQLType,
			GoType:      ti.Type,
			ImportPath:  ti.ImportPath,
			ImportAlias: ti.ImportAlias,
			Nullable:    nullable,
			IsOutput:    pm.IsOutput,
		})
	}

	var cols []ColumnIR
	needsResult := spec.Cmd == parser.CmdOne || spec.Cmd == parser.CmdMany
	if needsResult {
		if hasProcOverride && len(procOverride.Columns) > 0 {
			for idx, co := range procOverride.Columns {
				ti := MapSQLType(co.SQLType, co.Nullable, co.GoType, cfg)
				cols = append(cols, ColumnIR{
					Ordinal:     idx + 1,
					Name:        co.Name,
					FieldName:   ToPascalCase(co.Name),
					SQLType:     co.SQLType,
					GoType:      ti.Type,
					ImportPath:  ti.ImportPath,
					ImportAlias: ti.ImportAlias,
					Nullable:    co.Nullable,
				})
			}
		} else {
			if proc.ResultErr != "" {
				return QueryIR{}, fmt.Errorf("query %q (%s): SQL Server could not infer result set (%s). Define overrides.procedures.%s.columns in mssqlgen.yaml", spec.Name, procKey, proc.ResultErr, procKey)
			}
			if len(proc.Columns) == 0 {
				return QueryIR{}, fmt.Errorf("query %q (%s): declared as :%s but procedure returned no result columns", spec.Name, procKey, spec.Cmd)
			}
			for _, c := range proc.Columns {
				ti := MapSQLType(c.SQLType, c.IsNullable, "", cfg)
				cols = append(cols, ColumnIR{
					Ordinal:     c.Ordinal,
					Name:        c.Name,
					FieldName:   ToPascalCase(c.Name),
					SQLType:     c.SQLType,
					GoType:      ti.Type,
					ImportPath:  ti.ImportPath,
					ImportAlias: ti.ImportAlias,
					Nullable:    c.IsNullable,
				})
			}
		}
	}

	return QueryIR{
		Name:       spec.Name,
		Cmd:        string(spec.Cmd),
		SourceFile: spec.SourceFile,
		RawSQL:     spec.RawSQL,
		SQLHash:    spec.SQLHash,
		Schema:     proc.Schema,
		Procedure:  proc.Name,
		Params:     params,
		Columns:    cols,
	}, nil
}

func lookupProcOverride(m map[string]config.ProcedureOverride, key string) (config.ProcedureOverride, bool) {
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return config.ProcedureOverride{}, false
}

func lookupParamOverride(m map[string]config.ParamOverride, name string) (config.ParamOverride, bool) {
	clean := strings.TrimPrefix(name, "@")
	for k, v := range m {
		if strings.EqualFold(strings.TrimPrefix(k, "@"), clean) {
			return v, true
		}
	}
	return config.ParamOverride{}, false
}

func BaseSQLType(sqlType string) string {
	s := strings.ToLower(strings.TrimSpace(sqlType))
	if idx := strings.Index(s, "("); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func MapSQLType(sqlType string, nullable bool, customGoType string, cfg *config.Config) GoTypeInfo {
	base := BaseSQLType(sqlType)

	if customGoType == "" && cfg != nil {
		if ov, ok := cfg.Overrides.Types[base]; ok && ov != "" {
			customGoType = ov
		}
	}

	if customGoType != "" {
		ti := parseCustomGoType(customGoType)
		if nullable && !strings.HasPrefix(ti.Type, "*") && !strings.HasPrefix(ti.Type, "[]") {
			ti.Type = "*" + ti.Type
		}
		return ti
	}

	var ti GoTypeInfo
	switch base {
	case "bigint":
		ti = GoTypeInfo{Type: "int64"}
	case "int":
		ti = GoTypeInfo{Type: "int32"}
	case "smallint":
		ti = GoTypeInfo{Type: "int16"}
	case "tinyint":
		ti = GoTypeInfo{Type: "uint8"}
	case "bit":
		ti = GoTypeInfo{Type: "bool"}
	case "float":
		ti = GoTypeInfo{Type: "float64"}
	case "real":
		ti = GoTypeInfo{Type: "float32"}
	case "decimal", "numeric", "money", "smallmoney":
		if cfg != nil && cfg.Types.Decimal != "" && cfg.Types.Decimal != "float64" {
			ti = GoTypeInfo{
				Type:       "decimal.Decimal",
				ImportPath: cfg.Types.Decimal,
			}
		} else {
			ti = GoTypeInfo{Type: "float64"}
		}
	case "varchar", "nvarchar", "char", "nchar", "text", "ntext", "xml", "sysname":
		ti = GoTypeInfo{Type: "string"}
	case "date", "datetime", "datetime2", "smalldatetime", "datetimeoffset", "time":
		ti = GoTypeInfo{
			Type:       "time.Time",
			ImportPath: "time",
		}
	case "uniqueidentifier":
		ti = GoTypeInfo{
			Type:        "mssql.UniqueIdentifier",
			ImportPath:  "github.com/microsoft/go-mssqldb",
			ImportAlias: "mssql",
		}
	case "binary", "varbinary", "image", "rowversion", "timestamp":
		ti = GoTypeInfo{Type: "[]byte"}
	default:
		ti = GoTypeInfo{Type: "any"}
	}

	if nullable && ti.Type != "[]byte" && ti.Type != "any" {
		if cfg != nil && strings.EqualFold(cfg.Types.Nullable, "sql_null") {
			return mapToSQLNull(base, ti)
		}
		ti.Type = "*" + ti.Type
	}
	return ti
}

func mapToSQLNull(base string, fallback GoTypeInfo) GoTypeInfo {
	switch base {
	case "bigint":
		return GoTypeInfo{Type: "sql.NullInt64", ImportPath: "database/sql"}
	case "int":
		return GoTypeInfo{Type: "sql.NullInt32", ImportPath: "database/sql"}
	case "smallint":
		return GoTypeInfo{Type: "sql.NullInt16", ImportPath: "database/sql"}
	case "tinyint":
		return GoTypeInfo{Type: "sql.NullByte", ImportPath: "database/sql"}
	case "bit":
		return GoTypeInfo{Type: "sql.NullBool", ImportPath: "database/sql"}
	case "float", "real":
		return GoTypeInfo{Type: "sql.NullFloat64", ImportPath: "database/sql"}
	case "decimal", "numeric", "money", "smallmoney":
		if fallback.ImportPath != "" {
			return GoTypeInfo{Type: "decimal.NullDecimal", ImportPath: fallback.ImportPath}
		}
		return GoTypeInfo{Type: "sql.NullFloat64", ImportPath: "database/sql"}
	case "varchar", "nvarchar", "char", "nchar", "text", "ntext", "xml", "sysname":
		return GoTypeInfo{Type: "sql.NullString", ImportPath: "database/sql"}
	case "date", "datetime", "datetime2", "smalldatetime", "datetimeoffset", "time":
		return GoTypeInfo{Type: "sql.NullTime", ImportPath: "database/sql"}
	case "uniqueidentifier":
		return GoTypeInfo{
			Type:        "mssql.NullUniqueIdentifier",
			ImportPath:  "github.com/microsoft/go-mssqldb",
			ImportAlias: "mssql",
		}
	default:
		fallback.Type = "*" + fallback.Type
		return fallback
	}
}

func parseCustomGoType(spec string) GoTypeInfo {
	// Formats supported: "string", "*int64", "time.Time", "github.com/google/uuid.UUID"
	ptr := strings.HasPrefix(spec, "*")
	s := strings.TrimPrefix(spec, "*")
	lastSlash := strings.LastIndex(s, "/")
	if lastSlash != -1 {
		dot := strings.Index(s[lastSlash:], ".")
		if dot != -1 {
			importPath := s[:lastSlash+dot]
			typeName := s[lastSlash+dot+1:]
			pkgName := importPath[strings.LastIndex(importPath, "/")+1:]
			t := pkgName + "." + typeName
			if ptr {
				t = "*" + t
			}
			return GoTypeInfo{Type: t, ImportPath: importPath}
		}
	}
	if strings.HasPrefix(s, "time.") {
		t := s
		if ptr {
			t = "*" + t
		}
		return GoTypeInfo{Type: t, ImportPath: "time"}
	}
	return GoTypeInfo{Type: spec}
}

var commonAcronyms = map[string]string{
	"id":   "ID",
	"ids":  "IDs",
	"uuid": "UUID",
	"url":  "URL",
	"http": "HTTP",
	"grpc": "GRPC",
	"jwt":  "JWT",
	"json": "JSON",
	"sql":  "SQL",
	"cms":  "CMS",
	"rbac": "RBAC",
	"ip":   "IP",
	"api":  "API",
}

func splitWords(s string) []string {
	var words []string
	var cur []rune
	runes := []rune(s)
	for i, r := range runes {
		if r == '_' || r == '-' || r == ' ' || r == '.' {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = nil
			}
			continue
		}
		if i > 0 && unicode.IsUpper(r) && (unicode.IsLower(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = nil
			}
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	return words
}

func ToPascalCase(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for _, w := range words {
		low := strings.ToLower(w)
		if acr, ok := commonAcronyms[low]; ok {
			b.WriteString(acr)
			continue
		}
		if len(low) > 0 {
			b.WriteString(strings.ToUpper(low[:1]) + low[1:])
		}
	}
	if b.Len() == 0 {
		return "Field"
	}
	return b.String()
}

func ToCamelCase(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for i, w := range words {
		low := strings.ToLower(w)
		if i == 0 {
			b.WriteString(low)
			continue
		}
		if acr, ok := commonAcronyms[low]; ok {
			b.WriteString(acr)
			continue
		}
		if len(low) > 0 {
			b.WriteString(strings.ToUpper(low[:1]) + low[1:])
		}
	}
	res := b.String()
	if res == "" {
		return "arg"
	}
	if isGoKeyword(res) {
		return res + "Val"
	}
	return res
}

func isGoKeyword(s string) bool {
	switch s {
	case "break", "default", "func", "interface", "select",
		"case", "defer", "go", "map", "struct",
		"chan", "else", "goto", "package", "switch",
		"const", "fallthrough", "if", "range", "type",
		"continue", "for", "import", "return", "var":
		return true
	}
	return false
}

func SortManifest(m *Manifest) {
	sort.Slice(m.Queries, func(i, j int) bool {
		if m.Queries[i].SourceFile != m.Queries[j].SourceFile {
			return m.Queries[i].SourceFile < m.Queries[j].SourceFile
		}
		return m.Queries[i].Name < m.Queries[j].Name
	})
}

func WriteManifest(path string, m *Manifest) error {
	SortManifest(m)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func ReadManifest(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
