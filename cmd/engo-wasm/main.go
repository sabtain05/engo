//go:build js && wasm

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"
	"time"

	"github.com/sabtain05/engo/internal/format"
	"github.com/sabtain05/engo/internal/version"
	"github.com/sabtain05/engo/pkg/engo"
)

type runRequest struct {
	VFS            map[string]string `json:"vfs"`
	Stdin          any               `json:"stdin"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env"`
	Globals        map[string]any    `json:"globals"`
	MaxSteps       int64             `json:"maxSteps"`
	TimeoutMs      int64             `json:"timeoutMs"`
	MaxText        int               `json:"maxText"`
	MaxCollection  int               `json:"maxCollection"`
	MaxOutputBytes int               `json:"maxOutputBytes"`
	DisableIO      *bool             `json:"disableIO"`
	DOM            bool              `json:"dom"`
}

type runResponse struct {
	OK         bool              `json:"ok"`
	Output     string            `json:"output"`
	Error      string            `json:"error,omitempty"`
	ExitCode   int               `json:"exitCode"`
	DurationMs float64           `json:"durationMs"`
	VFS        map[string]string `json:"vfs,omitempty"`
	Globals    map[string]any    `json:"globals,omitempty"`
}

func parseRequest(args []js.Value) (string, runRequest, error) {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return "", runRequest{}, fmt.Errorf("expected Engo source string as first argument")
	}
	source := args[0].String()
	var req runRequest
	if len(args) >= 2 && args[1].Type() == js.TypeObject && !args[1].IsNull() && !args[1].IsUndefined() {
		raw := js.Global().Get("JSON").Call("stringify", args[1]).String()
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&req); err != nil {
			return "", req, fmt.Errorf("invalid options: %w", err)
		}
	}
	return source, req, nil
}

func buildOptions(req runRequest) (engo.Options, map[string]string) {
	opts := engo.DefaultSandboxOptions()
	if req.MaxSteps > 0 {
		opts.MaxSteps = req.MaxSteps
	}
	if req.TimeoutMs > 0 {
		opts.Timeout = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	if req.MaxText > 0 {
		opts.MaxTextLen = req.MaxText
	}
	if req.MaxCollection > 0 {
		opts.MaxCollectionSize = req.MaxCollection
	}
	if req.MaxOutputBytes > 0 {
		opts.MaxOutputBytes = req.MaxOutputBytes
	}
	if len(req.Args) > 0 {
		opts.Args = req.Args
	}
	if req.Stdin != nil {
		switch s := req.Stdin.(type) {
		case string:
			opts.Stdin = strings.NewReader(s)
		case []any:
			lines := make([]string, len(s))
			for i, item := range s {
				lines[i] = fmt.Sprint(item)
			}
			opts.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
		}
	}

	var vfs map[string]string
	if req.VFS != nil {
		vfs = make(map[string]string, len(req.VFS))
		for k, v := range req.VFS {
			vfs[k] = v
		}
		opts.VirtualFS = vfs
	}
	if req.Env != nil {
		opts.Env = req.Env
	}
	if req.DisableIO != nil {
		opts.DisableIO = *req.DisableIO
	} else if vfs != nil || req.Env != nil {
		// In browser/WASM playgrounds, virtual FS and virtual Env are isolated
		// in-memory maps, so enable them when supplied unless DisableIO is set.
		opts.DisableIO = false
	}
	if len(req.Globals) > 0 {
		opts.Globals = req.Globals
	}
	if req.DOM {
		opts.DOM = newBrowserDOM()
	}
	return opts, vfs
}

func toJSObject(v any) js.Value {
	raw, err := json.Marshal(v)
	if err != nil {
		return js.Global().Get("JSON").Call("parse", fmt.Sprintf(`{"ok":false,"error":%q}`, err.Error()))
	}
	return js.Global().Get("JSON").Call("parse", string(raw))
}

func jsRun(_ js.Value, args []js.Value) any {
	source, req, err := parseRequest(args)
	if err != nil {
		return toJSObject(runResponse{OK: false, Error: err.Error(), ExitCode: 1})
	}
	opts, vfs := buildOptions(req)
	res, runErr := engo.Run(source, opts)
	resp := runResponse{
		OK:         runErr == nil,
		Output:     res.Output,
		ExitCode:   res.ExitCode,
		DurationMs: float64(res.Duration.Microseconds()) / 1000.0,
		VFS:        vfs,
		Globals:    res.Globals,
	}
	if runErr != nil {
		resp.Error = runErr.Error()
	}
	return toJSObject(resp)
}

func jsCheck(_ js.Value, args []js.Value) any {
	source, req, err := parseRequest(args)
	if err != nil {
		return toJSObject(map[string]any{"ok": false, "error": err.Error()})
	}
	opts, _ := buildOptions(req)
	if err := engo.Check(source, opts); err != nil {
		return toJSObject(map[string]any{"ok": false, "error": err.Error()})
	}
	return toJSObject(map[string]any{"ok": true})
}

func jsMount(_ js.Value, args []js.Value) any {
	source, req, err := parseRequest(args)
	if err != nil {
		return toJSObject(map[string]any{"ok": false, "error": err.Error()})
	}
	opts, _ := buildOptions(req)
	opts.DOM = newBrowserDOM()
	app, mountErr := engo.Mount(source, opts)
	if mountErr != nil {
		return toJSObject(map[string]any{"ok": false, "error": mountErr.Error()})
	}
	ctrl := js.Global().Get("Object").New()
	ctrl.Set("ok", true)
	ctrl.Set("output", app.Output())
	ctrl.Set("globals", toJSObject(app.Globals()))
	var callFn js.Func
	var unmountFn js.Func
	callFn = js.FuncOf(func(_ js.Value, cArgs []js.Value) any {
		if len(cArgs) < 1 || cArgs[0].Type() != js.TypeString {
			return toJSObject(map[string]any{"ok": false, "error": "expected function name"})
		}
		goArgs := make([]any, len(cArgs)-1)
		for i := 1; i < len(cArgs); i++ {
			raw := js.Global().Get("JSON").Call("stringify", cArgs[i]).String()
			var v any
			_ = json.Unmarshal([]byte(raw), &v)
			goArgs[i-1] = v
		}
		val, cerr := app.Call(cArgs[0].String(), goArgs...)
		if cerr != nil {
			return toJSObject(map[string]any{"ok": false, "error": cerr.Error(), "output": app.Output()})
		}
		return toJSObject(map[string]any{"ok": true, "value": val, "output": app.Output(), "globals": app.Globals()})
	})
	unmountFn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		app.Close()
		callFn.Release()
		unmountFn.Release()
		return nil
	})
	ctrl.Set("call", callFn)
	ctrl.Set("unmount", unmountFn)
	return ctrl
}

func jsFormat(_ js.Value, args []js.Value) any {
	if len(args) < 1 || args[0].Type() != js.TypeString {
		return toJSObject(map[string]any{"ok": false, "error": "expected Engo source string"})
	}
	formatted := format.Source(args[0].String())
	return toJSObject(map[string]any{"ok": true, "formatted": formatted})
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("version", version.Version)
	api.Set("run", js.FuncOf(jsRun))
	api.Set("check", js.FuncOf(jsCheck))
	api.Set("format", js.FuncOf(jsFormat))
	api.Set("mount", js.FuncOf(jsMount))
	js.Global().Set("EngoWasm", api)

	// Notify any waiting browser/Node loader callback if registered.
	if cb := js.Global().Get("__engoWasmReady"); cb.Type() == js.TypeFunction {
		cb.Invoke(api)
	}

	select {}
}
