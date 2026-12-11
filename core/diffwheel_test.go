package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The wheel scrolls the diff view one display row at a time over a long
// deletion too: the rows that exist only on the base side are not skipped in
// one step, in either direction.
func TestWheelDiffScrollsThroughDeletionRowByRow(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git がありません")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	file := filepath.Join(dir, "a.txt")
	var head, work []string
	for i := range 100 {
		l := fmt.Sprintf("line %d", i)
		head = append(head, l)
		if i < 20 || i >= 60 { // the working tree deletes 40 lines
			work = append(work, l)
		}
	}
	os.WriteFile(file, []byte(strings.Join(head, "\n")+"\n"), 0o644)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	os.WriteFile(file, []byte(strings.Join(work, "\n")+"\n"), 0o644)
	for _, split := range []bool{true, false} {
		a := newApp(dir, file)
		resized(a, 100, 30)
		a.Gd.On, a.Gd.Base, a.Gd.Split = true, BaseHead, split
		a.ApplyChanges(LoadChanges(a.Gd.Gen, a.Root, BaseHead, nil).(ChangesLoadedMsg))
		a.OpenFile(file)
		resized(a, 100, 30) // the rows to edit again, now that the diff's heading takes one
		tb := a.CurText()
		dv := a.DiffFor(tb)
		if dv == nil {
			t.Fatal("no diff view")
		}
		h := diffRows(a.EditRows())
		if h <= 0 || len(dv.Rows) < 100 {
			t.Fatalf("split %v: %d rows to show, %d display rows", split, h, len(dv.Rows))
		}
		last := len(dv.Rows) - h
		a.FitCursor(tb, 80, a.EditRows()) // the frame after opening the file
		for want := 1; want <= last; want++ {
			a.WheelEditor(1)
			a.FitCursor(tb, 80, a.EditRows())
			if got := dv.Start(tb.Buf.ScrollRow); got != want {
				t.Fatalf("split %v: wheel down to row %d, the view starts at %d", split, want, got)
			}
		}
		a.WheelEditor(1)
		if got := dv.Start(tb.Buf.ScrollRow); got != last {
			t.Errorf("split %v: wheel down past the end starts at %d, want %d", split, got, last)
		}
		for want := last - 1; want >= 0; want-- {
			a.WheelEditor(-1)
			a.FitCursor(tb, 80, a.EditRows())
			if got := dv.Start(tb.Buf.ScrollRow); got != want {
				t.Fatalf("split %v: wheel up to row %d, the view starts at %d", split, want, got)
			}
		}
	}
}
