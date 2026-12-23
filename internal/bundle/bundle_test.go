package bundle

import (
	"bytes"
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

func TestExtractPayloadRejectsPlainBinary(t *testing.T) {
	if _, ok := ExtractPayload([]byte("not a bundle")); ok {
		t.Error("expected false for non-bundled binary")
	}
}
