package gtfparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A line typed while the server has echo off (a password) is never kept:
// not in the keyboard history, not in /recall's input history, not in the
// /log -i input log, not echoed by %kecho. TF keeps it gagged and logs it;
// this is a deliberate security departure.
func TestEchoOffInputNeverRecorded(t *testing.T) {
	h, in := newKB(t)
	logf := filepath.Join(t.TempDir(), "input.log")
	in.ExecFull("/log -i " + logf)
	in.ExecFull("/set kecho=on")

	in.Input().Set("say before", -1)
	in.SubmitInput()

	in.SetLocalEcho("", false) // the server sent WILL ECHO
	in.Input().Set("hunter2", -1)
	in.SubmitInput()
	in.RecordInput("hunter2")
	in.RecordInputAttr("hunter2", "g")
	in.Input().Set("^before^after", -1) // a password that starts with ^ is sent as typed
	in.SubmitInput()
	in.SetLocalEcho("", true)

	in.Input().Set("say after", -1)
	in.SubmitInput()

	if got := strings.Join(in.InputHistory(), "|"); got != "say before|say after" {
		t.Fatalf("keyboard history kept a secret: %s", got)
	}
	for _, l := range in.HistoryLines(HistInput, "") {
		if strings.Contains(l, "hunter2") || strings.Contains(l, "before^") {
			t.Fatalf("input history kept a secret: %q", l)
		}
	}
	for _, l := range h.out {
		if strings.Contains(l, "hunter2") || strings.Contains(l, "^before^after") {
			t.Fatalf("%%kecho echoed a secret: %q", l)
		}
	}
	if strings.Join(h.sent, "|") != "say before|hunter2|^before^after|say after" {
		t.Fatalf("lines must still be sent as typed: %v", h.sent)
	}
	in.ExecFull("/log -i off")
	b, _ := os.ReadFile(logf)
	if strings.Contains(string(b), "hunter2") || strings.Contains(string(b), "^before") {
		t.Fatalf("input log kept a secret: %q", b)
	}
}
