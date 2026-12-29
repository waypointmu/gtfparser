//go:build unix

package gtfparser

import "syscall"

// cpuTime is cputime(): the processor time the process has used, in seconds.
func cpuTime() Value {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		return Int(-1)
	}
	return Real(float64(u.Utime.Nano()+u.Stime.Nano()) / 1e9)
}
