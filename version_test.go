package gtfparser

import (
	"strings"
	"testing"
)

func TestVersionWithoutHostIdentityIsTheLibrarys(t *testing.T) {
	h := &tHost{}
	in := New(h)
	in.Exec("/version")
	want := "% gtfparser v" + Version()
	if len(h.out) != 3 || h.out[0] != want {
		t.Fatalf("/version = %q, want first line %q", h.out, want)
	}
	if strings.Contains(h.out[0], "TinyFugue") || strings.Contains(h.out[0], "beta 8") {
		t.Fatalf("the first line names TinyFugue: %q", h.out[0])
	}
	if !strings.Contains(h.out[2], "gtfparser v"+Version()) || !strings.Contains(h.out[2], "TinyFugue 5.0 beta 8 script compatibility") {
		t.Fatalf("engine line = %q", h.out[2])
	}
	if in.Var("version") != "gtfparser v"+Version() || in.Var("app_version") != Version() {
		t.Fatalf("version=%q app_version=%q", in.Var("version"), in.Var("app_version"))
	}
}

func TestVersionWithHostIdentity(t *testing.T) {
	h := &tHost{}
	in := New(h, WithIdentity(Identity{Name: "WaypointMU", Version: "0.4.5-beta.3", Variant: "desktop", Engine: "engine v0.4.6"}))
	in.Exec("/version")
	if len(h.out) != 3 || h.out[0] != "% WaypointMU 0.4.5-beta.3 (desktop)" {
		t.Fatalf("/version = %q", h.out)
	}
	if h.out[2] != "% engine v0.4.6, gtfparser v"+Version()+", TinyFugue 5.0 beta 8 script compatibility" {
		t.Fatalf("engine line = %q", h.out[2])
	}
	if in.Var("version") != "WaypointMU 0.4.5-beta.3 (desktop)" || in.Var("app_version") != "0.4.5-beta.3" || in.Var("app_name") != "WaypointMU" {
		t.Fatalf("version=%q app_version=%q app_name=%q", in.Var("version"), in.Var("app_version"), in.Var("app_name"))
	}
	// the language level stays what tf scripts test
	if in.Var("TFVERSION") != "5.0 beta 8" {
		t.Fatalf("TFVERSION = %q", in.Var("TFVERSION"))
	}
}

func TestSetIdentityLater(t *testing.T) {
	in := New(&tHost{})
	in.SetIdentity(Identity{Name: "wpmu", Version: "0.4.5-beta.3"})
	if in.Var("version") != "wpmu 0.4.5-beta.3" || in.Var("app_version") != "0.4.5-beta.3" {
		t.Fatalf("version=%q", in.Var("version"))
	}
}

func TestVerAndVercmpKeepTheLanguageLevel(t *testing.T) {
	h := &tHost{}
	in := New(h, WithIdentity(Identity{Name: "WaypointMU", Version: "0.4.5-beta.3"}))
	in.Exec("/def chk = /ver%; /echo ver=%?")
	in.Exec("/chk")
	in.Exec(`/test echo(strcat("cmp=", vercmp("5.0 beta 8", TFVERSION)))`)
	if got := strings.Join(h.out, "|"); !strings.HasSuffix(got, "ver=5.0 beta 8|cmp=0") {
		t.Fatalf("out = %q", got)
	}
}
