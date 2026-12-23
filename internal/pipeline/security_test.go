package pipeline

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/vm"
)

func TestSecurityDisableIOUncatchable(t *testing.T) {
	src := `try.
    show call file_exists with "any.txt".
on error as err.
    show "caught: " plus err.
end try.`

	var out bytes.Buffer
	err := RunSourceWithLimits(src, ".", strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{DisableIO: true},
	})
	if err == nil || !strings.Contains(err.Error(), "security policy violation") {
		t.Fatalf("expected uncatchable security policy error, got %v (out=%q)", err, out.String())
	}
}

func TestSecurityAllowDirEnforced(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "safe")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(allowed, "data.txt")
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	okSrc := fmt.Sprintf("call write_file with %q and \"ok\".\nshow call read_file with %q.\n", inside, inside)
	var out bytes.Buffer
	err := RunSourceWithLimits(okSrc, allowed, strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{AllowDir: allowed},
	})
	if err != nil {
		t.Fatalf("expected inside-dir I/O to succeed, got %v", err)
	}
	if strings.TrimSpace(out.String()) != "ok" {
		t.Fatalf("expected 'ok', got %q", out.String())
	}

	escapeSrc := fmt.Sprintf("try.\n    show call read_file with %q.\non error as err.\n    show \"caught\".\nend try.\n", outside)
	out.Reset()
	err = RunSourceWithLimits(escapeSrc, allowed, strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{AllowDir: allowed},
	})
	if err == nil || !strings.Contains(err.Error(), "outside allowed directory") {
		t.Fatalf("expected uncatchable outside-dir error, got %v (out=%q)", err, out.String())
	}

	missing := filepath.Join(allowed, "missing.txt")
	catchSrc := fmt.Sprintf("try.\n    show call read_file with %q.\non error as err.\n    show \"missing-caught\".\nend try.\n", missing)
	out.Reset()
	err = RunSourceWithLimits(catchSrc, allowed, strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{AllowDir: allowed},
	})
	if err != nil {
		t.Fatalf("expected normal missing-file error to be catchable, got %v", err)
	}
	if strings.TrimSpace(out.String()) != "missing-caught" {
		t.Fatalf("expected 'missing-caught', got %q", out.String())
	}
}
