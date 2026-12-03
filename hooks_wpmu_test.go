package gtfparser

import "testing"

func TestWpmuHooksOptional(t *testing.T) {
	in := New(nil)
	in.Warn = func(string) {}
	in.Exec("/def -hWPMU_BOOT_DONE bd = /set boot_seen=1")
	in.FireHookArgs("WPMU_BOOT_DONE")
	if in.Var("boot_seen") != "" {
		t.Fatal("WPMU_BOOT_DONE should be refused until enabled")
	}
	if err := in.EnableHookEvents("WPMU_BOOT_DONE", "WORLD_READY"); err != nil {
		t.Fatal(err)
	}
	in.Exec("/def -hWPMU_BOOT_DONE bd = /set boot_seen=1")
	in.Exec("/def -hWORLD_READY wr = /set ready_seen=%{*}")
	in.FireHookArgs("WPMU_BOOT_DONE")
	in.FireHookArgs("WORLD_READY", "nexus")
	if in.Var("boot_seen") != "1" || in.Var("ready_seen") != "nexus" {
		t.Fatalf("boot_seen=%q ready_seen=%q", in.Var("boot_seen"), in.Var("ready_seen"))
	}
}

func TestPanelHooksOptional(t *testing.T) {
	in := New(nil)
	in.Warn = func(string) {}
	in.Exec("/def -hPANEL_FOCUS pf = /set pf_seen=1")
	in.FireHookArgs("PANEL_FOCUS", "devtools", "world")
	if in.Var("pf_seen") != "" {
		t.Fatal("PANEL_FOCUS should be refused until enabled")
	}
	if err := in.EnableHookEvents("PANEL_FOCUS", "PANEL_OPEN", "PANEL_CLOSE", "PANEL_ATTENTION"); err != nil {
		t.Fatal(err)
	}
	in.Exec("/def -hPANEL_FOCUS pf = /set pf_seen=%{*}")
	in.Exec("/def -hPANEL_OPEN po = /set po_seen=%{*}")
	in.Exec("/def -hPANEL_CLOSE pc = /set pc_seen=%{*}")
	in.Exec("/def -hPANEL_ATTENTION pa = /set pa_seen=%{*}")
	in.FireHookArgs("PANEL_FOCUS", "devtools", "world")
	in.FireHookArgs("PANEL_OPEN", "devtools", "user")
	in.FireHookArgs("PANEL_CLOSE", "devtools", "script")
	in.FireHookArgs("PANEL_ATTENTION", "chat", "normal")
	for v, want := range map[string]string{"pf_seen": "devtools world", "po_seen": "devtools user", "pc_seen": "devtools script", "pa_seen": "chat normal"} {
		if got := in.Var(v); got != want {
			t.Errorf("%s=%q, want %q", v, got, want)
		}
	}
}
