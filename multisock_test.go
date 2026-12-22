package gtfparser

import (
	"strings"
	"testing"
	"time"
)

// msHost reports sockets itself and records what the engine asks of it.
type msHost struct {
	worldEvents
	socks   []SocketInfo
	fg, cur string // socket ids
	calls   []string
	ctl     map[string][3]string // world spec -> id, mine ("1"/""), ok
}

func (h *msHost) Sockets() []SocketInfo { return append([]SocketInfo(nil), h.socks...) }
func (h *msHost) Connect(w string) error {
	h.calls = append(h.calls, "connect "+w)
	return nil
}
func (h *msHost) Disconnect(w string) error {
	h.calls = append(h.calls, "dc "+w)
	return nil
}
func (h *msHost) Foreground(w string) error {
	h.calls = append(h.calls, "fg "+w)
	return nil
}
func (h *msHost) ForegroundWorld() string {
	for _, s := range h.socks {
		if s.ID == h.fg {
			return s.World
		}
	}
	return ""
}
func (h *msHost) Connected(w string) bool { return false }

type msIDHost struct{ *msHost }

func (h msIDHost) DisconnectSocket(id string) error {
	h.calls = append(h.calls, "dcsock "+id)
	return nil
}
func (h msIDHost) ForegroundSocket(id string, q bool) error {
	h.calls = append(h.calls, "fgsock "+id)
	return nil
}
func (h msIDHost) ForegroundSocketID() string { return h.fg }
func (h msIDHost) CurrentSocketID() string    { return h.cur }
func (h msIDHost) ConnectAnother(w string, o ConnectOptions) error {
	h.calls = append(h.calls, "another "+w)
	return nil
}
func (h msIDHost) Controller(w string) (string, bool, bool) {
	c, ok := h.ctl[w]
	return c[0], c[1] == "1", ok
}

// the engine holds the host in an interface: the methods above must be on the value it gets.
func msSetup(t *testing.T) (*msHost, *Interp, *[]string) {
	t.Helper()
	h := &msHost{ctl: map[string][3]string{}}
	in := New(msIDHost{h})
	var warns []string
	in.Warn = func(s string) { warns = append(warns, s) }
	in.Now = func() time.Time { return time.Unix(1000, 0) }
	if _, err := in.PutWorld(WorldInfo{Name: "Trek", Host: "h.example", Port: "1"}); err != nil {
		t.Fatal(err)
	}
	in.PutWorld(WorldInfo{Name: "Cave", Host: "c.example", Port: "2"})
	now := time.Unix(990, 0)
	h.socks = []SocketInfo{
		{World: "Trek", ID: "s1", Ordinal: 1, State: SockConnected, Host: "h.example", Port: "1", LastRecv: now, LastSend: now},
		{World: "Cave", ID: "s3", Ordinal: 1, State: SockConnected, Host: "c.example", Port: "2", LastRecv: now},
		{World: "Trek", ID: "s2", Ordinal: 2, State: SockConnected, Host: "h2.example", Port: "9", Login: true, Active: true, NewLines: 7, LastRecv: time.Unix(900, 0)},
	}
	h.fg, h.cur = "s1", ""
	return h, in, &warns
}

func capture(in *Interp, cmd string) []string {
	h := in.Host.(msIDHost)
	h.out = nil
	in.ExecFull(cmd)
	return h.out
}

func TestSocketsListLabelsAndSpecs(t *testing.T) {
	_, in, _ := msSetup(t)
	out := strings.Join(capture(in, "/listsockets"), "\n")
	if !strings.Contains(out, "Trek (2)") || strings.Count(out, "Trek") != 2 {
		t.Fatalf("listing:\n%s", out)
	}
	if got := capture(in, "/listsockets -s"); strings.Join(got, ",") != "Trek,Cave,Trek#2" {
		t.Fatalf("short listing %v", got)
	}
	in.Host.(msIDHost).socks[2].Label = "Trek alt"
	if out := strings.Join(capture(in, "/listsockets"), "\n"); !strings.Contains(out, "Trek alt") {
		t.Fatalf("host label not shown:\n%s", out)
	}
}

