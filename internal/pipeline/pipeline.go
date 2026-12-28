package pipeline

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/compiler"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/loader"
	"github.com/sabtain05/engo/internal/optimizer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/token"
	"github.com/sabtain05/engo/internal/vm"
)

type SyntaxErrors struct {
	Messages []string
	Spans    []token.Span
}

func (e *SyntaxErrors) Error() string {
	return "syntax error:\n  " + strings.Join(e.Messages, "\n  ")
}

func CompileSource(src string) (*code.Bytecode, error) {
	return CompileSourceWithPolicy(src, ".", stdlib.IOPolicy{})
}

func CompileSourceWithBaseDir(src, baseDir string) (*code.Bytecode, error) {
	return CompileSourceWithPolicy(src, baseDir, stdlib.IOPolicy{})
}

func CompileSourceWithPolicy(src, baseDir string, policy stdlib.IOPolicy) (*code.Bytecode, error) {
	return CompileSourceWithResolver(src, baseDir, loader.NewResolver(policy))
}

type CompileOptions struct {
	Globals   []string
	HostFuncs []string
}

func CompileSourceWithResolver(src, baseDir string, resolver *loader.Resolver) (*code.Bytecode, error) {
	return CompileSourceWithOptions(src, baseDir, resolver, CompileOptions{})
}

func CompileSourceWithOptions(src, baseDir string, resolver *loader.Resolver, opts CompileOptions) (*code.Bytecode, error) {
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	if len(p.Errors) > 0 {
		return nil, &SyntaxErrors{Messages: p.Errors, Spans: p.ErrorSpans}
	}

	program, _, err := resolver.ResolveWithMetadata(program, baseDir)
	if err != nil {
		return nil, err
	}

	program = optimizer.New().Optimize(program)

	state := compiler.NewState()
	state.PredefineGlobals(opts.Globals)
	state.RegisterHostFuncs(opts.HostFuncs)
	c := compiler.NewWithState(state)
	if err := c.Compile(program); err != nil {
		return nil, err
	}
	return c.Bytecode(), nil
}

func RunSource(src string, out io.Writer) error {
	return RunSourceWithLimits(src, ".", os.Stdin, out, vm.Limits{})
}

func RunSourceWithLimit(src string, out io.Writer, maxSteps int64) error {
	return RunSourceWithLimits(src, ".", os.Stdin, out, vm.Limits{MaxSteps: maxSteps})
}

func RunSourceWithIO(src string, in io.Reader, out io.Writer, maxSteps int64) error {
	return RunSourceWithLimits(src, ".", in, out, vm.Limits{MaxSteps: maxSteps})
}

func RunSourceWithOptions(src, baseDir string, in io.Reader, out io.Writer, maxSteps int64) error {
	return RunSourceWithLimits(src, baseDir, in, out, vm.Limits{MaxSteps: maxSteps})
}

func RunSourceWithLimits(src, baseDir string, in io.Reader, out io.Writer, limits vm.Limits) error {
	bytecode, err := CompileSourceWithPolicy(src, baseDir, limits.IO)
	if err != nil {
		return err
	}
	machine := vm.New(bytecode)
	machine.In = in
	machine.Out = out
	machine.SetLimits(limits)
	return machine.Run()
}

func RunFile(path string, in io.Reader, out io.Writer, maxSteps int64) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return RunSourceWithLimits(string(src), filepath.Dir(path), in, out, vm.Limits{MaxSteps: maxSteps})
}
