package engo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/loader"
	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/version"
	"github.com/sabtain05/engo/internal/vm"
)

// HostFunc is a Go callback registered with Options.Funcs / Options.WithFunc
// and callable from Engo scripts using `call <name> with ...`.
type HostFunc func(args ...any) (any, error)

type DOMBridge = stdlib.DOMBridge
type MemoryDOM = stdlib.MemoryDOM

func NewMemoryDOM() *MemoryDOM { return stdlib.NewMemoryDOM() }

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
	Globals           map[string]any
	Funcs             map[string]HostFunc
	VirtualFS         map[string]string
	Env               map[string]string
	DOM               DOMBridge
}

type Result struct {
	Output   string
	ExitCode int
	Duration time.Duration
	Globals  map[string]any
}

// Value returns the final value of a top-level Engo global variable.
func (r Result) Value(name string) (any, bool) {
	if r.Globals == nil {
		return nil, false
	}
	v, ok := r.Globals[name]
	return v, ok
}

// JSON marshals the named top-level Engo global variable as JSON.
func (r Result) JSON(name string) ([]byte, error) {
	v, ok := r.Value(name)
	if !ok {
		return nil, fmt.Errorf("engo: global %q not found", name)
	}
	return json.Marshal(v)
}

// Decode converts the named top-level Engo global variable into target
// (typically a pointer to a Go struct, slice, or map) using JSON semantics.
func (r Result) Decode(name string, target any) error {
	raw, err := r.JSON(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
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

func cloneMap[K comparable, V any](src map[K]V) map[K]V {
	if src == nil {
		return nil
	}
	dst := make(map[K]V, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// WithGlobal returns a shallow copy of Options with a single global variable bound.
func (o Options) WithGlobal(name string, value any) Options {
	g := cloneMap(o.Globals)
	if g == nil {
		g = make(map[string]any)
	}
	g[name] = value
	o.Globals = g
	return o
}

// WithGlobals returns a shallow copy of Options with all entries in globals merged in.
func (o Options) WithGlobals(globals map[string]any) Options {
	g := cloneMap(o.Globals)
	if g == nil {
		g = make(map[string]any, len(globals))
	}
	for k, v := range globals {
		g[k] = v
	}
	o.Globals = g
	return o
}

// WithJSON parses a JSON payload and binds it to the named Engo global variable.
func (o Options) WithJSON(name string, data []byte) (Options, error) {
	val, err := decodeJSONValue(data)
	if err != nil {
		return o, err
	}
	return o.WithGlobal(name, val), nil
}

// WithFunc returns a shallow copy of Options with a Go host callback registered.
func (o Options) WithFunc(name string, fn HostFunc) Options {
	f := cloneMap(o.Funcs)
	if f == nil {
		f = make(map[string]HostFunc)
	}
	f[name] = fn
	o.Funcs = f
	return o
}

// WithFuncs returns a shallow copy of Options with all host callbacks merged in.
func (o Options) WithFuncs(funcs map[string]HostFunc) Options {
	f := cloneMap(o.Funcs)
	if f == nil {
		f = make(map[string]HostFunc, len(funcs))
	}
	for k, v := range funcs {
		f[k] = v
	}
	o.Funcs = f
	return o
}

// WithVirtualFS returns a shallow copy of Options backed by an in-memory virtual filesystem.
// Note: DisableIO still takes precedence; set DisableIO = false to permit virtual file access.
func (o Options) WithVirtualFS(vfs map[string]string) Options {
	o.VirtualFS = vfs
	return o
}

// WithEnv returns a shallow copy of Options using an explicit virtual environment map for sys.env.
func (o Options) WithEnv(env map[string]string) Options {
	o.Env = cloneMap(env)
	return o
}

func (o Options) WithDOM(dom DOMBridge) Options {
	o.DOM = dom
	return o
}

func (o Options) WithMemoryDOM() Options {
	return o.WithDOM(NewMemoryDOM())
}

func (o Options) toPolicy() stdlib.IOPolicy {
	return stdlib.IOPolicy{
		DisableIO:   o.DisableIO,
		AllowDir:    o.AllowDir,
		MaxFileSize: o.MaxFileSize,
		VirtualFS:   o.VirtualFS,
		Env:         o.Env,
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
		DOM:               o.DOM,
		Args:              append([]string(nil), o.Args...),
	}
}

func (o Options) baseDir() string {
	if o.BaseDir != "" {
		return o.BaseDir
	}
	return "."
}

func (o Options) compileOptions() pipeline.CompileOptions {
	var globals []string
	for k := range o.Globals {
		globals = append(globals, k)
	}
	var funcs []string
	for k := range o.Funcs {
		funcs = append(funcs, k)
	}
	return pipeline.CompileOptions{
		Globals:   globals,
		HostFuncs: funcs,
	}
}

func Compile(source string, opts Options) (*Program, error) {
	resolver := loader.NewResolver(opts.toPolicy())
	bc, err := pipeline.CompileSourceWithOptions(source, opts.baseDir(), resolver, opts.compileOptions())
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

	for name, val := range opts.Globals {
		obj, err := toObject(val)
		if err != nil {
			return Result{ExitCode: 1}, fmt.Errorf("engo: global %q: %w", name, err)
		}
		machine.SetGlobal(name, obj)
	}

	if len(opts.Funcs) > 0 {
		hostFuncs := make(map[string]vm.HostFunc, len(opts.Funcs))
		for name, fn := range opts.Funcs {
			fn := fn
			if fn == nil {
				continue
			}
			hostFuncs[name] = func(args ...object.Object) (object.Object, error) {
				goArgs := make([]any, len(args))
				for i, a := range args {
					goArgs[i] = fromObject(a)
				}
				ret, err := fn(goArgs...)
				if err != nil {
					return nil, err
				}
				return toObject(ret)
			}
		}
		machine.HostFuncs = hostFuncs
	}

	start := time.Now()
	err := machine.Run()
	elapsed := time.Since(start)

	rawGlobals := machine.Globals()
	goGlobals := make(map[string]any, len(rawGlobals))
	for k, v := range rawGlobals {
		goGlobals[k] = fromObject(v)
	}

	res := Result{
		Output:   buf.String(),
		Duration: elapsed,
		Globals:  goGlobals,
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

// Version returns the active Engo language and runtime version string.
func Version() string { return version.Version }
