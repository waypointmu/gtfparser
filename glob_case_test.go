package gtfparser

import "testing"

// As in tf, a glob ignores the case of A-Z only; a [set] ignores the case of
// every letter.
func TestGlobFoldsASCIIOnly(t *testing.T) {
	in := New(nil)
	for _, c := range []struct {
		pat, line string
		want      bool
	}{
		{"*hello*", "HELLO 😊", true},
		{"*москва*", "москва зовёт", true},
		{"*москва*", "Москва зовёт", false},
		{"*René*", "René arrives.", true},
		{"*René*", "RENÉ arrives.", false},
		{"*rené*", "RENé arrives.", true},
		{"ÄPFEL", "äpfel", false},
		{"[Ä]pfel", "äPFEL", true},
		{"{rené|иван} waves", "ИВАН waves", false},
		{"*😊*", "hi 🎉", false},
		{"*田中*", "田中さんが来た", true},
	} {
		p, err := in.compilePattern(MatchGlob, c.pat)
		if err != nil {
			t.Fatal(err)
		}
		if ok, _ := p.Match(c.line); ok != c.want {
			t.Errorf("glob %q on %q: fires %v, want %v", c.pat, c.line, ok, c.want)
		}
	}
}