// one socket per world: the listing is what it was without ids, ordinals or labels.
func TestSocketsDefaultOutputUnchanged(t *testing.T) {
	list := func(withIDs bool) string {
		h := &msHost{}
		in := New(msIDHost{h})
		in.Now = func() time.Time { return time.Unix(1000, 0) }
		in.PutWorld(WorldInfo{Name: "Trek", Host: "h", Port: "1"})
		s := SocketInfo{World: "Trek", State: SockConnected, Host: "h", Port: "1", LastRecv: time.Unix(990, 0)}
		if withIDs {
			s.ID, s.Ordinal = "x", 1
		}
		h.socks = []SocketInfo{s}
		h.fg = "x"
		if !withIDs {
			h.fg = ""
		}
		return strings.Join(capture(in, "/listsockets"), "\n")
	}
	if a, b := list(false), list(true); a != b || !strings.Contains(a, "Trek") {
		t.Fatalf("output differs:\n%s\n--\n%s", a, b)
	}
}

func TestSocketsAddressing(t *testing.T) {
	h, in, w := msSetup(t)
	ev := func(e string) string { return evs(in, e) }
	for e, want := range map[string]string{
		`is_connected("Trek")`:          "1",
		`is_connected("Trek#2")`:        "1",
		`is_connected("Trek#3")`:        "0",
		`is_open("trek (2)")`:           "1",
		`nactive("Trek")`:               "0",
		`nactive("Trek#2")`:             "7",
		`nactive()`:                     "1",
		`world_info("Trek#2", "host")`:  "h.example",
		`world_info("Trek#2", "login")`: "1",
		`world_info("Trek", "login")`:   "0",
		`world_info("Trek#2", "name")`:  "Trek",
		`fg_world()`:                    "Trek",
	} {
		if got := ev(e); got != want {
			t.Errorf("%s = %q, want %q", e, got, want)
		}
	}
	// idle: the second socket received text longer ago
	if a, b := ev(`idle("Trek")`), ev(`idle("Trek#2")`); a == b {
		t.Errorf("idle of both sockets equal: %s", a)
	}
	h.fg = "s2"
	if got := ev("fg_world()"); got != "Trek#2" {
		t.Errorf("fg_world with socket 2 in front = %q", got)
	}
	// the current socket is the host's when it belongs to the current world
	in.SetCurrentWorld("Trek")
	h.cur = "s2"
	if ev("nactive()") != "1" || ev(`is_connected()`) != "1" || ev(`idle()`) == "" {
		t.Error("current-socket defaults")
	}
	h.cur = ""
	_ = w
}

func TestSocketsFgDc(t *testing.T) {
	h, in, w := msSetup(t)
	in.SetCurrentWorld("Trek")
	check := func(cmd, want string) {
		t.Helper()
		h.calls = nil
		in.ExecFull(cmd)
		if got := strings.Join(h.calls, ";"); got != want {
			t.Errorf("%s: calls %q, want %q (warnings %v)", cmd, got, want, *w)
		}
	}
	h.fg = "s3"
	check("/fg Trek#2", "fgsock s2")
	check("/fg Trek", "fgsock s1")
	check("/fg Cave", "") // already in front: nothing to do
	h.calls = nil
	h.fg = "s2"
	check("/fg Trek#2", "")
	check("/dc Trek#2", "dcsock s2")
	check("/dc Trek", "dcsock s1")
	check("/dc -all", "dcsock s1;dcsock s3;dcsock s2")
	h.cur = "s2"
	check("/dc", "dcsock s2")
	h.cur = ""
	h.fg = "s1"
	check("/fg -> ", "fgsock s3")
	// a socket that does not exist
	*w = nil
	check("/dc Trek#7", "")
	if len(*w) == 0 {
		t.Error("no warning for a missing socket")
	}
}

