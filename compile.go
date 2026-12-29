package gtfparser

import (
	"fmt"
	"strings"
)

// Structural check of a statement list, the part of tf's compiler (list() in
// expand.c) that decides whether /if, /while and friends are well formed. A
// macro body or typed line that is not well formed is not run at all: tf
// prints one diagnostic and drops it. The check runs once per distinct text
// (the result is cached next to the split statements) and its diagnostics are
// replayed each time the text runs.

type blockKind int

const (
	bOuter blockKind = iota
	bIf
	bElseif
	bThen
	bElse
	bWhile
	bDo
)

func (b blockKind) label() string {
	switch b {
	case bIf:
		return "IF"
	case bElseif:
		return "ELSEIF"
	case bThen:
		return "THEN"
	case bElse:
		return "ELSE"
	case bWhile:
		return "WHILE"
	case bDo:
		return "DO"
	}
	return ""
}

// stmtKeywords are the words of /if and /while, which are no commands.
var stmtKeywords = map[string]bool{"if": true, "then": true, "else": true, "elseif": true, "endif": true,
	"while": true, "do": true, "done": true, "break": true}

// blankStmt marks a statement that tf sends as a blank line to the server
// (the statement left empty after "/if (cond)" or "/else" when "%;" follows).
const blankStmt = "\x01"

// emptyStmt stands for a statement written empty ("%;%;", a body with nothing
// in it): tf sends an empty line for it. Unlike blankStmt it has a row of its
// own in SplitBody.
const emptyStmt = "\x02"

// cmdsubText is the text of a $( ... ) as tf compiles it: a separator just before
// the ")" leaves an empty statement, which is sent.
func cmdsubText(cmd string) string {
	parts := splitList(cmd)
	if n := len(parts); n > 1 && trimBlank(strings.TrimPrefix(parts[n-1], "\x00")) == "" {
		return cmd + "%;"
	}
	return cmd
}

type compiled struct {
	stmts  []string
	diags  []string // messages, replayed by every run (a "Warning: " prefix is part of the text)
	failed bool
	rows   []int // rows in SplitBody of the text (debug hook), computed on first use
}

var ctlKeywords = map[string]bool{
	"break": true, "do": true, "done": true, "else": true, "elseif": true, "endif": true,
	"if": true, "then": true, "while": true,
}

// specialKeywords are the keywords tf treats as special commands (not pipeable).
var specialKeywords = map[string]bool{
	"break": true, "do": true, "done": true, "else": true, "elseif": true, "endif": true,
	"if": true, "let": true, "result": true, "return": true, "set": true, "setenv": true,
	"test": true, "then": true, "while": true,
}

// foundText is error_text() in expand.c: the token at the start of s.
func foundText(s string) string {
	if s == "" {
		return "end of body"
	}
	end := 1
	c := s[0]
	if isAlnumByte(c) || c == '"' || c == '\'' || c == '`' || c == '/' {
		for end < len(s) && isAlnumByte(s[end]) {
			end++
		}
	}
	return "'" + s[:end] + "'"
}

