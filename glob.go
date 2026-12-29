package gtfparser

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// TF glob: * ? [set] [^set] {word|word|...} and \ escapes. Matching ignores
// case. A {...} group matches whole words: it must start at the beginning of
// the string or after a space, and end before a space or the end of string.

type gtok struct {
	kind byte // 'c' char, '*', '?', '[' set, '{' words
	r    rune
	set  []rune // set: pairs lo,hi
	neg  bool
	alts []*gpat
}

type gpat struct {
	toks []gtok
	flat bool // no {...}: matched iteratively, without closures
	word bool // inside {...}: wildcards do not match spaces
}

func parseGlob(p string) *gpat {
	g := &gpat{flat: true}
	defer func() {
		for i := range g.toks {
			if g.toks[i].kind == '{' {
				g.flat = false
			}
		}
	}()
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		switch c := rs[i]; c {
		case '*':
			g.toks = append(g.toks, gtok{kind: '*'})
		case '?':
			g.toks = append(g.toks, gtok{kind: '?'})
		case '\\':
			if i+1 < len(rs) {
				i++
			}
			g.toks = append(g.toks, gtok{kind: 'c', r: rs[i]})
		case '[':
			j := i + 1
			t := gtok{kind: '['}
			if j < len(rs) && rs[j] == '^' {
				t.neg = true
				j++
			}
			first := true
			for j < len(rs) && (rs[j] != ']' || first) {
				first = false
				lo := rs[j]
				if lo == '\\' && j+1 < len(rs) {
					j++
					lo = rs[j]
				}
				hi := lo
				if j+2 < len(rs) && rs[j+1] == '-' && rs[j+2] != ']' {
					hi = rs[j+2]
					j += 2
				}
				t.set = append(t.set, lo, hi)
				j++
			}
			if j >= len(rs) { // unterminated: literal '['
				g.toks = append(g.toks, gtok{kind: 'c', r: '['})
				continue
			}
			g.toks = append(g.toks, t)
			i = j
		case '{':
			j := i + 1
			depth := 0
			for j < len(rs) && !(rs[j] == '}' && depth == 0) {
				if rs[j] == '\\' {
					j++
				} else if rs[j] == '[' {
					depth++
				} else if rs[j] == ']' && depth > 0 {
					depth--
				}
				j++
			}
			if j >= len(rs) {
				g.toks = append(g.toks, gtok{kind: 'c', r: '{'})
				continue
			}
			t := gtok{kind: '{'}
			for _, a := range splitUnescaped(string(rs[i+1:j]), '|') {
				ap := parseGlob(a)
				ap.word = true
				t.alts = append(t.alts, ap)
			}
			g.toks = append(g.toks, t)
			i = j
		default:
			g.toks = append(g.toks, gtok{kind: 'c', r: c})
		}
	}
	return g
}

func splitUnescaped(s string, sep rune) []string {
	var out []string
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			b.WriteRune(rs[i])
			i++
			b.WriteRune(rs[i])
			continue
		}
		if rs[i] == sep {
			out = append(out, b.String())
			b.Reset()
			continue
		}
		b.WriteRune(rs[i])
	}
	return append(out, b.String())
}

// foldEq compares literal pattern characters, ignoring case. tf itself folds
// with tolower() on bytes and so only folds A-Z; we deliberately fold other
// alphabets too, as regexp patterns do (*москва* matches Москва). An ASCII
// character only ever equals another ASCII character.
func foldEq(a, b rune) bool {
	if a == b {
		return true
	}
	if a >= 0x80 || b >= 0x80 {
		return a >= 0x80 && b >= 0x80 && foldRune(a) == foldRune(b)
	}
	if 'A' <= a && a <= 'Z' {
		a += 'a' - 'A'
	}
	if 'A' <= b && b <= 'Z' {
		b += 'a' - 'A'
	}
	return a == b
}

// globSpace is what bounds a {word}: tf's is_space, so a tab as well as a space.
func globSpace(c rune) bool { return c == ' ' || c >= '\t' && c <= '\r' }

