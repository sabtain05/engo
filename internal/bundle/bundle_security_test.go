package bundle

import (
	"encoding/binary"
	"testing"
)

func TestDecodeRejectsCorruptLengthFields(t *testing.T) {
	cases := [][]byte{
		{0xFF, 0xFF, 0xFF, 0xFF},
		{0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF},
		{0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF},
		{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF},
		{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF},
	}
	for i, data := range cases {
		if _, err := Decode(data); err == nil {
			t.Fatalf("case %d: expected error on corrupt bundle, got nil", i)
		}
	}

	buf := make([]byte, 24)
	binary.BigEndian.PutUint32(buf[16:20], 0x7FFFFFFF)
	if _, err := Decode(buf); err == nil {
		t.Fatal("expected error on huge function count")
	}
}