// compileStmts checks a statement list. subst says the text will be run with
// substitution, so malformed substitutions reject it too.
func (in *Interp) compileStmts(stmts []string, cmdsub, subst bool) *compiled {
	c := &compiled{stmts: stmts}
	var out []string
	cur := bOuter
	var stack []blockKind
	fail := func(f string, a ...any) { c.diags = append(c.diags, fmt.Sprintf(f, a...)); c.failed = true }
	warn := func(f string, a ...any) { c.diags = append(c.diags, "Warning: "+fmt.Sprintf(f, a...)) }
	unexpected := func(kw string) {
		where := cur.label() + " block"
		switch cur {
		case bThen:
			where = "IF body"
		case bDo:
			where = "WHILE body"
		case bOuter:
			where = "outer block"
		}
		fail("unexpected /%s in %s", strings.ToUpper(kw), where)
	}
	endFound := func() string {
		if cmdsub {
			return "')'"
		}
		return "end of body"
	}
	for i := 0; i < len(stmts) && !c.failed; i++ {
		st := stmts[i]
		pipeIn := strings.HasPrefix(st, "\x00")
		st = strings.TrimLeft(strings.TrimPrefix(st, "\x00"), " \t\r\n")
		nextSep := ""
		if i+1 < len(stmts) {
			nextSep = "%;"
			if strings.HasPrefix(stmts[i+1], "\x00") {
				nextSep = "%|"
			}
		}
		out = append(out, stmts[i])
		// an empty statement is sent; what follows the last separator is not one
		if st == "" && (len(stmts) == 1 || i+1 < len(stmts)) {
			if pipeIn {
				out[len(out)-1] = "\x00" + emptyStmt
			} else {
				out[len(out)-1] = emptyStmt
			}
		}
		r := st
		isCmd, special := false, false
		first := true
		var pushedBlank bool
		for {
			r = strings.TrimLeft(r, " \t")
			if r == "" {
				break
			}
			isCmd = false
			if cur == bIf || cur == bElseif || cur == bWhile {
				if r[0] != '/' || strings.HasPrefix(r, "//") {
					if r[0] == '(' {
						p := &exprParser{in: in, s: r[1:], kind: "expression"}
						_, err := p.parseComma()
						c.diags = append(c.diags, p.warns...)
						if err != nil {
							fail("%v", err)
							break
						}
						p.ws()
						if p.pos >= len(p.s) || p.s[p.pos] != ')' {
							p.kind = "condition"
							fail("%v", p.syntaxErr("operator or ')'"))
							break
						}
						r = strings.TrimLeft(p.s[p.pos+1:], " \t")
						if r == "" && nextSep != "" {
							warn("\"%s\" following \"/%s (...)\" sends blank line to server, which is probably not what was intended.", nextSep, cur.label())
							pushedBlank = true
						}
						if cur == bWhile {
							cur = bDo
						} else {
							cur = bThen
						}
						first = false
						continue
					}
					warn("statement starting with %s in /%s condition sends text to server, which is probably not what was intended.", foundText(r), cur.label())
				}
			}
			if r[0] == '/' && !strings.HasPrefix(r, "//") {
				isCmd = true
				kw, rest := kwSplit(r[1:])
				lk := strings.ToLower(kw)
				if specialKeywords[lk] {
					special = true
				}
				old := cur
				if at := strings.TrimLeft(lk, "!"); strings.HasPrefix(at, "@") && !strings.ContainsAny(at, "%$\\") {
					name := at[1:] // "/@!x" looks for a builtin "!x"
					if _, ok := in.cmds[name]; !ok && name != "" && !specialKeywords[name] && !stmtKeywords[name] {
						fail("%s: not a builtin command", kw[strings.IndexByte(kw, '@')+1:])
						break
					}
				}
				switch lk {
				case "if", "while":
					stack = append(stack, cur)
					if lk == "if" {
						cur = bIf
					} else {
						cur = bWhile
					}
					r = rest
					first = false
					pushedBlank = pushedBlank || strings.TrimSpace(rest) == "" && nextSep != ""
					continue
				case "then":
					if old != bIf && old != bElseif {
						unexpected(lk)
						break
					}
					cur = bThen
					r, first = rest, false
					pushedBlank = pushedBlank || strings.TrimSpace(rest) == "" && nextSep != ""
					continue
				case "do":
					if old != bWhile {
						unexpected(lk)
						break
					}
					cur = bDo
					r, first = rest, false
					pushedBlank = pushedBlank || strings.TrimSpace(rest) == "" && nextSep != ""
					continue
				case "else", "elseif":
					if old != bThen {
						unexpected(lk)
						break
					}
					if lk == "else" {
						cur = bElse
						if strings.TrimSpace(rest) == "" && nextSep != "" {
							warn("\"%s\" following \"/ELSE\" sends blank line to server, which is probably not what was intended.", nextSep)
							pushedBlank = true
						}
					} else {
						cur = bElseif
						pushedBlank = pushedBlank || strings.TrimSpace(rest) == "" && nextSep != ""
					}
					r, first = rest, false
					continue
				case "endif", "done":
					if (lk == "endif" && old != bThen && old != bElse) || (lk == "done" && old != bDo) {
						unexpected(lk)
						break
					}
					cur = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					rest = strings.TrimLeft(rest, " \t")
					if rest != "" {
						fail("macro syntax error: expected end of statement after /%s, found %s.  (Possibly missing '%%;')", lk, foundText(rest))
					}
					r = ""
					continue
				case "break":
					rest = strings.TrimLeft(rest, " \t")
					if rest != "" {
						j := 0
						if rest[0] == '+' || rest[0] == '-' {
							j++
						}
						k := j
						for k < len(rest) && rest[k] >= '0' && rest[k] <= '9' {
							k++
						}
						if k == j || strings.TrimLeft(rest[:k], "+-0") == "" {
							fail("/BREAK syntax error: expected positive integer, found %s.", foundText(rest))
							break
						}
						rest = rest[k:]
					}
					r, first = rest, false
					continue
				case "return", "result":
					if cmdsub {
						fail("/%s may be called only directly from a macro, not in $() command substitution.", strings.ToUpper(lk))
					}
				}
				if c.failed {
					break
				}
			} else if pipeIn && first {
				fail("Piping input to a server command is not allowed.")
				break
			}
			// an ordinary statement runs to the end of the list element
			if !c.failed {
				var diags []string
				var bad bool
				if subst {
					diags, bad = in.subDiags(r, nextSep)
				} else {
					diags = in.cmdsubDiags(r)
					bad = len(diags) > 0 && strings.HasPrefix(diags[len(diags)-1], "unmatched (")
				}
				c.diags = append(c.diags, diags...)
				c.failed = c.failed || bad
			}
			r = ""
			break
		}
		if c.failed {
			break
		}
		if pushedBlank {
			out = append(out, blankStmt)
		}
		if nextSep == "%|" {
			if !isCmd {
				fail("Piping output of a server command is not allowed.")
			} else if special {
				fail("Piping output of a special command is not allowed.")
			}
		}
	}
	if !c.failed {
		if n := len(stmts); n > 0 && strings.HasPrefix(stmts[n-1], "\x00") && strings.TrimSpace(strings.TrimPrefix(stmts[n-1], "\x00")) == "" {
			fail("'%%|' must be followed by another command.")
		}
	}
	if !c.failed && cur != bOuter {
		exp := "/endif"
		switch cur {
		case bIf, bElseif:
			exp = "/then"
		case bWhile:
			exp = "/do"
		case bDo:
			exp = "/done"
		}
		fail("macro syntax error: expected %s, found %s.", exp, endFound())
	}
	c.stmts = out
	return c
}

