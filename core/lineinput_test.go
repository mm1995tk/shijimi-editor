package core

import (
	"testing"

	"github.com/mm1995tk/shijimi-editor/core/internal/lsp"
	"github.com/mm1995tk/shijimi-editor/core/msg"
)

func TestLineInputEditing(t *testing.T) {
	type step = Input
	for _, c := range []struct {
		name  string
		start string
		keys  []step
		want  string
		pos   int
	}{
		{"type", "", []step{textKey("a"), textKey("日"), textKey("b")}, "a日b", 3},
		{"backspace", "abc", []step{Key{Code: KeyBackspace}}, "ab", 2},
		{"left delete", "abc", []step{Key{Code: KeyLeft}, Key{Code: KeyDelete}}, "ab", 2},
		{"home type", "abc", []step{Key{Code: KeyHome}, textKey("x")}, "xabc", 1},
		{"ctrl+w", "foo bar", []step{Key{Code: 'w', Mod: ModCtrl}}, "foo ", 4},
		{"ctrl+u", "foo bar", []step{Key{Code: KeyLeft, Mod: ModCtrl}, Key{Code: 'u', Mod: ModCtrl}}, "bar", 0},
		{"ctrl+k", "foo bar", []step{Key{Code: KeyHome}, Key{Code: KeyRight, Mod: ModCtrl}, Key{Code: 'k', Mod: ModCtrl}}, "foo", 3},
		{"alt+d", "foo bar", []step{Key{Code: KeyHome}, Key{Code: 'd', Mod: ModAlt}}, " bar", 0},
		{"paste", "ab", []step{Key{Code: KeyLeft}, Paste{Content: "x\ny\tz"}}, "ax y zb", 6},
	} {
		l := newLineInput(0)
		l.Focus()
		l.SetValue(c.start)
		l.CursorEnd()
		for _, k := range c.keys {
			l.Update(k)
		}
		if l.Value() != c.want || l.Position() != c.pos {
			t.Errorf("%s: got %q at %d, want %q at %d", c.name, l.Value(), l.Position(), c.want, c.pos)
		}
	}
}

func TestLineInputLimitAndBlur(t *testing.T) {
	l := newLineInput(3)
	l.Focus()
	l.Insert("abcdef")
	if l.Value() != "abc" {
		t.Fatalf("limit: %q", l.Value())
	}
	l.Blur()
	l.Update(textKey("x"))
	if l.Value() != "abc" {
		t.Fatalf("blurred input changed the text: %q", l.Value())
	}
}

// In a list to choose a row from, Ctrl+J goes down and Ctrl+K goes up (the
// arrows stay); Ctrl+N and Ctrl+P do nothing there. A list in front takes
// Ctrl+K before the input's "delete to the end of the line".
func TestListRowKeysAreCtrlJK(t *testing.T) {
	ctrlJ, ctrlK := Key{Code: 'j', Mod: ModCtrl}, Key{Code: 'k', Mod: ModCtrl}
	ctrlN, ctrlP := Key{Code: 'n', Mod: ModCtrl}, Key{Code: 'p', Mod: ModCtrl}
	a := newApp(t.TempDir(), "")
	a.Pal.Pick(msg.Msg{}, []PaletteItem{{Label: msg.Msg{}}, {Label: msg.Msg{}}, {Label: msg.Msg{}}}, nil)
	a.Pal.filter(a.Commands)
	for _, c := range []struct {
		key  Key
		want int
	}{{ctrlJ, 1}, {ctrlJ, 2}, {ctrlK, 1}, {Key{Code: KeyDown}, 2}, {Key{Code: KeyUp}, 1}, {ctrlN, 0}, {ctrlP, 0}} {
		a.handlePaletteKey(c.key)
		if a.Pal.Sel != c.want {
			t.Fatalf("palette %v: Sel = %d, want %d", c.key, a.Pal.Sel, c.want)
		}
	}

	a.Comp = &CompletionPopup{Items: make([]lsp.CompletionItem, 3)}
	for _, c := range []struct {
		key  Key
		want int
	}{{ctrlN, 0}, {ctrlJ, 1}, {ctrlP, 1}, {ctrlK, 0}} {
		a.handleCompletionKey(c.key)
		if a.Comp.Sel != c.want {
			t.Fatalf("completion %v: Sel = %d, want %d", c.key, a.Comp.Sel, c.want)
		}
	}
}
