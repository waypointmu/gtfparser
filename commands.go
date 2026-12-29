package gtfparser

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type cmdFunc func(in *Interp, args string) Value

var builtinCmds = map[string]cmdFunc{}

func init() {
	for k, v := range map[string]cmdFunc{
		"set":    cmdSet,
		"setenv": cmdSetenv,
		"let":    cmdLet,
		"unset":  cmdUnset,
		"test":   cmdTest,
		"return": cmdReturn,
		"result": cmdResult,
		"break":  cmdBreak,
		"eval":   cmdEval,
		"send":   cmdSend,
		"load":   cmdLoad,
		"quit":   cmdQuit,
		"exit":   cmdExit,
		"export": cmdExport,
		"shift":  cmdShift,
	} {
		builtinCmds[k] = v
	}
}

func cmdSend(in *Interp, args string) Value {
	world := ""
	for {
		w, r := firstWord(args)
		if w == "-w" {
			world, args = firstWord(r)
			_, args = splitFirst(r)
			continue
		}
		if strings.HasPrefix(w, "-w") && len(w) > 2 {
			world, args = w[2:], r
			continue
		}
		if w == "-n" {
			args = r
			continue
		}
		break
	}
	return Bool(in.sendTo(world, args))
}

func splitFirst(s string) (string, string) { return firstWord(s) }

// nameValue splits "name=value" or "name value".
func nameValue(args string) (name, val string, has bool) {
	args = strings.TrimLeft(args, " \t")
	i := 0
	for i < len(args) && args[i] != ' ' && args[i] != '\t' && args[i] != '=' {
		i++
	}
	name = args[:i]
	if i >= len(args) {
		return name, "", false
	}
	if args[i] == '=' {
		return name, args[i+1:], true
	}
	return name, strings.TrimLeft(args[i:], " \t"), true
}

// varNameEnd is spanvar(): the length of the variable name at the start of s.
func varNameEnd(s string) int {
	i := 0
	for i < len(s) && (s[i] == '_' || s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z' || i > 0 && s[i] >= '0' && s[i] <= '9') {
		i++
	}
	return i
}

// setDelim is setdelim() in variable.c: it reads what follows the name in
// /set and /let. kind: -1 invalid, 0 no value, 1 a value (val).
func (in *Interp) setDelim(rest string) (kind int, val string) {
	switch {
	case rest == "":
		return 0, ""
	case rest[0] == ' ' || rest[0] == '\t':
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			// tf decides "no value" from the unexpanded text (see execOne).
			if in.rawSetValue {
				return 1, ""
			}
			return 0, ""
		}
		if rest[0] == '=' {
			in.warn("Warning: '=' following space is part of value.")
		}
		return 1, rest
	case rest[0] == '=':
		return 1, rest[1:]
	}
	return -1, ""
}

// varNameSpecial matches the names tf's looks_like_special_sub accepts.
func varNameSpecial(n string) bool {
	switch {
	case n == "R", n == "PL", n == "PR":
		return true
	case len(n) > 0 && (n[0] == 'L' || n[0] == 'P'):
		for _, c := range n[1:] {
			if c < '0' || c > '9' {
				return false
			}
		}
		return n[0] == 'L' || len(n) > 1
	}
	return false
}

func (in *Interp) setArgs(cmd, args string) (name, val string, kind int) {
	args = strings.TrimLeft(args, " \t")
	n := varNameEnd(args)
	name = args[:n]
	kind, val = in.setDelim(args[n:])
	if kind == -1 {
		j := 0
		for j < len(args) && args[j] != ' ' && args[j] != '\t' && args[j] != '=' {
			j++
		}
		old := in.curCmd
		in.curCmd = cmd // an invalid name falls through to the command proper, which is named
		in.warn("illegal variable name: %s", args[:j])
		in.curCmd = old
	}
	return
}

func cmdSet(in *Interp, args string) Value {
	if strings.TrimSpace(args) == "" {
		return Int(0)
	}
	name, val, kind := in.setArgs("SET", args)
	switch kind {
	case -1:
		return Int(0)
	case 0:
		if v, ok := in.globals[name]; ok {
			in.echo("% " + name + "=" + v.String())
			return Int(1)
		}
		in.echo("% " + name + " not set globally")
		return Int(0)
	}
	if !in.setGlobal(name, Str(val)) {
		return Int(0)
	}
	return Int(1)
}

