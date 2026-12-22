package gtfparser

import "testing"

func TestGlobalsListsVariablesAsText(t *testing.T) {
	in := New(&tHost{})
	in.SetVar("mine", "42")
	g := in.Globals()
	if g["mine"] != "42" || g["TFVERSION"] == "" {
		t.Fatalf("%d globals, mine=%q", len(g), g["mine"])
	}
	g["mine"] = "changed"
	if in.Var("mine") != "42" {
		t.Fatal("Globals is not a copy")
	}
}
