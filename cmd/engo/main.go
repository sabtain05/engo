package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/sabtain05/engo/internal/bundle"
	"github.com/sabtain05/engo/internal/format"
	"github.com/sabtain05/engo/internal/lsp"
	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/repl"
	"github.com/sabtain05/engo/internal/runner"
	"github.com/sabtain05/engo/internal/version"
	"github.com/sabtain05/engo/internal/vm"
)

func main() {
	if bc, ok, err := bundle.ReadSelf(); ok {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		m := vm.New(bc)
		m.In = os.Stdin
		m.Out = os.Stdout
		m.Args = os.Args[1:]
		if err := m.Run(); err != nil {
			var exitErr *vm.ExitError
			if errors.As(err, &exitErr) {
				os.Exit(exitErr.Code)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "repl":
			repl.Start(stdin, stdout)
			return 0
		case "run":
			path, limits, err := parseRunArgs(args[1:])
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
			return runFile(path, limits, stdin, stdout, stderr)
		case "fmt":
			return fmtCmd(args[1:], stdout, stderr)
		case "check":
			return checkCmd(args[1:], stdout, stderr)
		case "test":
			return testCmd(args[1:], stdout, stderr)
		case "build":
			return buildCmd(args[1:], stdout, stderr)
		case "lsp":
			if err := lsp.NewServer(stdin, stdout).Run(); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		case "version", "--version", "-v":
			fmt.Fprintln(stdout, "engo", version.Version)
			return 0
		case "help", "--help", "-h":
			printUsage(stdout)
			return 0
		}
	}

	printUsage(stdout)
	return 2
}

func printUsage(stdout io.Writer) {
	fmt.Fprintln(stdout, "Usage:")
	fmt.Fprintln(stdout, "  engo repl                           - Start the interactive shell")
	fmt.Fprintln(stdout, "  engo run [flags] [file.eng] [args]  - Run a program (default: main.eng)")
	fmt.Fprintln(stdout, "    --max-steps N                       Stop after N VM steps")
	fmt.Fprintln(stdout, "    --timeout DURATION                  Stop after duration (e.g. 500ms, 2s)")
	fmt.Fprintln(stdout, "    --max-collection N                  Cap list and map size to N items")
	fmt.Fprintln(stdout, "    --max-text N                        Cap text length to N bytes")
	fmt.Fprintln(stdout, "    --max-output BYTES                  Cap output length to BYTES")
	fmt.Fprintln(stdout, "    --no-io                             Disable file I/O and env access")
	fmt.Fprintln(stdout, "    --allow-dir DIR                     Restrict file I/O and imports to DIR")
	fmt.Fprintln(stdout, "    --max-file-size BYTES               Cap file read/write size in bytes")
	fmt.Fprintln(stdout, "  engo fmt [-w|-c] <file.eng>         - Format Engo source code")
	fmt.Fprintln(stdout, "  engo check [file.eng...]            - Check syntax and imports without running")
	fmt.Fprintln(stdout, "  engo test [path] [-run pattern]     - Run *_test.eng test suites")
	fmt.Fprintln(stdout, "  engo build [file] [-o out]          - Bundle into a standalone executable")
	fmt.Fprintln(stdout, "  engo lsp                            - Start the Language Server (LSP)")
	fmt.Fprintln(stdout, "  engo version                        - Print the version")
}

func parseRunArgs(args []string) (string, vm.Limits, error) {
	var limits vm.Limits
	path := "main.eng"
	pathSet := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if pathSet {
			limits.Args = append(limits.Args, arg)
			continue
		}
		switch {
		case arg == "--":
			if i+1 < len(args) {
				path = args[i+1]
				pathSet = true
				limits.Args = append(limits.Args, args[i+2:]...)
			}
			return path, limits, nil
		case arg == "--no-io":
			limits.IO.DisableIO = true
		case arg == "--allow-dir":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--allow-dir requires a directory path")
			}
			i++
			limits.IO.AllowDir = args[i]
		case strings.HasPrefix(arg, "--allow-dir="):
			limits.IO.AllowDir = strings.TrimPrefix(arg, "--allow-dir=")
		case arg == "--max-file-size":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--max-file-size requires a byte count")
			}
			i++
			n, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-file-size value: %q", args[i])
			}
			limits.IO.MaxFileSize = n
		case strings.HasPrefix(arg, "--max-file-size="):
			val := strings.TrimPrefix(arg, "--max-file-size=")
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-file-size value: %q", val)
			}
			limits.IO.MaxFileSize = n
		case arg == "--max-text":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--max-text requires a byte count")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-text value: %q", args[i])
			}
			limits.MaxTextLen = n
		case strings.HasPrefix(arg, "--max-text="):
			val := strings.TrimPrefix(arg, "--max-text=")
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-text value: %q", val)
			}
			limits.MaxTextLen = n
		case arg == "--max-output":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--max-output requires a byte count")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-output value: %q", args[i])
			}
			limits.MaxOutputBytes = n
		case strings.HasPrefix(arg, "--max-output="):
			val := strings.TrimPrefix(arg, "--max-output=")
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return "", limits, fmt.Errorf("invalid --max-output value: %q", val)
			}
			limits.MaxOutputBytes = n
		case arg == "--max-steps":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--max-steps requires a number")
			}
			i++
			n, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || n < 0 {
				return "", limits, fmt.Errorf("invalid --max-steps value: %q", args[i])
			}
			limits.MaxSteps = n
		case strings.HasPrefix(arg, "--max-steps="):
			val := strings.TrimPrefix(arg, "--max-steps=")
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil || n < 0 {
				return "", limits, fmt.Errorf("invalid --max-steps value: %q", val)
			}
			limits.MaxSteps = n
		case arg == "--timeout":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--timeout requires a duration")
			}
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil || d < 0 {
				return "", limits, fmt.Errorf("invalid --timeout value: %q", args[i])
			}
			limits.Timeout = d
		case strings.HasPrefix(arg, "--timeout="):
			val := strings.TrimPrefix(arg, "--timeout=")
			d, err := time.ParseDuration(val)
			if err != nil || d < 0 {
				return "", limits, fmt.Errorf("invalid --timeout value: %q", val)
			}
			limits.Timeout = d
		case arg == "--max-collection":
			if i+1 >= len(args) {
				return "", limits, fmt.Errorf("--max-collection requires a number")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return "", limits, fmt.Errorf("invalid --max-collection value: %q", args[i])
			}
			limits.MaxCollectionSize = n
		case strings.HasPrefix(arg, "--max-collection="):
			val := strings.TrimPrefix(arg, "--max-collection=")
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return "", limits, fmt.Errorf("invalid --max-collection value: %q", val)
			}
			limits.MaxCollectionSize = n
		case strings.HasPrefix(arg, "-"):
			return "", limits, fmt.Errorf("unknown flag: %s", arg)
		default:
			path = arg
			pathSet = true
		}
	}
	return path, limits, nil
}

