package gtfparser

import (
	"strings"
	"testing"
)

// Typed is true only in a macro the typed line called directly: a script calling the same macro
// (another macro, a trigger, a key binding, Exec as /quote -x and clients use, $(...)) sees false.
func TestTyped(t *testing.T) {
	h, in := newKB(t)
	in.RegisterFunction("typedp", func(in *Interp, _ []Value) (Value, error) {
		if in.Typed() {
			return Int(1), nil
		}
		return Int(0), nil
	})
	in.Exec("/def -i probe = /echo probe=$[typedp()]")
	in.Exec("/def outer = /probe")
	in.Exec("/def -t'ping' trig = /probe")
	in.Exec("/def -b'^A' key = /probe")
	in.Exec("/def capt = /echo captured=$(/probe)")

	typed := func(line string) {
		t.Helper()
		in.Input().Set(line, -1)
		in.SubmitInput()
	}
	last := func() string {
		t.Helper()
		for i := len(h.out) - 1; i >= 0; i-- {
			if strings.Contains(h.out[i], "probe=") {
				return h.out[i]
			}
		}
		return ""
	}
	check := func(what, want string) {
		t.Helper()
		if got := last(); got != want {
			t.Errorf("%s: %q, want %q (output %q)", what, got, want, h.out)
		}
		h.out = nil
	}

	typed("/probe")
	check("typed /probe", "probe=1")
	typed("/probe with args")
	check("typed /probe with arguments", "probe=1")
	typed("/outer")
	check("a macro the typed line called calls /probe", "probe=0")
	in.Exec("/probe")
	check("Exec /probe (a client's own command)", "probe=0")
	in.FakeRecv("", "ping", false)
	check("a trigger", "probe=0")
	in.KeyPressed("\x01")
	check("a key binding", "probe=0")
	typed("/capt")
	check("$(...)", "captured=probe=0")
	typed("/set sub=full")
	typed("/echo x $(/probe)")
	check("$(...) on a typed line", "x probe=0")
	typed("/set sub=off")

	// the flag does not leak to later calls
	typed("/probe")
	h.out = nil
	in.Exec("/probe")
	check("Exec after a typed line", "probe=0")
}
