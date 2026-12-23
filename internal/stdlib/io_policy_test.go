package stdlib

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sabtain05/engo/internal/object"
)

func TestIOPolicyDisableIO(t *testing.T) {
	p := IOPolicy{DisableIO: true}
	path := &object.String{Value: "any.txt"}
	body := &object.String{Value: "data"}

	cases := []struct {
		name string
		args []object.Object
	}{
		{"read_file", []object.Object{path}},
		{"write_file", []object.Object{path, body}},
		{"append_file", []object.Object{path, body}},
		{"file_exists", []object.Object{path}},
	}

	for _, tc := range cases {
		_, err := CallFileIO(tc.name, p, tc.args...)
		if !errors.Is(err, ErrSecurityPolicy) {
			t.Fatalf("%s: expected ErrSecurityPolicy, got %v", tc.name, err)
		}
	}
}

func TestIOPolicyAllowDir(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "sandbox")
	outside := filepath.Join(root, "secret.txt")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := IOPolicy{AllowDir: allowed}
	inside := filepath.Join(allowed, "note.txt")

	if err := p.WriteFile(inside, "hello"); err != nil {
		t.Fatalf("expected write inside sandbox to succeed: %v", err)
	}
	if err := p.AppendFile(inside, " world"); err != nil {
		t.Fatalf("expected append inside sandbox to succeed: %v", err)
	}
	got, err := p.ReadFile(inside)
	if err != nil || got != "hello world" {
		t.Fatalf("expected 'hello world', got %q (err=%v)", got, err)
	}
	ok, err := p.FileExists(inside)
	if err != nil || !ok {
		t.Fatalf("expected FileExists true, got %v (err=%v)", ok, err)
	}

	for _, ep := range []string{outside, filepath.Join(allowed, "..", "secret.txt")} {
		if _, err := p.ReadFile(ep); !errors.Is(err, ErrSecurityPolicy) {
			t.Fatalf("expected ErrSecurityPolicy for %q, got %v", ep, err)
		}
		if err := p.WriteFile(ep, "x"); !errors.Is(err, ErrSecurityPolicy) {
			t.Fatalf("expected ErrSecurityPolicy write for %q, got %v", ep, err)
		}
		if _, err := p.FileExists(ep); !errors.Is(err, ErrSecurityPolicy) {
			t.Fatalf("expected ErrSecurityPolicy exists for %q, got %v", ep, err)
		}
	}

	for _, bad := range []string{"", filepath.Join(allowed, "bad\x00name.txt")} {
		if _, err := p.ReadFile(bad); err == nil {
			t.Fatalf("expected invalid path error for %q", bad)
		}
	}
}

func TestIOPolicySizeLimitAndDirRead(t *testing.T) {
	dir := t.TempDir()
	p := IOPolicy{AllowDir: dir, MaxFileSize: 8}
	file := filepath.Join(dir, "small.txt")

	if err := p.WriteFile(file, "123456789"); err == nil {
		t.Fatal("expected write size limit error")
	}
	if err := p.WriteFile(file, "12345"); err != nil {
		t.Fatalf("unexpected write error: %v", err)
	}
	if err := p.AppendFile(file, "6789"); err == nil {
		t.Fatal("expected append size limit error")
	}
	if _, err := p.ReadFile(dir); err == nil {
		t.Fatal("expected error when reading a directory")
	}

	big := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(big, []byte("1234567890"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ReadFile(big); err == nil {
		t.Fatal("expected read size limit error")
	}
}
