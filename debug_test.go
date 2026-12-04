package gtfparser

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// dbgRec installs a hook that records events as short strings.
type dbgRec struct {
	evs []string
	fn  func(ev *DebugEvent) DebugAction
}

func newDbg(t *testing.T) (*Interp, *tHost, *dbgRec) {
	t.Helper()
	h := &tHost{}
	in := New(h)
	in.Warn = func(s string) { h.out = append(h.out, "!"+s) }
	r := &dbgRec{}
	in.SetDebugHook(func(ev *DebugEvent) DebugAction {
		switch ev.Kind {
		case DebugStmt:
			r.evs = append(r.evs, fmt.Sprintf("S %s %d %s", ev.Macro, ev.Row, ev.Stmt))
		case DebugCall:
			r.evs = append(r.evs, fmt.Sprintf("C %s %s %s", ev.Macro, ev.Cause, ev.Stmt))
		case DebugReturn:
			r.evs = append(r.evs, fmt.Sprintf("R %s %s", ev.Macro, ev.Result.String()))
		}
		if r.fn != nil {
			return r.fn(ev)
		}
		return DebugContinue
	})
	return in, h, r
}

// rows keeps the rows of the statement events of macro m.
func (r *dbgRec) rows(m string) []string {
	var out []string
	for _, e := range r.evs {
		if strings.HasPrefix(e, "S "+m+" ") {
			out = append(out, strings.TrimPrefix(e, "S "+m+" "))
		}
	}
	return out
}

