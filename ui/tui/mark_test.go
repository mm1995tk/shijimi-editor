package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mm1995tk/shijimi-editor/core"
	"github.com/mm1995tk/shijimi-editor/core/ctl"
)

// mark sends "shj mark add" to a as the control socket does and fails the
// test when it is refused.
func mark(t *testing.T, a *App, path, line, text string) {
	t.Helper()
	ch := make(chan core.CtlResponse, 1)
	a.Update(core.CtlRequest{Req: ctl.Request{Cmd: "mark", Op: "add", Path: path, Line: line, Text: text}, Reply: ch})
	if r := <-ch; !r.OK {
		t.Fatalf("mark %s %s: %+v", path, line, r)
	}
}

func TestMarkDrawsTheDiamondAndTheNoteRow(t *testing.T) {
	var src strings.Builder
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&src, "line %d\n", i)
	}
	a := newTestApp(t, src.String())
	mark(t, a, a.CurText().Buf.Path, "3", "List が遅いときの挙動を確認したい")
	rows := frameRows(a)
	at := -1
	for i, r := range rows {
		if strings.Contains(r, "line 3") && strings.Contains(r, "◆") { // the note row has ◆ but no "line"
			at = i
		}
	}
	if at < 0 || at+2 >= len(rows) {
		t.Fatalf("no ◆ on line 3:\n%s", strings.Join(rows, "\n"))
	}
	if !strings.Contains(rows[at+1], "◆ List が遅いときの挙動を確認したい") || strings.Contains(rows[at+1], "line") {
		t.Errorf("note row = %q", rows[at+1])
	}
	// the ◆ of the note row stands where the text of the lines begins
	col := func(row, s string) int { return ansi.StringWidth(row[:strings.Index(row, s)]) }
	if col(rows[at+1], "◆ List") != col(rows[at], "line 3") {
		t.Errorf("note row is not under the text:\n%s\n%s", rows[at], rows[at+1])
	}
	if !strings.Contains(rows[at+2], "line 4") {
		t.Errorf("row under the note = %q", rows[at+2])
	}

	// the cursor on the line shows the keys of the marks at the foot
	a.CurText().Buf.SetCursor(2, 0, false)
	if s := strings.Join(frameRows(a), "\n"); !strings.Contains(s, "]m:next mark") {
		t.Errorf("no hint:\n%s", s)
	}
	// Space k d removes it
	keys(a, "space", "k", "d")
	if s := strings.Join(frameRows(a), "\n"); strings.Contains(s, "◆") {
		t.Errorf("the mark is still drawn:\n%s", s)
	}
}
