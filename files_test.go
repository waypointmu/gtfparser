package gtfparser

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// memFS is a file system that is not the host's: nothing it holds exists outside it.
type memFS map[string]*bytes.Buffer

// memWriter stores nothing until it is closed, as the web client's writer does.
type memWriter struct {
	bytes.Buffer
	m          memFS
	name       string
	appendMode bool
}

func (w *memWriter) Close() error {
	if w.m[w.name] == nil || !w.appendMode {
		w.m[w.name] = &bytes.Buffer{}
	}
	w.m[w.name].Write(w.Bytes())
	return nil
}

func (m memFS) Open(name string) (io.ReadCloser, error) {
	b, ok := m[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return io.NopCloser(bytes.NewReader(b.Bytes())), nil // no Seek
}

func (m memFS) OpenFile(name string, appendMode bool) (io.WriteCloser, error) {
	return &memWriter{m: m, name: name, appendMode: appendMode}, nil
}

func (m memFS) Stat(name string) (os.FileInfo, error) {
	b, ok := m[name]
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return fstest.MapFS{"f": {Data: b.Bytes()}}.Stat("f")
}

type logsFS struct{ memFS }

func (l logsFS) LogName(name string) string { return "logs/" + name }

// /log and tfopen() go through FS: nothing reaches the host's files.
func TestFilesThroughFS(t *testing.T) {
	m := memFS{"in": bytes.NewBufferString("one\ntwo\n")}
	in := New(&tHost{})
	in.FS = logsFS{m}
	dir := t.TempDir()
	t.Chdir(dir)
	for _, l := range []string{
		`/log a.log`,
		`/echo logged`,
		`/test (w := tfopen("out", "w")), tfwrite(w, "hello"), tfflush(w), tfclose(w)`,
		`/test (a := tfopen("out", "a")), tfwrite(a, "again"), tfclose(a)`,
		`/test (l := tfopen("live", "w")), tfwrite(l, "seen"), (q := tfopen("live", "r")), tfread(q, got), fwrite("check", got), tfclose(q), tfclose(l)`,
		`/test (r := tfopen("in", "r")), tfread(r, line), tfread(r, line), tfclose(r)`,
		`/test (w2 := tfopen("copy", "w")), tfwrite(w2, line), tfclose(w2)`,
		`/log OFF`,
		`/test tfopen("` + filepath.ToSlash(filepath.Join(dir, "nothing")) + `", "r")`,
	} {
		in.Exec(l)
	}
	if got := m["out"]; got == nil || got.String() != "hello\nagain\n" {
		t.Errorf("out: %v", got)
	}
	if got := m["copy"]; got == nil || strings.TrimSpace(got.String()) != "two" {
		t.Errorf("copy: %v", got)
	}
	if got := m["check"]; got == nil || strings.TrimSpace(got.String()) != "seen" {
		t.Errorf("a stream still open for writing was not readable: %v", got)
	}
	if _, ok := m["logs/a.log"]; !ok {
		t.Errorf("no log under the FS's name: %v", m)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("the host's files were written: %v", left)
	}
}
