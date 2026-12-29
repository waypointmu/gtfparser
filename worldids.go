package gtfparser

// Stable world ids, temp-world allocation, view-only worlds and socket events.
// Everything here is opt-in: with ids off (the default) nothing is minted, saved or printed
// differently from stock TinyFugue behaviour.

import (
	"crypto/rand"
	"strconv"
	"strings"
)

const worldIDMarker = ";;; -i"

// worldExtMarker starts the comment line /saveworld writes before a world that
// has a link, options or its own charset: addworld() cannot carry them.
const worldExtMarker = ";;; -x"

func idUsable(id string) bool {
	return id != "" && !strings.ContainsAny(id, " \t\r\n\"\\")
}

// mintWorldID returns "w_" plus 12 random characters not used by any world.
func mintWorldID(db *worldDB) string {
	const alpha = "0123456789abcdefghijklmnopqrstuvwxyz"
	for {
		b := make([]byte, 12)
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		for i := range b {
			b[i] = alpha[int(b[i])%len(alpha)]
		}
		id := "w_" + string(b)
		dup := false
		for _, w := range db.worlds {
			if w.ID == id {
				dup = true
			}
		}
		if !dup {
			return id
		}
	}
}

// EnableWorldIDs turns stable world ids on or off. On: every world without an id gets one now
// and every new world gets one when defined, /saveworld writes a ";;; -i<id>" line before each
// world, and ids are saved with the state. Off (the default): no id is minted and /saveworld
// output is the stock TinyFugue text. Ids a host supplies or that were loaded are kept either way.
func (in *Interp) EnableWorldIDs(on bool) {
	db := &in.ds().wd
	db.ids = on
	if on {
		for _, w := range db.worlds {
			if w.ID == "" {
				w.ID = mintWorldID(db)
			}
		}
	}
}

// WorldIDsEnabled reports whether EnableWorldIDs(true) is in effect.
func (in *Interp) WorldIDsEnabled() bool { return in.ds().wd.ids }

// AllocTempWorld is the call peer-opened and relay sessions use, so the engine owns name
// collisions. It returns the existing world at the same host, port and SSL setting whose name is
// want (a saved world first, then a temp one, also a temp one named want-N), or else defines a
// Temp world at that address with a unique name derived from want (want, want-2, want-3, ...;
// "(unnamedN)" if want is empty). Spaces in want become "-". Errors: ErrWorldInvalid for a blank
// host or port.
func (in *Interp) AllocTempWorld(host, port, want string, ssl bool) (WorldInfo, error) {
	return in.AllocTempWorldFor(host, port, want, ssl, false)
}

// AllocTempWorldFor is AllocTempWorld with the "another socket" case. With another set (the
// session is an additional socket to a game the client already has), a world record at the same
// host, port and SSL setting is reused whatever its name (the one named want first, then a saved
// world, then a temp one) and no second record is made; only when there is none does it define a
// new temp world as AllocTempWorld does. With another false it is AllocTempWorld.
func (in *Interp) AllocTempWorldFor(host, port, want string, ssl, another bool) (WorldInfo, error) {
	if host == "" || port == "" {
		return WorldInfo{}, &worldErr{ErrWorldInvalid, "host and port are required"}
	}
	db := &in.ds().wd
	want = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return '-'
		}
		return r
	}, want)
	want = strings.TrimLeft(want, "(")
	if strings.EqualFold(want, "default") {
		want = ""
	}
	same := func(w *World) bool {
		return strings.EqualFold(w.Host, host) && w.Port == port && w.SSL == ssl
	}
	if want != "" {
		for _, temp := range []bool{false, true} {
			for _, w := range db.worlds {
				if w.Temp == temp && same(w) && (strings.EqualFold(w.Name, want) ||
					(temp && isNumberedName(w.Name, want))) {
					return *touchRev(w), nil
				}
			}
		}
	}
	if another {
		var pick *World
		for _, temp := range []bool{false, true} {
			for _, w := range db.worlds {
				if w.Temp == temp && same(w) && !strings.EqualFold(w.Name, "default") && pick == nil {
					pick = w
				}
			}
		}
		if pick != nil {
			return *touchRev(pick), nil
		}
	}
	name := want
	for n := 2; name != "" && db.find(name) != nil && strings.EqualFold(db.find(name).Name, name); n++ {
		name = want + "-" + strconv.Itoa(n)
	}
	flags := ""
	if ssl {
		flags = "x"
	}
	w := in.newWorld(name, "", host, port, "", "", "", flags, "", true)
	if w == nil {
		return WorldInfo{}, &worldErr{ErrWorldInvalid, "cannot define temp world " + name}
	}
	return *touchRev(w), nil
}

