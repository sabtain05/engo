package eval

import (
	"bufio"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/sabtain05/engo/internal/ast"
	"github.com/sabtain05/engo/internal/object"
)

type Environment struct {
	mu        sync.RWMutex
	store     map[string]object.Object
	outer     *Environment
	In        io.Reader
	inReader  *bufio.Reader
	inSource  io.Reader
	Out       io.Writer
	functions map[string]*ast.FunctionDefinition
	callDepth int
}

func NewEnvironment() *Environment {
	return &Environment{store: make(map[string]object.Object)}
}

func NewEnclosedEnvironment(outer *Environment) *Environment {
	env := NewEnvironment()
	env.outer = outer
	env.Out = outer.Out
	env.In = outer.In
	return env
}

func (e *Environment) Root() *Environment {
	for e.outer != nil {
		e = e.outer
	}
	return e
}

func (e *Environment) Writer() io.Writer {
	if e.Out != nil {
		return e.Out
	}
	return os.Stdout
}

func (e *Environment) ReadLine() (string, error) {
	root := e.Root()
	src := root.In
	if src == nil {
		src = os.Stdin
	}
	if root.inReader == nil || root.inSource != src {
		root.inReader = bufio.NewReader(src)
		root.inSource = src
	}
	line, err := root.inReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (e *Environment) HasOwn(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.store[name]
	return ok
}

func (e *Environment) Get(name string) (object.Object, bool) {
	e.mu.RLock()
	obj, ok := e.store[name]
	e.mu.RUnlock()

	if !ok && e.outer != nil {
		return e.outer.Get(name)
	}
	return obj, ok
}

func (e *Environment) Set(name string, val object.Object) object.Object {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store[name] = val
	return val
}

func (e *Environment) Update(name string, val object.Object) bool {
	e.mu.Lock()
	_, ok := e.store[name]
	if ok {
		e.store[name] = val
		e.mu.Unlock()
		return true
	}
	e.mu.Unlock()

	if e.outer != nil {
		return e.outer.Update(name, val)
	}
	return false
}