// A host without socket ids still gets plain world names and refuses to guess for the others.
func TestSocketsNoIDHost(t *testing.T) {
	h := &msHost{}
	in := New(h)
	var warns []string
	in.Warn = func(s string) { warns = append(warns, s) }
	in.PutWorld(WorldInfo{Name: "Trek", Host: "h", Port: "1"})
	h.socks = []SocketInfo{{World: "Trek", State: SockConnected}, {World: "Trek", State: SockConnected}}
	h.fg = ""
	in.ExecFull("/dc Trek")
	in.ExecFull("/dc Trek#2")
	if strings.Join(h.calls, ";") != "dc Trek" || len(warns) != 1 {
		t.Fatalf("calls %v warns %v", h.calls, warns)
	}
	if evs(in, `is_connected("Trek#2")`) != "1" {
		t.Error("no ordinals: Trek#2 is the second socket in list order")
	}
}

func TestSocketsConnectAnother(t *testing.T) {
	h, in, w := msSetup(t)
	h.calls = nil
	in.ExecFull("/connect -a Trek")
	if strings.Join(h.calls, ";") != "another Trek" {
		t.Fatalf("calls %v", h.calls)
	}
	// host and port of a known game: no second record
	before := len(in.Worlds())
	h.calls = nil
	in.ExecFull("/connect -a h.example 1")
	if strings.Join(h.calls, ";") != "another Trek" || len(in.Worlds()) != before {
		t.Fatalf("calls %v, worlds %d -> %d", h.calls, before, len(in.Worlds()))
	}
	// a host without AnotherHost
	h2 := &msHost{}
	in2 := New(h2)
	in2.Warn = func(s string) { *w = append(*w, s) }
	in2.PutWorld(WorldInfo{Name: "Trek", Host: "h", Port: "1"})
	*w = nil
	in2.ExecFull("/connect -a Trek")
	if len(*w) == 0 || !strings.Contains((*w)[0], "not supported") {
		t.Fatalf("warnings %v", *w)
	}
	// stock switches still stock
	h.calls = nil
	in.ExecFull("/connect Trek")
	if strings.Join(h.calls, ";") != "connect Trek" {
		t.Fatalf("plain connect went %v", h.calls)
	}
}

func TestAllocTempWorldAnother(t *testing.T) {
	_, in, _ := msSetup(t)
	n := len(in.Worlds())
	a, err := in.AllocTempWorldFor("h.example", "1", "other-name", false, true)
	if err != nil || a.Name != "Trek" || len(in.Worlds()) != n {
		t.Fatalf("another: %+v %v worlds %d->%d", a, err, n, len(in.Worlds()))
	}
	b, _ := in.AllocTempWorldFor("new.example", "5", "fresh", false, true)
	if b.Name != "fresh" || len(in.Worlds()) != n+1 {
		t.Fatalf("no record yet: %+v", b)
	}
	c, _ := in.AllocTempWorldFor("new.example", "5", "fresh", false, true)
	if c.Name != "fresh" || len(in.Worlds()) != n+1 {
		t.Fatalf("second socket made a record: %+v", c)
	}
}

func TestSocketsPerSocketStateFollowsRename(t *testing.T) {
	_, in, _ := msSetup(t)
	in.moreFor("Trek#2").Paused = true
	in.SetPrompt("Trek#2", "p2> ")
	in.SetLocalEcho("Trek#2", false)
	if p := in.VerifyWorlds(); len(p) != 0 {
		t.Fatalf("verify: %v", p)
	}
	if _, err := in.RenameWorld("Trek", "Voyager"); err != nil {
		t.Fatal(err)
	}
	if !in.moreFor("Voyager#2").Paused || in.PromptText("voyager#2") != "p2> " || in.LocalEcho("Voyager#2") {
		t.Error("socket state did not follow the rename")
	}
	if len(in.ts().more) != 1 || len(in.ts().prompts) != 1 {
		t.Errorf("old keys linger: %v %v", in.ts().more, in.ts().prompts)
	}
	in.DeleteWorld("Cave")
	h := in.Host.(msIDHost)
	h.socks = h.socks[:0]
	if err := in.DeleteWorld("Voyager"); err != nil {
		t.Fatal(err)
	}
	if ts := in.ts(); len(ts.more)+len(ts.prompts)+len(ts.echoOff) != 0 {
		t.Errorf("socket state survived delete: %v %v %v", ts.more, ts.prompts, ts.echoOff)
	}
}

