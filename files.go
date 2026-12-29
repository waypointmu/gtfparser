package gtfparser

import (
	"io"
	"os"
	"syscall"
)

// Every file a script opens goes through Interp.FS: /load, /save and fwrite(), and here /log,
// tfopen() and the logs and streams reopened from a saved state. Without an FS (or with the host's
// own) they are opened as TinyFugue opens them, with its permissions and a real file offset.
//
// A log is left open for hours and a stream may be read while it is written, so on another FS each
// write opens the file for appending, writes and closes it: an FS that only stores on Close keeps
// every line all the same, and needs nothing more than FS.

// LogNamer is an FS with its own place for logs: the name /log opens for the name it was given.
// The answer is what is shown, saved in the state and reopened.
type LogNamer interface {
	LogName(name string) string
}

// OpensThroughFS reports that /log and tfopen() open files through FS too, so a host whose FS
// confines scripts need not refuse them in its Policy.
func (in *Interp) OpensThroughFS() bool { return true }

// hostFiles says whether files are the operating system's own.
func (in *Interp) hostFiles() bool {
	_, ok := in.fs().(nativeFS)
	return ok
}

// openWrite opens a file for /log and tfopen(); perm is used on the host's files only.
func (in *Interp) openWrite(name string, appendMode bool, perm os.FileMode) (io.WriteCloser, error) {
	if !in.hostFiles() {
		// open once now: it empties or makes the file, and a refusal is told to the caller
		w := &eachWrite{in.fs(), name}
		return w, w.put(appendMode, nil)
	}
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if appendMode {
		flag = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	return os.OpenFile(name, flag, perm)
}

// eachWrite is a file of another FS held open: nothing is left unstored between writes.
type eachWrite struct {
	fs   FS
	name string
}

func (w *eachWrite) put(appendMode bool, p []byte) error {
	f, err := w.fs.OpenFile(w.name, appendMode)
	if err != nil {
		return err
	}
	if len(p) > 0 {
		if _, err := f.Write(p); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}

func (w *eachWrite) Write(p []byte) (int, error) {
	if err := w.put(true, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *eachWrite) Close() error { return nil }

// openRead opens a file for tfopen(); a folder is refused.
func (in *Interp) openRead(name string) (io.ReadCloser, error) {
	if !in.hostFiles() {
		if fi, err := in.fs().Stat(name); err == nil && fi.IsDir() {
			return nil, syscall.EISDIR
		}
		return in.fs().Open(name)
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	if fi, e := f.Stat(); e == nil && fi.IsDir() {
		f.Close()
		return nil, syscall.EISDIR
	}
	return f, nil
}

// counted keeps a stream's offset, which a saved state resumes at, for any kind of file.
type countedReader struct {
	io.ReadCloser
	n int64
}

func (c *countedReader) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	return n, err
}

type countedWriter struct {
	io.WriteCloser
	n int64
}

func (c *countedWriter) Write(p []byte) (int, error) {
	n, err := c.WriteCloser.Write(p)
	c.n += int64(n)
	return n, err
}

// reopenRead opens a saved read stream again, at where it was.
func (in *Interp) reopenRead(name string, offset int64) (*countedReader, error) {
	f, err := in.openRead(name)
	if err != nil {
		return nil, err
	}
	if s, ok := f.(io.Seeker); ok {
		_, err = s.Seek(offset, io.SeekStart)
	} else if _, err = io.CopyN(io.Discard, f, offset); err == io.EOF {
		err = nil // the file is shorter now: at its end
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &countedReader{f, offset}, nil
}

// reopenWrite opens a saved write or append stream again. A 'w' stream keeps the file's content
// and resumes where it was; a FS that only appends resumes at the end.
func (in *Interp) reopenWrite(name string, mode byte, offset int64) (*countedWriter, error) {
	if !in.hostFiles() {
		f, err := in.fs().OpenFile(name, true)
		if err != nil {
			return nil, err
		}
		return &countedWriter{f, offset}, nil
	}
	flag := os.O_WRONLY
	if mode == 'a' {
		flag = os.O_APPEND | os.O_CREATE | os.O_WRONLY
	}
	f, err := os.OpenFile(name, flag, 0o666)
	if err != nil {
		return nil, err
	}
	if mode == 'w' {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			f.Close()
			return nil, err
		}
	}
	return &countedWriter{f, offset}, nil
}
