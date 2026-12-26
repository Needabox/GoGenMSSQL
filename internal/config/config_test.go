package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mssqlgen.yaml")
	if err := os.WriteFile(path, []byte(DefaultYAML()), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Database.DefaultSchema != "dbo" {
		t.Fatalf("expected default schema dbo, got %q", cfg.Database.DefaultSchema)
	}
	if cfg.Types.Nullable != "pointer" {
		t.Fatalf("expected pointer nullable mode, got %q", cfg.Types.Nullable)
	}
	if cfg.RawHash == "" {
		t.Fatalf("expected non-empty RawHash")
	}
}
