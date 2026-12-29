package gtfparser

import "time"

// Host is what every front end provides: a place to show text and a way to
// send a line to a world. Everything else is optional; a command that needs
// a capability the host lacks warns "not supported by this client" and
// returns 0 (it never silently succeeds).
type Host interface {
	// Echo shows text to the user (TF's tfout / screen).
	Echo(text string)
	// Send sends a line to the named world (empty = current); false if
	// there is no such connection.
	Send(world, text string) bool
}

// EchoOpts are /echo's options.
type EchoOpts struct {
	World  string // -w: show in this world's window ("" = the current one)
	Attrs  string // -a: display attributes, e.g. "BCred"
	Markup bool   // -p: the text contains @{attr} markup
}

// EchoHost is an optional extension of Host for clients that can show
// attributed text or direct output at a world. /echo calls it instead of
// Echo when it was given -w, -a or -p. (Text captured by a pipe or $(...)
// loses the options: only the text is captured.)
type EchoHost interface {
	EchoTo(o EchoOpts, text string)
}

// WorldHost is implemented by clients that manage connections: it backs
// /connect, /dc, /fg and the connection-state functions.
type WorldHost interface {
	Connect(world string) error
	Disconnect(world string) error
	Foreground(world string) error
	ForegroundWorld() string
	Connected(world string) bool
}

// Event is a notification the interpreter raises when state a client may
// need to react to changes (the interpreter owns the state; the client owns
// the display).
type Event struct {
	Kind string   // "beep", "localecho", "status", "limit", "log", "suspend", "restrict", ...
	Args []string // event-specific
}

// Notifier receives Events. Optional.
type Notifier interface{ Notify(Event) }

// HelpHost shows help topics (the interpreter has no help text of its own).
type HelpHost interface{ Help(topic string) }

func (in *Interp) notify(kind string, args ...string) {
	if n, ok := in.base().(Notifier); ok {
		n.Notify(Event{Kind: kind, Args: args})
	}
}

// KeyHost knows the terminal's key sequences (termcap/terminfo): keycode().
// Without it keycode() answers "" ("the terminal defines no such key").
type KeyHost interface{ KeyCode(name string) string }

// TermHost reports the display size for columns() and lines(). Without it the
// documented defaults of 80x24 are used.
type TermHost interface{ Size() (cols, lines int) }

func (in *Interp) termSize() (int, int) {
	if t, ok := in.base().(TermHost); ok {
		return t.Size()
	}
	return 80, 24
}

// ---------------------------------------------------------------------------
// Optional capabilities used by the world/connection builtins (worlds.go,
// misc_state.go). A host implements only what it supports; a command that
// needs more says "not supported by this client".

// SockState is the state of a connection, in TF's order.
type SockState int

const (
	SockNew        SockState = iota // not started
	SockResolving                   // hostname lookup pending
	SockResolved                    // lookup done
	SockConnecting                  // connect pending
	SockConnected                   // connection established
	SockOpen                        // open without a connection
	SockZombie                      // connection dead, some text unseen
	SockDead                        // connection dead, all text seen
)

// SocketInfo describes one connection (a world with a socket).
type SocketInfo struct {
	World      string
	Host, Port string    // as connected to
	Addr       string    // numeric address ("" until resolved)
	State      SockState //
	Proxy      bool      // via a proxy
	Compressed bool      // MCCP active
	SSL        bool
	Subneg     bool      // in a telnet subnegotiation
	Login      bool      // auto-login in effect
	Cipher     string    // SSL cipher name
	NewLines   int       // unseen lines
	OldLines   int       // seen lines still in the background buffer
	Active     bool      // has unseen text
	WorldID    string    // the world record's stable id (filled from the world database when the host leaves it empty)
	ID         string    // the socket's own id, opaque, minted by the host ("" = the host does not use socket ids)
	Ordinal    int       // 1 for the first socket of a world, 2.. for the others; 0 = the host does not use it
	Label      string    // what /listsockets shows in the name column ("" = World, or "World (N)" for Ordinal > 1)
	NoSend     bool      // view-only: sends to this world are refused (see SetWorldNoSend)
	LastRecv   time.Time // last text received
	LastSend   time.Time // last text sent
}

// SocketHost lists connections (in TF's socket-list order, the first being
// what "/fg" with no argument selects). Without it, /listsockets reports no
// sockets and is_open()/is_connected() fall back to WorldHost.Connected.
type SocketHost interface {
	Sockets() []SocketInfo
}

// IdleHost reports keyboard idleness for idle() with no argument.
type IdleHost interface{ LastKeyboard() time.Time }

// ConnectOptions are the options of /connect.
type ConnectOptions struct {
	NoLogin    bool // -l
	Quiet      bool // -q
	SSL        bool // -x
	Foreground bool // -f
	Background bool // -b
	Another    bool // -a: open an additional socket to a world that already has a live one
}

// ConnectHost is a WorldHost that honors /connect's options. The world has
// already been defined (a "(unnamedN)" world for "/connect host port") in the
// Interp's world database; the host reads it with Interp.World.
type ConnectHost interface {
	ConnectWith(world string, opts ConnectOptions) error
}

// AnotherHost is a ConnectHost that can open an additional socket to a world that already has a
// live one (/connect -a). The Interp world record is shared: the new socket is attached to it
// (the engine never makes a second record for it). With no live socket for the world it behaves
// as ConnectWith. A host without it makes /connect -a "not supported by this client"; every other
// /connect behaves as before.
type AnotherHost interface {
	ConnectAnother(world string, opts ConnectOptions) error
}

// SocketIDHost is an optional extension of WorldHost for hosts that report several sockets for
// one world (SocketInfo.ID). The engine calls these instead of Disconnect/Foreground when the
// socket it resolved has a non-empty ID; for sockets without ids the plain WorldHost methods are
// used exactly as before.
type SocketIDHost interface {
	DisconnectSocket(id string) error
	ForegroundSocket(id string, quiet bool) error
	// ForegroundSocketID is the id of the socket in the foreground ("" = none or unknown).
	ForegroundSocketID() string
	// CurrentSocketID is the id of the socket the running trigger or command belongs to
	// ("" = unknown: the first socket of the current world is meant).
	CurrentSocketID() string
}

// ControlHost is an optional host interface: who controls (is allowed to run game effects on) the
// session of a world. world may be a socket address ("name#2"). id is the controller's label as the
// host wants scripts to see it (control() returns it unchanged); mine says this client holds
// control; ok is false when the world is unknown or the host cannot tell. See control(),
// control_mine() and the CONTROL hook.
type ControlHost interface {
	Controller(world string) (id string, mine bool, ok bool)
}

// FgHost is a WorldHost that can switch the foreground quietly (/fg -q).
type FgHost interface {
	ForegroundQuiet(world string, quiet bool) error
}

// RebootHost restarts the client in place, preserving its sessions when it
// can (TF's /reboot re-execs itself). Optional.
type RebootHost interface {
	// Reboot restarts the client. Interactive confirmation is the client's
	// business; force is true when -y was given.
	Reboot(force bool) error
}
