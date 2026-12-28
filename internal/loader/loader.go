package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/lexer"
	"github.com/sabtain05/engo/internal/parser"
	"github.com/sabtain05/engo/internal/stdlib"
	"github.com/sabtain05/engo/internal/token"
)

type DefinitionSource struct {
	Path   string
	Source string
	Span   token.Span
}

type cachedSource struct {
	modTime int64
	size    int64
	source  string
}

type Resolver struct {
	policy stdlib.IOPolicy
	mu     sync.Mutex
	cache  map[string]cachedSource
}

func NewResolver(policy stdlib.IOPolicy) *Resolver {
	return &Resolver{
		policy: policy,
		cache:  make(map[string]cachedSource),
	}
}

func (r *Resolver) ResolveWithMetadata(program *ast.Program, baseDir string) (*ast.Program, map[string]DefinitionSource, error) {
	if program == nil {
		return nil, nil, nil
	}
	st := &loaderState{
		loading:     map[string]bool{},
		loaded:      map[string]bool{},
		policy:      r.policy,
		resolver:    r,
		nodeSources: map[ast.Statement]DefinitionSource{},
	}
	stmts, err := st.resolveStatements(program.Statements, baseDir)
	if err != nil {
		return nil, nil, err
	}
	definitions := make(map[string]DefinitionSource)
	for _, stmt := range stmts {
		if source, found := st.nodeSources[stmt]; found {
			switch def := stmt.(type) {
			case *ast.FunctionDefinition:
				definitions[def.Name] = source
			case *ast.VarDeclarationNode:
				definitions[def.Name] = source
			}
		}
	}
	return &ast.Program{Statements: stmts}, definitions, nil
}

type loaderState struct {
	loading     map[string]bool
	loaded      map[string]bool
	policy      stdlib.IOPolicy
	resolver    *Resolver
	nodeSources map[ast.Statement]DefinitionSource
}

func Resolve(program *ast.Program, baseDir string) (*ast.Program, error) {
	return ResolveWithPolicy(program, baseDir, stdlib.IOPolicy{})
}

func ResolveWithPolicy(program *ast.Program, baseDir string, policy stdlib.IOPolicy) (*ast.Program, error) {
	resolved, _, err := NewResolver(policy).ResolveWithMetadata(program, baseDir)
	if err != nil {
		return nil, err
	}
	return resolved, nil
}

func (st *loaderState) resolveStatements(stmts []ast.Statement, baseDir string) ([]ast.Statement, error) {
	out := make([]ast.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		u, ok := stmt.(*ast.UseStatement)
		if !ok {
			out = append(out, stmt)
			continue
		}
		if stdlib.IsStdlibModule(u.Path) {
			if u.Alias != "" {
				return nil, token.NewPositionError(u.Token, fmt.Sprintf("cannot alias built-in module '%s'", u.Path), nil)
			}
			continue
		}
		imported, err := st.loadFile(u, baseDir)
		if err != nil {
			return nil, err
		}
		out = append(out, imported...)
	}
	return out, nil
}

