package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Version   string        `yaml:"version"`
	SQL       SQLConfig     `yaml:"sql"`
	Database  DBConfig      `yaml:"database"`
	Generate  GenConfig     `yaml:"generate"`
	Types     TypesConfig   `yaml:"types"`
	Overrides OverrideCfg   `yaml:"overrides"`
	RawHash   string        `yaml:"-"`
}

type SQLConfig struct {
	Queries []string `yaml:"queries"`
}

type DBConfig struct {
	Driver        string `yaml:"driver"`
	DSNEnv        string `yaml:"dsn_env"`
	DefaultSchema string `yaml:"default_schema"`
}

type GenConfig struct {
	Go GoGenConfig `yaml:"go"`
}

type GoGenConfig struct {
	Package string `yaml:"package"`
	Output  string `yaml:"output"`
	Runtime string `yaml:"runtime"`
}

type TypesConfig struct {
	Nullable string `yaml:"nullable"`
	Decimal  string `yaml:"decimal"`
}

type OverrideCfg struct {
	Procedures map[string]ProcedureOverride `yaml:"procedures"`
	Types      map[string]string            `yaml:"types"`
}

type ProcedureOverride struct {
	Params  map[string]ParamOverride `yaml:"params"`
	Columns []ColumnOverride         `yaml:"columns"`
}

type ParamOverride struct {
	GoType   string `yaml:"go_type"`
	Nullable *bool  `yaml:"nullable"`
}

type ColumnOverride struct {
	Name     string `yaml:"name"`
	SQLType  string `yaml:"sql_type"`
	GoType   string `yaml:"go_type"`
	Nullable bool   `yaml:"nullable"`
}

func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	if cfg.Version == "" {
		cfg.Version = "1"
	}
	if cfg.Database.Driver == "" {
		cfg.Database.Driver = "sqlserver"
	}
	if cfg.Database.DSNEnv == "" {
		cfg.Database.DSNEnv = "MSSQLGEN_DSN"
	}
	if cfg.Database.DefaultSchema == "" {
		cfg.Database.DefaultSchema = "dbo"
	}
	if cfg.Generate.Go.Package == "" {
		cfg.Generate.Go.Package = "db"
	}
	if cfg.Generate.Go.Output == "" {
		cfg.Generate.Go.Output = "internal/db"
	}
	if cfg.Generate.Go.Runtime == "" {
		cfg.Generate.Go.Runtime = "database/sql"
	}
	if cfg.Types.Nullable == "" {
		cfg.Types.Nullable = "pointer"
	}
	if cfg.Types.Decimal == "" {
		cfg.Types.Decimal = "github.com/shopspring/decimal"
	}
	if cfg.Overrides.Procedures == nil {
		cfg.Overrides.Procedures = map[string]ProcedureOverride{}
	}
	if cfg.Overrides.Types == nil {
		cfg.Overrides.Types = map[string]string{}
	}

	sum := sha256.Sum256(raw)
	cfg.RawHash = hex.EncodeToString(sum[:])

	if len(cfg.SQL.Queries) == 0 {
		return nil, fmt.Errorf("config %s: sql.queries must not be empty", path)
	}

	return &cfg, nil
}

func DefaultYAML() string {
	return `version: "1"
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
  nullable: pointer
  decimal: github.com/shopspring/decimal
overrides:
  procedures: {}
  types: {}
`
}
