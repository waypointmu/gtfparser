package gtfparser

import (
	"strings"
	"testing"
	"time"
)

type cleanHost struct {
	worldEvents
	socks []SocketInfo
}

func (h *cleanHost) Sockets() []SocketInfo { return h.socks }

func cleanSetup(t *testing.T) (*cleanHost, *Interp) {
	t.Helper()
	h := &cleanHost{}
	in := New(h)
	in.Now = func() time.Time { return time.Unix(1000, 0) }
	if _, err := in.PutWorld(WorldInfo{Name: "Trek", Host: "h", Port: "1"}); err != nil {
		t.Fatal(err)
	}
	return h, in
}

func populate(in *Interp, w string) {
	in.ExecFull("/def -w" + w + " -t'ping*' wmac = /echo pong")
	in.ExecFull("/def -w" + w + " -h'CONNECT' whook = /echo hi")
	in.ExecFull("/repeat -w" + w + " -n 5 60 /echo tick")
	in.SetPrompt(w, "pr> ")
	in.SetLocalEcho(w, false)
	in.moreFor(w).Paused = true
}

func TestWorldRenameMovesPerWorldState(t *testing.T) {
	_, in := cleanSetup(t)
	populate(in, "Trek")
	if _, err := in.RenameWorld("trek", "Voyager"); err != nil {
		t.Fatal(err)
	}
	for _, m := range in.Macros() {
		if m.World != "" && m.World != "Voyager" {
			t.Errorf("macro %s still restricted to %q", m.Name, m.World)
		}
	}
	if len(in.procs) != 1 || in.procs[0].World != "Voyager" {
		t.Errorf("proc world not migrated: %+v", in.procs)
	}
	if in.PromptText("voyager") != "pr> " || in.PromptText("Trek") != "" {
		t.Error("prompt not migrated")
	}
	if in.LocalEcho("Voyager") || !in.LocalEcho("Trek") {
		t.Error("echoOff not migrated")
	}
	if !in.moreFor("VOYAGER").Paused {
		t.Error("more state not migrated")
	}
	// the world trigger still fires for the new name only
	in.SetWorld("Voyager")
	if r := in.Process("ping x", true); len(r.Ran) == 0 {
		t.Errorf("world trigger no longer fires after rename: %+v", r)
	}
	if p := in.VerifyWorlds(); len(p) != 0 {
		t.Errorf("verify after rename: %v", p)
	}
}

func TestWorldRenameKeepsCurrent(t *testing.T) {
	_, in := cleanSetup(t)
	in.SetCurrentWorld("Trek")
	in.RenameWorld("Trek", "Voyager")
	if in.CurrentWorld() != "Voyager" {
		t.Errorf("cur = %q", in.CurrentWorld())
	}
}

func TestWorldDeleteLeavesNothingAndNameReuseInheritsNothing(t *testing.T) {
	_, in := cleanSetup(t)
	populate(in, "Trek")
	if err := in.DeleteWorld("TREK"); err != nil {
		t.Fatal(err)
	}
	if p := in.VerifyWorlds(); len(p) != 0 {
		t.Fatalf("lingering state: %v", p)
	}
	ts := in.ts()
	if len(ts.echoOff)+len(ts.more)+len(ts.prompts) != 0 {
		t.Errorf("terminal state lingers: %v %v %v", ts.echoOff, ts.more, ts.prompts)
	}
	in.PutWorld(WorldInfo{Name: "trek", Host: "h", Port: "1"})
	in.SetWorld("trek")
	if r := in.Process("ping x", true); len(r.Ran) != 0 {
		t.Error("reused name inherited a trigger")
	}
	if in.PromptText("trek") != "" || !in.LocalEcho("trek") || len(in.procs) != 0 {
		t.Error("reused name inherited state")
	}
}

func TestWorldCaseFolding(t *testing.T) {
	_, in := cleanSetup(t)
	in.SetPrompt("Trek", "a")
	in.SetPrompt("trek", "b")
	in.SetLocalEcho("TREK", false)
	in.SetLocalEcho("trek", true)
	if in.PromptText("TREK") != "b" || len(in.ts().prompts) != 1 {
		t.Errorf("prompts split: %v", in.ts().prompts)
	}
	if !in.LocalEcho("Trek") || len(in.ts().echoOff) != 0 {
		t.Error("echoOff split")
	}
	in.moreFor("Trek").Paused = true
	if !in.moreFor("trek").Paused {
		t.Error("more split")
	}
}

func TestTempWorldEvents(t *testing.T) {
	h, in := cleanSetup(t)
	h.ev = nil
	w := in.newWorld("", "", "x", "2", "", "", "", "", "", true)
	if w == nil || !w.Temp {
		t.Fatal("no temp world")
	}
	in.WorldClosed(w.Name)
	got := strings.Join(h.ev, ";")
	if got != "world add (unnamed1);world remove (unnamed1)" {
		t.Errorf("temp events: %s", got)
	}
	w = in.newWorld("", "", "x", "2", "", "", "", "", "", true)
	h.ev = nil
	in.RenameWorld(w.Name, "kept")
	if got := strings.Join(h.ev, ";"); got != "renameworld (unnamed2) kept;worldpromote (unnamed2) kept" {
		t.Errorf("promote events: %s", got)
	}
	h.ev = nil
	in.RenameWorld("kept", "kept2")
	if strings.Contains(strings.Join(h.ev, ";"), "worldpromote") {
		t.Error("non-temp rename must not promote")
	}
}

func TestVerifyWorlds(t *testing.T) {
	h, in := cleanSetup(t)
	if p := in.VerifyWorlds(); len(p) != 0 {
		t.Fatalf("clean: %v", p)
	}
	h.socks = []SocketInfo{{World: "ghost"}, {World: "trek"}}
	in.ExecFull("/def -wgone -t'x' m1 = /echo")
	in.ExecFull("/repeat -wgone2 -n 1 60 /echo")
	in.SetPrompt("nowhere", "p")
	in.SetLocalEcho("nowhere2", false)
	in.moreFor("nowhere3")
	p := strings.Join(in.VerifyWorlds(), "\n")
	for _, want := range []string{`socket for world "ghost"`, `world "gone"`, `world "gone2"`, `trigger list for missing world "gone"`,
		`prompt state for missing world "nowhere"`, `echo state for missing world "nowhere2"`, `more state for missing world "nowhere3"`} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q in:\n%s", want, p)
		}
	}
	if strings.Contains(p, `"trek"`) || strings.Contains(p, `"Trek"`) {
		t.Errorf("known world reported: %s", p)
	}
}

func TestWorldDeleteKillsWorldMacros(t *testing.T) {
	_, in := cleanSetup(t)
	populate(in, "Trek")
	in.DeleteWorld("Trek")
	for _, m := range in.Macros() {
		if m.World != "" {
			t.Errorf("macro %s survives with world %q", m.Name, m.World)
		}
	}
}
