package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type QueryCmd string

const (
	CmdOne      QueryCmd = "one"
	CmdMany     QueryCmd = "many"
	CmdExec     QueryCmd = "exec"
	CmdExecRows QueryCmd = "execrows"
)

type ParamBinding struct {
	Placeholder string // e.g., "p1"
	Position    int    // 1-based position
	SPParamName string // e.g., "@course_id" (empty if positional)
}

type QuerySpec struct {
	Name       string
	Cmd        QueryCmd
	SourceFile string
	RawSQL     string
	SQLHash    string
	Schema     string
	Procedure  string
	Bindings   []ParamBinding
}

var (
	nameHeaderRe   = regexp.MustCompile(`(?i)^--\s*name:\s*([A-Za-z_][A-Za-z0-9_]*)\s+:(one|many|exec|execrows)\s*$`)
	execProcRe     = regexp.MustCompile(`(?is)\bEXEC(?:UTE)?\s+(?:\[?([A-Za-z_][A-Za-z0-9_]*)\]?\.)?\[?([A-Za-z_][A-Za-z0-9_]*)\]?(.*)$`)
	namedBindRe    = regexp.MustCompile(`(@[A-Za-z_][A-Za-z0-9_]*)\s*=\s*@p([0-9]+)`)
	posPlaceholder = regexp.MustCompile(`@p([0-9]+)`)
)

func ParseGlobs(patterns []string, defaultSchema string) ([]QuerySpec, error) {
	fileSet := map[string]struct{}{}
	for _, p := range patterns {
		matches, err := filepath.Glob(p)
		if err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", p, err)
		}
		for _, m := range matches {
			fileSet[filepath.Clean(m)] = struct{}{}
		}
	}

	files := make([]string, 0, len(fileSet))
	for f := range fileSet {
		files = append(files, f)
	}
	sort.Strings(files)

	var all []QuerySpec
	seenNames := map[string]string{}
	for _, f := range files {
		specs, err := ParseFile(f, defaultSchema)
		if err != nil {
			return nil, err
		}
		for _, s := range specs {
			if prev, exists := seenNames[s.Name]; exists {
				return nil, fmt.Errorf("duplicate query name %q in %s and %s", s.Name, prev, f)
			}
			seenNames[s.Name] = f
			all = append(all, s)
		}
	}
	return all, nil
}

func ParseFile(path string, defaultSchema string) ([]QuerySpec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read query file %s: %w", path, err)
	}
	return ParseContent(path, string(raw), defaultSchema)
}

func ParseContent(sourceFile, content, defaultSchema string) ([]QuerySpec, error) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	var specs []QuerySpec
	var curName string
	var curCmd QueryCmd
	var sqlLines []string

	flush := func() error {
		if curName == "" {
			return nil
		}
		sqlText := strings.TrimSpace(strings.Join(sqlLines, "\n"))
		if sqlText == "" {
			return fmt.Errorf("%s: query %q has empty SQL body", sourceFile, curName)
		}
		spec, err := buildSpec(sourceFile, curName, curCmd, sqlText, defaultSchema)
		if err != nil {
			return err
		}
		specs = append(specs, spec)
		curName = ""
		curCmd = ""
		sqlLines = nil
		return nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if m := nameHeaderRe.FindStringSubmatch(trimmed); m != nil {
			if err := flush(); err != nil {
				return nil, err
			}
			curName = m[1]
			curCmd = QueryCmd(strings.ToLower(m[2]))
			continue
		}
		if curName != "" {
			if strings.HasPrefix(trimmed, "--") {
				continue
			}
			sqlLines = append(sqlLines, line)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return specs, nil
}

func buildSpec(sourceFile, name string, cmd QueryCmd, sqlText, defaultSchema string) (QuerySpec, error) {
	m := execProcRe.FindStringSubmatch(sqlText)
	if m == nil {
		return QuerySpec{}, fmt.Errorf("%s: query %q must invoke a stored procedure with EXEC <schema>.<proc>", sourceFile, name)
	}

	schema := m[1]
	if schema == "" {
		schema = defaultSchema
	}
	proc := m[2]
	argsPart := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[3]), ";"))

	bindings, err := parseBindings(argsPart)
	if err != nil {
		return QuerySpec{}, fmt.Errorf("%s: query %q: %w", sourceFile, name, err)
	}

	sum := sha256.Sum256([]byte(sqlText))
	return QuerySpec{
		Name:       name,
		Cmd:        cmd,
		SourceFile: filepath.ToSlash(sourceFile),
		RawSQL:     sqlText,
		SQLHash:    hex.EncodeToString(sum[:]),
		Schema:     schema,
		Procedure:  proc,
		Bindings:   bindings,
	}, nil
}

func parseBindings(argsPart string) ([]ParamBinding, error) {
	if argsPart == "" {
		return nil, nil
	}

	byPos := map[int]ParamBinding{}
	namedMatches := namedBindRe.FindAllStringSubmatch(argsPart, -1)
	for _, nm := range namedMatches {
		pos, err := strconv.Atoi(nm[2])
		if err != nil {
			return nil, fmt.Errorf("invalid placeholder @p%s", nm[2])
		}
		byPos[pos] = ParamBinding{
			Placeholder: fmt.Sprintf("p%d", pos),
			Position:    pos,
			SPParamName: nm[1],
		}
	}

	allMatches := posPlaceholder.FindAllStringSubmatch(argsPart, -1)
	for _, am := range allMatches {
		pos, err := strconv.Atoi(am[1])
		if err != nil {
			return nil, fmt.Errorf("invalid placeholder @p%s", am[1])
		}
		if _, exists := byPos[pos]; !exists {
			byPos[pos] = ParamBinding{
				Placeholder: fmt.Sprintf("p%d", pos),
				Position:    pos,
			}
		}
	}

	positions := make([]int, 0, len(byPos))
	for p := range byPos {
		positions = append(positions, p)
	}
	sort.Ints(positions)

	out := make([]ParamBinding, 0, len(positions))
	for _, p := range positions {
		out = append(out, byPos[p])
	}
	return out, nil
}
