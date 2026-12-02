package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mm1995tk/shijimi-editor/core"
)

// A control character in a file's text or in a file name is drawn as a visible
// stand-in, not written to the terminal as it is.
func TestControlCharsAreDrawnVisibly(t *testing.T) {
	a := newTestApp(t, "safe\x1b[8mhidden\x1b[0m\x07\u009b\n")
	screen := a.render()
	if strings.ContainsAny(screen, "\x07\u009b") || strings.Contains(screen, "\x1b[8mhidden") {
		t.Fatalf("a control character in the text reached the screen: %q", screen)
	}
	if !strings.Contains(screen, "␛") || !strings.Contains(screen, "␇") || !strings.Contains(screen, "␦") {
		t.Fatalf("no stand-in in the screen: %q", screen)
	}

	dir := t.TempDir()
	name := "safe\x1b[8mhidden\x1b[0m.txt"
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e := core.NewExplorer(dir)
	lines := renderExplorer(e, 60, 4, false, "")
	if got := strings.Join(lines, "\n"); strings.Contains(got, "\x1b[8mhidden") || !strings.Contains(got, "␛[8mhidden") {
		t.Fatalf("explorer = %q", got)
	}
}
