package gtfparser

import (
	"strings"
	"testing"
)

// While a world's automation is paused (another client controls its session), what a trigger, a
// timer or a hook sends is held back quietly; typed lines and their aliases still go out, and
// display effects (gag) still run.
func TestWorldAutomationPause(t *testing.T) {
	h, in := newIDInterp()
	in.PutWorld(WorldInfo{Name: "Game", Host: "h", Port: "1"})
	in.SetWorld("game")
	in.ExecFull("/def -t'ping*' trig = pong")
	in.ExecFull("/def -t'viaalias*' trig2 = /go")
	in.ExecFull("/def go = pang")
	in.ExecFull("/def -t'hushed*' -ag trig3 = quiet")
	in.ExecFull("/repeat -wgame -n 1 1 tick")
	in.ExecFull("/def -hSEND_NEVER hk = hooked")

	in.SetWorldAutomationPaused("GAME", true)
	if !in.WorldAutomationPaused("game") || !in.WorldAutomationPaused("game#2") || !in.WorldAutomationPaused("") {
		t.Fatal("not paused")
	}
	h.sent, h.out = nil, nil
	in.Process("ping 1", true)
	in.Process("viaalias 2", true)
	in.Process("hushed", true)
	in.stepProc(in.procs[0])
	if len(h.sent) != 0 {
		t.Errorf("automation sent while paused: %v", h.sent)
	}
	if got := in.AutomationSuppressed("game"); got != 4 {
		t.Errorf("suppressed %d, want 4 (trigger, trigger via alias, gagged trigger, timer)", got)
	}
	if strings.Contains(strings.Join(h.out, "|"), "not sent") {
		t.Errorf("a warning was printed: %v", h.out)
	}
	// typed input and aliases pass
	in.ExecFull("look")
	in.ExecFull("/go")
	in.ExecFull("/send -wgame direct")
	if strings.Join(h.sent, ",") != "|look,|pang,game|direct" {
		t.Errorf("typed lines: %v", h.sent)
	}
	// a rename carries the pause
	in.RenameWorld("Game", "G2")
	if !in.WorldAutomationPaused("g2") || in.WorldAutomationPaused("game") {
		t.Error("pause not moved by rename")
	}
	in.SetWorldAutomationPaused("g2", false)
	if in.WorldAutomationPaused("g2") || in.AutomationSuppressed("g2") != 0 {
		t.Error("still paused")
	}
	h.sent = nil
	in.Process("ping 3", true)
	if strings.Join(h.sent, ",") != "|pong" {
		t.Errorf("after resume: %v", h.sent)
	}
	// a deleted world drops the pause
	in.SetWorldAutomationPaused("g2", true)
	in.DeleteWorld("g2")
	if in.WorldAutomationPaused("g2") {
		t.Error("pause survives delete")
	}
}
