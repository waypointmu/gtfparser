package gtfparser

import "testing"

func TestGlobIgnoresCaseInOtherAlphabets(t *testing.T) {
	in := New(nil)
	for _, c := range []struct {
		pat, line string
		want      bool
	}{
		{"*москва*", "Москва зовёт", true},
		{"*МОСКВА*", "москва зовёт", true},
		{"*René*", "RENÉ arrives.", true},
		{"rené *", "RENÉ arrives.", true},
		{"*λέει*", "ΛΈΕΙ γεια", true},
		{"{rené|иван} waves", "ИВАН waves", true},
		{"*René*", "Rene arrives.", false}, // an accent is a different letter
		{"*москва*", "Минск зовёт", false},
		{"*hello*", "HELLO 😊", true},
		{"*😊*", "hi 😊", true},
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
