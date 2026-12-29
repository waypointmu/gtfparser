package gtfparser

import (
	"errors"
	"fmt"
	"strings"
)

// Debug hook: a debugger (WaypointMU's) watches statements run, macro calls
// and returns, inspects the running macros' scopes and can stop the running
// command chain. With no hook set the interpreter pays one nil check per
// statement and per macro call.

// DebugKind says what a DebugEvent reports.
type DebugKind int

const (
	DebugStmt   DebugKind = iota // a statement is about to run
	DebugCall                    // a user macro's body is about to run
	DebugReturn                  // a user macro's body has ended
)

// DebugAction is the hook's answer.
type DebugAction int

const (
	DebugContinue DebugAction = iota // go on
	// DebugAbort stops the running command chain up to the top-level command,
	// as Interrupt does, with the warning "... stopped by the debugger".
	DebugAbort
)

// DebugEvent is what the hook receives. It is only valid during the call.
type DebugEvent struct {
	Kind    DebugKind
	Macro   string // macro whose body is running ("" at top level and for unnamed triggers/hooks)
	MacroID int    // its number (0 if none)
	Stmt    string // DebugStmt: the statement as written (unexpanded); DebugCall: the macro's arguments
	Row     int    // index of the statement in SplitBody(macro body), or -1 if unknown
	Depth   int    // macro call depth
	Result  Value  // DebugReturn: the macro's result
	Cause   string // DebugCall: "command", "function", "trigger", "hook", "key", "timer" or "load" (best effort)
}

// DebugFrame describes one running macro (or the top level, the last frame),
// as DebugFrames reports it.
type DebugFrame struct {
	Macro    string
	Args     string
	Params   []string          // %1..%n
	Locals   map[string]string // /let variables of this frame
	Captures []string          // %P0.. visible here, if any
	Stmt     string            // statement running in this frame
	Row      int               // its row in SplitBody(macro body), or -1
}

type dbgEntry struct {
	name string
	id   int
	fr   *frame
	args string
	stmt string
	row  int
}

type dbgState struct {
	hook  func(ev *DebugEvent) DebugAction
	busy  bool       // the hook is running: no events (reentrancy guard)
	stack []dbgEntry // running user macro bodies, outermost first
	top   dbgEntry   // the top level
	cause string     // cause for the next Call (set by key bindings and timers)
	ev    DebugEvent // the event passed to the hook
}

// SetDebugHook installs fn to be called on every statement, macro call and
// macro return; nil removes it. fn runs on the interpreter's goroutine and
// must not run commands itself (use DebugEval and DebugExpand to inspect).
func (in *Interp) SetDebugHook(fn func(ev *DebugEvent) DebugAction) {
	if fn == nil {
		in.dbg = nil
		return
	}
	if in.dbg != nil {
		in.dbg.hook = fn
		return
	}
	in.dbg = &dbgState{hook: fn, top: dbgEntry{row: -1}}
}

// SplitBody flattens a macro body into the rows a debugger's source view
// shows, the statements the interpreter runs: one row per %;- (or %|-)
// separated statement, so /if (cond), /then, /elseif, /else, /endif, /while,
// /do and /done stand on rows of their own whenever the body separates them
// with %;. A branch or loop body written on the same statement as its
// keyword ("/if (x) /echo a") shares that keyword's row. Row in a
// DebugEvent indexes into this slice.
func SplitBody(body string) []string {
	parts := splitList(body)
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimLeft(strings.TrimPrefix(p, "\x00"), " \t\r\n")
	}
	return out
}

// rows maps c.stmts to rows of SplitBody: compileStmts inserts blank-line
// statements that belong to the row before them.
func (c *compiled) bodyRows() []int {
	if c.rows == nil {
		c.rows = make([]int, len(c.stmts))
		r := -1
		for i, s := range c.stmts {
			if s != blankStmt {
				r++
			}
			c.rows[i] = max(r, 0)
		}
	}
	return c.rows
}

func rowAt(rows []int, i int) int {
	if i < len(rows) {
		return rows[i]
	}
	return -1
}

// execBody runs a macro body; with a debug hook set, its statements carry
// their rows.
func (in *Interp) execBody(body string) Value {
	if in.dbg == nil {
		return in.execText(body)
	}
	c := in.split(body)
	if len(c.diags) > 0 {
		for _, d := range c.diags {
			in.warnEval("%s", d)
		}
		if c.failed {
			return in.leaf(Int(0))
		}
	}
	return in.execStmtsR(c.stmts, c.bodyRows())
}

func (d *dbgState) cur() *dbgEntry {
	if n := len(d.stack); n > 0 {
		return &d.stack[n-1]
	}
	return &d.top
}

// dbgStmt reports a statement about to run; true means stop.
func (in *Interp) dbgStmt(stmt string, row int) bool {
	d := in.dbg
	e := d.cur()
	e.stmt, e.row = stmt, row
	return in.dbgFire(d, DebugEvent{Kind: DebugStmt, Macro: e.name, MacroID: e.id, Stmt: stmt, Row: row, Depth: in.depth})
}

func (in *Interp) dbgFire(d *dbgState, ev DebugEvent) bool {
	d.ev = ev // one event, reused: the hook gets no copy of its own
	d.busy = true
	act := d.hook(&d.ev)
	d.busy = false
	if act == DebugAbort {
		in.warn("stopped by the debugger")
		in.ctl = ctlExit
		return true
	}
	return false
}

