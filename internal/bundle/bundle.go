package bundle

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/object"
)

const magic = "ENGOBNDL"
const sourceMetadataMagic = "ENGOSRC1"

const (
	tagInt byte = iota + 1
	tagFloat
	tagString
	tagBool
	tagNull
)

func Encode(bc *code.Bytecode) ([]byte, error) {
	var buf bytes.Buffer
	writeBytes(&buf, bc.Instructions)
	writeLineTable(&buf, bc.Lines)
	writeStrings(&buf, bc.VarNames)

	writeUint32(&buf, uint32(len(bc.Constants)))
	for _, c := range bc.Constants {
		if err := writeObject(&buf, c); err != nil {
			return nil, err
		}
	}

	writeUint32(&buf, uint32(len(bc.Functions)))
	for _, fn := range bc.Functions {
		writeString(&buf, fn.Name)
		writeStrings(&buf, fn.Params)
		writeUint32(&buf, uint32(fn.NumLocals))
		writeStrings(&buf, fn.LocalNames)
		writeBytes(&buf, fn.Instructions)
		writeLineTable(&buf, fn.Lines)
	}
	buf.WriteString(sourceMetadataMagic)
	writeStrings(&buf, bc.SourceTable)
	writeSourceMap(&buf, bc.Sources)
	writeUint32(&buf, uint32(len(bc.Functions)))
	for _, fn := range bc.Functions {
		writeSourceMap(&buf, fn.Sources)
	}
	return buf.Bytes(), nil
}

func Decode(data []byte) (*code.Bytecode, error) {
	r := bytes.NewReader(data)
	ins, err := readBytes(r)
	if err != nil {
		return nil, err
	}
	lines, err := readLineTable(r)
	if err != nil {
		return nil, err
	}
	varNames, err := readStrings(r)
	if err != nil {
		return nil, err
	}

	numConsts, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(numConsts) > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: constant count %d exceeds remaining %d bytes", numConsts, r.Len())
	}
	consts := make([]object.Object, numConsts)
	for i := range consts {
		obj, err := readObject(r)
		if err != nil {
			return nil, err
		}
		consts[i] = obj
	}

	numFns, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(numFns)*24 > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: function count %d exceeds remaining %d bytes", numFns, r.Len())
	}
	fns := make([]*code.Function, numFns)
	for i := range fns {
		name, err := readString(r)
		if err != nil {
			return nil, err
		}
		params, err := readStrings(r)
		if err != nil {
			return nil, err
		}
		numLocals, err := readUint32(r)
		if err != nil {
			return nil, err
		}
		localNames, err := readStrings(r)
		if err != nil {
			return nil, err
		}
		fnIns, err := readBytes(r)
		if err != nil {
			return nil, err
		}
		fnLines, err := readLineTable(r)
		if err != nil {
			return nil, err
		}
		fns[i] = &code.Function{
			Name:         name,
			Params:       params,
			NumLocals:    int(numLocals),
			LocalNames:   localNames,
			Instructions: fnIns,
			Lines:        fnLines,
		}
	}

	bc := &code.Bytecode{
		Instructions: ins,
		Constants:    consts,
		VarNames:     varNames,
		Functions:    fns,
		Lines:        lines,
	}
	if r.Len() < len(sourceMetadataMagic) {
		return bc, nil
	}
	position, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	marker := make([]byte, len(sourceMetadataMagic))
	if _, err := io.ReadFull(r, marker); err != nil {
		return nil, err
	}
	if string(marker) != sourceMetadataMagic {
		if _, err := r.Seek(position, io.SeekStart); err != nil {
			return nil, err
		}
		return bc, nil
	}
	sources, err := readStrings(r)
	if err != nil {
		return nil, err
	}
	mainMap, err := readSourceMap(r, len(sources), len(ins))
	if err != nil {
		return nil, err
	}
	functionMapCount, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if int(functionMapCount) != len(fns) {
		return nil, fmt.Errorf("corrupt bundle: source map count %d does not match function count %d", functionMapCount, len(fns))
	}
	bc.SourceTable = sources
	bc.Sources = mainMap
	for i, fn := range fns {
		fn.Sources, err = readSourceMap(r, len(sources), len(fn.Instructions))
		if err != nil {
			return nil, err
		}
		bc.Functions[i] = fn
	}
	return bc, nil
}

func BuildExecutable(hostExe, outPath string, bc *code.Bytecode) error {
	hostBytes, err := os.ReadFile(hostExe)
	if err != nil {
		return err
	}
	if base, ok := stripExistingPayload(hostBytes); ok {
		hostBytes = base
	}
	payload, err := Encode(bc)
	if err != nil {
		return err
	}
	outBytes := AppendPayload(hostBytes, payload)
	return os.WriteFile(outPath, outBytes, 0o755)
}

func AppendPayload(base, payload []byte) []byte {
	var footer [16]byte
	binary.LittleEndian.PutUint64(footer[:8], uint64(len(payload)))
	copy(footer[8:], magic)
	out := make([]byte, 0, len(base)+len(payload)+len(footer))
	out = append(out, base...)
	out = append(out, payload...)
	out = append(out, footer[:]...)
	return out
}

func ExtractPayload(exeBytes []byte) ([]byte, bool) {
	if len(exeBytes) < 16 {
		return nil, false
	}
	footer := exeBytes[len(exeBytes)-16:]
	if string(footer[8:]) != magic {
		return nil, false
	}
	size := binary.LittleEndian.Uint64(footer[:8])
	if size > uint64(len(exeBytes)-16) {
		return nil, false
	}
	start := len(exeBytes) - 16 - int(size)
	return exeBytes[start : len(exeBytes)-16], true
}

