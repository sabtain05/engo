package vm

import (
	"fmt"
	"strings"
)

type TraceEntry struct {
	Function string
	File     string
	Line     int
}

type RuntimeError struct {
	Message string
	Trace   []TraceEntry
}

func (e *RuntimeError) Error() string {
	var b strings.Builder
	b.WriteString("runtime error: ")
	b.WriteString(e.Message)

	const head, tail = 8, 3
	n := len(e.Trace)
	for i, t := range e.Trace {
		if n > head+tail+1 && i >= head && i < n-tail {
			if i == head {
				fmt.Fprintf(&b, "\n  ... %d more calls ...", n-head-tail)
			}
			continue
		}
		where := "the main program"
		if t.Function != "" {
			where = t.Function
		}
		if t.File != "" && t.Line > 0 {
			fmt.Fprintf(&b, "\n  file %s, line %d, in %s", t.File, t.Line, where)
		} else if t.File != "" {
			fmt.Fprintf(&b, "\n  file %s, in %s", t.File, where)
		} else if t.Line > 0 {
			fmt.Fprintf(&b, "\n  line %d, in %s", t.Line, where)
		} else {
			fmt.Fprintf(&b, "\n  in %s", where)
		}
	}
	return b.String()
}
