package gtfparser

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTF(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newIn(t *testing.T, libs ...string) *Interp {
	in := New(&tHost{})
	in.Warn = func(s string) { t.Log("warn:", s) }
	in.LibDirs = libs
	return in
}

// A file that has no /loaded line is loaded once by /load -o, however often it is asked for.
func TestLoadOnceNeedsNoLoadedLine(t *testing.T) {
	lib := t.TempDir()
	writeTF(t, lib, "counter.tf", "/test n := n + 1\n")
	in := newIn(t, lib)
	in.SetVar("n", "0")
	for i := 0; i < 3; i++ {
		in.Exec("/load -o counter.tf")
	}
	if got := in.Var("n"); got != "1" {
		t.Fatalf("loaded %s times, want once", got)
	}
	if files := in.LoadedFiles(); len(files) != 1 || !strings.HasSuffix(files[0], "counter.tf") {
		t.Fatalf("LoadedFiles = %v", files)
	}
}

// Whatever loaded the file counts: /load first, then /load -o skips it.
func TestLoadOnceSkipsWhatWasLoaded(t *testing.T) {
	lib := t.TempDir()
	writeTF(t, lib, "c.tf", "/test n := n + 1\n")
	in := newIn(t, lib)
	in.SetVar("n", "0")
	in.Exec("/load c.tf")
	in.Exec("/load -o c.tf")
	if in.Var("n") != "1" {
		t.Fatalf("n = %s", in.Var("n"))
	}
	if !in.Loaded(filepath.Join(lib, "c.tf")) || !in.Loaded(filepath.Join(lib, ".", "c.tf")) {
		t.Fatal("Loaded must match the full path however it is written")
	}
}

// Two files with the same name in different folders are different files. The old record kept the base
// name only, so the second would have looked loaded.
func TestLoadOnceTellsSameNamesApart(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	writeTF(t, a, "bind.tf", "/set a=1\n")
	writeTF(t, b, "bind.tf", "/set b=1\n")
	in := newIn(t)
	in.Exec("/load -o " + filepath.Join(a, "bind.tf"))
	in.Exec("/load -o " + filepath.Join(b, "bind.tf"))
	if in.Var("a") != "1" || in.Var("b") != "1" {
		t.Fatalf("a=%q b=%q: both files must load", in.Var("a"), in.Var("b"))
	}
	if len(in.LoadedFiles()) != 2 {
		t.Fatalf("%v", in.LoadedFiles())
	}
}

// A file that asks for itself again is not loaded in a loop.
func TestLoadOnceIsRecursionSafe(t *testing.T) {
	lib := t.TempDir()
	writeTF(t, lib, "self.tf", "/test n := n + 1\n/load -o self.tf\n")
	in := newIn(t, lib)
	in.SetVar("n", "0")
	in.Exec("/load -o self.tf")
	if in.Var("n") != "1" {
		t.Fatalf("n = %s", in.Var("n"))
	}
}

// A script written for tf (a /loaded line) and one written without it can be mixed: a name that
// /load -o loaded is skipped by a later tf-style /require, and the other way round.
func TestLoadOnceAndLoadedInteroperate(t *testing.T) {
	lib := t.TempDir()
	writeTF(t, lib, "old.tf", "/loaded old.tf\n/test old := old + 1\n")
	writeTF(t, lib, "new.tf", "/test new := new + 1\n")
	in := newIn(t, lib)
	in.SetVar("old", "0")
	in.SetVar("new", "0")

	in.Exec("/require old.tf")    // tf style, with /loaded
	in.Exec("/require -o old.tf") // the once switch over it: skipped by path
	in.Exec("/require old.tf")    // /loaded stops it
	if in.Var("old") != "1" {
		t.Fatalf("old.tf ran %s times", in.Var("old"))
	}
	in.Exec("/load -o new.tf")
	in.Exec("/load -o new.tf")
	if in.Var("new") != "1" {
		t.Fatalf("new.tf ran %s times", in.Var("new"))
	}
	if !strings.Contains(in.Var("_loaded_libs"), "new.tf") {
		t.Fatalf("a tf-style /require could not tell new.tf is loaded: _loaded_libs=%q", in.Var("_loaded_libs"))
	}
}

func TestLoadOnceErrorsAndRestrictions(t *testing.T) {
	var warns []string
	in := New(&tHost{})
	in.Warn = func(s string) { warns = append(warns, s) }
	in.Exec("/load -o")
	in.Exec("/load -x foo.tf")
	in.Exec("/load -o nothere.tf")
	joined := strings.Join(warns, "\n")
	for _, want := range []string{"missing filename", "nothere.tf"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no warning with %q:\n%s", want, joined)
		}
	}
	lib := t.TempDir()
	writeTF(t, lib, "r.tf", "/set r=1\n")
	in2 := newIn(t, lib)
	in2.Exec("/restrict file")
	in2.Exec("/load -o r.tf")
	if in2.Var("r") == "1" {
		t.Fatal("/restrict file must stop /load -o like /load")
	}
}

// The loaded files survive a /restart's state export, as full paths.
func TestLoadedPathsAreInTheExportedState(t *testing.T) {
	lib := t.TempDir()
	p := writeTF(t, lib, "keep.tf", "/set k=1\n")
	in := newIn(t, lib)
	in.Exec("/load -o keep.tf")
	var buf bytes.Buffer
	if err := in.SaveState(&buf); err != nil {
		t.Fatal(err)
	}
	in2 := newIn(t, lib)
	if err := in2.LoadState(&buf); err != nil {
		t.Fatal(err)
	}
	if !in2.Loaded(p) {
		t.Fatal("the loaded set was not restored")
	}
}

// /require passes its arguments to /load, so the once switch works through it too, and a macro a
// library defines on top (/def require_once = /load -o %*) needs nothing more from the engine.
func TestOnceSwitchThroughRequireAndAMacro(t *testing.T) {
	lib := t.TempDir()
	writeTF(t, lib, "m.tf", "/test m := m + 1\n")
	writeTF(t, lib, "r.tf", "/test r := r + 1\n")
	in := newIn(t, lib)
	in.SetVar("m", "0")
	in.SetVar("r", "0")
	in.Exec("/def require_once = /load -o %{*}")
	in.Exec("/require_once m.tf")
	in.Exec("/require_once m.tf")
	in.Exec("/require -o r.tf")
	in.Exec("/require -o r.tf")
	if in.Var("m") != "1" || in.Var("r") != "1" {
		t.Fatalf("m=%s r=%s, each should have loaded once", in.Var("m"), in.Var("r"))
	}
	// without the switch /load keeps tf's meaning: every call loads
	in.Exec("/load m.tf")
	if in.Var("m") != "2" {
		t.Fatalf("plain /load must load again: m=%s", in.Var("m"))
	}
}