func runFile(path string, limits vm.Limits, stdin io.Reader, stdout, stderr io.Writer) int {
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(stderr, "Error reading", path+":", err)
		return 1
	}
	if err := pipeline.RunSourceWithLimits(string(src), filepath.Dir(path), stdin, stdout, limits); err != nil {
		var exitErr *vm.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func fmtCmd(args []string, stdout, stderr io.Writer) int {
	writeBack := false
	checkOnly := false
	var files []string

	for _, a := range args {
		switch a {
		case "-w":
			writeBack = true
		case "-c":
			checkOnly = true
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "unknown flag: %s\n", a)
				return 2
			}
			files = append(files, a)
		}
	}
	if len(files) == 0 {
		fmt.Fprintln(stderr, "Usage: engo fmt [-w|-c] <file.eng>...")
		return 2
	}

	unformatted := false
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "Error reading", f+":", err)
			return 1
		}
		orig := string(raw)
		formatted := format.Source(orig)
		if checkOnly {
			if formatted != normalizeLineEndingsOutsideStrings(orig) {
				fmt.Fprintln(stdout, f)
				unformatted = true
			}
			continue
		}
		if writeBack {
			if err := os.WriteFile(f, []byte(formatted), 0o644); err != nil {
				fmt.Fprintln(stderr, "Error writing", f+":", err)
				return 1
			}
			continue
		}
		fmt.Fprint(stdout, formatted)
	}
	if checkOnly && unformatted {
		return 1
	}
	return 0
}

