// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package gtfparser

import (
	"io"
	"os"
)

// FS is the file system the interpreter reads and writes through. The default (Interp.FS nil) is
// the host's filesystem. A client supplies one to give TF a virtual file system (waypointmu/vfs),
// which is how the browser build loads and saves files. The stateful open-handle features (/log,
// /stream, /save state) still use the host's files directly.
type FS interface {
	Open(name string) (io.ReadCloser, error)
	OpenFile(name string, appendMode bool) (io.WriteCloser, error)
	Stat(name string) (os.FileInfo, error)
}

// nativeFS is the FS over the host's filesystem.
type nativeFS struct{}

func (nativeFS) Open(name string) (io.ReadCloser, error) { return os.Open(name) }

func (nativeFS) OpenFile(name string, appendMode bool) (io.WriteCloser, error) {
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if appendMode {
		flag = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	return os.OpenFile(name, flag, 0o600)
}

func (nativeFS) Stat(name string) (os.FileInfo, error) { return os.Stat(name) }

// fs returns the interpreter's file system: its own when set, else the host's.
func (in *Interp) fs() FS {
	if in.FS != nil {
		return in.FS
	}
	return nativeFS{}
}