func stripExistingPayload(exeBytes []byte) ([]byte, bool) {
	payload, ok := ExtractPayload(exeBytes)
	if !ok {
		return exeBytes, false
	}
	return exeBytes[:len(exeBytes)-16-len(payload)], true
}

func ReadSelf() (*code.Bytecode, bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, false, nil
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return nil, false, nil
	}
	payload, ok := ExtractPayload(data)
	if !ok {
		return nil, false, nil
	}
	bc, err := Decode(payload)
	if err != nil {
		return nil, true, err
	}
	return bc, true, nil
}

func writeUint32(w *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	w.Write(b[:])
}

func readUint32(r *bytes.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

func writeBytes(w *bytes.Buffer, b []byte) {
	writeUint32(w, uint32(len(b)))
	w.Write(b)
}

func readBytes(r *bytes.Reader) ([]byte, error) {
	n, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(n) > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: byte length %d exceeds remaining %d bytes", n, r.Len())
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	return b, nil
}

func writeString(w *bytes.Buffer, s string) {
	writeBytes(w, []byte(s))
}

func readString(r *bytes.Reader) (string, error) {
	b, err := readBytes(r)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func writeStrings(w *bytes.Buffer, ss []string) {
	writeUint32(w, uint32(len(ss)))
	for _, s := range ss {
		writeString(w, s)
	}
}

func readStrings(r *bytes.Reader) ([]string, error) {
	n, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(n)*4 > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: string count %d exceeds remaining %d bytes", n, r.Len())
	}
	ss := make([]string, n)
	for i := range ss {
		s, err := readString(r)
		if err != nil {
			return nil, err
		}
		ss[i] = s
	}
	return ss, nil
}

func writeLineTable(w *bytes.Buffer, lt code.LineTable) {
	writeUint32(w, uint32(len(lt)))
	for _, e := range lt {
		writeUint32(w, uint32(e.Offset))
		writeUint32(w, uint32(e.Line))
	}
}

func readLineTable(r *bytes.Reader) (code.LineTable, error) {
	n, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(n)*8 > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: line table count %d exceeds remaining %d bytes", n, r.Len())
	}
	lt := make(code.LineTable, n)
	for i := range lt {
		off, err := readUint32(r)
		if err != nil {
			return nil, err
		}
		ln, err := readUint32(r)
		if err != nil {
			return nil, err
		}
		lt[i] = code.LineEntry{Offset: int(off), Line: int(ln)}
	}
	return lt, nil
}

func writeSourceMap(w *bytes.Buffer, sourceMap code.SourceMap) {
	writeUint32(w, uint32(len(sourceMap)))
	for _, entry := range sourceMap {
		writeUint32(w, uint32(entry.Offset))
		writeUint32(w, uint32(entry.SourceID))
	}
}

func readSourceMap(r *bytes.Reader, sourceCount, instructionLen int) (code.SourceMap, error) {
	n, err := readUint32(r)
	if err != nil {
		return nil, err
	}
	if uint64(n)*8 > uint64(r.Len()) {
		return nil, fmt.Errorf("corrupt bundle: source map count %d exceeds remaining %d bytes", n, r.Len())
	}
	sourceMap := make(code.SourceMap, n)
	for i := range sourceMap {
		offset, err := readUint32(r)
		if err != nil {
			return nil, err
		}
		sourceID, err := readUint32(r)
		if err != nil {
			return nil, err
		}
		if int(sourceID) >= sourceCount || int(offset) >= instructionLen || (i > 0 && int(offset) <= sourceMap[i-1].Offset) {
			return nil, fmt.Errorf("corrupt bundle: invalid source map entry at index %d", i)
		}
		sourceMap[i] = code.SourceEntry{Offset: int(offset), SourceID: int(sourceID)}
	}
	return sourceMap, nil
}

func writeObject(w *bytes.Buffer, o object.Object) error {
	switch v := o.(type) {
	case *object.Integer:
		w.WriteByte(tagInt)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(v.Value))
		w.Write(b[:])
	case *object.Float:
		w.WriteByte(tagFloat)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], math.Float64bits(v.Value))
		w.Write(b[:])
	case *object.String:
		w.WriteByte(tagString)
		writeString(w, v.Value)
	case *object.Boolean:
		w.WriteByte(tagBool)
		if v.Value {
			w.WriteByte(1)
		} else {
			w.WriteByte(0)
		}
	case *object.Null:
		w.WriteByte(tagNull)
	default:
		return fmt.Errorf("cannot bundle constant of type %T", o)
	}
	return nil
}

func readObject(r *bytes.Reader) (object.Object, error) {
	tag, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	switch tag {
	case tagInt:
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return nil, err
		}
		return &object.Integer{Value: int64(binary.BigEndian.Uint64(b[:]))}, nil
	case tagFloat:
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return nil, err
		}
		return &object.Float{Value: math.Float64frombits(binary.BigEndian.Uint64(b[:]))}, nil
	case tagString:
		s, err := readString(r)
		if err != nil {
			return nil, err
		}
		return &object.String{Value: s}, nil
	case tagBool:
		v, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		return object.FromBool(v != 0), nil
	case tagNull:
		return object.Nothing, nil
	default:
		return nil, fmt.Errorf("unknown constant tag %d", tag)
	}
}