func isNumberedName(name, base string) bool {
	if len(name) <= len(base)+1 || !strings.EqualFold(name[:len(base)], base) || name[len(base)] != '-' {
		return false
	}
	_, err := strconv.Atoi(name[len(base)+1:])
	return err == nil
}

// SetWorldNoSend marks a world view-only (an admin's mirror session) or clears the mark. While
// set, the engine's send paths (/send, bare lines, macros, triggers, /repeat, hooks, the Send
// method) refuse with a warning and send nothing. A host that writes to its connection itself
// must also consult WorldNoSend. The mark is runtime state: it follows a rename, is dropped when
// the world is deleted, and is not saved.
func (in *Interp) SetWorldNoSend(name string, on bool) {
	db := &in.ds().wd
	if name == "" {
		name = db.cur
	}
	k := fold(name)
	if on {
		if db.noSend == nil {
			db.noSend = map[string]bool{}
		}
		db.noSend[k] = true
	} else {
		delete(db.noSend, k)
	}
}

// WorldNoSend reports whether sends to world ("" = the current world) are refused: the mark of
// SetWorldNoSend or SocketInfo.NoSend on its socket.
func (in *Interp) WorldNoSend(world string) bool {
	db := &in.ds().wd
	if world == "" {
		world = db.cur
	}
	if world == "" {
		return false
	}
	if db.noSend[fold(world)] {
		return true
	}
	if s, ok := in.sockOf(world); ok && s.NoSend {
		return true
	}
	return false
}

// hostSend is the one place the engine hands a line to the host.
func (in *Interp) hostSend(world, text string) bool {
	if in.WorldNoSend(world) {
		w := world
		if w == "" {
			w = in.CurrentWorld()
		}
		in.warn("%s: view-only world, line not sent", w)
		return false
	}
	if in.autoDepth > 0 && in.automationHeld(world) {
		return false
	}
	return in.Host.Send(world, text)
}

// SetWorldAutomationPaused pauses or resumes the game-effect automation of a world ("" = the
// current world). While paused, a line that a trigger, a timer (/repeat, /quote) or a hook (and any
// macro they call) tries to send is not sent, quietly: only AutomationSuppressed counts it. A line
// typed by the player, and the aliases it runs, still go out, and display effects (gag, hilite,
// substitution) are not affected. A host pauses a world whose session another client controls
// (docs/design 38, section 3) and resumes it when control returns. The mark is runtime state: it
// follows a rename, is dropped when the world is deleted, and is not saved. Resuming resets the
// count.
func (in *Interp) SetWorldAutomationPaused(name string, on bool) {
	db := &in.ds().wd
	if name == "" {
		name = db.cur
	}
	k := autoKey(name)
	if k == "" {
		return
	}
	if !on {
		delete(db.autoPaused, k)
		return
	}
	if db.autoPaused == nil {
		db.autoPaused = map[string]int{}
	}
	if _, ok := db.autoPaused[k]; !ok {
		db.autoPaused[k] = 0
	}
}

// WorldAutomationPaused reports whether the world's automation is paused ("" = the current world).
func (in *Interp) WorldAutomationPaused(name string) bool {
	_, ok := in.ds().wd.autoPaused[in.autoWorldKey(name)]
	return ok
}

// AutomationSuppressed is how many sends of a paused world's automation were held back since it was
// paused (0 when it is not paused).
func (in *Interp) AutomationSuppressed(name string) int {
	return in.ds().wd.autoPaused[in.autoWorldKey(name)]
}

// autoKey is the key of a world or socket address ("name#2" is the world "name").
func autoKey(name string) string {
	if i := strings.LastIndexByte(name, '#'); i > 0 {
		if _, err := strconv.Atoi(name[i+1:]); err == nil {
			name = name[:i]
		}
	}
	return fold(name)
}

func (in *Interp) autoWorldKey(name string) string {
	if name == "" {
		name = in.ds().wd.cur
	}
	return autoKey(name)
}

// automationHeld counts and reports a send of paused automation.
func (in *Interp) automationHeld(world string) bool {
	db := &in.ds().wd
	if len(db.autoPaused) == 0 {
		return false
	}
	k := in.autoWorldKey(world)
	if _, ok := db.autoPaused[k]; !ok {
		return false
	}
	db.autoPaused[k]++
	return true
}

