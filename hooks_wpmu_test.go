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
