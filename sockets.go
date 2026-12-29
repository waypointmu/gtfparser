package gtfparser

// Several sockets for one world record.
//
// ADDRESSING. The host may list several SocketInfo with the same World (a second connection to a
// game, opened with /connect -a). One socket is addressed, in every command and function that
// takes a world (/fg, /dc, /world-style arguments, is_connected(), is_open(), idle(), sidle(),
// nactive(), world_info(), control(), control_mine()), by a socket spec:
//
//	name       the FIRST socket of that world in the host's list (TinyFugue's first match). This is
//	           the only form a host without socket ids ever sees.
//	name#N     the socket whose Ordinal is N (Ordinal counts from 1); when the host reports no
//	           ordinals (all 0) the Nth socket of that world in list order.
//	label      the socket's Label, matched without regard to case; when the host sets no Label,
//	           "name (N)" for an Ordinal above 1.
//
// A world name that is itself the exact World of a socket always wins over the other readings.
// With the arguments omitted, the "current socket" is the host's CurrentSocketID (SocketIDHost)
// when it belongs to the current world, else the first socket of the current world.
//
// PER WORLD OR PER SOCKET. The world record is shared by all its sockets and keeps, per WORLD:
// the definition, history, macros, triggers and hooks restricted with -w, processes (/repeat -w),
// prompts, echo state, view-only mark, fg/current-world tracking (db.cur is a world name) and
// MoreState. What is inherently per SOCKET is the paging/screen state, the prompt and the echo-off
// (password) state of the telnet session: a host that has several sockets for a world keeps those
// for the sockets after the first under the key "name#N" (SetMoreState("name#2", ...),
// SetLocalEcho("name#2", ...), SetPrompt("name#2", ...)); the first socket keeps using the plain
// name, so a host that never uses socket ids behaves exactly as before. Renaming or deleting the
// world carries or drops its "name#N" keys with it.
//
// WHAT THE ENGINE DOES NOT DO: it does not open, close or number sockets; the host mints SocketInfo.ID
// and Ordinal, lists the sockets and implements AnotherHost and SocketIDHost.

import (
	"fmt"
	"strconv"
	"strings"
)

// sockDefaultLabel is the label of a socket when the host sets none.
func sockDefaultLabel(s SocketInfo) string {
	if s.Ordinal > 1 {
		return fmt.Sprintf("%s (%d)", s.World, s.Ordinal)
	}
	return s.World
}

// sockLabel is what /listsockets shows for a socket.
func sockLabel(s SocketInfo) string {
	if s.Label != "" {
		return s.Label
	}
	return sockDefaultLabel(s)
}

// resolveSock finds the index in ss of the socket a spec addresses.
func resolveSock(ss []SocketInfo, spec string) (int, bool) {
	if spec == "" {
		return 0, false
	}
	for i, s := range ss {
		if strings.EqualFold(s.World, spec) {
			return i, true
		}
	}
	for i, s := range ss {
		if s.Label != "" && strings.EqualFold(s.Label, spec) {
			return i, true
		}
	}
	for i, s := range ss {
		if s.Ordinal > 1 && strings.EqualFold(sockDefaultLabel(s), spec) {
			return i, true
		}
	}
	if k := strings.LastIndexByte(spec, '#'); k > 0 {
		n, err := strconv.Atoi(spec[k+1:])
		if err != nil || n < 1 {
			return 0, false
		}
		var same []int
		ordinals := false
		for i, s := range ss {
			if strings.EqualFold(s.World, spec[:k]) {
				same = append(same, i)
				if s.Ordinal > 0 {
					ordinals = true
				}
			}
		}
		if ordinals {
			for _, i := range same {
				if ss[i].Ordinal == n {
					return i, true
				}
			}
		} else if n <= len(same) {
			return same[n-1], true
		}
	}
	return 0, false
}

// firstOfWorld reports whether ss[i] is the first socket of its world (what a bare name means).
func firstOfWorld(ss []SocketInfo, i int) bool {
	for j := 0; j < i; j++ {
		if strings.EqualFold(ss[j].World, ss[i].World) {
			return false
		}
	}
	return true
}