func TestSplitBody(t *testing.T) {
	got := SplitBody("/if (x) /echo a%; /elseif (y)%;/echo b %; /else /echo c%;  /endif%; /while (i) /x%; /done%| /y")
	want := []string{"/if (x) /echo a", "/elseif (y)", "/echo b", "/else /echo c", "/endif", "/while (i) /x", "/done", "/y"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestDebugPlainBody(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def p = /echo a%; /echo b%; /echo c")
	r.evs = nil
	in.Exec("/p x")
	want := []string{"S  -1 /p x", "C p command x", "S p 0 /echo a", "S p 1 /echo b", "S p 2 /echo c", "R p 1"}
	if !reflect.DeepEqual(r.evs, want) {
		t.Fatalf("got %q\nwant %q", r.evs, want)
	}
	if strings.Join(h.out, "|") != "a|b|c" {
		t.Fatalf("output %q", h.out)
	}
}

func TestDebugIfRows(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def q = /if ({1}==1) /echo one%; /elseif ({1}==2) /echo two%; /else /echo other%; /endif%; /echo end")
	for _, c := range []struct {
		arg  string
		want []string
	}{
		{"1", []string{"0 /if ({1}==1) /echo one", "0 /echo one", "4 /echo end"}},
		{"2", []string{"0 /if ({1}==1) /echo one", "1 /elseif ({1}==2) /echo two", "1 /echo two", "4 /echo end"}},
		{"3", []string{"0 /if ({1}==1) /echo one", "1 /elseif ({1}==2) /echo two", "2 /echo other", "4 /echo end"}},
	} {
		r.evs, h.out = nil, nil
		in.Exec("/q " + c.arg)
		if got := r.rows("q"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("/q %s: got %q\nwant %q", c.arg, got, c.want)
		}
	}
	// list-form condition, keywords on rows of their own
	in.Exec("/def l = /if /test {1}%; /then /echo y%; /else%; /echo n%; /endif")
	r.evs = nil
	in.Exec("/l 0")
	if got, want := r.rows("l"), []string{"0 /test {1}", "3 /echo n"}; !reflect.DeepEqual(got, want) {
		t.Errorf("/l: got %q\nwant %q", got, want)
	}
}

func TestDebugWhileRows(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def w = /let i=0%; /while (i<2) /let i=$[i+1]%; /echo %i%; /done%; /echo fin")
	r.evs = nil
	in.Exec("/w")
	var rows []string
	for _, e := range r.rows("w") {
		rows = append(rows, strings.Fields(e)[0])
	}
	if got, want := strings.Join(rows, ","), "0,1,1,2,1,1,2,1,4"; got != want {
		t.Fatalf("rows %s want %s (%q)", got, want, r.evs)
	}
	if strings.Join(h.out, "|") != "1|2|fin" {
		t.Fatalf("output %q", h.out)
	}
}

func TestDebugNestedIfInWhile(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def n = /let i=0%; /while (i<2) /let i=$[i+1]%; /if (i==2) /echo two%; /else /echo not%; /endif%; /done%; /echo end")
	r.evs = nil
	in.Exec("/n")
	var rows []string
	for _, e := range r.rows("n") {
		rows = append(rows, strings.Fields(e)[0])
	}
	// /let, while head, /let, /if head, /else body; again with the /then body; final head; /echo end
	if got, want := strings.Join(rows, ","), "0,1,1,2,3,1,1,2,2,1,6"; got != want {
		t.Fatalf("rows %s want %s (%q)", got, want, r.evs)
	}
	if strings.Join(h.out, "|") != "not|two|end" {
		t.Fatalf("output %q", h.out)
	}
	if b := SplitBody(in.macros["n"].Body); b[6] != "/echo end" || b[3] != "/else /echo not" {
		t.Fatalf("SplitBody %q", b)
	}
}

func TestDebugTrigger(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec(`/def -mregexp -t'^hp (\d+)' trg = /echo got%; /show %P1`)
	in.Exec("/def show = /echo hp=%1")
	r.evs = nil
	in.ProcessLine("hp 42")
	want := []string{"C trg trigger hp 42", "S trg 0 /echo got", "S trg 1 /show %P1", "C show command 42", "S show 0 /echo hp=%1", "R show 1", "R trg 1"}
	if !reflect.DeepEqual(r.evs, want) {
		t.Fatalf("got %q\nwant %q", r.evs, want)
	}
	if strings.Join(h.out, "|") != "got|hp=42" {
		t.Fatalf("output %q", h.out)
	}
	// captures are visible to the debugger
	var caps []string
	r.fn = func(ev *DebugEvent) DebugAction {
		if ev.Kind == DebugStmt && ev.Macro == "trg" && ev.Row == 1 {
			caps = in.DebugFrames()[0].Captures
		}
		return DebugContinue
	}
	in.ProcessLine("hp 7")
	if !reflect.DeepEqual(caps, []string{"hp 7", "7"}) {
		t.Fatalf("captures %q", caps)
	}
}

func TestDebugCausesAndBalance(t *testing.T) {
	in, _, r := newDbg(t)
	in.Exec("/def fact = /if ({1} <= 1) /return 1%; /else /return {1}*fact({1}-1)%; /endif")
	in.Exec("/def rec = /rec")
	in.Exec("/def ex = /echo a%; /exit%; /echo b")
	in.Exec("/def brk = /while (1) /break%; /done")
	r.evs = nil
	in.ExecFull("/echo $[fact(4)]")
	in.Exec("/rec")
	in.Exec("/ex")
	in.Exec("/brk")
	calls, rets := 0, 0
	for _, e := range r.evs {
		switch e[0] {
		case 'C':
			calls++
		case 'R':
			rets++
		}
	}
	if calls != rets || calls < 100 {
		t.Fatalf("calls %d returns %d", calls, rets)
	}
	if !contains(r.evs, "C fact function 4") || !contains(r.evs, "R fact 24") {
		t.Fatalf("fact events %q", r.evs[:8])
	}
	if d := in.dbg; len(d.stack) != 0 {
		t.Fatalf("stack left %d", len(d.stack))
	}

	// a /repeat timer
	in.Exec("/def tm = /echo tick")
	in.ExecFull("/repeat -n 1 /tm")
	r.evs = nil
	in.RunDue()
	if !contains(r.evs, "C tm timer ") {
		t.Fatalf("timer events %q", r.evs)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestDebugAbortEndlessWhile(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def inf = /while (1) /let x=1%; /done")
	in.Exec("/def outer = /inf%; /echo after")
	n := 0
	r.fn = func(ev *DebugEvent) DebugAction {
		if ev.Kind == DebugStmt {
			if n++; n == 1000 {
				return DebugAbort
			}
		}
		return DebugContinue
	}
	in.Exec("/outer")
	if n != 1000 {
		t.Fatalf("%d statement events after abort", n)
	}
	out := strings.Join(h.out, "|")
	if !strings.Contains(out, "stopped by the debugger") || strings.Contains(out, "after") {
		t.Fatalf("output %q", h.out)
	}
	if len(in.dbg.stack) != 0 {
		t.Fatalf("stack left %d", len(in.dbg.stack))
	}
	// the next command runs normally
	r.fn, h.out = nil, nil
	in.Exec("/echo ok")
	if strings.Join(h.out, "|") != "ok" {
		t.Fatalf("output %q", h.out)
	}
}

func TestDebugInspect(t *testing.T) {
	in, h, r := newDbg(t)
	in.Exec("/def helper = /echo helper ran%; /return 99")
	in.Exec("/def inner = /let loc=5%; /echo %1")
	in.Exec("/def outer = /let o=7%; /inner x y")
	var frames []DebugFrame
	var ev1, ev2 Value
	var ex string
	var err1, err2, err3 error
	nested := 0
	r.fn = func(ev *DebugEvent) DebugAction {
		if ev.Kind == DebugStmt && ev.Macro == "inner" && ev.Row == 1 {
			frames = in.DebugFrames()
			before := len(r.evs)
			ev1, err1 = in.DebugEval(0, "loc*2 + helper()")
			ev2, err2 = in.DebugEval(1, "o")
			ex, err3 = in.DebugExpand(0, "a=%1 l=%{loc} n=%#")
			nested = len(r.evs) - before
		}
		return DebugContinue
	}
	in.Exec("/outer")
	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatal(err1, err2, err3)
	}
	if ev1.Int() != 109 || ev2.Int() != 7 || ex != "a=x l=5 n=2" {
		t.Fatalf("eval %v %v expand %q", ev1, ev2, ex)
	}
	if nested != 0 {
		t.Fatalf("%d events fired inside the hook", nested)
	}
	if len(frames) != 3 || frames[0].Macro != "inner" || frames[1].Macro != "outer" || frames[2].Macro != "" {
		t.Fatalf("frames %+v", frames)
	}
	f := frames[0]
	if !reflect.DeepEqual(f.Params, []string{"x", "y"}) || f.Locals["loc"] != "5" || f.Stmt != "/echo %1" || f.Row != 1 || f.Args != "x y" {
		t.Fatalf("inner frame %+v", f)
	}
	if frames[1].Locals["o"] != "7" || frames[1].Row != 1 || frames[2].Stmt != "/outer" {
		t.Fatalf("outer frames %+v", frames[1:])
	}
	// the evaluation inside the hook did not disturb the run
	if strings.Join(h.out, "|") != "helper ran|x" {
		t.Fatalf("output %q", h.out)
	}
	if _, err := in.DebugEval(0, "1"); err == nil {
		t.Fatal("DebugEval outside the hook should fail")
	}
}

func TestDebugLoad(t *testing.T) {
	in, _, r := newDbg(t)
	in.Exec("/def p = /echo a")
	path := t.TempDir() + "/x.tf"
	if err := os.WriteFile(path, []byte("/set v=1\n/p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.evs = nil
	in.Exec("/load " + path)
	for _, w := range []string{"S  -1 /set v=1", "S  -1 /p", "C p load "} {
		if !contains(r.evs, w) {
			t.Fatalf("missing %q in %q", w, r.evs)
		}
	}
}

func TestDebugHookRemoved(t *testing.T) {
	in, _, r := newDbg(t)
	in.SetDebugHook(nil)
	in.Exec("/def p = /echo a")
	in.Exec("/p")
	if len(r.evs) != 0 || in.dbg != nil {
		t.Fatalf("events with no hook: %q", r.evs)
	}
}

const benchWhile = "/def bw = /let i=0%; /while (i<100000) /let i=$[i+1]%; /done"

func BenchmarkWhileNoHook(b *testing.B) {
	in := New(&tHost{})
	in.Exec(benchWhile)
	b.ResetTimer()
	for b.Loop() {
		in.Exec("/bw")
	}
}

func BenchmarkWhileHook(b *testing.B) {
	in := New(&tHost{})
	in.SetDebugHook(func(*DebugEvent) DebugAction { return DebugContinue })
	in.Exec(benchWhile)
	b.ResetTimer()
	for b.Loop() {
		in.Exec("/bw")
	}
}
