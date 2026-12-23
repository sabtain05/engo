package pipeline_test

import (
	"io"
	"testing"

	"github.com/sabtain05/engo/internal/pipeline"
	"github.com/sabtain05/engo/internal/vm"
)

func benchVM(b *testing.B, src string) {
	b.Helper()
	bc, err := pipeline.CompileSource(src)
	if err != nil {
		b.Fatal(err)
	}
	machine := vm.New(bc)
	machine.Out = io.Discard
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		machine.LoadProgram(bc)
		if err := machine.Run(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFib15(b *testing.B) {
	src := `define fib with n.
check if n is at most 1.
give back n.
end check.
give back (call fib with n minus 1) plus (call fib with n minus 2).
end define.
show call fib with 15.`
	benchVM(b, src)
}

func BenchmarkLoopSum1000(b *testing.B) {
	src := `create variable named total set to 0.
create variable named i set to 0.
repeat while i is less than 1000.
total is now total plus i.
i is now i plus 1.
end repeat.
show total.`
	benchVM(b, src)
}

func BenchmarkListBuildAndIterate(b *testing.B) {
	src := `create variable named items set to call range with 0 and 200.
create variable named total set to 0.
for each x in items.
total is now total plus x.
end each.
show total.`
	benchVM(b, src)
}

func BenchmarkMapLookup(b *testing.B) {
	src := `create variable named m set to {"a": 1, "b": 2, "c": 3, "d": 4}.
create variable named i set to 0.
create variable named total set to 0.
repeat while i is less than 500.
total is now total plus m["a"] plus m["d"].
i is now i plus 1.
end repeat.
show total.`
	benchVM(b, src)
}

func BenchmarkTryCatch(b *testing.B) {
	src := `create variable named i set to 0.
repeat while i is less than 200.
try.
raise "err".
on error as e.
end try.
i is now i plus 1.
end repeat.`
	benchVM(b, src)
}