// SocketEvent tells the Notifier about a connection's life: op is "add", "state" or "remove".
// The event is Kind "socket" with Args op, world name, world id ("" if unknown) and the numeric
// SockState. The engine does not own sockets, so the host calls this where it opens, changes and
// closes them.
func (in *Interp) SocketEvent(op string, s SocketInfo) {
	id := s.WorldID
	if id == "" {
		if w := in.ds().wd.find(s.World); w != nil && s.World != "" {
			id = w.ID
		}
	}
	in.notify("socket", op, s.World, id, strconv.Itoa(int(s.State)))
}

// WorldSockets is the host's socket list with SocketInfo.WorldID filled in from the world
// database where the host left it empty.
func (in *Interp) WorldSockets() []SocketInfo { return in.sockets() }

// ---------------------------------------------------------------- /addworld

// splitAddworld splits like the web client's world file reader: double quotes group, a backslash
// escapes.
func splitAddworld(s string) ([]string, bool) {
	var out []string
	var cur strings.Builder
	inq, has := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				cur.WriteByte('\n')
			case '"', '\\':
				cur.WriteByte(s[i])
			default:
				cur.WriteByte('\\')
				cur.WriteByte(s[i])
			}
			has = true
		case c == '"':
			inq, has = !inq, true
		case (c == ' ' || c == '\t') && !inq:
			if has {
				out, has = append(out, cur.String()), false
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	if inq {
		return nil, false
	}
	if has {
		out = append(out, cur.String())
	}
	return out, true
}

// cmdAddworld is /addworld [-Ttype] [-pxe] [-s<src>] [-i<id>] [-n<name>] [-g<game>] [-o<k>=<v>]
// name [char pass] host port [file]. The first three are stock TinyFugue; the rest are the
// extensions the web client's world file uses. Unknown switches are warned about and ignored.
func cmdAddworld(in *Interp, args string) Value {
	f, ok := splitAddworld(strings.TrimSpace(args))
	if !ok {
		in.warn("/addworld: unbalanced quotes")
		return Int(0)
	}
	var typ, src, flags string
	ext := worldExt{}
	set := func(k, v string) {
		if ext.Opts == nil {
			ext.Opts = map[string]string{}
		}
		ext.Opts[k] = v
	}
	for end := false; !end && len(f) > 0 && strings.HasPrefix(f[0], "-") && len(f[0]) > 1; {
		opt := f[0]
		f = f[1:]
		switch {
		case opt == "--":
			end = true
		case strings.HasPrefix(opt, "-T"):
			typ = strings.Trim(opt[2:], `"'`)
		case strings.HasPrefix(opt, "-s"):
			src = opt[2:]
		case strings.HasPrefix(opt, "-i"):
			ext.ID = opt[2:]
		case strings.HasPrefix(opt, "-g"):
			set("game_type", opt[2:])
		case strings.HasPrefix(opt, "-n"):
			set("name", opt[2:])
		case strings.HasPrefix(opt, "-o"):
			if k, v, found := strings.Cut(opt[2:], "="); found && k != "" {
				set(k, v)
			} else {
				in.warn("/addworld: ignoring switch %s (want -o<key>=<value>)", opt)
			}
		case strings.Trim(opt, "-pxe") == "":
			flags += opt[1:]
		default:
			in.warn("/addworld: ignoring unknown switch %s", opt)
		}
	}
	if g, ssl := expandAddress(f); len(g) != len(f) {
		f = g
		if ssl && !strings.Contains(flags, "x") {
			flags += "x"
		}
	}
	var name, char, pass, host, port, mfile string
	switch {
	case len(f) >= 1 && strings.EqualFold(f[0], "default") && len(f) <= 4:
		name = f[0]
		if len(f) > 1 {
			char = f[1]
		}
		if len(f) > 2 {
			pass = f[2]
		}
		if len(f) > 3 {
			mfile = f[3]
		}
	case len(f) == 3 || len(f) == 4:
		name, host, port = f[0], f[1], f[2]
		if len(f) == 4 {
			mfile = f[3]
		}
	case len(f) == 5 || len(f) == 6:
		name, char, pass, host, port = f[0], f[1], f[2], f[3], f[4]
		if len(f) == 6 {
			mfile = f[5]
		}
	default:
		in.warn("/addworld: usage: /addworld [-T<type>] [-pxe] [-s<src>] name [char pass] host port [file]")
		return Int(0)
	}
	if !in.allow(OpNewWorld, "/addworld", name) {
		return Int(0)
	}
	for _, c := range flags {
		if !strings.ContainsRune("pxe", c) {
			in.warn("/addworld: ignoring flag %c", c)
		}
	}
	return Bool(in.newWorldExt(name, typ, host, port, char, pass, mfile, flags, src, false, &ext) != nil)
}

func init() { builtinCmds["addworld"] = cmdAddworld }
