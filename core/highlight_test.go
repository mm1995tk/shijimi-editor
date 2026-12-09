package core

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/mm1995tk/shijimi-editor/core/screen"
)

func newGoApp(t *testing.T, src string) (*App, *Tab) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "a.go")
	os.WriteFile(p, []byte(src), 0o644)
	a := newApp(dir, p)
	resized(a, 100, 30)
	return a, a.CurText()
}

// Until an edit is lexed, unchanged lines keep their colors and edited ones
// have none, even when lines were inserted above.
func TestAlignColors(t *testing.T) {
	lexed := []string{"a", "b", "c"}
	colors := [][]string{{"1"}, {"2"}, {"3"}}
	got := alignColors(lexed, colors, [][]rune{[]rune("a"), []rune("x"), []rune("y"), []rune("c")})
	want := [][]string{{"1"}, nil, nil, {"3"}}
	for i := range want {
		if len(got[i]) != len(want[i]) || len(got[i]) > 0 && got[i][0] != want[i][0] {
			t.Fatalf("line %d = %v, want %v", i, got[i], want[i])
		}
	}
}

// chroma's Go lexer gives every "//x" comment the preprocessor color; only
// directives keep it (#634).
func TestLexColorsGoComment(t *testing.T) {
	style := chroma.MustNewStyle("test", chroma.StyleEntries{
		chroma.Comment:        "#111111",
		chroma.CommentPreproc: "#222222",
	})
	pre := style.Get(chroma.CommentPreproc).Colour.String()
	com := style.Get(chroma.CommentSingle).Colour.String()
	lines := []string{
		"//RecordMain は x", "// RecordMain は x", "//go:build linux",
		"//go:generate stringer", "//line a.go:1", "//export Foo", "//http://x",
		"//nolint", "//nolint // why", "//nolintx",
	}
	want := []string{com, com, pre, pre, pre, pre, com, pre, pre, com}
	got := LexColors(lexers.Get("go"), style, lines)
	for i := range lines {
		if got[i][0] != want[i] {
			t.Errorf("%q: color %q, want %q", lines[i], got[i][0], want[i])
		}
	}
}

// The old (left) side of a diff colors a line with LexSpans, the text of a tab
// with LexColors. Both must agree on Go comments, so "//foo" is a comment on
// both sides and a directive is a directive on both (#634).
func TestGoCommentColorIsTheSameOnBothSidesOfADiff(t *testing.T) {
	lex := chroma.Coalesce(lexers.Get("go"))
	com := syntaxStyleOf(tokenColor(chroma.CommentSingle))
	pre := syntaxStyleOf(tokenColor(chroma.CommentPreproc))
	if com == pre {
		t.Fatalf("the theme gives a comment and a directive the same style %q", com)
	}
	cases := []struct {
		line string
		want screen.Style
	}{
		{"//foo", com},
		{"// foo", com},
		{"//go:build linux", pre},
		{"//nolint", pre},
	}
	for _, c := range cases {
		spans := LexSpans(c.line, lex)
		if len(spans) != 1 || spans[0].Style != c.want {
			t.Errorf("LexSpans(%q) = %+v, want one span of %q", c.line, spans, c.want)
		}
		col := LexColors(lex, ChromaStyle, []string{c.line})[0][0]
		if got := syntaxStyleOf(col); got != c.want {
			t.Errorf("LexColors(%q) = %q (%q), want %q", c.line, col, got, c.want)
		}
	}
}
