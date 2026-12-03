package gtfparser

import "testing"

func TestShellCmdLine(t *testing.T) {
	for _, c := range []struct{ comspec, cmd, want string }{
		{`C:\Windows\system32\cmd.exe`, `dir /b "a b"`, `C:\Windows\system32\cmd.exe /d /s /c "dir /b "a b""`},
		{`C:\Program Files\Shell\cmd.exe`, `echo hi`, `"C:\Program Files\Shell\cmd.exe" /d /s /c "echo hi"`},
	} {
		if got := shellCmdLine(c.comspec, c.cmd); got != c.want {
			t.Errorf("shellCmdLine(%q, %q) = %q, want %q", c.comspec, c.cmd, got, c.want)
		}
	}
	if got := crlfToLF([]byte("a\r\nb\r\n")); got != "a\nb\n" {
		t.Errorf("crlfToLF = %q", got)
	}
}