// specOf is the spec that addresses ss[i] ("name" for the first socket, "name#N" for the others).
func specOf(ss []SocketInfo, i int) string {
	if firstOfWorld(ss, i) {
		return ss[i].World
	}
	if ss[i].Ordinal > 0 {
		return fmt.Sprintf("%s#%d", ss[i].World, ss[i].Ordinal)
	}
	n := 0
	for j := 0; j <= i; j++ {
		if strings.EqualFold(ss[j].World, ss[i].World) {
			n++
		}
	}
	return fmt.Sprintf("%s#%d", ss[i].World, n)
}

func (in *Interp) socketIDHost() (SocketIDHost, bool) {
	h, ok := in.base().(SocketIDHost)
	return h, ok
}

// sockSpecLookup resolves a spec against the host's list.
func (in *Interp) sockSpecLookup(spec string) (ss []SocketInfo, i int, ok bool) {
	ss = in.sockets()
	i, ok = resolveSock(ss, spec)
	return
}

// isFgSock: s is the socket in the foreground.
func (in *Interp) isFgSock(s SocketInfo, fgWorld string) bool {
	if s.ID != "" {
		if h, ok := in.socketIDHost(); ok {
			if id := h.ForegroundSocketID(); id != "" {
				return id == s.ID
			}
		}
	}
	return strings.EqualFold(s.World, fgWorld)
}

// isCurSock: s is the socket of the current world (the current socket when the host says which).
func (in *Interp) isCurSock(s SocketInfo, curWorld string) bool {
	if !strings.EqualFold(s.World, curWorld) {
		return false
	}
	if s.ID != "" {
		if h, ok := in.socketIDHost(); ok {
			if id := h.CurrentSocketID(); id != "" {
				return id == s.ID
			}
		}
	}
	return true
}

// curSockSpec is the spec of the current socket: the host's current socket when it belongs to
// the current world, else the current world's name (its first socket).
func (in *Interp) curSockSpec() string {
	w := in.CurrentWorld()
	if w == "" {
		return ""
	}
	if h, ok := in.socketIDHost(); ok {
		if id := h.CurrentSocketID(); id != "" {
			ss := in.sockets()
			for i, s := range ss {
				if s.ID == id && strings.EqualFold(s.World, w) {
					return specOf(ss, i)
				}
			}
		}
	}
	return w
}

// stripSockKey maps a per-socket state key "name#N" to its world name.
func stripSockKey(k string) string {
	if i := strings.LastIndexByte(k, '#'); i > 0 {
		if _, err := strconv.Atoi(k[i+1:]); err == nil {
			return k[:i]
		}
	}
	return k
}

// sockKeyOf reports whether key k is world's own key or one of its per-socket keys.
func sockKeyOf(k, folded string) bool {
	return k == folded || (strings.HasPrefix(k, folded+"#") && stripSockKey(k) == folded)
}

// ---------------------------------------------------------------- control()

// control([world]) is the label of the client that controls the session, "" when nobody does or
// the host cannot tell (no ControlHost, unknown world). control_mine([world]) is 1 when this
// client holds control, 0 when another does or it is unknown; 1 when the host has no ControlHost
// (a client that does not share sessions always controls). world is a socket spec; with no
// argument the current socket.
func fnControl(in *Interp, a []Value) (Value, error) {
	ch, ok := in.base().(ControlHost)
	if !ok {
		return Str(""), nil
	}
	id, _, known := ch.Controller(in.sockArgWorld(a))
	if !known {
		return Str(""), nil
	}
	return Str(id), nil
}

func fnControlMine(in *Interp, a []Value) (Value, error) {
	ch, ok := in.base().(ControlHost)
	if !ok {
		return Int(1), nil
	}
	_, mine, known := ch.Controller(in.sockArgWorld(a))
	return Bool(known && mine), nil
}

func init() {
	builtinFuncs["control"] = fnControl
	builtinFuncs["control_mine"] = fnControlMine
}