func (t *gtok) inSet(r rune) bool {
	in := false
	lr, ur := unicode.ToLower(r), unicode.ToUpper(r)
	for i := 0; i+1 < len(t.set); i += 2 {
		lo, hi := t.set[i], t.set[i+1]
		if (r >= lo && r <= hi) || (lr >= lo && lr <= hi) || (ur >= lo && ur <= hi) {
			in = true
			break
		}
	}
	return in != t.neg
}

// match reports whether toks[ti:] matches s[si:] to the end of s.
func (g *gpat) match(ti int, s string, si int) bool {
	if g.flat && !g.word {
		return g.matchFlat(ti, s, si)
	}
	return g.matchEnd(ti, s, si, func(e int) bool { return e == len(s) })
}

// matchFlat is the usual two-pointer wildcard match: on a mismatch, go back to
// the last '*' and let it take one more character.
func (g *gpat) matchFlat(ti int, s string, si int) bool {
	toks := g.toks
	star, back := -1, 0
	for {
		if ti < len(toks) {
			t := &toks[ti]
			if t.kind == '*' {
				ti++
				if ti == len(toks) {
					return true
				}
				star, back = ti, si
				continue
			}
			if si < len(s) {
				r, n := rune(s[si]), 1
				if r >= 0x80 {
					r, n = utf8.DecodeRuneInString(s[si:])
				}
				ok := true
				switch t.kind {
				case 'c':
					ok = foldEq(r, t.r)
				case '[':
					ok = t.inSet(r)
				}
				if ok {
					si += n
					ti++
					continue
				}
			}
		} else if si == len(s) {
			return true
		}
		if star < 0 || back >= len(s) {
			return false
		}
		if s[back] < 0x80 {
			back++
		} else {
			_, n := utf8.DecodeRuneInString(s[back:])
			back += n
		}
		ti, si = star, back
	}
}

// matchEnd is match with a continuation on the end position (used by {...}).
func (g *gpat) matchEnd(ti int, s string, si int, k func(int) bool) bool {
	for ti < len(g.toks) {
		t := &g.toks[ti]
		switch t.kind {
		case 'c':
			if si >= len(s) {
				return false
			}
			r, n := utf8.DecodeRuneInString(s[si:])
			if !foldEq(r, t.r) {
				return false
			}
			si += n
			ti++
		case '?':
			if si >= len(s) {
				return false
			}
			r, n := utf8.DecodeRuneInString(s[si:])
			if g.word && globSpace(r) {
				return false
			}
			si += n
			ti++
		case '[':
			if si >= len(s) {
				return false
			}
			r, n := utf8.DecodeRuneInString(s[si:])
			if !t.inSet(r) || g.word && globSpace(r) {
				return false
			}
			si += n
			ti++
		case '*':
			for ti+1 < len(g.toks) && g.toks[ti+1].kind == '*' {
				ti++
			}
			if ti+1 == len(g.toks) && !g.word {
				return k(len(s))
			}
			for j := si; j <= len(s); {
				if g.matchEnd(ti+1, s, j, k) {
					return true
				}
				if j == len(s) {
					break
				}
				r, n := utf8.DecodeRuneInString(s[j:])
				if g.word && globSpace(r) {
					return false
				}
				j += n
			}
			return false
		case '{':
			if si > 0 && !globSpace(rune(s[si-1])) {
				return false
			}
			for _, a := range t.alts {
				if a.matchEnd(0, s, si, func(e int) bool {
					if e < len(s) && !globSpace(rune(s[e])) {
						return false
					}
					return g.matchEnd(ti+1, s, e, k)
				}) {
					return true
				}
			}
			return false
		}
	}
	return k(si)
}

var (
	globMu    sync.Mutex
	globCache = map[string]*gpat{}
)

// globMatch matches s against a TF glob pattern.
func globMatch(pat, s string) bool {
	globMu.Lock()
	g, ok := globCache[pat]
	if !ok {
		g = parseGlob(pat)
		if len(globCache) > 4096 {
			globCache = map[string]*gpat{}
		}
		globCache[pat] = g
	}
	globMu.Unlock()
	return g.match(0, s, 0)
}
