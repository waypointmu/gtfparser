package gtfparser

import "strings"

// shellCmdLine is the Windows command line that runs cmd with the interpreter comspec: the program
// (quoted when its path has a space), then /d (no AutoRun commands), /s and /c with the command in
// quotes, which /s strips again, so the command reaches cmd.exe exactly as typed.
func shellCmdLine(comspec, cmd string) string {
	prog := comspec
	if strings.ContainsAny(prog, " \t") {
		prog = `"` + prog + `"`
	}
	return prog + ` /d /s /c "` + cmd + `"`
}

// crlfToLF turns "\r\n" line ends into "\n".
func crlfToLF(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
