package gtfparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type idHost struct {
	cleanHost
	sent []string
}

func (h *idHost) Send(w, s string) bool { h.sent = append(h.sent, w+"|"+s); return true }

func newIDInterp() (*idHost, *Interp) {
	h := &idHost{}
	in := New(h)
	return h, in
}

func TestWorldIDsOffByDefault(t *testing.T) {
	_, in := newIDInterp()
	in.PutWorld(WorldInfo{Name: "a", Host: "h", Port: "1"})
	if w, _ := in.World("a"); w.ID != "" {
		t.Fatalf("minted with ids off: %q", w.ID)
	}
	defs := in.WorldDefinitions()
	if len(defs) != 1 || strings.HasPrefix(defs[0], ";") {
		t.Fatalf("saveworld output changed: %v", defs)
	}
}

func TestWorldIDsMintKeepAndSave(t *testing.T) {
	_, in := newIDInterp()
	in.PutWorld(WorldInfo{Name: "a", Host: "h", Port: "1"})
	in.EnableWorldIDs(true) // existing worlds get ids
	w, _ := in.World("a")
	if !strings.HasPrefix(w.ID, "w_") || len(w.ID) != 14 {
		t.Fatalf("id %q", w.ID)
	}
	id := w.ID
	in.PutWorld(WorldInfo{Name: "A", Host: "h2", Port: "2"})
	in.DefineWorld(WorldInfo{Name: "a", Host: "h3"})
	in.RenameWorld("a", "b")
	if w, _ := in.World("b"); w.ID != id {
		t.Fatalf("id changed: %q vs %q", w.ID, id)
	}
	defs := in.WorldDefinitions()
	if len(defs) != 2 || defs[0] != ";;; -i"+id {
		t.Fatalf("defs %v", defs)
	}
	// state round trip keeps id, link, opts
	in.PutWorld(WorldInfo{Name: "b", Host: "h2", Port: "2", Link: "relay:1/xyz", Opts: map[string]string{"game_type": "mush"}})
	var sb strings.Builder
	if err := in.SaveState(&sb); err != nil {
		t.Fatal(err)
	}
	in2 := New(&idHost{})
	if err := in2.LoadState(strings.NewReader(sb.String())); err != nil {
		t.Fatal(err)
	}
	w2, _ := in2.World("b")
	if w2.ID != id || w2.Link != "relay:1/xyz" || w2.Opts["game_type"] != "mush" {
		t.Fatalf("after load: %+v", w2)
	}
	if ws := in.Worlds(); ws[0].ID == "" {
		t.Error("Worlds lacks id")
	}
}

func TestWorldIDSuppliedAndDuplicate(t *testing.T) {
	_, in := newIDInterp()
	if _, err := in.PutWorld(WorldInfo{Name: "a", Host: "h", Port: "1", ID: "w_given"}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.PutWorld(WorldInfo{Name: "b", Host: "h", Port: "1", ID: "w_given"}); err == nil {
		t.Error("duplicate id accepted by PutWorld")
	}
	if in.DefineWorld(WorldInfo{Name: "c", Host: "h", Port: "1", ID: "w_given"}) {
		t.Error("duplicate id accepted by DefineWorld")
	}
	if _, err := in.PutWorld(WorldInfo{Name: "a", Host: "h", Port: "1", ID: "w_other"}); err == nil {
		t.Error("id change accepted")
	}
	if _, ok := in.World("c"); ok {
		t.Error("refused world exists")
	}
}

func TestAddworldCommandAndMarkers(t *testing.T) {
	h, in := newIDInterp()
	in.ExecFull(`/addworld -Ttiny -x -s10.0.0.1 -iw_one -n"Pretty Name" -gmush -omotd=hi w1 bob secret host.example 4000 mf`)
	w, ok := in.World("w1")
	if !ok || w.Type != "tiny" || !w.SSL || w.SrcHost != "10.0.0.1" || w.Character != "bob" || w.Port != "4000" || w.MFile != "mf" ||
		w.ID != "w_one" || w.Opts["name"] != "Pretty Name" || w.Opts["game_type"] != "mush" || w.Opts["motd"] != "hi" {
		t.Fatalf("w1: %+v ok=%v out=%v", w, ok, h.out)
	}
	in.ExecFull(`/addworld -Zbogus w2 host2 23`)
	if _, ok := in.World("w2"); !ok {
		t.Error("unknown switch must not be fatal")
	}
	if !strings.Contains(strings.Join(h.out, "|"), "unknown switch -Zbogus") {
		t.Errorf("no warning: %v", h.out)
	}
	// with ids on, saveworld writes markers and a marker line before a world defines its id
	in.EnableWorldIDs(true)
	dir := t.TempDir()
	p := filepath.Join(dir, "worlds.tf")
	in.ExecFull("/saveworld " + p)
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), ";;; -iw_one\n/test addworld(\"w1\"") {
		t.Fatalf("file:\n%s", b)
	}
	in2 := New(&idHost{})
	in2.EnableWorldIDs(true)
	if err := in2.LoadFile(p); err != nil {
		t.Fatal(err)
	}
	if w, _ := in2.World("w1"); w.ID != "w_one" {
		t.Errorf("marker not read: %+v", w)
	}
	if w, _ := in2.World("w2"); w.ID == "w_one" || !strings.HasPrefix(w.ID, "w_") {
		t.Errorf("marker leaked to next world: %q", w.ID)
	}
}

