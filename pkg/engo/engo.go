package engo

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/vm"
)

type Options struct {
	MaxSteps          int64
	Timeout           time.Duration
	MaxCollectionSize int
	MaxTextLen        int
	MaxOutputBytes    int
	DisableIO         bool
	AllowDir          string
	MaxFileSize       int64
	BaseDir           string
	Args              []string
	Stdin             io.Reader
	Stdout            io.Writer
}

type Result struct {
	Output   string
	ExitCode int
	Duration time.Duration
}

type Program struct {
	bytecode *code.Bytecode
}

func DefaultSandboxOptions() Options {
	return Options{
		MaxSteps:          100_000,
		Timeout:           2 * time.Second,
		MaxCollectionSize: 10_000,
		MaxTextLen:        1 << 20,
		MaxOutputBytes:    1 << 20,
		DisableIO:         true,
	}
}

func (o Options) toPolicy() stdlib.IOPolicy {
	return stdlib.IOPolicy{
		DisableIO:   o.DisableIO,
		AllowDir:    o.AllowDir,
		MaxFileSize: o.MaxFileSize,
	}
}

func (o Options) toLimits() vm.Limits {
	return vm.Limits{
		MaxSteps:          o.MaxSteps,
		Timeout:           o.Timeout,
		MaxCollectionSize: o.MaxCollectionSize,
		MaxTextLen:        o.MaxTextLen,
		MaxOutputBytes:    o.MaxOutputBytes,
		IO:                o.toPolicy(),
		Args:              append([]string(nil), o.Args...),
	}
}

func (o Options) baseDir() string {
	if o.BaseDir != "" {
		return o.BaseDir
	}
	return "."
}

func Compile(source string, opts Options) (*Program, error) {
	bc, err := pipeline.CompileSourceWithPolicy(source, opts.baseDir(), opts.toPolicy())
	if err != nil {
		return nil, err
	}
	return &Program{bytecode: bc}, nil
}

func (p *Program) Run(opts Options) (Result, error) {
	if p == nil || p.bytecode == nil {
		return Result{ExitCode: 1}, errors.New("engo: nil program")
	}

	var buf bytes.Buffer
	out := io.Writer(&buf)
	if opts.Stdout != nil {
		out = io.MultiWriter(&buf, opts.Stdout)
	}

	in := opts.Stdin
	if in == nil {
		in = strings.NewReader("")
	}

	machine := vm.New(p.bytecode)
	machine.In = in
	machine.Out = out
	machine.SetLimits(opts.toLimits())

	start := time.Now()
	err := machine.Run()
	elapsed := time.Since(start)

	res := Result{
		Output:   buf.String(),
		Duration: elapsed,
	}

	if err != nil {
		var exitErr *vm.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.Code
			if exitErr.Code == 0 {
				return res, nil
			}
			return res, err
		}
		res.ExitCode = 1
		return res, err
	}

	return res, nil
}

func Run(source string, opts Options) (Result, error) {
	prog, err := Compile(source, opts)
	if err != nil {
		return Result{ExitCode: 1}, err
	}
	return prog.Run(opts)
}

func RunSandboxed(source string) (Result, error) {
	return Run(source, DefaultSandboxOptions())
}

func RunFile(path string, opts Options) (Result, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return Result{ExitCode: 1}, err
	}
	if opts.BaseDir == "" {
		opts.BaseDir = filepath.Dir(path)
	}
	return Run(string(src), opts)
}

func Check(source string, opts Options) error {
	_, err := Compile(source, opts)
	return err
}

func ExitCode(err error) (int, bool) {
	var exitErr *vm.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code, true
	}
	return 0, false
}
