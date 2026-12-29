// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 Rick Bird

package gtfparser

import "strings"

// ProtocolHost is implemented by clients that can send GMCP and MSDP: it backs
// gmcp() and msdp(). world "" means the current world.
type ProtocolHost interface {
	// SendGMCP sends the package pkg with data (JSON text, "" for none).
	SendGMCP(world, pkg, data string) error
	// SendMSDP sends one variable; value is a string or, for a list, a []any of strings.
	SendMSDP(world, name string, value any) error
}

func init() {
	builtinFuncs["gmcp"] = fnGMCP
	builtinFuncs["msdp"] = fnMSDP
}

// protocolArgs resolves the host and the optional world argument.
func (in *Interp) protocolArgs(name string, a []Value) (ProtocolHost, string, bool) {
	h, ok := in.base().(ProtocolHost)
	if !ok {
		in.unsupported(name)
		return nil, "", false
	}
	if len(a) > 1 {
		return h, a[1].String(), true
	}
	return h, "", true
}

// fnGMCP is gmcp("Package.Name json" [, world]): 1 if it was sent.
func fnGMCP(in *Interp, a []Value) (Value, error) {
	h, world, ok := in.protocolArgs("gmcp()", a)
	if !ok {
		return Int(0), nil
	}
	pkg := strings.TrimSpace(a[0].String())
	data := ""
	if i := strings.IndexAny(pkg, " \t"); i >= 0 {
		pkg, data = pkg[:i], strings.TrimSpace(pkg[i+1:])
	}
	return Bool(pkg != "" && h.SendGMCP(world, pkg, data) == nil), nil
}

// fnMSDP is msdp("VAR=value" [, world]); "VAR={ a b }" sends a list.
func fnMSDP(in *Interp, a []Value) (Value, error) {
	h, world, ok := in.protocolArgs("msdp()", a)
	if !ok {
		return Int(0), nil
	}
	name, val, _ := strings.Cut(a[0].String(), "=")
	name, val = strings.TrimSpace(name), strings.TrimSpace(val)
	var v any = val
	if len(val) >= 2 && val[0] == '{' && val[len(val)-1] == '}' {
		var list []any
		for _, w := range strings.Fields(val[1 : len(val)-1]) {
			list = append(list, w)
		}
		v = list
	}
	return Bool(name != "" && h.SendMSDP(world, name, v) == nil), nil
}
