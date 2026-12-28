package gtfparser

import "testing"

func TestPastedAddressInAddworld(t *testing.T) {
	_, in := newIDInterp()
	for _, c := range []struct {
		line, host, port string
		ssl              bool
	}{
		{"/addworld a telnets://mud.example", "mud.example", "992", true},
		{"/addworld b telnet://mud.example:4000", "mud.example", "4000", false},
		{"/addworld c Alice secret https://mud.example/ws", "wss://mud.example/ws", "443", false},
		{"/addworld d mud.example 4201", "mud.example", "4201", false},
	} {
		in.Exec(c.line)
		name := c.line[len("/addworld ") : len("/addworld ")+1]
		w, ok := in.World(name)
		if !ok || w.Host != c.host || w.Port != c.port || w.SSL != c.ssl {
			t.Errorf("%s: %v %+v", c.line, ok, w)
		}
	}
}

// The client's /addworld (AddWorldCommand, the library macro's port) takes a pasted address too.
func TestPastedAddressInAddWorldCommand(t *testing.T) {
	_, in := newIDInterp()
	in.RegisterCommand("addworld", AddWorldCommand("addworld", ""))
	in.Exec("/addworld a telnets://mud.example")
	in.Exec("/addworld b Alice secret wss://mud.example/ws")
	if w, ok := in.World("a"); !ok || w.Host != "mud.example" || w.Port != "992" || !w.SSL {
		t.Errorf("a: %v %+v", ok, w)
	}
	if w, ok := in.World("b"); !ok || w.Host != "wss://mud.example/ws" || w.Port != "443" || w.Character != "Alice" {
		t.Errorf("b: %v %+v", ok, w)
	}
}
