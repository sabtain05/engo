package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/stdlib"
)

func parseSrc(t *testing.T, src string) *parser.Parser {
	t.Helper()
	return parser.New(lexer.New(src))
}

func TestResolveStdlibAndLocalModules(t *testing.T) {
	dir := t.TempDir()
	helperPath := filepath.Join(dir, "helper.eng")
	if err := os.WriteFile(helperPath, []byte("define double with n.\ngive back n times 2.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := parseSrc(t, "use \"math\".\nuse \"helper.eng\" as h.\nshow call h.double with 5.")
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatalf("syntax errors: %v", p.Errors)
	}
	resolved, err := Resolve(prog, dir)
	if err != nil {
		t.Fatalf("Resolve error: %v", err)
	}
	got := resolved.String()
	if !strings.Contains(got, "define h.double with n") {
		t.Errorf("expected namespaced function, got %s", got)
	}
}

func TestResolveCircularImportError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.eng"), []byte("use \"b.eng\".\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.eng"), []byte("use \"a.eng\".\n"), 0o644)

	p := parseSrc(t, "use \"a.eng\".")
	prog := p.ParseProgram()
	_, err := Resolve(prog, dir)
	if err == nil || !strings.Contains(err.Error(), "circular import") {
		t.Errorf("expected circular import error, got %v", err)
	}
}

func TestResolveMissingModuleError(t *testing.T) {
	dir := t.TempDir()
	p := parseSrc(t, "use \"missing.eng\".")
	prog := p.ParseProgram()
	_, err := Resolve(prog, dir)
	if err == nil || !strings.Contains(err.Error(), "could not load module") {
		t.Errorf("expected missing module error, got %v", err)
	}
}

func TestResolverRefreshesChangedModuleMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "module.eng")
	if err := os.WriteFile(path, []byte("define first with value.\ngive back value.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := parseSrc(t, "use \"module.eng\".")
	program := p.ParseProgram()
	resolver := NewResolver(stdlib.IOPolicy{})
	_, definitions, err := resolver.ResolveWithMetadata(program, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := definitions["first"]; !ok {
		t.Fatalf("first resolution did not include imported definition: %#v", definitions)
	}
	if err := os.WriteFile(path, []byte("define replacement with value.\ngive back value.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, definitions, err = resolver.ResolveWithMetadata(program, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := definitions["replacement"]; !ok {
		t.Fatalf("refreshed resolution did not include updated definition: %#v", definitions)
	}
	if _, ok := definitions["first"]; ok {
		t.Fatalf("refreshed resolution retained stale definition: %#v", definitions)
	}
}
