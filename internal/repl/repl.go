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
	reader := bufio.NewReader(in)
	state := compiler.NewState()
	machine := newMachine(reader, out)

	fmt.Fprintln(out, "--- Engo Interactive REPL Console ---")
	fmt.Fprintln(out, "Type Engo statements, 'help' for commands, or 'exit' to quit.")
	fmt.Fprintln(out, "Blocks and functions may span several lines; type 'cancel' to discard an unfinished one.")

	var buf strings.Builder
	for {
		if buf.Len() == 0 {
			fmt.Fprint(out, prompt)
		} else {
			fmt.Fprint(out, continuePrompt)
		}

		rawLine, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			fmt.Fprintf(out, "Input Error: %s\n", err)
			return
		}
		if err == io.EOF && len(rawLine) == 0 {
			return
		}

		line := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(line)

		if buf.Len() == 0 {
			switch trimmed {
			case "exit", "quit":
				fmt.Fprintln(out, "Goodbye!")
				return
			case "help":
				fmt.Fprintln(out, "REPL commands:")
				fmt.Fprintln(out, "  help    - Show this help message")
				fmt.Fprintln(out, "  reset   - Clear all session variables and functions")
				fmt.Fprintln(out, "  cancel  - Discard an unfinished multi-line block")
				fmt.Fprintln(out, "  exit    - Exit the REPL (alias: quit)")
				continue
			case "reset":
				state = compiler.NewState()
				machine = newMachine(reader, out)
				fmt.Fprintln(out, "Session state cleared.")
				continue
			case "":
				if err == io.EOF {
					return
				}
				continue
			}
		} else if trimmed == "cancel" {
			buf.Reset()
			if err == io.EOF {
				return
			}
			continue
		}

		buf.WriteString(line)
		buf.WriteByte('\n')

		p := parser.New(lexer.New(buf.String()))
		program := p.ParseProgram()

		if p.Incomplete {
			if err == io.EOF {
				return
			}
			continue
		}
		buf.Reset()

		if len(p.Errors) > 0 {
			for _, msg := range p.Errors {
				fmt.Fprintf(out, "Syntax Error: %s\n", msg)
			}
			if err == io.EOF {
				return
			}
			continue
		}

		resolved, rerr := loader.Resolve(program, ".")
		if rerr != nil {
			fmt.Fprintf(out, "Import Error: %s\n", rerr)
			if err == io.EOF {
				return
			}
			continue
		}

		resolved = optimizer.New().Optimize(resolved)
		next := state.Clone()
		c := compiler.NewWithState(next)
		if cerr := c.Compile(resolved); cerr != nil {
			fmt.Fprintf(out, "Compile Error: %s\n", cerr)
			if err == io.EOF {
				return
			}
			continue
		}
		state = next

		machine.LoadProgram(c.Bytecode())
		if runErr := machine.Run(); runErr != nil {
			fmt.Fprintf(out, "%s\n", runErr)
		}
		if err == io.EOF {
			return
		}
	}
}

func newMachine(in io.Reader, out io.Writer) *vm.VM {
	machine := vm.New(&code.Bytecode{Instructions: code.Instruction{}})
	machine.In = in
	machine.Out = out
	return machine
}
