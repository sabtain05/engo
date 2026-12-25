package bundle

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func TestEncodeDecodeAndExecute(t *testing.T) {
	src := `define double with n.
give back n times 2.
end define.
create variable named x set to 3.5.
show call double with 21.
show x.
show "bundled".`

	bc, err := pipeline.CompileSource(src)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Encode(bc)
	if err != nil {
		t.Fatal(err)
	}
	bundled := AppendPayload([]byte("FAKE_BINARY_HEADER"), raw)
	extracted, ok := ExtractPayload(bundled)
	if !ok {
		t.Fatal("failed to extract payload")
	}
	decoded, err := Decode(extracted)
	if err != nil {
		t.Fatal(err)
	}

	machine := vm.New(decoded)
	var out bytes.Buffer
	machine.Out = &out
	if err := machine.Run(); err != nil {
		t.Fatal(err)
	}
	want := "42\n3.5\nbundled\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestDecodeLegacyBundleWithoutSourceMetadata(t *testing.T) {
	bc, err := pipeline.CompileSource("show \"legacy\".")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Encode(bc)
	if err != nil {
		t.Fatal(err)
	}
	metadataOffset := bytes.Index(raw, []byte(sourceMetadataMagic))
	if metadataOffset < 0 {
		t.Fatal("encoded bundle has no source metadata marker")
	}
	decoded, err := Decode(raw[:metadataOffset])
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	machine := vm.New(decoded)
	machine.Out = &out
	if err := machine.Run(); err != nil {
		t.Fatal(err)
	}
	if out.String() != "legacy\n" {
		t.Errorf("got %q, want %q", out.String(), "legacy\n")
	}
}

func TestSourceMetadataSurvivesBundleRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.eng")
	if err := os.WriteFile(path, []byte("define fail.\n    show 1 divided by 0.\nend define.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bc, err := pipeline.CompileSourceWithBaseDir("use \"helper.eng\".\ncall fail.", dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := Encode(bc)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	err = vm.New(decoded).Run()
	var re *vm.RuntimeError
	if !errors.As(err, &re) || len(re.Trace) == 0 || re.Trace[0].File != path || re.Trace[0].Line != 2 {
		t.Fatalf("trace = %+v, error %v", re, err)
	}
	if !strings.Contains(err.Error(), "file "+path+", line 2") {
		t.Errorf("error does not include imported path and line:\n%s", err)
	}
}

func TestExtractPayloadRejectsPlainBinary(t *testing.T) {
	if _, ok := ExtractPayload([]byte("not a bundle")); ok {
		t.Error("expected false for non-bundled binary")
	}
}
