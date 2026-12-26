package runner

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

type CaseResult struct {
	File   string
	Name   string
	Passed bool
	Err    string
}

type Summary struct {
	Results []CaseResult
	Passed  int
	Failed  int
}

func Discover(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{root}, nil
	}
	var files []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), "_test.eng") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func Run(root string, out io.Writer) (Summary, error) {
	return RunWithPattern(root, "", out)
}

func RunWithPattern(root, pattern string, out io.Writer) (Summary, error) {
	matcher, err := regexp.Compile(pattern)
	if err != nil {
		return Summary{}, fmt.Errorf("invalid test pattern: %w", err)
	}
	files, err := Discover(root)
	if err != nil {
		return Summary{}, err
	}
	var sum Summary
	for _, f := range files {
		fileResults, err := runFile(f, matcher)
		if err != nil {
			sum.Results = append(sum.Results, CaseResult{
				File:   f,
				Name:   "(load)",
				Passed: false,
				Err:    err.Error(),
			})
			sum.Failed++
			fmt.Fprintf(out, "FAIL %s: %s\n", f, err.Error())
			continue
		}
		for _, r := range fileResults {
			sum.Results = append(sum.Results, r)
			if r.Passed {
				sum.Passed++
				fmt.Fprintf(out, "PASS %s::%s\n", r.File, r.Name)
			} else {
				sum.Failed++
				fmt.Fprintf(out, "FAIL %s::%s: %s\n", r.File, r.Name, r.Err)
			}
		}
	}
	fmt.Fprintf(out, "\n%d passed, %d failed\n", sum.Passed, sum.Failed)
	return sum, nil
}

func runFile(path string, matcher *regexp.Regexp) ([]CaseResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	src := string(raw)
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		return nil, &pipeline.SyntaxErrors{Messages: p.Errors}
	}

	var tests []string
	for _, stmt := range prog.Statements {
		if fn, ok := stmt.(*ast.FunctionDefinition); ok {
			if strings.HasPrefix(fn.Name, "test_") && len(fn.Params) == 0 && matcher.MatchString(fn.Name) {
				tests = append(tests, fn.Name)
			}
		}
	}

	var results []CaseResult
	baseDir := filepath.Dir(path)
	for _, name := range tests {
		harness := src + "\ncall " + name + ".\n"
		var buf bytes.Buffer
		err := pipeline.RunSourceWithLimits(harness, baseDir, strings.NewReader(""), &buf, vm.Limits{})
		if err != nil {
			results = append(results, CaseResult{File: path, Name: name, Passed: false, Err: err.Error()})
		} else {
			results = append(results, CaseResult{File: path, Name: name, Passed: true})
		}
	}
	return results, nil
}
