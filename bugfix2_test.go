package gtfparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Behaviour taken from runs of tf; each case was a difference.

// tfRun loads script and returns what it printed, sent and warned, in order.
func tfRun(t *testing.T, script string) string {
	t.Helper()
	h := &tfHost{}
	in := New(h)
	in.Warn = func(s string) {
		if i := strings.LastIndex(s, "line "); i >= 0 {
			_, s, _ = strings.Cut(s[i:], ": ")
		}
		h.log = append(h.log, "!"+s)
	}
	p := filepath.Join(t.TempDir(), "c.tf")
	if err := os.WriteFile(p, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := in.LoadFile(p); err != nil {
		t.Fatal(err)
	}
	return strings.Join(h.log, "\n")
}

type tfHost struct{ log []string }

func (h *tfHost) Echo(s string)            { h.log = append(h.log, s) }
func (h *tfHost) Send(w, line string) bool { h.log = append(h.log, ">"+line); return true }

func TestTfDifferences(t *testing.T) {
	for _, c := range []struct{ name, script, want string }{
		{"bad substitution rejects the body",
			"/def t = /echo a%;/echo %{x%;/echo c\n/def u = /t%;/echo d\n/u",
			"!t: unmatched { or illegal character '%'\nd"},
		{"bad substitution in a branch not taken",
			"/def t = /echo a%;/if (0) /echo $[1 +]%; /endif\n/t",
			"!t: expression syntax error: expected operand, found ']'."},
		{"bad substitution inside $()",
			"/def t = /echo a%;/echo $(/echo %{x)\n/t",
			"!t: unmatched { or bad substitution"},
		{"%{} substitutes nothing",
			"/def t = /echo a%{}b\n/t", "ab"},
		{"%; inside a string of $[] or a condition",
			"/def t = /echo $[strcat(\"a%;b\")]%;/if (\"x%;y\" =~ \"x%%;y\") /echo n%; /else /echo m%; /endif\n/t",
			"a%;b\nm"},
		{"runtime error in /test abandons the macro only",
			"/def t = /echo a%;/test nofunc()%;/echo c\n/def u = /t%;/echo d\n/u",
			"a\n!t: nofunc: no such function\nd"},
		{"runtime error in /return and /result",
			"/def t = /result nofunc()%;/echo c\n/def u = /t%;/echo d\n/u",
			"!t: nofunc: no such function\nd"},
		{"a substituted /test goes on",
			"/def t = /test nofunc(%1)%;/echo c\n/t",
			"!t: nofunc: no such function\nc"},
		{"a syntax error in /test goes on",
			"/def t = /test 1 +%;/echo c\n/t",
			"!t: expression syntax error: expected operand, found end of body.\nc"},
		{"/if condition",
			"/def t = /if (nofunc()) /echo y%; /else /echo n%; /endif%;/echo after\n/def u = /t%;/echo d\n/u",
			"!t: nofunc: no such function\nd"},
		{"/while condition list",
			"/def t = /while /test nofunc()%; /do /echo y%; /done%;/echo after\n/t",
			"!t: nofunc: no such function"},
		{"an abandoned command call is false",
			"/def b = /test 5%;/test nofunc()%;/echo no\n/def t = /if /b%; /then /echo T%; /else /echo F%; /endif\n/t",
			"!b: nofunc: no such function\nF"},
		{"an abandoned function call abandons the caller",
			"/def b = /test nofunc()\n/def t = /echo a%;/echo $[b()]%;/echo no\n/def u = /t%;/echo d\n/u",
			"a\n!b: nofunc: no such function\nd"},
		{"error inside $()",
			"/def t = /echo a%;/echo $(/test nofunc())%;/echo no\n/def u = /t%;/echo d\n/u",
			"a\n!t: nofunc: no such function\nd"},
		{"error inside /eval",
			"/def t = /eval /test nofunc()%;/echo c\n/t",
			"!t: nofunc: no such function\nc"},
		{"empty statements send a line",
			"/def t = one%;  %;%;two%;\n/t", ">one\n>\n>\n>two"},
		{"leading empty statement",
			"/def t = %;lead\n/t", ">\n>lead"},
		{"empty body", "/def t =\n/t", ">"},
		{"empty before the end of $()",
			"/def t = /echo a$(/echo b%;)c\n/t", ">\nabc"},
		{"after /then and /do",
			"/def t = /if /test 1%; /then%; /echo y%; /endif\n/t", ">\ny"},
		{"empty trigger body sends nothing",
			"/def -t\"x\" g =\n/trigger x\n/echo end", "end"},
		{"%\\ ends a statement",
			"/def t = /echo a%\\\n/t", "a"},
		{"$() shares the scope",
			"/def t = /echo $(/shift%;/echo %*) / %*%;/let v=1%;/echo $(/let v=2)%v\n/t a b c",
			"b c / b c\n2"},
		{"%L1x and %P1x",
			"/def t = /test regmatch(\"(b)\",\"abc\")%;/echo %L1x %P1x\n/t p q", "qx bx"},
		{"failed regmatch clears the captures",
			"/def t = /test regmatch(\"(b)\",\"abc\")%;/test regmatch(\"(z)\",\"abc\")%;/echo [%P1][%P0]\n/t",
			"[][]"},
		{"tab bounds a {word}",
			"/def t = /test echo(strcat(\"a\", char(9), \"foo\", char(9), \"b\") =/ \"*{foo}*\")\n/t", "1"},
		{"/trigger with no world",
			"/def -wfoo -p2 -t\"w*\" a = /echo foo\n/def -t\"w*\" b = /echo any\n/addworld foo h 1\n/trigger wx", "any"},
		{"/trigger -h shows its text",
			"/def -hRESIZE h = /echo ran\n/trigger -hRESIZE hello", "hello\nran"},
		{"/quote keeps quotes",
			"/def t = /quote -S /echo 6 `/echo \"q\"%;/quote -S /echo 7 `/echo 'r' \"s\"\n/t",
			"6 \"q\"\n7 'r' \"s\""},
		{"%? is kept when no branch or loop body runs",
			"/def t = /test 4%;/while (0) /done%;/echo a=%?%;/test 5%;/if (0) x%;/endif%;/echo b=%?%;/test 6%;/if (1) /endif%;/echo c=%?%;/test 7%;/if (0) x%; /else /endif%;/echo d=%?\n/t",
			"a=4\nb=5\nc=6\nd=7"},
		{"status after a list-form /while",
			"/def t = /set i=0%;/while /test i<2%; /do /test ++i%;/test 9%;/done%;/echo %?\n/t", "0"},
		{"/set and /let leave %? alone",
			"/def t = /test 5%;/set q=1%;/echo %?%;/let r=2%;/echo %?%;/test 0%;/if /let r=3%; /then /echo T%; /else /echo F%; /endif\n/t",
			"5\n1\nF"},
		{"%0 is empty under /eval",
			"/def t = /eval /echo [%%{0}]\n/t", "[]"},
		{"an error message is not captured by $()",
			"/def a = /let b=${nosuch}%;/echo in\n/def t = /echo <$(/a)>\n/t", "% macro not defined: nosuch\n<in>"},
		{"$name is the macro's body",
			"/def fo = F\n/def t = /echo $[strlen(\"$x\")] [$fo] <$fo$fo> $$fo\n/t", "% macro not defined: fo]\n2 [ <Ffo> $fo"},
		{"$name ends at a blank or $",
			"/def fo = F\n/def t = /echo $fo $fo$x $ y\n/t", "% macro not defined: \nF Fx  y"},
		{"an unknown command leaves %? alone",
			"/def t = /test 5%;/nosuch%;/echo %?%;/test 3%;/!nosuch%;/echo %?\n/t",
			"!t: nosuch: no such command or macro\n5\n!t: nosuch: no such command or macro\n0"},
		{"/!test is not a command",
			"/def t = /test 3%;/!test 0%;/echo %?\n/t", "!t: test: no such command or macro\n0"},
		{"/@ on something not built in rejects the body",
			"/def t = /echo a%;/if (0) /@zz%;/endif%;/echo b\n/def u = /t%;/echo d\n/u", "!t: zz: not a builtin command\nd"},
		{"a command line is a level of max_recur",
			"/set max_recur=3\n/def r = /test echo({1})%;/r x%1\n/r 1",
			"1\nx1\n!r: recursion count exceeded %max_recur (3)"},
	} {
		if got := tfRun(t, c.script); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestCputimeIsProcessorTime(t *testing.T) {
	if v := cpuTime().Float(); v < 0 || v > 3600 {
		t.Fatalf("cputime %v", v)
	}
}
