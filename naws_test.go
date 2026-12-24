package gtfparser

import "testing"

// The width a game is told: %wrapsize when %wrap is on and %wrapsize is set, else the window's width.
// The default (%wrapsize 0) is the window's own width, so a client that never sets it sends what it
// always sent. /wrap N, /set wrapsize and /set wrap change it; a raw emulation ignores them.
func TestNAWSWidth(t *testing.T) {
	in := New(&tHost{})
	if got := in.NAWSWidth(120); got != 120 {
		t.Fatalf("default: %d, want 120", got)
	}
	in.ExecFull("/set wrapsize=70")
	if got := in.NAWSWidth(120); got != 70 {
		t.Fatalf("wrapsize 70: %d", got)
	}
	in.ExecFull("/set wrap=off")
	if got := in.NAWSWidth(120); got != 120 {
		t.Fatalf("wrap off: %d, want the window's 120", got)
	}
	in.ExecFull("/wrap 90") // sets wrapsize and turns wrap on
	if got := in.NAWSWidth(120); got != 90 {
		t.Fatalf("/wrap 90: %d", got)
	}
	in.ExecFull("/set emulation=raw")
	if got := in.NAWSWidth(120); got != 120 {
		t.Fatalf("raw emulation: %d, want 120", got)
	}
	in.ExecFull("/set emulation=ansi_attr")
	in.ExecFull("/set wrapsize=0")
	if got := in.NAWSWidth(120); got != 120 {
		t.Fatalf("wrapsize 0: %d", got)
	}
}

// A client re-sends the width when wrap or wrapsize changes: OnVarChange reports both.
func TestNAWSVarsReportChanges(t *testing.T) {
	in := New(&tHost{})
	var seen []string
	in.OnVarChange(func(name, old, val string) {
		if name == "wrap" || name == "wrapsize" {
			seen = append(seen, name+"="+val)
		}
	})
	in.PollVars()
	in.ExecFull("/wrap 80")
	in.PollVars()
	in.ExecFull("/set wrap=off")
	in.PollVars()
	want := "wrapsize=80 wrap=off"
	got := ""
	for i, s := range seen {
		if i > 0 {
			got += " "
		}
		got += s
	}
	if got != want {
		t.Fatalf("changes %q, want %q", got, want)
	}
}