// kwSplit cuts the keyword (up to a blank, '%' or ')') from the text after
// a statement's slash.
func kwSplit(s string) (kw, rest string) {
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '%' && s[i] != ')' && s[i] != '(' {
		i++
	}
	return s[:i], s[i:]
}

// cmdsubDiags checks the $( ... ) substitutions of a statement.
func (in *Interp) cmdsubDiags(s string) []string {
	var out []string
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '$':
			if i+1 < len(s) && s[i+1] == '(' {
				end := matchCloseCmd(s, i+1)
				if end < 0 {
					return out
				}
				inner := s[i+2 : end]
				sub := in.compileStmts(splitList(inner), true, false)
				out = append(out, sub.diags...)
				if sub.failed {
					out = append(out, "unmatched (")
					return out
				}
				i = end
			}
		}
	}
	return out
}

// subDiags checks the substitutions of a statement, which tf compiles with the
// whole body: a malformed one, or a syntax error in $[...], means nothing runs.
// failed reports that; sep is the separator that ended the statement.
func (in *Interp) subDiags(s, sep string) (diags []string, failed bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			continue
		}
		if c != '%' && c != '$' {
			continue
		}
		if i+1 < len(s) && s[i+1] == c { // "%%", "$$": literal
			for i+1 < len(s) && s[i+1] == c {
				i++
			}
			continue
		}
		n, kind, arg := parseSub(s[i:])
		if n == 0 {
			continue
		}
		var inner []string
		switch kind {
		case subErr:
			// tf scans on into the separator, and names what it found there
			if sep != "" && arg == "unmatched { or bad substitution" && !strings.HasSuffix(s, "}") {
				arg = "unmatched { or illegal character '%'"
			}
			return append(diags, arg), true
		case subBrace:
			if _, def, ok := splitSelector(arg); ok {
				inner, failed = in.subDiags(def, sep)
			}
		case subMacro:
			inner, failed = in.subDiags(arg, sep)
		case subExpr:
			if err := in.parseExpr(arg).err; err != nil {
				msg := strings.Replace(err.Error(), "expected end of expression", "expected operator or ']'", 1)
				msg = strings.Replace(msg, "found end of body.", "found ']'.", 1)
				return append(diags, msg), true
			}
		case subCmd:
			sub := in.compileStmts(splitList(arg), true, true)
			inner, failed = sub.diags, sub.failed
			if failed && len(inner) > 0 && !strings.HasPrefix(inner[len(inner)-1], "unmatched") {
				inner = append(inner, "unmatched (")
			}
		}
		diags = append(diags, inner...)
		if failed {
			return diags, true
		}
		i += n - 1
	}
	return diags, false
}