func TestAllocTempWorld(t *testing.T) {
	h, in := newIDInterp()
	in.PutWorld(WorldInfo{Name: "trek", Host: "t.example", Port: "4000"})
	w, err := in.AllocTempWorld("T.example", "4000", "trek", false)
	if err != nil || w.Temp || w.Name != "trek" {
		t.Fatalf("saved world not reused: %+v %v", w, err)
	}
	h.ev = nil
	a, _ := in.AllocTempWorld("other", "1", "trek", false) // name taken, other address
	if !a.Temp || a.Name != "trek-2" {
		t.Fatalf("a: %+v", a)
	}
	if got := strings.Join(h.ev, ";"); got != "world add trek-2" {
		t.Errorf("events %s", got)
	}
	b, _ := in.AllocTempWorld("other", "1", "trek-2", false)
	if b.Name != "trek-2" {
		t.Errorf("temp not reused: %+v", b)
	}
	c, _ := in.AllocTempWorld("other", "1", "trek", false) // temp numbered reuse
	if c.Name != "trek-2" {
		t.Errorf("numbered temp not reused: %+v", c)
	}
	d, _ := in.AllocTempWorld("third", "1", "my game", true)
	if d.Name != "my-game" || !d.SSL || !d.Temp {
		t.Errorf("d: %+v", d)
	}
	e, _ := in.AllocTempWorld("fourth", "1", "", false)
	if e.Name != "(unnamed1)" {
		t.Errorf("e: %+v", e)
	}
	if _, err := in.AllocTempWorld("", "1", "x", false); err == nil {
		t.Error("blank host accepted")
	}
}

func TestWorldNoSend(t *testing.T) {
	h, in := newIDInterp()
	in.PutWorld(WorldInfo{Name: "Mirror", Host: "h", Port: "1"})
	in.SetWorld("mirror")
	in.SetWorldNoSend("MIRROR", true)
	if in.Send("mirror", "x") || in.ExecFull("/send -wmirror hello").Truth() {
		t.Error("send went through")
	}
	in.ExecFull("hello bare")
	in.ExecFull("/repeat -wmirror -n 1 1 /echo y")
	in.ExecFull("/def -t'z*' tz = zap")
	in.Process("zzz", true)
	for _, s := range h.sent {
		t.Errorf("sent %q", s)
	}
	if !strings.Contains(strings.Join(h.out, "|"), "view-only world") {
		t.Errorf("no warning: %v", h.out)
	}
	in.RenameWorld("Mirror", "M2")
	if !in.WorldNoSend("m2") || in.WorldNoSend("mirror") {
		t.Error("mark not moved by rename")
	}
	in.SetWorldNoSend("m2", false)
	if !in.Send("m2", "ok") || len(h.sent) != 1 {
		t.Errorf("send after clear: %v", h.sent)
	}
	in.SetWorldNoSend("m2", true)
	in.DeleteWorld("m2")
	if in.WorldNoSend("m2") {
		t.Error("mark survives delete")
	}
	// socket flag
	h.socks = []SocketInfo{{World: "viewer", NoSend: true}}
	if !in.WorldNoSend("viewer") {
		t.Error("SocketInfo.NoSend ignored")
	}
}

func TestSocketEventAndWorldIDInSockets(t *testing.T) {
	h, in := newIDInterp()
	in.EnableWorldIDs(true)
	in.PutWorld(WorldInfo{Name: "a", Host: "h", Port: "1"})
	w, _ := in.World("a")
	h.socks = []SocketInfo{{World: "a", State: SockConnected}}
	if s := in.WorldSockets(); s[0].WorldID != w.ID {
		t.Errorf("socket id %q want %q", s[0].WorldID, w.ID)
	}
	h.ev = nil
	in.SocketEvent("add", h.socks[0])
	if got := strings.Join(h.ev, ";"); got != "socket add a "+w.ID+" 4" {
		t.Errorf("event %q", got)
	}
}
