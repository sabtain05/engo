package optimizer

import (
	"math"
	"testing"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
)

func parseAndOptimize(t *testing.T, src, source string) *ast.Program {
	t.Helper()
	p := parser.New(lexer.NewWithSource(src, source))
	prog := p.ParseProgram()
	if len(p.Errors) > 0 {
		t.Fatalf("unexpected parse errors: %v", p.Errors)
	}
	return New().Optimize(prog)
}

func TestOptimizeNilProgram(t *testing.T) {
	if got := New().Optimize(nil); got != nil {
		t.Fatalf("expected nil, got %#v", got)
	}
}

func TestFoldArithmeticAndPreserveSourceMetadata(t *testing.T) {
	prog := parseAndOptimize(t, "\nshow 2 plus 3 times 4.", "/tmp/math_mod.eng")
	show, ok := prog.Statements[0].(*ast.ShowStatement)
	if !ok {
		t.Fatalf("expected ShowStatement, got %T", prog.Statements[0])
	}
	lit, ok := show.Value.(*ast.IntegerLiteral)
	if !ok {
		t.Fatalf("expected folded IntegerLiteral, got %T", show.Value)
	}
	if lit.Value != 14 {
		t.Fatalf("expected 14, got %d", lit.Value)
	}
	if lit.Token.Line != 2 {
		t.Errorf("line = %d, want 2", lit.Token.Line)
	}
	if lit.Token.Source != "/tmp/math_mod.eng" {
		t.Errorf("source = %q, want %q", lit.Token.Source, "/tmp/math_mod.eng")
	}
	if lit.Token.Span.End <= lit.Token.Span.Start {
		t.Errorf("expected non-empty span, got %#v", lit.Token.Span)
	}
}

func TestFoldPrefixNegationAndLogicalNot(t *testing.T) {
	tests := []struct {
		src      string
		wantInt  *int64
		wantBool *bool
	}{
		{src: "show -42.", wantInt: ptrInt64(-42)},
		{src: "show not true.", wantBool: ptrBool(false)},
		{src: "show not false.", wantBool: ptrBool(true)},
		{src: "show not 0.", wantBool: ptrBool(true)},
		{src: "show not \"\".", wantBool: ptrBool(true)},
		{src: "show not nothing.", wantBool: ptrBool(true)},
		{src: "show not \"hi\".", wantBool: ptrBool(false)},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			prog := parseAndOptimize(t, tc.src, "mod.eng")
			show := prog.Statements[0].(*ast.ShowStatement)
			if tc.wantInt != nil {
				lit, ok := show.Value.(*ast.IntegerLiteral)
				if !ok || lit.Value != *tc.wantInt {
					t.Fatalf("got %#v, want integer %d", show.Value, *tc.wantInt)
				}
				if lit.Token.Line != 1 || lit.Token.Source != "mod.eng" {
					t.Errorf("lost token metadata: %#v", lit.Token)
				}
			}
			if tc.wantBool != nil {
				lit, ok := show.Value.(*ast.BooleanLiteral)
				if !ok || lit.Value != *tc.wantBool {
					t.Fatalf("got %#v, want bool %v", show.Value, *tc.wantBool)
				}
				if lit.Token.Line != 1 || lit.Token.Source != "mod.eng" {
					t.Errorf("lost token metadata: %#v", lit.Token)
				}
			}
		})
	}
}

func TestFoldBooleanAndComparisonLiterals(t *testing.T) {
	tests := []struct {
		src  string
		want bool
	}{
		{src: "show true and false.", want: false},
		{src: "show true or false.", want: true},
		{src: "show false or true.", want: true},
		{src: "show true equals true.", want: true},
		{src: "show \"abc\" equals \"abc\".", want: true},
		{src: "show \"abc\" is not equal to \"def\".", want: true},
		{src: "show nothing equals nothing.", want: true},
		{src: "show 2 equals 2.0.", want: true},
		{src: "show 3 is less than 5 and not false.", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.src, func(t *testing.T) {
			prog := parseAndOptimize(t, tc.src, "")
			show := prog.Statements[0].(*ast.ShowStatement)
			lit, ok := show.Value.(*ast.BooleanLiteral)
			if !ok {
				t.Fatalf("expected folded BooleanLiteral, got %T (%#v)", show.Value, show.Value)
			}
			if lit.Value != tc.want {
				t.Fatalf("got %v, want %v", lit.Value, tc.want)
			}
		})
	}
}

func TestDoesNotFoldRuntimeErrorsOrStringConcat(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{name: "divide by zero", src: "show 10 divided by 0."},
		{name: "modulo by zero", src: "show 10 modulo 0."},
		{name: "int64 overflow", src: "show 9223372036854775807 plus 1."},
		{name: "string concat left for VM max-text policy", src: "show \"hello\" plus \" world\"."},
		{name: "non-literal right operand in logical expression", src: "create variable named x set to 1.\nshow false and x."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog := parseAndOptimize(t, tc.src, "")
			stmt := prog.Statements[len(prog.Statements)-1].(*ast.ShowStatement)
			if _, ok := stmt.Value.(*ast.InfixExpression); !ok {
				t.Fatalf("expected expression to remain unfolded InfixExpression, got %T", stmt.Value)
			}
		})
	}

	// Negating MinInt64 overflows and must remain unfolded.
	prog := &ast.Program{
		Statements: []ast.Statement{
			&ast.ShowStatement{
				Value: &ast.PrefixExpression{
					Operator: "-",
					Right:    &ast.IntegerLiteral{Value: math.MinInt64},
				},
			},
		},
	}
	New().Optimize(prog)
	show := prog.Statements[0].(*ast.ShowStatement)
	if _, ok := show.Value.(*ast.PrefixExpression); !ok {
		t.Fatalf("expected MinInt64 negation to remain unfolded, got %T", show.Value)
	}
}

func TestFoldInsideNestedStructures(t *testing.T) {
	src := `define compute with x.
    create variable named nums set to [1 plus 2, 3 times 4].
    create variable named m set to {"k": 10 minus 4}.
    check if 2 is less than 5.
        give back nums[0 plus 1] plus m["k"] plus x.
    end check.
end define.`
	prog := parseAndOptimize(t, src, "")
	fn := prog.Statements[0].(*ast.FunctionDefinition)
	nums := fn.Body[0].(*ast.VarDeclarationNode).Value.(*ast.ListLiteral)
	if nums.Elements[0].(*ast.IntegerLiteral).Value != 3 || nums.Elements[1].(*ast.IntegerLiteral).Value != 12 {
		t.Fatalf("list elements not folded: %#v", nums.Elements)
	}
	m := fn.Body[1].(*ast.VarDeclarationNode).Value.(*ast.MapLiteral)
	if m.Values[0].(*ast.IntegerLiteral).Value != 6 {
		t.Fatalf("map value not folded: %#v", m.Values[0])
	}
	ifNode := fn.Body[2].(*ast.IfConditionNode)
	if !ifNode.Condition.(*ast.BooleanLiteral).Value {
		t.Fatalf("if condition not folded to true")
	}
}

func ptrInt64(v int64) *int64 { return &v }
func ptrBool(v bool) *bool    { return &v }
