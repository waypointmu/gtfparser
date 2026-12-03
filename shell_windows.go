//go:build windows

package gtfparser

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// shellCommand runs cmd with the Windows command interpreter, %COMSPEC% (cmd.exe when unset), as
// TinyFugue's Windows builds do. The command line is passed as written (shellCmdLine): cmd.exe
// parses it itself, so Go's argument quoting must not touch it.
func shellCommand(cmd string) *exec.Cmd {
	comspec := os.Getenv("COMSPEC")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	c := exec.Command(comspec)
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: shellCmdLine(comspec, cmd)}
	return c
}

// shellOutput drops the "\r" of the "\r\n" line ends Windows programs write.
func shellOutput(b []byte) string { return crlfToLF(b) }

// shellLine is one line read from a command's output, without its "\n": the "\r" goes too.
func shellLine(s string) string { return strings.TrimSuffix(s, "\r") }
