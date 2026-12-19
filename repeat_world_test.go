package gtfparser

import (
	"testing"
	"time"
)

// worldHost records which world each send went to. An empty world means the
// current one, so it resolves that through the interpreter.
type worldHost struct {
	in   *Interp
	sent []string // "world|text"
}

func (h *worldHost) Echo(string) {}
func (h *worldHost) Send(w, s string) bool {
	if w == "" {
		w = h.in.CurrentWorld()
	}
	h.sent = append(h.sent, w+"|"+s)
	return true
}

// A /repeat -wWORLD runs its command with WORLD current, so a bare line (which
// sends to the current world) reaches WORLD, not whatever world is in front.
func TestRepeatWorldSendsToItsWorld(t *testing.T) {
	h := &worldHost{}
	in := New(h)
	h.in = in
	in.Now = func() time.Time { return time.Unix(1000, 0) }
	in.SetCurrentWorld("home")
	in.ExecFull("/repeat -wtrek -n 1 th b")
	in.RunDue()
	if len(h.sent) != 1 || h.sent[0] != "trek|th b" {
		t.Fatalf("sent %v, want [trek|th b]", h.sent)
	}
	if got := in.CurrentWorld(); got != "home" {
		t.Fatalf("current world after the timer = %q, want home", got)
	}
}

// Without -w a repeat still sends to the world in front.
func TestRepeatWithoutWorldSendsToCurrent(t *testing.T) {
	h := &worldHost{}
	in := New(h)
	h.in = in
	in.Now = func() time.Time { return time.Unix(1000, 0) }
	in.SetCurrentWorld("home")
	in.ExecFull("/repeat -n 1 th b")
	in.RunDue()
	if len(h.sent) != 1 || h.sent[0] != "home|th b" {
		t.Fatalf("sent %v, want [home|th b]", h.sent)
	}
}
