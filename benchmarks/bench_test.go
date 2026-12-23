package benchmarks

import (
	"testing"

	"github.com/sabtain05/engo/pkg/engo"
)

const fibSource = `
define fib with n.
  check if n is less than 2.
    give back n.
  end check.
  give back (call fib with n minus 1) plus (call fib with n minus 2).
end define.
create variable named out set to call fib with 25.
`

const loopSumSource = `
create variable named i set to 0.
create variable named total set to 0.
repeat while i is less than 10000.
  total is now total plus i.
  i is now i plus 1.
end repeat.
`

const ruleEngineSource = `
define evaluate with amount and verified.
  create variable named risk set to 0.
  check if amount is greater than 1000.
    risk is now risk plus 40.
  end check.
  check if not verified.
    risk is now risk plus 35.
  end check.
  check if risk is at least 70.
    give back "BLOCK".
  end check.
  give back "APPROVE".
end define.
create variable named decision set to call evaluate with 2500 and false.
`

func BenchmarkFib25(b *testing.B) {
	opts := engo.Options{DisableIO: true}
	prog, err := engo.Compile(fibSource, opts)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := prog.Run(opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLoopSum10K(b *testing.B) {
	opts := engo.Options{DisableIO: true}
	prog, err := engo.Compile(loopSumSource, opts)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := prog.Run(opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRuleEngineSandboxed(b *testing.B) {
	opts := engo.DefaultSandboxOptions()
	prog, err := engo.Compile(ruleEngineSource, opts)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := prog.Run(opts); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompileAndRunColdStart(b *testing.B) {
	opts := engo.DefaultSandboxOptions()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := engo.Run(ruleEngineSource, opts); err != nil {
			b.Fatal(err)
		}
	}
}
