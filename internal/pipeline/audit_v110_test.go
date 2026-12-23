package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/vm"
)

func TestTextDoublingBlockedUncatchable(t *testing.T) {
	src := `create variable named s set to "aaaaaaaaaa".
try.
    repeat while true.
        s is now s plus s.
    end repeat.
on error as err.
    show "caught".
end try.`

	var out bytes.Buffer
	err := RunSourceWithLimits(src, ".", strings.NewReader(""), &out, vm.Limits{
		MaxSteps:   100000,
		MaxTextLen: 1024,
	})
	if err == nil || !strings.Contains(err.Error(), "maximum length") {
		t.Fatalf("expected uncatchable text length error, got %v (out=%q)", err, out.String())
	}
}

func TestUseBlockedByNoIOAndAllowDir(t *testing.T) {
	root := t.TempDir()
	allowed := filepath.Join(root, "safe")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secret, []byte("this is secret content"), 0o644); err != nil {
		t.Fatal(err)
	}

	src := fmt.Sprintf("use %q.\n", secret)
	var out bytes.Buffer
	err := RunSourceWithLimits(src, allowed, strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{DisableIO: true},
	})
	if err == nil || !strings.Contains(err.Error(), "security policy violation") || strings.Contains(err.Error(), "this is") {
		t.Fatalf("expected clean no-io block on use, got %v", err)
	}

	err = RunSourceWithLimits(src, allowed, strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{AllowDir: allowed},
	})
	if err == nil || !strings.Contains(err.Error(), "outside allowed directory") || strings.Contains(err.Error(), "this") {
		t.Fatalf("expected clean allow-dir block on use, got %v", err)
	}
}

func TestDanglingSymlinkBlockedInAllowDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	root := t.TempDir()
	allowed := filepath.Join(root, "safe")
	if err := os.MkdirAll(allowed, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideTarget := filepath.Join(root, "escaped.txt")
	dangling := filepath.Join(allowed, "link.txt")
	if err := os.Symlink(outsideTarget, dangling); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}

	p := stdlib.IOPolicy{AllowDir: allowed}
	if err := p.WriteFile(dangling, "pwned"); !errors.Is(err, stdlib.ErrSecurityPolicy) {
		t.Fatalf("expected ErrSecurityPolicy for dangling symlink write, got %v", err)
	}
	if _, err := os.Stat(outsideTarget); !os.IsNotExist(err) {
		t.Fatal("dangling symlink escaped jail and created outside file")
	}
}

func TestTimeoutInterruptsSleep(t *testing.T) {
	src := `use "time".
call time.sleep with 10000.`

	start := time.Now()
	var out bytes.Buffer
	err := RunSourceWithLimits(src, ".", strings.NewReader(""), &out, vm.Limits{
		Timeout: 120 * time.Millisecond,
	})
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "time limit") {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("sleep was not interrupted by timeout; took %s", elapsed)
	}
}

func TestSysBuiltinsArgsEnvReadLineAndExit(t *testing.T) {
	t.Setenv("ENGO_AUDIT_TEST", "verified")
	src := `use "sys".
show call sys.args.
show call sys.env with "ENGO_AUDIT_TEST".
show call sys.read_line.
call sys.exit with 7.`

	var out bytes.Buffer
	err := RunSourceWithLimits(src, ".", strings.NewReader("hello-stdin\n"), &out, vm.Limits{
		Args: []string{"one", "two"},
	})
	var exitErr *vm.ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 7 {
		t.Fatalf("expected ExitError(7), got %v", err)
	}
	want := "[\"one\", \"two\"]\nverified\nhello-stdin\n"
	if out.String() != want {
		t.Fatalf("expected %q, got %q", want, out.String())
	}

	envBlocked := `use "sys".
show call sys.env with "ENGO_AUDIT_TEST".`
	out.Reset()
	err = RunSourceWithLimits(envBlocked, ".", strings.NewReader(""), &out, vm.Limits{
		IO: stdlib.IOPolicy{DisableIO: true},
	})
	if err == nil || !strings.Contains(err.Error(), "security policy violation") {
		t.Fatalf("expected sys.env blocked under --no-io, got %v", err)
	}
}