// dbgEnter records a user macro body starting in frame f and reports the
// call; true means stop (the body is not run, the return is still reported).
func (in *Interp) dbgEnter(d *dbgState, m *Macro, f *frame, args, cause string) bool {
	if cause == "" {
		switch {
		case d.cause != "":
			cause = d.cause
		case len(d.stack) == 0 && in.loadName != "":
			cause = "load"
		default:
			cause = "command"
		}
	}
	d.cause = ""
	d.stack = append(d.stack, dbgEntry{name: m.Name, id: m.ID, fr: f, args: args, row: -1})
	if d.busy {
		return false
	}
	return in.dbgFire(d, DebugEvent{Kind: DebugCall, Macro: m.Name, MacroID: m.ID, Stmt: args, Row: -1, Depth: in.depth, Cause: cause})
}

// dbgLeave reports the end of the innermost body dbgEnter recorded.
func (in *Interp) dbgLeave(d *dbgState, res Value) {
	n := len(d.stack)
	if n == 0 {
		return
	}
	e := d.stack[n-1]
	if !d.busy {
		in.dbgFire(d, DebugEvent{Kind: DebugReturn, Macro: e.name, MacroID: e.id, Stmt: e.args, Row: e.row, Depth: in.depth, Result: res})
	}
	d.stack = d.stack[:n-1]
}

// dbgSetCause sets the cause of the next macro call, if a hook is set.
func (in *Interp) dbgSetCause(c string) {
	if d := in.dbg; d != nil {
		d.cause = c
	}
}

// DebugFrames lists the running macros, innermost first, ending with the top
// level. It answers only while the debug hook runs (nil otherwise).
func (in *Interp) DebugFrames() []DebugFrame {
	d := in.dbg
	if d == nil || !d.busy {
		return nil
	}
	out := make([]DebugFrame, 0, len(d.stack)+1)
	for i := len(d.stack) - 1; i >= 0; i-- {
		out = append(out, d.stack[i].frame())
	}
	top := d.top
	top.fr = in.rootFrame()
	return append(out, top.frame())
}

func (e *dbgEntry) frame() DebugFrame {
	df := DebugFrame{Macro: e.name, Args: e.args, Stmt: e.stmt, Row: e.row}
	if f := e.fr; f != nil {
		df.Params = append([]string(nil), f.words...)
		if len(f.vars) > 0 {
			df.Locals = make(map[string]string, len(f.vars))
			for k, v := range f.vars {
				df.Locals[k] = v.String()
			}
		}
		for g := f; g != nil; g = g.parent {
			if g.regs != nil {
				df.Captures = append([]string(nil), g.regs...)
				break
			}
		}
	}
	return df
}

// dbgScope switches to frame n's scope while the hook runs and returns the
// function that restores the interpreter.
func (in *Interp) dbgScope(n int) (func(), error) {
	d := in.dbg
	if d == nil || !d.busy {
		return nil, errors.New("not inside the debug hook")
	}
	if n < 0 || n > len(d.stack) {
		return nil, fmt.Errorf("no frame %d", n)
	}
	var f *frame
	if n == len(d.stack) {
		f = in.rootFrame()
	} else {
		f = d.stack[len(d.stack)-1-n].fr
	}
	oldFr, oldCtl, oldRetv, oldUser, oldLast := in.fr, in.ctl, in.retv, in.userRes, in.lastRet
	oldSub, oldExp, oldCmd, oldBrk, oldInstr := in.subFail, in.noExp, in.curCmd, in.brk, in.instr
	oldAborted, oldFailed, oldFixed := in.aborted, in.macroFailed, in.fixedExpr
	in.fr, in.ctl, in.subFail, in.noExp = f, ctlNone, false, false
	in.fixedExpr = false
	return func() {
		in.fr, in.ctl, in.retv, in.userRes, in.lastRet = oldFr, oldCtl, oldRetv, oldUser, oldLast
		in.subFail, in.noExp, in.curCmd, in.brk, in.instr = oldSub, oldExp, oldCmd, oldBrk, oldInstr
		in.aborted, in.macroFailed, in.fixedExpr = oldAborted, oldFailed, oldFixed
	}, nil
}

// DebugEval evaluates a TF expression (what goes inside $[...]) in the scope
// of frame n of DebugFrames: its parameters and locals are visible. It works
// only while the debug hook runs; no events fire during it, and the
// interpreter's control state is restored afterwards (the expression's own
// effects, such as assignments, stay).
func (in *Interp) DebugEval(n int, expr string) (Value, error) {
	restore, err := in.dbgScope(n)
	if err != nil {
		return Value{}, err
	}
	defer restore()
	return in.evalExpr(expr)
}

// DebugExpand substitutes %-variables and %{...} in text in the scope of
// frame n, as a macro body would (for logpoint messages such as
// "hp=%{hp} arg=%1"). Like DebugEval it works only inside the hook.
func (in *Interp) DebugExpand(n int, text string) (string, error) {
	restore, err := in.dbgScope(n)
	if err != nil {
		return "", err
	}
	defer restore()
	s := in.expand(text)
	if in.subFail {
		return s, errors.New("bad substitution")
	}
	return s, nil
}
