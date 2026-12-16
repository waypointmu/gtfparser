package gtfparser

// The "could this pattern possibly match this line?" check shared by regexp and glob patterns. A
// pattern that always contains some literal text cannot match a line without that text, and
// looking for the text is far cheaper than running the matcher. It can only rule a pattern out;
// the matcher still decides every match.

import (
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// foldRune is the smallest character in r's case-fold orbit. go-pcre matches caselessly by
// unicode.SimpleFold, so two characters it treats as equal always fold to the same rune here.
func foldRune(r rune) rune {
	if r < 0x80 {
		if 'a' <= r && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}
	min := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < min {
			min = f
		}
	}
	return min
}

// foldKey folds every character of s. Bytes that are not valid UTF-8 are kept as they are.
func foldKey(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		if c := s[i]; c < 0x80 {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b = append(b, c)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			b = append(b, s[i])
		} else {
			b = utf8.AppendRune(b, foldRune(r))
		}
		i += n
	}
	return string(b)
}

type foldedLine struct{ text, key string }

var lastFolded atomic.Pointer[foldedLine]

// foldedText is foldKey(text), computed once for a line and reused by every trigger tried on it.
func foldedText(text string) string {
	if e := lastFolded.Load(); e != nil && e.text == text {
		return e.key
	}
	e := &foldedLine{text, foldKey(text)}
	lastFolded.Store(e)
	return e.key
}

// globRequired is the longest run of literal characters in the glob, folded, or "".
func globRequired(g *gpat) string {
	best, cur := "", []byte(nil)
	for _, t := range g.toks {
		if t.kind == 'c' && t.r != utf8.RuneError {
			cur = utf8.AppendRune(cur, foldRune(t.r))
			if len(cur) > len(best) {
				best = string(cur)
			}
			continue
		}
		cur = cur[:0]
	}
	if len(best) < 2 {
		return ""
	}
	return best
}
