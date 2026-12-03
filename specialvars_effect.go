package gtfparser

// Special variables that change what the core itself shows: %qecho and
// %secho (with their prefixes and attributes) and %mecho_attr. The others
// a script may set are read where the behaviour lives (%quiet by /connect,
// %lpquote by the process scheduler, %prompt_wait by the clients).

import "time"

// PromptWait is %prompt_wait: how long a client waits for the rest of an
// unterminated line before it treats the line as a prompt (tf's prompt_wait,
// 0.25 seconds unless set).
func (in *Interp) PromptWait() time.Duration {
	v, ok := in.globals["prompt_wait"]
	if !ok {
		return 250 * time.Millisecond
	}
	f := v.Float()
	if f < 0 {
		f = 0
	}
	return time.Duration(f * float64(time.Second))
}

// echoStyled shows a message line with the display attributes held in the
// variable attrVar (tf's tfprintf(tferr, "%S%A", ..., getattrvar(...))); a
// variable that is unset or holds no attribute leaves the line plain.
func (in *Interp) echoStyled(text, attrVar string) {
	if s := in.globals[attrVar].String(); s != "" {
		if a, _, err := in.attrCtx().Parse(s, 0); err == nil && a != 0 {
			in.echoAttr(AttrString{Text: text, Attr: a})
			return
		}
	}
	in.Host.Echo(text)
}

// onPrompt reports whether process p steps when a prompt arrives rather than
// on its timer: /quote -P and /repeat -P, and every process while %lpquote
// is on (tf's runall: promptable = lpquote || ptime == PTIME_PROMPT).
func (in *Interp) onPrompt(p *Proc) bool { return p.OnPromp || in.varOn("lpquote") }

// sechoLine is %secho: show a line sent to world, after %sprefix, in
// %secho_attr (tf's handle_send echo). Unlike tf, nothing is shown while the
// world's server has echo off: that line is a password.
func (in *Interp) sechoLine(world, text string) {
	if in.varOn("secho") && in.LocalEcho(world) {
		in.echoStyled(in.globals["sprefix"].String()+text, "secho_attr")
	}
}

// sendTo sends text to world ("" = the current one) through the host and,
// when it went, shows it as %secho asks.
func (in *Interp) sendTo(world, text string) bool {
	if !in.Host.Send(world, text) {
		return false
	}
	in.sechoLine(world, text)
	return true
}