func normalizeLineEndingsOutsideStrings(src string) string {
	var out strings.Builder
	inString := false
	inComment := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if ch == '\r' && i+1 < len(src) && src[i+1] == '\n' {
			if inString {
				out.WriteString("\r\n")
			} else {
				out.WriteByte('\n')
			}
			i++
			inComment = false
			continue
		}
		out.WriteByte(ch)
		if ch == '\n' {
			inComment = false
			continue
		}
		if inComment {
			continue
		}
		if ch == '\\' && inString && i+1 < len(src) {
			i++
			out.WriteByte(src[i])
			continue
		}
		if ch == '#' && !inString {
			inComment = true
			continue
		}
		if ch == '"' {
			inString = !inString
		}
	}
	return out.String()
}

func checkCmd(args []string, stdout, stderr io.Writer) int {
	var paths []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			fmt.Fprintf(stderr, "unknown flag: %s\n", arg)
			return 2
		}
		paths = append(paths, arg)
	}
	if len(paths) == 0 {
		paths = []string{"main.eng"}
	}
	failed := false
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(stderr, "Error reading", path+":", err)
			failed = true
			continue
		}
		if _, err := pipeline.CompileSourceWithBaseDir(string(raw), filepath.Dir(path)); err != nil {
			if len(paths) > 1 {
				fmt.Fprintf(stderr, "%s: %v\n", path, err)
			} else {
				fmt.Fprintln(stderr, err)
			}
			failed = true
		}
	}
	if failed {
		return 1
	}
	fmt.Fprintln(stdout, "OK")
	return 0
}

func testCmd(args []string, stdout, stderr io.Writer) int {
	root := "."
	pattern := ""
	rootSet := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-run" || arg == "--run":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				fmt.Fprintln(stderr, "-run requires a pattern")
				return 2
			}
			i++
			pattern = args[i]
		case strings.HasPrefix(arg, "-run="):
			pattern = strings.TrimPrefix(arg, "-run=")
		case strings.HasPrefix(arg, "--run="):
			pattern = strings.TrimPrefix(arg, "--run=")
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "unknown flag: %s\n", arg)
			return 2
		default:
			if !rootSet {
				root = arg
				rootSet = true
			}
		}
	}
	sum, err := runner.RunWithPattern(root, pattern, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if sum.Failed > 0 {
		return 1
	}
	return 0
}

func buildCmd(args []string, stdout, stderr io.Writer) int {
	srcPath := "main.eng"
	srcSet := false
	outPath := ""

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-o":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "-o requires an output path")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(arg, "-o="):
			outPath = strings.TrimPrefix(arg, "-o=")
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "unknown flag: %s\n", arg)
			return 2
		default:
			if !srcSet {
				srcPath = arg
				srcSet = true
			}
		}
	}

	raw, err := os.ReadFile(srcPath)
	if err != nil {
		fmt.Fprintln(stderr, "Error reading", srcPath+":", err)
		return 1
	}
	bc, err := pipeline.CompileSourceWithBaseDir(string(raw), filepath.Dir(srcPath))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if outPath == "" {
		base := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		if runtime.GOOS == "windows" {
			base += ".exe"
		}
		outPath = base
	}

	hostExe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(stderr, "Error locating host binary:", err)
		return 1
	}
	if err := bundle.BuildExecutable(hostExe, outPath, bc); err != nil {
		fmt.Fprintln(stderr, "Error building executable:", err)
		return 1
	}
	fmt.Fprintln(stdout, "Built", outPath)
	return 0
}