// cmdSetenv is /setenv: /set that also exports the variable, so commands
// run by /sh, /quote ! and the like see it in their environment (tf's
// command_set with exportflag).
func cmdSetenv(in *Interp, args string) Value {
	if strings.TrimSpace(args) == "" {
		return Int(0)
	}
	name, val, kind := in.setArgs("SETENV", args)
	switch kind {
	case -1:
		return Int(0)
	case 0:
		if v, ok := in.globals[name]; ok {
			in.echo("% " + name + "=" + v.String())
			return Int(1)
		}
		in.echo("% " + name + " not set globally")
		return Int(0)
	}
	if !in.setGlobal(name, Str(val)) {
		return Int(0)
	}
	in.exported[name] = true
	return Int(1)
}

func cmdLet(in *Interp, args string) Value {
	if strings.TrimSpace(args) == "" {
		return Int(0)
	}
	name, val, kind := in.setArgs("LET", args)
	if kind == -1 {
		return Int(0)
	}
	if kind == 0 {
		if v, ok := in.fr.vars[name]; ok {
			in.echo("% " + name + "=" + v.String())
			return Int(1)
		}
		in.echo("% " + name + " not set locally")
		return Int(0)
	}
	if _, has := in.fr.vars[name]; !has {
		if _, g := in.globals[name]; g {
			in.FireHookArgs("SHADOW", name)
		}
	}
	in.fr.vars[name] = Str(val)
	return Int(1)
}

func cmdUnset(in *Interp, args string) Value {
	name := strings.TrimSpace(args)
	if sp, ok := specialVars[name]; ok && sp.kind == "pos" {
		in.warn("%s must be a positive integer, so can not be unset.", name)
		return Int(0)
	}
	o, ok := in.globals[name]
	if !ok {
		return Int(0)
	}
	delete(in.globals, name)
	in.fireVarChange(name, o.String(), "")
	return Int(1)
}

func cmdTest(in *Interp, args string) Value {
	v, _ := in.commandExpr(args)
	return v
}

// commandExpr evaluates the expression of /test, /return or /result. A syntax
// error gives 0 and the macro goes on; an error while evaluating gives 0 too,
// but abandons the macro (aborted) if the expression was not built by
// substitution, as in tf.
func (in *Interp) commandExpr(args string) (v Value, aborted bool) {
	fixed := in.fixedExpr
	in.fixedExpr = false
	parsed := in.parseExpr(args).err == nil
	v, err := in.evalExpr(args)
	if err == nil {
		return v, false
	}
	in.warn("%v", err)
	if fixed && parsed {
		in.abort()
		return Int(0), true
	}
	return Int(0), false
}

func cmdReturn(in *Interp, args string) Value {
	in.retv = Int(0)
	if strings.TrimSpace(args) != "" {
		v, aborted := in.commandExpr(args)
		if aborted {
			return v
		}
		in.retv = v
	}
	in.ctl = ctlReturn
	in.userRes = in.retv
	return in.retv
}

func cmdResult(in *Interp, args string) Value {
	v := cmdReturn(in, args)
	if !in.fr.asFunc && !in.aborted {
		in.echo(v.String())
	}
	return v
}

func cmdBreak(in *Interp, args string) Value {
	n := 1
	if w, _ := firstWord(args); w != "" {
		if k, err := strconv.Atoi(w); err == nil && k > 0 {
			n = k
		}
	}
	in.ctl, in.brk = ctlBreak, n
	return Int(0)
}

// cmdEval runs its text as a macro body: substitution happens as each
// statement executes (so inside a macro the text is substituted twice).
func cmdEval(in *Interp, args string) Value {
	level := ""
	if strings.HasPrefix(args, "-s") {
		w, r := firstWord(args)
		level, args = w[2:], r
	}
	return in.evalText(args, level == "0" || level == "off" || level == "literal")
}

// evalText is /eval and eval(): text run as a program of its own.
func (in *Interp) evalText(args string, literal bool) Value {
	if !in.enterLine() {
		return Int(0)
	}
	old := in.noExp
	defer func() { in.noExp = old }()
	in.noExp = literal
	in.pushFrame("", in.fr.text) // %0 is empty: the text is not a macro's
	in.fr.words, in.fr.offs, in.fr.regs = in.fr.parent.words, in.fr.parent.offs, in.fr.parent.regs
	in.fr.asFunc = in.fr.parent.asFunc
	in.inEval++
	res := in.execText(args)
	in.inEval--
	in.popFrame()
	if in.aborted {
		res = in.leaf(Int(0))
	}
	in.leaveLine()
	// the eval is a scope of its own: /return ends it (not the macro around it) and a
	// /break with no loop inside it does not reach a loop outside
	switch in.ctl {
	case ctlReturn:
		in.ctl, res = ctlNone, in.retv
	case ctlBreak:
		in.ctl, in.brk = ctlNone, 0
	}
	return res
}

