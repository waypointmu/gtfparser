package gtfparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixHost struct{ lines []string }

func (h *fixHost) Echo(s string)         { h.lines = append(h.lines, s) }
func (h *fixHost) Send(_, _ string) bool { return true }
func (h *fixHost) Size() (int, int)      { return 123, 45 }
func (h *fixHost) out() string           { return strings.Join(h.lines, "\n") }

func TestStrayBreakDoesNotStopLaterLines(t *testing.T) {
	h := &fixHost{}
	in := New(h)
	in.Run("/break")
	in.Run("/echo after")
	if h.out() != "after" {
		t.Fatalf("got %q", h.out())
	}
}

func TestMaxOutput(t *testing.T) {
	h := &fixHost{}
	l := DefaultLimits()
	l.MaxOutput = 3
	in := New(h, WithLimits(l))
	in.Run("/test 1%; /while (1) /echo x%; /done")
	if len(h.lines) != 4 || !strings.Contains(h.lines[3], "output limit") {
		t.Fatalf("got %q", h.lines)
	}
	h.lines = nil
	in.Run("/echo next")
	if h.out() != "next" {
		t.Fatalf("after the limit: %q", h.lines)
	}
}

func TestMaxLoadDeep(t *testing.T) {
	h := &fixHost{}
	l := DefaultLimits()
	l.MaxLoadDeep = 3
	in := New(h, WithLimits(l))
	p := filepath.ToSlash(filepath.Join(t.TempDir(), "self.tf"))
	if err := os.WriteFile(p, []byte("/load "+p+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in.Run("/load " + p)
	if !strings.Contains(h.out(), "too many nested loads") {
		t.Fatalf("got %q", h.out())
	}
}

func TestDecodeAnsiKeepsUTF8(t *testing.T) {
	for _, s := range []string{"é", "Û", "日本"} {
		out, _ := AttrCtx{}.DecodeAnsi("\x1b[1m"+s, 0, EmulAnsiAttr, 0)
		if out.Text != s {
			t.Errorf("DecodeAnsi(%q) = %q", s, out.Text)
		}
	}
}

func TestEnvironmentValuesSurviveDefaults(t *testing.T) {
	t.Setenv("TERM", "xterm-test")
	t.Setenv("TZ", "UTC")
	h := &fixHost{}
	New(h).Run("/echo -- %TERM %TZ")
	if h.out() != "xterm-test UTC" {
		t.Fatalf("got %q", h.out())
	}
}

func TestCaptureKeepsHostCapabilities(t *testing.T) {
	h := &fixHost{}
	New(h).Run("/echo -- $[columns()] $(/test echo(columns()))")
	if h.out() != "123 123" {
		t.Fatalf("got %q", h.out())
	}
}

func TestSaveworldKeepsExtras(t *testing.T) {
	h := &fixHost{}
	in := New(h)
	in.Run(`/addworld -ggame -nNice -ocolor=red w example.org 23`)
	in.DefineWorld(WorldInfo{Name: "l", Host: "h", Port: "1", Link: "relay one"})
	p := filepath.ToSlash(filepath.Join(t.TempDir(), "worlds.tf"))
	in.Run("/saveworld " + p)
	again := New(&fixHost{})
	again.Run("/load " + p)
	w, _ := again.World("w")
	l, _ := again.World("l")
	if w.Opts["game_type"] != "game" || w.Opts["name"] != "Nice" || w.Opts["color"] != "red" || l.Link != "relay one" || l.Opts != nil && len(l.Opts) > 0 {
		t.Fatalf("w=%+v l=%+v", w, l)
	}
}