func TestVerifyWorldsSockets(t *testing.T) {
	h, in, _ := msSetup(t)
	h.socks[2].ID = "s1"
	h.socks[1].Ordinal = 2
	h.socks[2].Ordinal = 2
	p := strings.Join(in.VerifyWorlds(), "|")
	if !strings.Contains(p, "duplicate socket id") || !strings.Contains(p, "ordinal") {
		// Cave/2 and Trek/2 differ by world, so only the id clash must show
		if !strings.Contains(p, "duplicate socket id") {
			t.Fatalf("verify: %q", p)
		}
	}
	h.socks[1].Ordinal = 1
	h.socks[2].ID = "s2"
	h.socks[0].Ordinal, h.socks[2].Ordinal = 2, 2
	if p := strings.Join(in.VerifyWorlds(), "|"); !strings.Contains(p, "ordinal 2") {
		t.Fatalf("verify: %q", p)
	}
}

func TestControlFunctionsAndHook(t *testing.T) {
	h, in, _ := msSetup(t)
	in.SetCurrentWorld("Trek")
	h.ctl["Trek"] = [3]string{"Relay1", "", "ok"}
	h.ctl["Trek#2"] = [3]string{"me", "1", "ok"}
	ev := func(e string) string { return evs(in, e) }
	if ev(`control("Trek")`) != "Relay1" || ev(`control_mine("Trek")`) != "0" {
		t.Error("first socket")
	}
	if ev(`control("Trek#2")`) != "me" || ev(`control_mine("Trek#2")`) != "1" {
		t.Error("second socket")
	}
	if ev(`control()`) != "Relay1" {
		t.Error("default is the current socket")
	}
	if ev(`control("Nowhere")`) != "" || ev(`control_mine("Nowhere")`) != "0" {
		t.Error("unknown world")
	}
	// no ControlHost: this client controls everything
	in2 := New(&tHost{})
	if evs(in2, `control_mine("x")`) != "1" || evs(in2, `control("x")`) != "" {
		t.Error("host without ControlHost")
	}
}

// The hook is the host's alone: game text never fires it, however it looks.
func TestControlHookOnlyFromHost(t *testing.T) {
	in := New(&tHost{})
	if err := in.EnableHookEvents("CONTROL"); err != nil {
		t.Fatal(err)
	}
	in.Exec("/def -hCONTROL ctl = /set ctl_seen=%{*}")
	in.Exec("/def -t'*' any = /set line_seen=%{*}")
	for _, line := range []string{
		"% Relay1 has assumed control of your session.",
		"CONTROL phone me assume",
		"% Session control has returned to your client.",
	} {
		in.ProcessLine(line)
	}
	if in.Var("ctl_seen") != "" {
		t.Fatalf("a game line fired CONTROL: %q", in.Var("ctl_seen"))
	}
	if in.Var("line_seen") == "" {
		t.Fatal("the ordinary trigger did not see the line")
	}
	in.FireHookArgs("CONTROL", "Relay1", "me", "assume")
	if got := in.Var("ctl_seen"); got != "Relay1 me assume" {
		t.Fatalf("ctl_seen = %q", got)
	}
}

func evs(in *Interp, e string) string {
	v, err := in.Eval(e)
	if err != nil {
		return "ERR:" + err.Error()
	}
	return v.String()
}