func cmdQuit(in *Interp, args string) Value { in.Quit = true; return Int(1) }
func cmdExit(in *Interp, args string) Value {
	in.ctl = ctlExit
	in.exitReq = true // ends the /load that is running, if any
	return Int(1)
}

func (in *Interp) findFile(name string) (string, bool) {
	if filepath.IsAbs(name) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") {
		if strings.HasPrefix(name, "~/") {
			if h, err := os.UserHomeDir(); err == nil {
				name = filepath.Join(h, name[2:])
			}
		}
		_, err := in.fs().Stat(name)
		return name, err == nil
	}
	for _, d := range append([]string{"."}, in.LibDirs...) {
		p := filepath.Join(d, name)
		if st, err := in.fs().Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return name, false
}

// cmdLoad is /load [-qo] file. -o (once) is WaypointMU's: the file is skipped, with no error, when it has
// already been loaded by any means. The interpreter records every file it loads, under its full path,
// so the file needs no /loaded line. /require passes its arguments on, so /require -o works too.
func cmdLoad(in *Interp, args string) Value {
	quiet, once := false, false
	for strings.HasPrefix(args, "-") {
		var w string
		w, args = firstWord(args)
		for _, c := range w[1:] {
			switch c {
			case 'q':
				quiet = true
			case 'o':
				once = true
			default:
				return Int(0)
			}
		}
	}
	name := strings.TrimSpace(args)
	if !in.allow(OpFileRead, "/load", name) {
		return Int(0)
	}
	if name == "" {
		in.warn("/load: missing filename")
		return Int(0)
	}
	if quiet {
		in.quietLoad++
		defer func() { in.quietLoad-- }()
	}
	p, ok := in.findFile(name)
	if !ok {
		in.loadFail(name, cErr(syscall.ENOENT))
		return Int(0)
	}
	if st, err := in.fs().Stat(p); err == nil && st.IsDir() {
		in.loadFail(name, cErr(syscall.EISDIR))
		return Int(0)
	}
	if once && in.Loaded(p) {
		return Int(1)
	}
	in.FireHookEvent(HookEvent{Name: "LOAD", Args: []string{p}, NoMessage: in.quietLoad > 0})
	if err := in.LoadFile(p); err != nil {
		if err != errLoadAborted {
			in.loadFail(name, cErr(err))
		}
		return Int(0)
	}
	if once {
		in.markRequired(name)
	}
	return Int(1)
}

// canonPath is the name a file is recorded under: absolute, cleaned, symlinks resolved when they can be.
func canonPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		p = a
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}

// noteLoaded records that a file is being loaded, however it was asked for (/load, /require,
// /require_once, the startup files, a client's own LoadFile). It is recorded before the file runs,
// so a file that asks for itself again is skipped by /require_once rather than loaded in a loop.
func (in *Interp) noteLoaded(path string) {
	c := canonPath(path)
	if !in.loaded[c] {
		in.loadedOrder = append(in.loadedOrder, c)
	}
	in.loaded[c] = true
}

// Loaded reports whether the file at path has been loaded, by any means.
func (in *Interp) Loaded(path string) bool { return in.loaded[canonPath(path)] }

// LoadedFiles lists the files loaded so far, in the order they were first loaded.
func (in *Interp) LoadedFiles() []string { return append([]string(nil), in.loadedOrder...) }

// markRequired adds the file's name to tf's _loaded_libs, so that a later tf-style /require of the same
// name is skipped too.
func (in *Interp) markRequired(name string) {
	libs := in.expand("%{_loaded_libs}")
	if strings.Contains(libs, name) {
		return
	}
	in.dispatchLine("/set _loaded_libs="+strings.TrimSpace(libs+" "+name), func() bool { return true })
}

// loadFail reports a failed /load through the LOADFAIL hook, as tf does (the
// default message is an error line; a gagging hook, such as the one stdlib.tf
// installs around its optional local.tf, silences it).
func (in *Interp) loadFail(name, reason string) {
	old := in.curCmd
	in.curCmd = "LOAD"
	defer func() { in.curCmd = old }()
	in.FireHookArgs("LOADFAIL", name, reason)
}

// inLibDir reports whether path is inside one of the library directories.
func (in *Interp) inLibDir(path string) bool {
	for _, d := range in.LibDirs {
		if rel, err := filepath.Rel(d, path); err == nil && !strings.HasPrefix(rel, "..") {
			return true
		}
	}
	return false
}

