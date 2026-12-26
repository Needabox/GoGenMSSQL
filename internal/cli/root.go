package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Needabox/GoGenMSSQL/internal/codegen"
	"github.com/Needabox/GoGenMSSQL/internal/config"
	"github.com/Needabox/GoGenMSSQL/internal/introspect"
	"github.com/Needabox/GoGenMSSQL/internal/ir"
	"github.com/Needabox/GoGenMSSQL/internal/parser"
)

const ManifestPath = ".mssqlgen/metadata.json"

var (
	Version   = "0.1.0"
	Commit    = "dev"
	BuildDate = "unknown"
)

var (
	cfgPath string
	dsnFlag string
)

func Execute() error {
	rootCmd := &cobra.Command{
		Use:   "mssqlgen",
		Short: "Stored-procedure-first SQL Server Go code generator",
	}

	rootCmd.PersistentFlags().StringVarP(&cfgPath, "config", "c", "mssqlgen.yaml", "path to mssqlgen.yaml")
	rootCmd.PersistentFlags().StringVar(&dsnFlag, "dsn", "", "override SQL Server DSN (defaults to env var in config)")

	rootCmd.AddCommand(
		newInitCmd(),
		newGenerateCmd(),
		newVerifyCmd(),
		newInspectCmd(),
		newVersionCmd(),
	)

	return rootCmd.Execute()
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print mssqlgen version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("mssqlgen v%s (commit=%s, built=%s)\n", Version, Commit, BuildDate)
		},
	}
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Initialize mssqlgen.yaml and db/queries directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := os.Stat(cfgPath); err == nil {
				return fmt.Errorf("%s already exists", cfgPath)
			}
			if err := os.WriteFile(cfgPath, []byte(config.DefaultYAML()), 0o644); err != nil {
				return err
			}
			if err := os.MkdirAll("db/queries", 0o755); err != nil {
				return err
			}
			fmt.Printf("Initialized %s and db/queries/\n", cfgPath)
			return nil
		},
	}
}

func resolveDSN(cfg *config.Config) (string, error) {
	if dsnFlag != "" {
		return dsnFlag, nil
	}
	if env := os.Getenv(cfg.Database.DSNEnv); env != "" {
		return env, nil
	}
	return "", fmt.Errorf("missing DSN: set --dsn or environment variable %s", cfg.Database.DSNEnv)
}

func newGenerateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "generate",
		Short: "Introspect SQL Server procedures and generate Go query code + metadata manifest",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			dsn, err := resolveDSN(cfg)
			if err != nil {
				return err
			}
			specs, err := parser.ParseGlobs(cfg.SQL.Queries, cfg.Database.DefaultSchema)
			if err != nil {
				return err
			}
			if len(specs) == 0 {
				return fmt.Errorf("no annotated queries found matching %v", cfg.SQL.Queries)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			inspector, err := introspect.Open(ctx, dsn)
			if err != nil {
				return err
			}
			defer inspector.Close()

			procCache := map[string]*introspect.ProcedureMeta{}
			queriesIR := make([]ir.QueryIR, 0, len(specs))
			for _, spec := range specs {
				key := strings.ToLower(spec.Schema + "." + spec.Procedure)
				procMeta, ok := procCache[key]
				if !ok {
					procMeta, err = inspector.InspectProcedure(ctx, spec.Schema, spec.Procedure)
					if err != nil {
						return err
					}
					procCache[key] = procMeta
				}
				qir, err := ir.BuildQueryIR(spec, procMeta, cfg)
				if err != nil {
					return err
				}
				queriesIR = append(queriesIR, qir)
			}

			manifest := &ir.Manifest{
				SchemaVersion:  ir.SchemaVersion,
				ConfigHash:     cfg.RawHash,
				Package:        cfg.Generate.Go.Package,
				OutputDir:      cfg.Generate.Go.Output,
				NullableMode:   cfg.Types.Nullable,
				DecimalPkg:     cfg.Types.Decimal,
				Queries:        queriesIR,
				GeneratedFiles: map[string]string{},
			}

			files, err := codegen.Render(manifest)
			if err != nil {
				return err
			}
			if err := codegen.WriteFiles(cfg.Generate.Go.Output, files); err != nil {
				return err
			}
			for _, f := range files {
				manifest.GeneratedFiles[f.Filename] = f.SHA256
			}
			if err := ir.WriteManifest(ManifestPath, manifest); err != nil {
				return err
			}

			fmt.Printf("Generated %d file(s) in %s (%d queries) and updated %s\n",
				len(files), cfg.Generate.Go.Output, len(queriesIR), ManifestPath)
			return nil
		},
	}
}

func newVerifyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "verify",
		Short: "Verify generated Go files match queries, config, and .mssqlgen/metadata.json offline",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			manifest, err := ir.ReadManifest(ManifestPath)
			if err != nil {
				return fmt.Errorf("read %s: %w (run mssqlgen generate first)", ManifestPath, err)
			}

			if manifest.ConfigHash != cfg.RawHash {
				return fmt.Errorf("config drift detected: %s changed since last mssqlgen generate", cfgPath)
			}

			specs, err := parser.ParseGlobs(cfg.SQL.Queries, cfg.Database.DefaultSchema)
			if err != nil {
				return err
			}
			if len(specs) != len(manifest.Queries) {
				return fmt.Errorf("query count mismatch: found %d in SQL files vs %d in %s", len(specs), len(manifest.Queries), ManifestPath)
			}

			manifestByName := map[string]ir.QueryIR{}
			for _, q := range manifest.Queries {
				manifestByName[q.Name] = q
			}
			for _, s := range specs {
				mq, ok := manifestByName[s.Name]
				if !ok {
					return fmt.Errorf("query %q missing from %s", s.Name, ManifestPath)
				}
				if mq.SQLHash != s.SQLHash || mq.Cmd != string(s.Cmd) || mq.SourceFile != s.SourceFile {
					return fmt.Errorf("query %q drifted from %s (re-run mssqlgen generate)", s.Name, ManifestPath)
				}
			}

			rendered, err := codegen.Render(manifest)
			if err != nil {
				return err
			}

			for _, f := range rendered {
				diskPath := filepath.Join(cfg.Generate.Go.Output, f.Filename)
				diskBytes, err := os.ReadFile(diskPath)
				if err != nil {
					return fmt.Errorf("missing generated file %s: %w", diskPath, err)
				}
				sum := sha256.Sum256(diskBytes)
				diskHash := hex.EncodeToString(sum[:])
				if diskHash != f.SHA256 {
					return fmt.Errorf("drift detected in %s (expected %s, got %s)", diskPath, f.SHA256[:12], diskHash[:12])
				}
				if expectedHash, ok := manifest.GeneratedFiles[f.Filename]; !ok || expectedHash != diskHash {
					return fmt.Errorf("manifest checksum mismatch for %s", f.Filename)
				}
			}

			fmt.Printf("Verified OK: %d queries and %d generated files match %s\n", len(specs), len(rendered), ManifestPath)
			return nil
		},
	}
}

func newInspectCmd() *cobra.Command {
	var procName string
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "inspect",
		Short: "Inspect SQL Server stored procedures (read-only)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			dsn, err := resolveDSN(cfg)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			inspector, err := introspect.Open(ctx, dsn)
			if err != nil {
				return err
			}
			defer inspector.Close()

			if procName == "" {
				procs, err := inspector.ListProcedures(ctx, cfg.Database.DefaultSchema)
				if err != nil {
					return err
				}
				if asJSON {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(procs)
				}
				for _, p := range procs {
					fmt.Println(p)
				}
				return nil
			}

			schema := cfg.Database.DefaultSchema
			name := procName
			if parts := strings.SplitN(procName, ".", 2); len(parts) == 2 {
				schema, name = parts[0], parts[1]
			}

			meta, err := inspector.InspectProcedure(ctx, schema, name)
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(meta)
			}

			fmt.Printf("Procedure: %s.%s (object_id=%d)\n", meta.Schema, meta.Name, meta.ObjectID)
			fmt.Println("Parameters:")
			for _, p := range meta.Params {
				fmt.Printf("  %-24s %-18s output=%v default_null=%v\n", p.Name, p.SQLType, p.IsOutput, p.DefaultIsNull)
			}
			fmt.Println("Result Columns:")
			if meta.ResultErr != "" {
				fmt.Printf("  [inference error] %s\n", meta.ResultErr)
			} else if len(meta.Columns) == 0 {
				fmt.Println("  (none)")
			} else {
				for _, c := range meta.Columns {
					fmt.Printf("  %-24s %-18s nullable=%v\n", c.Name, c.SQLType, c.IsNullable)
				}
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&procName, "proc", "p", "", "stored procedure name (e.g. dbo.GetCourseByID)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "output as JSON")
	return cmd
}
