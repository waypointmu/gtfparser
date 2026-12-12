package gtfparser

import (
	"os"
	"path/filepath"
	"testing"
)

// A library directory earlier in LibDirs shadows a file of the same name in a later one: a
// person's own bind.tf is found instead of the installed one, and files they did not copy still
// come from the installed library. %TFLIBDIR stays the installed library.
func TestLibDirsShadowByName(t *testing.T) {
	mine, installed := t.TempDir(), t.TempDir()
	write := func(dir, name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(installed, "bind.tf", "/set which=installed\n")
	write(installed, "other.tf", "/set other=installed\n")
	write(mine, "bind.tf", "/set which=mine\n")

	h := &tHost{}
	in := New(h)
	in.Warn = func(string) {}
	in.LibDirs = []string{mine, installed}
	in.LibHome = installed
	if err := in.LoadFile(filepath.Join(installed, "other.tf")); err != nil {
		t.Fatal(err)
	}
	if p, ok := in.findFile("bind.tf"); !ok || p != filepath.Join(mine, "bind.tf") {
		t.Fatalf("bind.tf resolved to %q", p)
	}
	if p, ok := in.findFile("other.tf"); !ok || p != filepath.Join(installed, "other.tf") {
		t.Fatalf("other.tf resolved to %q", p)
	}
	if got := in.globals["TFLIBDIR"].String(); got != installed {
		t.Fatalf("TFLIBDIR = %q, want the installed library %q", got, installed)
	}
	in.LibHome = ""
	_ = in.LoadFile(filepath.Join(installed, "other.tf"))
	if got := in.globals["TFLIBDIR"].String(); got != mine {
		t.Fatalf("without LibHome TFLIBDIR is LibDirs[0] as before: %q", got)
	}
}
