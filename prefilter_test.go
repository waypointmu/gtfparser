package gtfparser

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// The prefilter may only save time: every pattern must give the same answer, captures included,
// with it and without it.
func TestPrefilterChangesNothing(t *testing.T) {
	in := New(nil)
	words := []string{"hello", "Bob", "says", "hi", "привет", "ПРИВЕТ", "Иван", "λέει", "ΛΈΕΙ", "你好", "田中", "René", "RENÉ", "straße", "😊", "’", "K", "K", "ſ", "k", "s", "안녕", "مرحبا", "שלום", "ǅ", "ǆ", "İ", "ı", " ", "\xff", "\xe2\x80"}
	styles := map[string][]string{
		"regexp": {`%s`, `^%s`, `%s$`, `(\w+) %s`, `%s (.*)`, `%s.*%s`, `(.+)%s`, `%s+`, `%s?x?%s`, `[a-z]*%s`, `\b%s\b`, `%s|%s`},
		"glob":   {`%s`, `*%s*`, `%s*`, `*%s`, `*%s*%s*`, `?%s*`, `*{%s|%s}*`, `*[a-z]%s*`},
	}
	r := rand.New(rand.NewSource(7))
	checked, filtered := 0, 0
	for style, shapes := range styles {
		for i := 0; i < 15000; i++ {
			f := shapes[r.Intn(len(shapes))]
			var a []any
			for j := 0; j < strings.Count(f, "%s"); j++ {
				a = append(a, words[r.Intn(len(words)-3)])
			}
			p, err := in.compilePattern(style, fmt.Sprintf(f, a...))
			if err != nil {
				continue
			}
			bare := *p
			bare.req, bare.rlit, bare.lit = "", "", ""
			if p.req != "" {
				filtered++
			}
			for k := 0; k < 40; k++ {
				var b strings.Builder
				for m := 1 + r.Intn(6); m > 0; m-- {
					b.WriteString(words[r.Intn(len(words))])
					if r.Intn(2) == 0 {
						b.WriteByte(' ')
					}
				}
				line := b.String()
				ok1, c1 := p.Match(line)
				ok2, c2 := bare.Match(line)
				if ok1 != ok2 || !reflect.DeepEqual(c1, c2) {
					t.Fatalf("%s %q on %q: with prefilter %v %v, without %v %v", style, p.Str, line, ok1, c1, ok2, c2)
				}
				checked++
			}
		}
	}
	if filtered < 5000 {
		t.Fatalf("only %d patterns had a prefilter; the test is not testing it", filtered)
	}
	t.Logf("%d matches compared, %d patterns with a prefilter", checked, filtered)
}
