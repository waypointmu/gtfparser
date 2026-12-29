package gtfparser

// Regression tests for behaviour the help writers found wrong while
// documenting the client (each test names the tf behaviour it checks).

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// /repeat -P steps once per prompt, not once per line: clearing the prompt
// (what a client does for every complete line) is not a prompt (tf runs
// prompted processes only in handle_prompt). A process bound to a world with
// -w waits for that world's prompts.
func TestRepeatOnPromptOnly(t *testing.T) {
	h := &tHost{}
	in := New(h)
	in.Exec("/repeat -P 5 /echo step")
	in.Exec("/repeat -P -wother 5 /echo other")
	for i := 0; i < 3; i++ {
		in.SetPrompt("w", "") // a line arrived: the prompt is cleared
	}
	if len(h.out) != 0 {
		t.Fatalf("stepped on lines: %v", h.out)
	}
	in.SetPrompt("w", "HP> ")
	in.SetPrompt("w", "")
	in.SetPrompt("w", "HP> ")
	if got := len(h.out); got != 2 {
		t.Fatalf("want 2 steps for 2 prompts, got %v", h.out)
	}
	in.SetPrompt("other", "> ")
	if len(h.out) != 4 || h.out[3] != "other" {
		t.Fatalf("prompt from other: %v", h.out)
	}
}

// /let at top level lasts until the end of its command line, as in tf, where
// every line runs in a scope of its own: it never hides a global afterwards,
// so /unset removes what /set made.
func TestTopLevelLetEndsWithTheLine(t *testing.T) {
	h := &tHost{}
	in := New(h)
	in.ExecFull("/set foo=global")
	in.ExecFull("/let foo=local%; /echo in line: %foo")
	in.ExecFull("/echo after: %foo")
	in.ExecFull("/unset foo")
	in.ExecFull("/echo unset: [%foo]")
	want := []string{"in line: local", "after: global", "unset: []"}
	if strings.Join(noWarn(h.out), "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", h.out, want)
	}
}

func needShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
}

// /setenv exports the variable to the commands /sh runs (tf's command_set
// with exportflag); /set alone does not.
func TestSetenvReachesSh(t *testing.T) {
	needShell(t)
	h := &tHost{}
	in := New(h, WithoutEnvironment())
	in.ExecFull("/set GTF_HF_PLAIN=plain")
	in.ExecFull("/setenv GTF_HF_EXPORTED=exported")
	in.ExecFull(`/sh echo "[$$GTF_HF_PLAIN] [$$GTF_HF_EXPORTED]"`)
	if got := strings.Join(h.out, "|"); got != "[] [exported]" {
		t.Fatalf("got %q", got)
	}
}

// /sh returns the command's exit status (tf's shell_status), not 1 for success.
func TestShReturnsExitStatus(t *testing.T) {
	needShell(t)
	h := &tHost{}
	in := New(h)
	if v := in.ExecFull("/sh exit 3"); v.Int() != 3 {
		t.Fatalf("/sh exit 3 returned %v", v)
	}
	if v := in.ExecFull("/sh true"); v.Int() != 0 {
		t.Fatalf("/sh true returned %v", v)
	}
}

// /restrict takes a level by number as well as by name (tf's enum2int).
func TestRestrictByNumber(t *testing.T) {
	h := &tHost{}
	in := New(h)
	if v := in.ExecFull("/restrict 1"); v.Int() != 1 || in.Restriction() != RestrictShell {
		t.Fatalf("/restrict 1 returned %v, level %d", v, in.Restriction())
	}
	if v := in.ExecFull("/restrict 2"); v.Int() != 2 || in.Restriction() != RestrictFile {
		t.Fatalf("/restrict 2 returned %v, level %d", v, in.Restriction())
	}
	var warns []string
	in.Warn = func(s string) { warns = append(warns, s) }
	if v := in.ExecFull("/restrict 9"); v.Int() != 0 || len(warns) == 0 {
		t.Fatalf("/restrict 9 returned %v, warnings %q", v, warns)
	}
}

// /quote # sends the lines /recall would show (tf's P_QRECALL); a bad recall
// makes /quote fail.
func TestQuoteRecall(t *testing.T) {
	h := &tHost{}
	in := New(h)
	for _, l := range []string{"one", "two", "three"} {
		in.RecordLocalLine(l)
	}
	in.ExecFull("/quote -S -decho >#-l 2")
	if got := strings.Join(h.out, "|"); got != ">two|>three" {
		t.Fatalf("got %q", got)
	}
	in.Warn = func(string) {}
	if v := in.ExecFull("/quote -S -decho #-l nonsense"); v.Int() != 0 {
		t.Fatalf("bad recall: /quote returned %v", v)
	}
}

