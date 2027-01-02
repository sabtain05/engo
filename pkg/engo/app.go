package engo

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/sabtain05/engo/internal/object"
	"github.com/sabtain05/engo/internal/vm"
)

type App struct {
	mu      sync.Mutex
	machine *vm.VM
	buf     *bytes.Buffer
	dom     DOMBridge
	closed  bool
}

func Mount(source string, opts Options) (*App, error) {
	prog, err := Compile(source, opts)
	if err != nil {
		return nil, err
	}
	return prog.Mount(opts)
}

func (p *Program) Mount(opts Options) (*App, error) {
	if opts.DOM == nil {
		opts.DOM = NewMemoryDOM()
	}
	var buf bytes.Buffer
	var out io.Writer = &buf
	if opts.Stdout != nil {
		out = io.MultiWriter(&buf, opts.Stdout)
	}
	in := opts.Stdin
	if in == nil {
		in = strings.NewReader("")
	}
	machine := vm.New(p.bytecode)
	machine.In = in
	machine.Out = out
	machine.SetLimits(opts.toLimits())
	for name, val := range opts.Globals {
		obj, err := toObject(val)
		if err != nil {
			return nil, fmt.Errorf("engo: global %q: %w", name, err)
		}
		machine.SetGlobal(name, obj)
	}
	if len(opts.Funcs) > 0 {
		hostFuncs := make(map[string]vm.HostFunc, len(opts.Funcs))
		for name, fn := range opts.Funcs {
			fn := fn
			if fn == nil {
				continue
			}
			hostFuncs[name] = func(args ...object.Object) (object.Object, error) {
				goArgs := make([]any, len(args))
				for i, a := range args {
					goArgs[i] = fromObject(a)
				}
				ret, err := fn(goArgs...)
				if err != nil {
					return nil, err
				}
				return toObject(ret)
			}
		}
		machine.HostFuncs = hostFuncs
	}
	app := &App{
		machine: machine,
		buf:     &buf,
		dom:     opts.DOM,
	}
	opts.DOM.SetEventDispatcher(app.dispatchEvent)
	if err := machine.Run(); err != nil {
		app.Close()
		return nil, err
	}
	return app, nil
}

func (a *App) dispatchEvent(handlerName string, event map[string]any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return fmt.Errorf("engo: app is closed")
	}
	arity, ok := a.machine.FunctionArity(handlerName)
	if !ok {
		return fmt.Errorf("engo: event handler %q not found", handlerName)
	}
	if arity == 0 {
		_, err := a.machine.CallFunction(handlerName)
		return err
	}
	evObj, err := toObject(event)
	if err != nil {
		return err
	}
	_, err = a.machine.CallFunction(handlerName, evObj)
	return err
}

func (a *App) Call(name string, args ...any) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil, fmt.Errorf("engo: app is closed")
	}
	objArgs := make([]object.Object, len(args))
	for i, arg := range args {
		o, err := toObject(arg)
		if err != nil {
			return nil, err
		}
		objArgs[i] = o
	}
	ret, err := a.machine.CallFunction(name, objArgs...)
	if err != nil {
		return nil, err
	}
	return fromObject(ret), nil
}

func (a *App) Dispatch(elOrSelector, event string, payload map[string]any) error {
	mem, ok := a.dom.(*MemoryDOM)
	if !ok {
		return fmt.Errorf("engo: Dispatch requires MemoryDOM")
	}
	return mem.Dispatch(elOrSelector, event, payload)
}

func (a *App) Output() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.buf.String()
}

func (a *App) Globals() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	raw := a.machine.Globals()
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		out[k] = fromObject(v)
	}
	return out
}

func (a *App) DOM() DOMBridge { return a.dom }

func (a *App) HTML() string {
	if mem, ok := a.dom.(*MemoryDOM); ok {
		return mem.HTML()
	}
	return ""
}

func (a *App) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return
	}
	a.closed = true
	if a.dom != nil {
		a.dom.Close()
	}
}
