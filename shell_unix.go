//go:build !windows

package gtfparser

import "os/exec"

// shellCommand runs cmd with the system shell, as TinyFugue does: sh -c.
func shellCommand(cmd string) *exec.Cmd { return exec.Command("sh", "-c", cmd) }

// shellOutput is a command's output as text (unchanged here; on Windows the "\r" of "\r\n" goes).
func shellOutput(b []byte) string { return string(b) }

// shellLine is one line read from a command's output, without its "\n".
func shellLine(s string) string { return s }
