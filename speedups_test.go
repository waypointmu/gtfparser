package gtfparser

import (
	"math/rand"
	"strings"
	"testing"
)

func TestFlatGlobSame(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pp := []string{"a", "B", "b", "*", "?", "[ab]", "[^a]", "[a-c]", "\\*", " ", "é", "*"}
	ss := []string{"a", "A", "b", "B", "c", " ", "*", "é", "É", "\xff"}
	n := 0
	for i := 0; i < 3000000; i++ {
		var p, s strings.Builder
		for k := r.Intn(7); k > 0; k-- {
			p.WriteString(pp[r.Intn(len(pp))])
		}
		for k := r.Intn(9); k > 0; k-- {
			s.WriteString(ss[r.Intn(len(ss))])
		}
		g := parseGlob(p.String())
		if !g.flat {
			continue
		}
		str := s.String()
		want := g.matchEnd(0, str, 0, func(e int) bool { return e == len(str) })
		if got := g.matchFlat(0, str, 0); got != want {
			t.Fatalf("%q %q got %v want %v", p.String(), str, got, want)
		}
		n++
	}
	t.Logf("%d cases identical", n)
}

func TestRequiredSound(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	pp := []string{"ab", "c", "B", "a", "*", "?", "+", "{0,2}", "{2}", "(", ")", "[ab]", "[^c]", ".", "\\d", "\\w", "\\.", "^", "$", "(x)?", "(ab)", "a*", "b?", "c+"}
	ss := []string{"a", "A", "b", "B", "c", "ab", "abc", "1", ".", "x", " "}
	n, m := 0, 0
	for i := 0; i < 2000000; i++ {
		var p strings.Builder
		for k := 1 + r.Intn(6); k > 0; k-- {
			p.WriteString(pp[r.Intn(len(pp))])
		}
		lit := regexpRequired(p.String())
		if lit == "" {
			continue
		}
		re, err := compileRegexp(p.String())
		if err != nil {
			continue
		}
		for j := 0; j < 12; j++ {
			var s strings.Builder
			for k := r.Intn(7); k > 0; k-- {
				s.WriteString(ss[r.Intn(len(ss))])
			}
			n++
			if re.match(s.String(), 0) != nil {
				m++
				if !strings.Contains(foldKey(s.String()), lit) {
					t.Fatalf("%q matched %q but lit %q", p.String(), s.String(), lit)
				}
			}
		}
	}
	t.Logf("%d cases (%d matching), no false rejects", n, m)
}
