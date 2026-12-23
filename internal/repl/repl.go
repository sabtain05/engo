package repl

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/sabtain05/engo/internal/code"
	"github.com/sabtain05/engo/internal/compiler"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/loader"
	"github.com/sabtain05/engo/internal/optimizer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/vm"
)

const prompt = "engo> "
const continuePrompt = "  ... "

func Start(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	state := compiler.NewState()
	machine := vm.New(&code.Bytecode{Instructions: code.Instruction{}})
	machine.Out = out

	fmt.Fprintln(out, "--- Engo Interactive REPL Console ---")
	fmt.Fprintln(out, "Type Engo statements, or 'exit' to quit.")
	fmt.Fprintln(out, "Blocks and functions may span several lines; type 'cancel' to discard an unfinished one.")

	var buf strings.Builder
	for {
		if buf.Len() == 0 {
			fmt.Fprint(out, prompt)
		} else {
			fmt.Fprint(out, continuePrompt)
		}

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				fmt.Fprintf(out, "Scanner Execution Error: %s\n", err)
			}
			return
		}

		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if buf.Len() == 0 {
			if trimmed == "exit" {
				fmt.Fprintln(out, "Goodbye!")
				return
			}
			if trimmed == "" {
				continue
			}
		} else if trimmed == "cancel" {
			buf.Reset()
			continue
		}

		buf.WriteString(line)
		buf.WriteByte('\n')

		p := parser.New(lexer.New(buf.String()))
		program := p.ParseProgram()

		if p.Incomplete {
			continue
		}
		buf.Reset()

		if len(p.Errors) > 0 {
			for _, msg := range p.Errors {
				fmt.Fprintf(out, "Syntax Error: %s\n", msg)
			}
			continue
		}

		resolved, err := loader.Resolve(program, ".")
		if err != nil {
			fmt.Fprintf(out, "Import Error: %s\n", err)
			continue
		}

		resolved = optimizer.New().Optimize(resolved)
		next := state.Clone()
		c := compiler.NewWithState(next)
		if err := c.Compile(resolved); err != nil {
			fmt.Fprintf(out, "Compile Error: %s\n", err)
			continue
		}
		state = next

		machine.LoadProgram(c.Bytecode())
		if err := machine.Run(); err != nil {
			fmt.Fprintf(out, "%s\n", err)
		}
	}
}
