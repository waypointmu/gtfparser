package gtfparser

import (
	"strings"
	"testing"
)

type recallHost struct {
	tHost
	got []string
}

func (h *recallHost) EchoRecalled(prefix string, l HistLine) {
	h.got = append(h.got, prefix+"<"+l.Styled.(string)+">"+l.Text)
}

// A world with no record (a client's relay world) has a history of its own: /recall in it, with no
// option, reads that world's lines alone, not the global history; -g reads the global one.
func TestRecallXWorldHistory(t *testing.T) {
	h := &recallHost{}
	in := New(h)
	in.AddHistoryWorld("trek")
	in.AddHistoryWorld("other")
	in.RecordLocalLine("% client message")
	in.RecordWorldLineStyled("trek", "trek one", "", "S1")
	in.RecordWorldLineStyled("other", "other one", "", "S2")
	in.RecordWorldLineStyled("trek", "trek two", "", "S3")
	in.SetCurrentWorld("trek")

	in.Exec("/recall -q 10")
	if want := []string{"<S1>trek one", "<S3>trek two"}; strings.Join(h.got, "|") != strings.Join(want, "|") {
		t.Fatalf("recall in trek: %q (host out %q)", h.got, h.out)
	}
	if len(h.out) != 0 {
		t.Fatalf("a quiet recall wrote %q", h.out)
	}

	h.got, h.out = nil, nil
	in.Exec("/recall -wother -q 10")
	if strings.Join(h.got, "|") != "<S2>other one" {
		t.Fatalf("recall -wother: %q", h.got)
	}

	h.got, h.out = nil, nil
	in.Exec("/recall -g -q 10")
	if strings.Join(h.got, "|") != "<S1>trek one|<S2>other one|<S3>trek two" || strings.Join(h.out, "|") != "% client message" {
		t.Fatalf("recall -g: %q out %q", h.got, h.out)
	}

	// plain-text hosts, and a recall in a pipe, get the text
	h2 := &tHost{}
	in2 := New(h2)
	in2.AddHistoryWorld("trek")
	in2.RecordWorldLineStyled("trek", "trek one", "", "S1")
	in2.SetCurrentWorld("trek")
	in2.Exec("/recall -q 5")
	if strings.Join(h2.out, "|") != "trek one" {
		t.Fatalf("plain host: %q", h2.out)
	}
}

// SeedHistory puts restored lines before the held ones, keeps the capacity, and the line numbers count on.
func TestSeedHistory(t *testing.T) {
	in := New(&tHost{})
	in.AddHistoryWorld("trek")
	in.RecordWorldLine("trek", "live")
	if n := in.SeedHistory("trek", []HistLine{{Text: "old1"}, {Text: "old2"}}); n != 2 {
		t.Fatalf("seeded %d", n)
	}
	ls, first := in.History(HistWorld, "trek")
	if len(ls) != 3 || ls[0].Text != "old1" || ls[2].Text != "live" || first != 0 && first != 1 {
		t.Fatalf("%v first %d", ls, first)
	}
	if in.SeedHistory("nope", []HistLine{{Text: "x"}}) != 0 {
		t.Fatal("seeded a world with no history")
	}
}
