package gtfparser

import (
	"sort"
	"strings"
)

// CmdFunc implements a builtin command. args is the text after the command
// name (already substituted, unless the line was a top-level one).
type CmdFunc = cmdFunc

// FuncFunc implements a builtin function.
type FuncFunc = fn

// The package-level tables are the DEFAULTS. Each Interp copies them at New,
// so a client can add, override or disable commands and functions for one
// interpreter without touching any other.
var defaultCmds = map[string]cmdFunc{}
var defaultFuncs = map[string]fn{}

func (in *Interp) initRegistry() {
	in.cmds = make(map[string]cmdFunc, len(builtinCmds))
	for k, v := range builtinCmds {
		in.cmds[k] = v
	}
	in.funcs = make(map[string]fn, len(builtinFuncs))
	for k, v := range builtinFuncs {
		in.funcs[k] = v
	}
	in.disabled = map[string]bool{}
	in.placeholders = nil
	// every builtin real tf has but this package lacks fails loudly
	for _, n := range tfCommands {
		if _, ok := in.cmds[n]; !ok {
			name := n
			in.placeholders = append(in.placeholders, "/"+n)
			in.cmds[n] = func(in *Interp, args string) Value { return in.unsupported("/" + name) }
		}
	}
	for _, n := range tfFunctions {
		if _, ok := in.funcs[n]; !ok {
			name := n
			in.placeholders = append(in.placeholders, n+"()")
			in.funcs[n] = func(in *Interp, a []Value) (Value, error) {
				in.unsupported(name + "()")
				return Int(0), nil
			}
		}
	}
}

// RegisterCommand installs (or replaces) the builtin command /name.
func (in *Interp) RegisterCommand(name string, f CmdFunc) {
	name = strings.ToLower(name)
	in.cmds[name] = f
	delete(in.disabled, "/"+name)
}

// RegisterFunction installs (or replaces) the builtin function name().
func (in *Interp) RegisterFunction(name string, f FuncFunc) {
	in.funcs[name] = f
	delete(in.disabled, name+"()")
}

// DisableCommand makes /name fail with a "disabled" warning. User macros of
// the same name are unaffected; use it to keep scripts away from a feature.
func (in *Interp) DisableCommand(name string) {
	name = strings.ToLower(name)
	in.disabled["/"+name] = true
}

// DisableFunction makes name() fail with a "disabled" error.
func (in *Interp) DisableFunction(name string) { in.disabled[name+"()"] = true }

// Command returns the current implementation of /name, so an override can
// wrap the default.
func (in *Interp) Command(name string) (CmdFunc, bool) {
	f, ok := in.cmds[strings.ToLower(name)]
	return f, ok
}

// CommandNames returns the name (without the slash, lower case, sorted) of
// every builtin command this interpreter has: tf's, including the ones only
// stubbed out (Placeholders), and those the client added with RegisterCommand.
// A disabled command is still listed: /name exists and says it is disabled.
// Macros are not commands and are not listed.
func (in *Interp) CommandNames() []string {
	out := make([]string, 0, len(in.cmds))
	for n := range in.cmds {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Function returns the current implementation of name().
func (in *Interp) Function(name string) (FuncFunc, bool) {
	f, ok := in.funcs[name]
	return f, ok
}

// unsupported is what a command does when the host lacks the capability it
// needs: say so, and fail. Nothing in this package silently pretends to work.
func (in *Interp) unsupported(what string) Value {
	in.warn("%s: not supported by this client", what)
	return Int(0)
}

// Placeholders lists the builtins real tf has that this interpreter only stubs
// out ("/name" for commands, "name()" for functions): running one warns
// "not supported by this client". A name leaves the list when the package
// implements it. RegisterCommand/RegisterFunction do not change the list, so
// it describes the engine's own coverage, not a particular embedding.
func (in *Interp) Placeholders() []string {
	return append([]string(nil), in.placeholders...)
}

// TFCommands returns the name of every command builtin of real tf (without
// the slash), whether or not this package implements it.
func TFCommands() []string { return append([]string(nil), tfCommands...) }

// TFFunctions returns the name of every builtin function of real tf.
func TFFunctions() []string { return append([]string(nil), tfFunctions...) }
