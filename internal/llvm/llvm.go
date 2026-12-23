package llvm

import (
	"fmt"
	"os"
	"strings"

	"github.com/sabtain05/engo/internal/ast"
)

type Generator struct {
	irBuilder     strings.Builder
	registerCount int
}

func NewGenerator() *Generator { return &Generator{} }

func (l *Generator) GenerateIR(program *ast.Program, filename string) error {
	l.irBuilder.WriteString("; ModuleID = 'EngoCompiler'\n")
	l.irBuilder.WriteString("source_filename = \"main.eng\"\n")
	l.irBuilder.WriteString("target triple = \"x86_64-pc-windows-msvc\"\n\n")
	l.irBuilder.WriteString("define dso_local i32 @main() {\n")
	l.irBuilder.WriteString("entry:\n")

	for _, stmt := range program.Statements {
		if stmt != nil {
			if err := l.generateStatement(stmt); err != nil {
				return err
			}
		}
	}

	l.irBuilder.WriteString("  ret i32 0\n")
	l.irBuilder.WriteString("}\n")

	return os.WriteFile(filename, []byte(l.irBuilder.String()), 0644)
}

func (l *Generator) generateStatement(stmt ast.Statement) error {
	switch node := stmt.(type) {
	case *ast.VarDeclarationNode:
		varName := node.Name
		l.irBuilder.WriteString(fmt.Sprintf("  %%%s = alloca i32, align 4\n", varName))

		if node.Value != nil {
			valRegister, err := l.generateExpression(node.Value)
			if err != nil {
				return err
			}
			l.irBuilder.WriteString(fmt.Sprintf("  store i32 %s, ptr %%%s, align 4\n", valRegister, varName))
		} else {
			l.irBuilder.WriteString(fmt.Sprintf("  store i32 0, ptr %%%s, align 4\n", varName))
		}
	default:
		return fmt.Errorf("the LLVM backend does not support %T yet", stmt)
	}
	return nil
}

func (l *Generator) generateExpression(expr ast.Expression) (string, error) {
	switch node := expr.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("%d", node.Value), nil

	case *ast.Identifier:
		l.registerCount++
		reg := fmt.Sprintf("%%t%d", l.registerCount)
		l.irBuilder.WriteString(fmt.Sprintf("  %s = load i32, ptr %%%s, align 4\n", reg, node.Value))
		return reg, nil

	case *ast.InfixExpression:
		leftReg, err := l.generateExpression(node.Left)
		if err != nil {
			return "", err
		}
		rightReg, err := l.generateExpression(node.Right)
		if err != nil {
			return "", err
		}

		l.registerCount++
		targetReg := fmt.Sprintf("%%t%d", l.registerCount)

		switch node.Operator {
		case "+":
			l.irBuilder.WriteString(fmt.Sprintf("  %s = add nsw i32 %s, %s\n", targetReg, leftReg, rightReg))
		case "-":
			l.irBuilder.WriteString(fmt.Sprintf("  %s = sub nsw i32 %s, %s\n", targetReg, leftReg, rightReg))
		case "*":
			l.irBuilder.WriteString(fmt.Sprintf("  %s = mul nsw i32 %s, %s\n", targetReg, leftReg, rightReg))
		case "/":
			l.irBuilder.WriteString(fmt.Sprintf("  %s = sdiv i32 %s, %s\n", targetReg, leftReg, rightReg))
		default:
			return "", fmt.Errorf("the LLVM backend does not support the operator %q yet", node.Operator)
		}
		return targetReg, nil
	}
	return "", fmt.Errorf("the LLVM backend does not support %T yet", expr)
}
