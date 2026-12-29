//go:build !unix

package gtfparser

// cpuTime is cputime(): -1 where the processor time cannot be read, as tf says.
func cpuTime() Value { return Int(-1) }