func (st *loaderState) loadFile(u *ast.UseStatement, baseDir string) ([]ast.Statement, error) {
	if st.policy.DisableIO {
		return nil, token.NewPositionError(u.Token, fmt.Sprintf("%v: cannot import file '%s' when file I/O is disabled", stdlib.ErrSecurityPolicy, u.Path), stdlib.ErrSecurityPolicy)
	}
	if st.policy.VirtualFS != nil {
		target := strings.ReplaceAll(u.Path, `\`, "/")
		if baseDir != "" && baseDir != "." && !strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(strings.ReplaceAll(baseDir, `\`, "/")+"/"+target, "./")
		}
		exists, err := st.policy.FileExists(target)
		if err != nil {
			return nil, token.NewPositionError(u.Token, err.Error(), err)
		}
		if !exists && !strings.HasSuffix(target, ".eng") {
			withExt := target + ".eng"
			if extExists, err2 := st.policy.FileExists(withExt); err2 == nil && extExists {
				target = withExt
			}
		}
		resolvedPath, err := st.policy.ResolvePath(target)
		if err != nil {
			return nil, token.NewPositionError(u.Token, err.Error(), err)
		}
		key := resolvedPath + "|" + u.Alias
		if st.loading[resolvedPath] {
			return nil, token.NewPositionError(u.Token, fmt.Sprintf("circular import detected for '%s'", u.Path), nil)
		}
		if st.loaded[key] {
			return nil, nil
		}
		src, err := st.policy.ReadFile(resolvedPath)
		if err != nil {
			return nil, token.NewPositionError(u.Token, fmt.Sprintf("could not load module '%s': %v", u.Path, err), err)
		}
		p := parser.New(lexer.NewWithSource(src, resolvedPath))
		modProg := p.ParseProgram()
		if len(p.Errors) > 0 {
			return nil, fmt.Errorf("syntax error in module '%s':\n  %s", u.Path, strings.Join(p.Errors, "\n  "))
		}
		st.recordSources(modProg.Statements, resolvedPath, src)
		st.loading[resolvedPath] = true
		nextBase := "."
		if slash := strings.LastIndex(resolvedPath, "/"); slash > 0 {
			nextBase = resolvedPath[:slash]
		}
		resolved, err := st.resolveStatements(modProg.Statements, nextBase)
		delete(st.loading, resolvedPath)
		if err != nil {
			return nil, err
		}
		st.loaded[key] = true
		if u.Alias != "" {
			return namespaceStatements(resolved, u.Alias), nil
		}
		return resolved, nil
	}
	target := u.Path
	if !filepath.IsAbs(target) {
		if baseDir == "" {
			baseDir = "."
		}
		target = filepath.Join(baseDir, target)
	}
	exists, err := st.policy.FileExists(target)
	if err != nil {
		return nil, token.NewPositionError(u.Token, err.Error(), err)
	}
	if !exists && !strings.HasSuffix(target, ".eng") {
		withExt := target + ".eng"
		if extExists, err2 := st.policy.FileExists(withExt); err2 == nil && extExists {
			target = withExt
		}
	}
	resolvedPath, err := st.policy.ResolvePath(target)
	if err != nil {
		return nil, token.NewPositionError(u.Token, err.Error(), err)
	}
	abs, err := filepath.Abs(resolvedPath)
	if err != nil {
		return nil, token.NewPositionError(u.Token, fmt.Sprintf("could not resolve module '%s': %s", u.Path, err), nil)
	}
	key := abs + "|" + u.Alias
	if st.loading[abs] {
		return nil, token.NewPositionError(u.Token, fmt.Sprintf("circular import detected for '%s'", u.Path), nil)
	}
	if st.loaded[key] {
		return nil, nil
	}

	src, err := st.resolver.readFile(abs)
	if err != nil {
		return nil, token.NewPositionError(u.Token, fmt.Sprintf("could not load module '%s': %v", u.Path, err), err)
	}

	p := parser.New(lexer.NewWithSource(src, abs))
	modProg := p.ParseProgram()
	if len(p.Errors) > 0 {
		if st.policy.AllowDir != "" {
			return nil, fmt.Errorf("syntax error in module '%s'", u.Path)
		}
		return nil, fmt.Errorf("syntax error in module '%s':\n  %s", u.Path, strings.Join(p.Errors, "\n  "))
	}
	st.recordSources(modProg.Statements, abs, src)

	st.loading[abs] = true
	resolved, err := st.resolveStatements(modProg.Statements, filepath.Dir(abs))
	delete(st.loading, abs)
	if err != nil {
		return nil, err
	}
	st.loaded[key] = true

	if u.Alias != "" {
		return namespaceStatements(resolved, u.Alias), nil
	}
	return resolved, nil
}

func (r *Resolver) readFile(path string) (string, error) {
	if r.policy.VirtualFS != nil {
		return r.policy.ReadFile(path)
	}
	info, statErr := os.Stat(path)
	if statErr == nil && !info.IsDir() {
		r.mu.Lock()
		cached, ok := r.cache[path]
		r.mu.Unlock()
		if ok && cached.modTime == info.ModTime().UnixNano() && cached.size == info.Size() {
			return cached.source, nil
		}
	}
	source, err := r.policy.ReadFile(path)
	if err != nil {
		return "", err
	}
	if statErr == nil && !info.IsDir() {
		r.mu.Lock()
		r.cache[path] = cachedSource{
			modTime: info.ModTime().UnixNano(),
			size:    info.Size(),
			source:  source,
		}
		r.mu.Unlock()
	}
	return source, nil
}

func (st *loaderState) recordSources(statements []ast.Statement, path, source string) {
	tokens := lexModuleTokens(source)
	for _, stmt := range statements {
		var name string
		var definitionToken token.Token
		switch def := stmt.(type) {
		case *ast.FunctionDefinition:
			name = def.Name
			definitionToken = def.Token
		case *ast.VarDeclarationNode:
			name = def.Name
			definitionToken = def.Token
		default:
			continue
		}
		for _, tok := range tokens {
			if tok.Span.Start < definitionToken.Span.End {
				continue
			}
			if tok.Line != definitionToken.Line {
				break
			}
			if tok.Type == token.IDENT && tok.Literal == name {
				st.nodeSources[stmt] = DefinitionSource{Path: path, Source: source, Span: tok.Span}
				break
			}
		}
	}
}

func lexModuleTokens(source string) []token.Token {
	l := lexer.New(source)
	var tokens []token.Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == token.EOF {
			return tokens
		}
	}
}

func namespaceStatements(stmts []ast.Statement, alias string) []ast.Statement {
	localFns := map[string]bool{}
	for _, s := range stmts {
		if def, ok := s.(*ast.FunctionDefinition); ok {
			localFns[def.Name] = true
		}
	}
	for _, s := range stmts {
		if def, ok := s.(*ast.FunctionDefinition); ok {
			def.Name = alias + "." + def.Name
			rewriteStmts(def.Body, localFns, alias)
		} else {
			rewriteStmt(s, localFns, alias)
		}
	}
	return stmts
}

func rewriteStmts(stmts []ast.Statement, localFns map[string]bool, alias string) {
	for _, s := range stmts {
		rewriteStmt(s, localFns, alias)
	}
}

func rewriteStmt(s ast.Statement, localFns map[string]bool, alias string) {
	switch n := s.(type) {
	case *ast.VarDeclarationNode:
		rewriteExpr(n.Value, localFns, alias)
	case *ast.AssignStatement:
		rewriteExpr(n.Value, localFns, alias)
	case *ast.IndexAssignStatement:
		rewriteExpr(n.Target, localFns, alias)
		rewriteExpr(n.Index, localFns, alias)
		rewriteExpr(n.Value, localFns, alias)
	case *ast.ShowStatement:
		rewriteExpr(n.Value, localFns, alias)
	case *ast.RaiseStatement:
		rewriteExpr(n.Value, localFns, alias)
	case *ast.ExpressionStatement:
		rewriteExpr(n.Expression, localFns, alias)
	case *ast.GiveBackStatement:
		rewriteExpr(n.Value, localFns, alias)
	case *ast.LoopBlockNode:
		rewriteExpr(n.Condition, localFns, alias)
		rewriteStmts(n.Body, localFns, alias)
	case *ast.ForEachStatement:
		rewriteExpr(n.Collection, localFns, alias)
		rewriteStmts(n.Body, localFns, alias)
	case *ast.TryStatement:
		rewriteStmts(n.Body, localFns, alias)
		rewriteStmts(n.Handler, localFns, alias)
	case *ast.IfConditionNode:
		rewriteExpr(n.Condition, localFns, alias)
		rewriteStmts(n.Consequent, localFns, alias)
		rewriteStmts(n.Alternative, localFns, alias)
	}
}

func rewriteExpr(e ast.Expression, localFns map[string]bool, alias string) {
	if e == nil {
		return
	}
	switch n := e.(type) {
	case *ast.CallExpression:
		if localFns[n.Name] {
			n.Name = alias + "." + n.Name
		}
		for _, a := range n.Arguments {
			rewriteExpr(a, localFns, alias)
		}
	case *ast.ListLiteral:
		for _, el := range n.Elements {
			rewriteExpr(el, localFns, alias)
		}
	case *ast.MapLiteral:
		for i := range n.Keys {
			rewriteExpr(n.Keys[i], localFns, alias)
			rewriteExpr(n.Values[i], localFns, alias)
		}
	case *ast.IndexExpression:
		rewriteExpr(n.Left, localFns, alias)
		rewriteExpr(n.Index, localFns, alias)
	case *ast.AskExpression:
		rewriteExpr(n.Prompt, localFns, alias)
	case *ast.PrefixExpression:
		rewriteExpr(n.Right, localFns, alias)
	case *ast.InfixExpression:
		rewriteExpr(n.Left, localFns, alias)
		rewriteExpr(n.Right, localFns, alias)
	}
}
