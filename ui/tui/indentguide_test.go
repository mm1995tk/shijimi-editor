package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mm1995tk/shijimi-editor/core"
)

func guideRows(src string, on bool) []string {
	b := core.NewBuffer()
	b.Lines = nil
	for l := range strings.SplitSeq(src, "\n") {
		b.Lines = append(b.Lines, []rune(l))
	}
	rows := renderEditor(core.NewTab(b), 40, len(b.Lines), core.EditorOpts{IndentGuides: on})
	gw := core.GutterWidth(b)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.TrimRight(string([]rune(ansi.Strip(r))[gw:]), " ")
	}
	return out
}

func TestIndentGuides(t *testing.T) {
	src := "func x() {\n    if ok {\n\n        f()\n    }\n}"
	got := guideRows(src, true)
	want := []string{
		"func x() {",
		"│   if ok {",
		"│   │",
		"│   │   f()",
		"│   }",
		"}",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestIndentGuidesTabsAndOff(t *testing.T) {
	src := "a {\n\tb {\n\t\tc\n\t}\n}"
	got := guideRows(src, true)
	if got[2] != "│   │   c" {
		t.Errorf("tab row = %q", got[2])
	}
	if off := guideRows(src, false); strings.Contains(strings.Join(off, ""), "│") {
		t.Errorf("guides drawn while disabled: %q", off)
	}
}

// The base side of a diff (the left pane of a split diff, the deleted lines of
// a unified one) gets indent guides as the buffer's side does.
func TestIndentGuidesOnDiffBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git がありません")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	file := filepath.Join(dir, "a.go")
	os.WriteFile(file, []byte("func f() {\n    a()\n    b()\n}\n"), 0o644)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	os.WriteFile(file, []byte("func f() {\n    a()\n}\n"), 0o644)
	a := mustNew(dir, file)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.Gd.On = true
	a.Gd.Base = core.BaseHead
	a.ApplyChanges(core.LoadChanges(a.Gd.Gen, a.Root, core.BaseHead, nil).(core.ChangesLoadedMsg))
	tb := a.CurText()
	o := a.EditorOpts(tb, true).PaneOpts
	o.IndentGuides = true

	a.Gd.Split = true
	panes := a.BuildDiffPanes(tb, a.DiffFor(tb), a.dvGeom(a.layout()), o)
	if len(panes) != 2 {
		t.Fatalf("split diff has %d panes", len(panes))
	}
	left, right := panes[0], panes[1]
	want := right.Lines[1].Guides // "    a()" on the buffer's side
	if len(want) == 0 {
		t.Fatalf("no guides on the right: %+v", right.Lines[1])
	}
	for _, row := range []int{1, 2} { // "    a()" and the deleted "    b()"
		if got := left.Lines[row].Guides; !slices.Equal(got, want) {
			t.Errorf("left row %d guides = %v, want %v", row, got, want)
		}
	}
	if got := left.Lines[0].Guides; len(got) != 0 {
		t.Errorf("left row 0 guides = %v, want none", got)
	}

	a.Gd.Split = false
	panes = a.BuildDiffPanes(tb, a.DiffFor(tb), a.dvGeom(a.layout()), o)
	if got := panes[0].Lines[2].Guides; !slices.Equal(got, want) { // the deleted "    b()"
		t.Errorf("unified deleted line guides = %v, want %v", got, want)
	}

	o.IndentGuides = false
	a.Gd.Split = true
	panes = a.BuildDiffPanes(tb, a.DiffFor(tb), a.dvGeom(a.layout()), o)
	if got := panes[0].Lines[1].Guides; len(got) != 0 {
		t.Errorf("guides while disabled: %v", got)
	}
}