// LoadFile executes a TF script file. A trailing backslash joins a line
// with the next (whose leading blanks are dropped); lines starting with ';'
// are comments.
func (in *Interp) LoadFile(path string) error {
	if m := in.limits.MaxLoadDeep; m > 0 && in.loadDepth >= m {
		return fmt.Errorf("%s: too many nested loads (limit %d)", path, m)
	}
	in.loadDepth++
	defer func() { in.loadDepth-- }()
	f, err := in.fs().Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in.noteLoaded(path)
	if in.inLibDir(path) {
		in.macs().libLoad++
		defer func() { in.mac.libLoad-- }()
	}
	if in.LibHome != "" {
		in.globals["TFLIBDIR"] = Str(in.LibHome)
	} else if len(in.LibDirs) > 0 {
		in.globals["TFLIBDIR"] = Str(in.LibDirs[0])
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 16<<10), 16<<20)
	var cur strings.Builder
	exited, failed := false, false
	oldName, oldStart, oldLine, oldCmd := in.loadName, in.loadStart, in.loadLine, in.curCmd
	in.loadName, in.curCmd = path, ""
	defer func() {
		in.loadName, in.loadStart, in.loadLine, in.curCmd = oldName, oldStart, oldLine, oldCmd
		in.ds().wd.pending, in.ds().wd.pendExt = "", nil
	}()
	lineNo, startNo, lastCmdLine := 0, 0, 0
	newCmd := true
	for sc.Scan() && !exited {
		l := strings.TrimRight(sc.Text(), "\r")
		lineNo++
		if newCmd {
			startNo = lineNo
		}
		if strings.HasPrefix(l, worldIDMarker) {
			// ";;; -i<id>" before a world line: the id of the next world defined (see EnableWorldIDs)
			if f := strings.Fields(l[len(worldIDMarker):]); len(f) > 0 && idUsable(strings.Trim(f[0], `"`)) {
				in.ds().wd.pending = strings.Trim(f[0], `"`)
			}
		}
		if strings.HasPrefix(l, worldExtMarker) {
			e := &worldExt{}
			if json.Unmarshal([]byte(l[len(worldExtMarker):]), e) == nil {
				in.ds().wd.pendExt = e
			}
		}
		if l != "" && (l[0] == ';' || l[0] == '#') {
			continue // a comment: ';' or '#' in the first column (also inside a continued line)
		}
		t := strings.TrimLeft(l, " \t")
		if t != "" {
			if newCmd && (l[0] == ' ' || l[0] == '\t') && lastCmdLine > 0 {
				in.Warn(fmt.Sprintf("%s: line %d: Warning: possibly missing trailing \\", path, lastCmdLine))
			}
			lastCmdLine = lineNo
			cur.WriteString(t)
			// a trailing backslash continues the line unless it follows a '%' (tf's do_file_load)
			if strings.HasSuffix(t, "\\") {
				if len(t) < 2 || t[len(t)-2] != '%' {
					s := cur.String()
					cur.Reset()
					cur.WriteString(s[:len(s)-1])
					newCmd = false
					continue
				}
			} else if strings.HasSuffix(strings.TrimRight(t, " \t"), "\\") {
				in.loadStart, in.loadLine = startNo, lineNo
				in.curCmd = oldCmd // the loader's own diagnostics name the command that loads
				in.warn("Warning: whitespace following final '\\'")
				in.curCmd = ""
			}
		} else {
			lastCmdLine = 0
		}
		newCmd = true
		if cur.Len() == 0 {
			continue
		}
		line := cur.String()
		if line[0] != '/' {
			in.loadStart, in.loadLine = startNo, lineNo
			in.curCmd = oldCmd
			in.warn("Invalid command. Aborting.")
			in.curCmd = ""
			failed = true
			break
		}
		cur.Reset()
		in.depth = 0
		in.loadStart, in.loadLine = startNo, lineNo
		in.exitReq = false
		in.Exec(line)
		if in.exitReq {
			exited = true
			in.exitReq = false
		}
		in.ctl = ctlNone
	}
	if cur.Len() > 0 {
		in.Warn(fmt.Sprintf("%s: line %d: last command is incomplete because of trailing \\", path, lastCmdLine))
	}
	if failed {
		return errLoadAborted
	}
	return sc.Err()
}

var errLoadAborted = errors.New("load aborted")

// /export name... marks variables for export to child processes (/sh, /quote !).
func cmdExport(in *Interp, args string) Value {
	n := strings.TrimSpace(args)
	if _, has := in.globals[n]; !has {
		in.warn("%s not defined.", n)
		return Int(0)
	}
	in.exported[n] = true
	return Int(1)
}

// childEnv is the environment given to shell commands: the process
// environment plus variables the script exported.
func (in *Interp) childEnv() []string {
	env := environ(in.noEnv)
	for n := range in.exported {
		if v, ok := in.lookup(n); ok {
			env = append(env, n+"="+v.String())
		}
	}
	return env
}
