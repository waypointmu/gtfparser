package gtfparser

import (
	"strings"
	"testing"
)

func varChangeInterp(t *testing.T, enable bool) (*tHost, *Interp) {
	t.Helper()
	h := &tHost{}
	in := New(h)
	if enable {
		if err := in.EnableHookEvents("VARCHANGE"); err != nil {
			t.Fatal(err)
		}
	}
	return h, in
}

// The hook gets the name and the new value, and a pattern after the event name is matched against
// "name value".
func TestVarChangeHookArgsAndPattern(t *testing.T) {
	h, in := varChangeInterp(t, true)
	in.Exec(`/def -h"VARCHANGE hp*" hpwatch = /echo %1:%2`)
	in.ExecFull("/set hp=5")
	in.ExecFull("/set hp=4")
	in.ExecFull("/set hpmax=9")
	in.ExecFull("/set mana=1") // no match
	want := []string{"hp:5", "hp:4", "hpmax:9"}
	if strings.Join(h.out, "|") != strings.Join(want, "|") {
		t.Fatalf("hook output %q, want %q", h.out, want)
	}
}

// A set to the value a variable has fires nothing; an unset fires with an empty value; one exact name
// is written with a trailing "*" for the value.
func TestVarChangeSameValueAndUnset(t *testing.T) {
	h, in := varChangeInterp(t, true)
	in.Exec(`/def -h"VARCHANGE x *" w = /echo [%1][%2]`)
	in.ExecFull("/set x=1")
	in.ExecFull("/set x=1")
	in.ExecFull("/unset x")
	in.ExecFull("/unset x") // already gone
	in.ExecFull("/set y=1") // a different name: the pattern does not match
	want := "[x][1]|[x][]"
	if got := strings.Join(h.out, "|"); got != want {
		t.Fatalf("output %q, want %q", got, want)
	}
}

// The event exists only when a client enables it.
func TestVarChangeOffUntilEnabled(t *testing.T) {
	h, in := varChangeInterp(t, false)
	in.Exec(`/def -hVARCHANGE w = /echo fired`)
	in.ExecFull("/set x=1")
	for _, l := range h.out {
		if l == "fired" {
			t.Fatalf("the hook ran though VARCHANGE was not enabled: %q", h.out)
		}
	}
}

// A hook that sets the variable it watches to a new value each time stops at a depth limit.
func TestVarChangeLoopGuard(t *testing.T) {
	h, in := varChangeInterp(t, true)
	in.Exec(`/def -h"VARCHANGE n *" bump = /set n=$[n+1]`)
	in.ExecFull("/set n=1")
	if got := in.Var("n"); got == "1" || got == "" {
		t.Fatalf("n = %q: the hook did not run", got)
	}
	warned := false
	for _, l := range h.out {
		if strings.Contains(l, "keeps changing") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("no loop warning in %q (n = %s)", h.out, in.Var("n"))
	}
}

// /hook is the same as /def -h.
func TestVarChangeHookShortcut(t *testing.T) {
	h, in := varChangeInterp(t, true)
	in.Exec(`/hook VARCHANGE = /echo changed %1`)
	in.ExecFull("/set z=1")
	if len(h.out) != 1 || h.out[0] != "changed z" {
		t.Fatalf("output %q", h.out)
	}
}

// WatchAllVars reports a user variable the client never named; without it only the special and the
// watched ones are reported.
func TestWatchAllVars(t *testing.T) {
	in := New(&tHost{})
	var seen []string
	in.OnVarChange(func(name, old, new string) { seen = append(seen, name+"="+new) })
	in.PollVars() // the starting point
	in.ExecFull("/set plainvar=1")
	in.PollVars()
	if len(seen) != 0 {
		t.Fatalf("an unwatched variable was reported without WatchAllVars: %v", seen)
	}
	in.WatchAllVars(true)
	in.PollVars() // takes the starting point for the variables it now covers
	in.ExecFull("/set loudvar=2")
	in.PollVars()
	if len(seen) != 1 || seen[0] != "loudvar=2" {
		// not the list itself: the interpreter's variables include the process environment
		t.Fatalf("with WatchAllVars saw %d changes, want only loudvar=2", len(seen))
	}
}

func TestSpecialVarInfo(t *testing.T) {
	if k, e, ok := SpecialVarInfo("wrap"); !ok || k != "enum" || len(e) != 2 || e[0] != "off" || e[1] != "on" {
		t.Errorf("wrap: %q %v %v", k, e, ok)
	}
	if k, _, ok := SpecialVarInfo("wrapsize"); !ok || k != "int" {
		t.Errorf("wrapsize: %q %v", k, ok)
	}
	if _, _, ok := SpecialVarInfo("not_special"); ok {
		t.Error("a user variable was reported special")
	}
}

func TestIsEnvVar(t *testing.T) {
	t.Setenv("GTF_TEST_SECRET", "x")
	in := New(&tHost{})
	if !in.IsEnvVar("GTF_TEST_SECRET") {
		t.Error("an imported environment variable was not marked")
	}
	in.ExecFull("/set plainvar=1")
	if in.IsEnvVar("plainvar") || in.IsEnvVar("wrap") {
		t.Error("a script or special variable was marked as environment")
	}
	if New(&tHost{}, WithoutEnvironment()).IsEnvVar("GTF_TEST_SECRET") {
		t.Error("WithoutEnvironment still marked an environment variable")
	}
}