// tfread("i", var) reads the pipe a command runs at the right of (tf's tfin),
// which textutil's /head, /wc and /copyio rely on; it is the keyboard only
// outside a pipe.
func TestTfreadPipeHandle(t *testing.T) {
	h := &tHost{}
	in := New(h)
	f := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(f, []byte("a1\nb2\nc3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in.Exec(`/def -i rd = /let n=0%; /let l=%; /while (tfread("i", l) >= 0) /test ++n%; /echo [%l]%; /done%; /echo read %n`)
	in.Exec(`/def -i lines = /test h := tfopen({1}, "r")%; /while (tfread(h, l) >= 0) /echo %l%; /done%; /test tfclose(h)`)
	in.ExecFull("/lines " + f + " %| /rd")
	if got := strings.Join(noWarn(h.out), "|"); got != "[a1]|[b2]|[c3]|read 3" {
		t.Fatalf("got %q", got)
	}
	h.out = nil
	var warns []string
	in.Warn = func(s string) { warns = append(warns, s) }
	in.ExecFull(`/test tfread("i", x)`)
	if len(warns) == 0 || !strings.Contains(warns[0], "keyboard") {
		t.Fatalf("outside a pipe: warnings %q", warns)
	}
}

// %quiet on makes /connect quiet without -q (tf's quietflag).
func TestQuietVarMakesConnectQuiet(t *testing.T) {
	h := &stHost{connected: map[string]bool{}, visible: 1}
	in := New(h)
	in.ExecFull(`/test addworld("w", "", "host", "4000")`)
	in.ExecFull("/connect w")
	in.ExecFull("/set quiet=on")
	in.ExecFull("/connect w")
	if len(h.connOpts) != 2 || h.connOpts[0].Quiet || !h.connOpts[1].Quiet {
		t.Fatalf("connect options %+v", h.connOpts)
	}
}

// %qecho shows each line /quote sends, after %qprefix; %secho shows each line
// a script sends, after %sprefix (tf's do_quote and handle_send echoes).
func TestQechoSecho(t *testing.T) {
	h := &tHost{}
	in := New(h)
	in.ExecFull("/set qecho=on")
	in.ExecFull("/set qprefix=Q:")
	in.ExecFull("/quote -S -decho `/echo one")
	in.ExecFull("/set qecho=off")
	in.ExecFull("/set secho=on")
	in.ExecFull("/set sprefix=S:")
	in.ExecFull("/send hello")
	in.ExecFull("/test send(\"bye\")")
	if got := strings.Join(h.out, "|"); got != "Q:one|one|S:hello|S:bye" {
		t.Fatalf("got %q", got)
	}
	if got := strings.Join(h.sent, "|"); got != "hello|bye" {
		t.Fatalf("sent %q", got)
	}
	// a line sent while the server has echo off is a password: %secho does not show it
	in.SetLocalEcho("", false)
	h.out = nil
	in.ExecFull("/send hunter2")
	if len(h.out) != 0 || h.sent[len(h.sent)-1] != "hunter2" {
		t.Fatalf("echo off: shown %q, sent %q", h.out, h.sent)
	}
}

// %lpquote on makes every /quote and /repeat wait for prompts instead of
// their timers (tf's runall: promptable = lpquote || -P).
func TestLpquote(t *testing.T) {
	h := &tHost{}
	in := New(h)
	clock := time.Unix(1000, 0)
	in.Now = func() time.Time { return clock }
	in.ExecFull("/set lpquote=on")
	in.Exec("/repeat -1 3 /echo tick")
	clock = clock.Add(5 * time.Second)
	in.RunDue()
	if len(h.out) != 0 {
		t.Fatalf("ran on its timer: %v", h.out)
	}
	if _, ok := in.NextDue(); ok {
		t.Fatal("NextDue reports a prompt-driven process")
	}
	in.SetPrompt("w", "> ")
	if len(h.out) != 1 {
		t.Fatalf("prompt: %v", h.out)
	}
	in.ExecFull("/set lpquote=off")
	clock = clock.Add(5 * time.Second)
	in.RunDue()
	if len(h.out) < 2 {
		t.Fatalf("timer after lpquote off: %v", h.out)
	}
}

// noWarn drops the "% ..." messages (the SHADOW warning) from captured output.
func noWarn(out []string) []string {
	var r []string
	for _, l := range out {
		if !strings.HasPrefix(l, "% ") {
			r = append(r, l)
		}
	}
	return r
}

// CommandNames lists every builtin command, sorted, including the ones a
// client registers.
func TestCommandNames(t *testing.T) {
	in := New(&tHost{})
	in.RegisterCommand("Zzhelpfix", func(*Interp, string) Value { return Int(1) })
	names := in.CommandNames()
	if !sort.StringsAreSorted(names) || len(names) < 100 {
		t.Fatalf("%d names, sorted %v", len(names), sort.StringsAreSorted(names))
	}
	has := map[string]bool{}
	for _, n := range names {
		has[n] = true
	}
	for _, n := range []string{"def", "set", "setenv", "quote", "limit", "zzhelpfix"} {
		if !has[n] {
			t.Errorf("missing %s", n)
		}
	}
}
