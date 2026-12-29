package gtfparser

import (
	"fmt"
	"testing"
)

type protoHost struct {
	fixHost
	sent []string
}

func (h *protoHost) SendGMCP(w, p, d string) error {
	h.sent = append(h.sent, fmt.Sprintf("gmcp|%s|%s|%s", w, p, d))
	return nil
}

func (h *protoHost) SendMSDP(w, n string, v any) error {
	h.sent = append(h.sent, fmt.Sprintf("msdp|%s|%s|%v", w, n, v))
	return nil
}

func TestProtocolFunctions(t *testing.T) {
	h := &protoHost{}
	in := New(h)
	in.Run(`/test gmcp('Core.Ping {"a":1}', 'w'), msdp("LIST={ a b }")`)
	want := `[gmcp|w|Core.Ping|{"a":1} msdp||LIST|[a b]]`
	if got := fmt.Sprint(h.sent); got != want {
		t.Fatalf("sent %s; out %q", got, h.lines)
	}
}

func TestProtocolFunctionsWithoutHost(t *testing.T) {
	h := &fixHost{}
	New(h).Run(`/echo -- $[gmcp("Core.Ping")]`)
	if len(h.lines) != 2 || h.lines[1] != "0" {
		t.Fatalf("got %q", h.lines)
	}
}
