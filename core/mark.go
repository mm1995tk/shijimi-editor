package core

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/mm1995tk/shijimi-editor/core/config"
	"github.com/mm1995tk/shijimi-editor/core/ctl"
	"github.com/mm1995tk/shijimi-editor/core/internal/buffer"
	"github.com/mm1995tk/shijimi-editor/core/msg"
)

// mark.go is the marks of an agent (shj mark, #699): "look at this later",
// left on a line with a few words, which stay until the person removes them.
// A line with a mark has a purple ◆ before its number and its words on a row
// of their own under it (the note row), in the plain editor and in the diff
// view alike; CHANGES counts the marks of each file. The marks of a folder are
// kept in a file of the user's state directory, not in the repository, and
// are never sent to GitHub.
//
// A mark keeps its line's number and its line's text. When the file changes
// and the text is no longer on that line, the mark is shown on the nearest
// line that has the text, and on its own number when no line has it
// (placeMark).

// LineMark is one mark.
type LineMark struct {
	Path string // the file, an absolute path
	Line int    // the line, 0-based, where it was put (or last found)
	Text string // the text of the line when it was put, to follow the line when the file changes
	Note string // the words of the agent, one line
}

// markState is the marks of the folder the editor has open.
type markState struct {
	root    string     // the folder they belong to (Core.Root when they were read)
	file    string     // where they are kept; "" = nowhere (no state directory)
	list    []LineMark // sorted by path, then line
	changed bool       // changed since they were read; flushMarks writes them when the editor ends
}

// markSeq numbers the writes of the marks file, so that a write that was
// started before another and ends after it does not undo it.
var markSeq struct {
	sync.Mutex
	n    int            // the number of the last write asked for
	last map[string]int // the number of the last write done, by file
}

// MarksSaved is the end of a write of the marks file; Err is why it failed.
type MarksSaved struct{ Err error }

func (MarksSaved) isEvent() {}

// marksFile is where the marks of the folder root are kept: a file named by
// the folder under marks/ in the user's state directory (stateDir), next to
// the list of trusted folders.
func marksFile(o config.Options, root string) (string, bool) {
	dir, ok := stateDir(o)
	if !ok {
		return "", false
	}
	sum := sha256.Sum256([]byte(canonical(root)))
	return filepath.Join(dir, "marks", hex.EncodeToString(sum[:8])+".json"), true
}

// marksJSON is the marks file: the folder (for a person who looks into the
// file) and the marks, with lines 1-based as people write them.
type marksJSON struct {
	Folder string     `json:"folder"`
	Marks  []markJSON `json:"marks"`
}

type markJSON struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
	Note string `json:"note"`
}

// readMarks reads the marks kept for the folder root. A missing or broken
// file is no marks.
func readMarks(o config.Options, root string) *markState {
	s := &markState{root: root}
	file, ok := marksFile(o, root)
	if !ok {
		return s
	}
	s.file = file
	data, err := os.ReadFile(file)
	if err != nil {
		return s
	}
	var in marksJSON
	if json.Unmarshal(data, &in) != nil {
		return s
	}
	for _, m := range in.Marks {
		if filepath.IsAbs(m.Path) && m.Line >= 1 {
			s.list = append(s.list, LineMark{Path: filepath.Clean(m.Path), Line: m.Line - 1, Text: m.Text, Note: m.Note})
		}
	}
	sortMarks(s.list)
	return s
}

// writeMarks writes the marks file: data, or no file when there are no marks
// (empty). seq is the number of this write; an older one than the last
// written is dropped.
func writeMarks(file string, seq int, data []byte, empty bool) error {
	markSeq.Lock()
	defer markSeq.Unlock()
	if markSeq.last == nil {
		markSeq.last = map[string]int{}
	}
	if seq <= markSeq.last[file] {
		return nil
	}
	markSeq.last[file] = seq
	if empty {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

func sortMarks(list []LineMark) {
	slices.SortStableFunc(list, func(a, b LineMark) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
}

// markList is the marks of the folder open now, read when they are first
// needed (and again when the folder changed). Single-file mode has none: it
// has no folder of its own (its Root is the folder of the file), and none of
// the keys of the marks (Space k).
func (a *Core) markList() *markState {
	if a.single {
		if a.marks == nil {
			a.marks = &markState{root: a.Root}
		}
		return a.marks
	}
	if a.marks == nil || a.marks.root != a.Root {
		a.marks = readMarks(a.build().Config, a.Root)
		a.markGen++
	}
	return a.marks
}

// marksChanged is what follows a change of the marks: the views built with
// the old ones are out of date, and the file is written again (off the main
// loop).
func (a *Core) marksChanged() []Effect {
	a.markGen++
	s := a.markList()
	sortMarks(s.list)
	s.changed = true
	write := s.writer()
	if write == nil {
		return nil
	}
	return async(func() Event { return MarksSaved{write()} })
}

// writer is the write of the marks file with the marks as they are now, to
// run later (off the main loop, or at the end); nil when they are kept
// nowhere. A write made after it (a newer one) runs first or drops it.
func (s *markState) writer() func() error {
	if s.file == "" {
		return nil
	}
	out := marksJSON{Folder: s.root, Marks: []markJSON{}}
	for _, m := range s.list {
		out.Marks = append(out.Marks, markJSON{Path: m.Path, Line: m.Line + 1, Text: m.Text, Note: m.Note})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil
	}
	file, empty := s.file, len(s.list) == 0
	markSeq.Lock()
	markSeq.n++
	seq := markSeq.n
	markSeq.Unlock()
	return func() error { return writeMarks(file, seq, data, empty) }
}

// flushMarks writes the marks file now when the marks changed, for the end
// of the editor: a write asked for by a save just before (:wq) may not have
// run yet, and one that has run is written again with the same marks.
func (a *Core) flushMarks() {
	s := a.marks
	if s == nil || !s.changed {
		return
	}
	if write := s.writer(); write != nil {
		_ = write() // the editor is ending: there is no status line to tell a failure on
	}
}

// marksSaved reports a write of the marks file that failed.
func (a *Core) marksSaved(m MarksSaved) {
	if m.Err != nil {
		a.Fail(msg.ErrOf(msg.T("mark.savefail", m.Err)))
	}
}

// placeMark is the line m is shown on in lines: its own line while that line
// still has m's text, the nearest line that has the text when the file
// changed, and its own line (or the last one) when no line has it.
func placeMark(m LineMark, lines [][]rune) int {
	if len(lines) == 0 {
		return 0
	}
	at := min(m.Line, len(lines)-1)
	if m.Line < len(lines) && string(lines[m.Line]) == m.Text {
		return m.Line
	}
	for d := 1; m.Line-d >= 0 || m.Line+d < len(lines); d++ {
		if i := m.Line - d; i >= 0 && i < len(lines) && string(lines[i]) == m.Text {
			return i
		}
		if i := m.Line + d; i < len(lines) && string(lines[i]) == m.Text {
			return i
		}
	}
	return at
}

// marksOn is the marks of the file of t as t shows it: the note of each line
// that has one (several marks on one line join their notes). nil when it has
// none.
func (a *Core) marksOn(t *Tab) map[int]string {
	if t == nil || t.Kind != TabText || t.Buf.Path == "" || t.leftOf != nil { // the base of a diff has no marks
		return nil
	}
	var out map[int]string
	for _, m := range a.markList().list {
		if m.Path != t.Buf.Path {
			continue
		}
		if out == nil {
			out = map[int]string{}
		}
		l := placeMark(m, t.Buf.Lines)
		if n, ok := out[l]; ok {
			out[l] = n + " / " + m.Note
		} else {
			out[l] = m.Note
		}
	}
	return out
}

// HasNoteRow reports whether the editor shows a note row under line of t (in
// the plain editor and in the diff view alike, right under the line).
func (a *Core) HasNoteRow(t *Tab, line int) bool {
	_, ok := a.marksOn(t)[line]
	return ok
}

// MarkCount is how many marks the file at path (absolute) has.
func (a *Core) MarkCount(path string) int {
	n := 0
	for _, m := range a.markList().list {
		if m.Path == path {
			n++
		}
	}
	return n
}

// placedMark is a mark with the line it is shown on now.
type placedMark struct {
	LineMark
	at int
}

// placedMarks is every mark with the line it is shown on now (in the open
// tab of its file, or in the file on disk), sorted by path and that line. A
// file that cannot be read keeps the marks' own lines.
func (a *Core) placedMarks() []placedMark {
	var out []placedMark
	lines := map[string][][]rune{}
	for _, m := range a.markList().list {
		ls, ok := lines[m.Path]
		if !ok {
			ls, _ = a.shownLines(m.Path)
			lines[m.Path] = ls
		}
		at := m.Line
		if ls != nil {
			at = placeMark(m, ls)
		}
		out = append(out, placedMark{m, at})
	}
	slices.SortStableFunc(out, func(a, b placedMark) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.at, b.at))
	})
	return out
}

// settleMarks writes down where the marks of the file of t are now, when the
// file is saved: a mark whose line moved keeps its new number, so that it
// follows the next change from there.
func (a *Core) settleMarks(t *Tab) []Effect {
	if t == nil || t.Kind != TabText {
		return nil
	}
	moved := false
	s := a.markList()
	for i, m := range s.list {
		if m.Path != t.Buf.Path {
			continue
		}
		if l := placeMark(m, t.Buf.Lines); l != m.Line && l < len(t.Buf.Lines) && string(t.Buf.Lines[l]) == m.Text {
			s.list[i].Line, moved = l, true
		}
	}
	if !moved {
		return nil
	}
	return a.marksChanged()
}

// markAtCursor is the note of the mark on the cursor's line of the current
// text tab, and whether there is one.
func (a *Core) markAtCursor() (string, bool) {
	t := a.markTab()
	if t == nil {
		return "", false
	}
	n, ok := a.marksOn(t)[t.Buf.Cur.Row]
	return n, ok
}

// markTab is the current text tab when its lines can have marks: not the
// base side of a diff, whose lines are not the file's.
func (a *Core) markTab() *Tab {
	if t := a.CurText(); t != nil && t.leftOf == nil {
		return t
	}
	return nil
}

// MarkHint is the keys of the marks, shown at the foot while the cursor of
// the editor is on a line with a mark; nothing otherwise.
func (a *Core) MarkHint() msg.Msg {
	if a.Focus != FocusEditor {
		return msg.Msg{}
	}
	if _, ok := a.markAtCursor(); !ok {
		return msg.Msg{}
	}
	return msg.T("mark.hint")
}

// gotoMark moves to the next mark (d = 1) or the previous one (d = -1) after
// the cursor, going on into the next file and round from the last mark to
// the first.
func (a *Core) gotoMark(d int) []Effect {
	if a.single {
		return nil // single-file mode has no marks
	}
	path, row := "", -1
	if t := a.CurText(); t != nil {
		path, row = t.Buf.Path, t.Buf.Cur.Row
	}
	ms := a.placedMarks()
	if len(ms) == 0 {
		a.Info("mark.none")
		return nil
	}
	after := func(m placedMark) bool { return m.Path > path || m.Path == path && m.at > row }
	before := func(m placedMark) bool { return m.Path < path || m.Path == path && m.at < row }
	i := slices.IndexFunc(ms, after)
	if d < 0 {
		i = -1
		for j, m := range slices.Backward(ms) {
			if before(m) {
				i = j
				break
			}
		}
		if i < 0 {
			i = len(ms) - 1
		}
	} else if i < 0 {
		i = 0
	}
	return a.showMark(ms[i])
}

// showMark opens the file of m and puts the cursor on its line, as a
// pointing does but without the light and the bubble, and gives the keys to
// the editor: the person moved to the mark (Space k n from the file tree, a
// pick from the list), unlike a pointing of an agent.
func (a *Core) showMark(m placedMark) []Effect {
	p, e := a.pointTarget(Pointer{Path: m.Path, Start: m.at, End: m.at})
	if !e.IsZero() {
		a.Fail(msg.ErrOf(e))
		return nil
	}
	t, e := a.openPointed(p)
	if !e.IsZero() {
		a.Fail(msg.ErrOf(e))
		return nil
	}
	a.placeAtPoint(t, p)
	return a.SetFocus(FocusEditor)
}

// removeMarkAtCursor removes the marks on the cursor's line (Space k d: the
// person has looked at it).
func (a *Core) removeMarkAtCursor() []Effect {
	t := a.markTab()
	if t == nil {
		a.Info("mark.noneline")
		return nil
	}
	s := a.markList()
	n := len(s.list)
	s.list = slices.DeleteFunc(s.list, func(m LineMark) bool {
		return m.Path == t.Buf.Path && placeMark(m, t.Buf.Lines) == t.Buf.Cur.Row
	})
	if len(s.list) == n {
		a.Info("mark.noneline")
		return nil
	}
	a.Info("mark.removed")
	return a.marksChanged()
}

// removeFileMarks removes the marks of the file of the current tab (Space k D).
func (a *Core) removeFileMarks() []Effect {
	t := a.markTab()
	if t == nil {
		a.Info("mark.nonefile")
		return nil
	}
	n := a.clearMarks(t.Buf.Path)
	if n == 0 {
		a.Info("mark.nonefile")
		return nil
	}
	a.Info("mark.cleared", n)
	return a.marksChanged()
}

// clearMarks removes the marks of the file at path, or all of them when path
// is "". The answer is how many were removed; the caller saves them.
func (a *Core) clearMarks(path string) int {
	s := a.markList()
	n := len(s.list)
	s.list = slices.DeleteFunc(s.list, func(m LineMark) bool { return path == "" || m.Path == path })
	return n - len(s.list)
}

// markPicker lists the marks (Space k l); picking one moves to it.
func (a *Core) markPicker() []Effect {
	ms := a.placedMarks()
	if len(ms) == 0 {
		a.Info("mark.none")
		return nil
	}
	items := make([]PaletteItem, len(ms))
	for i, m := range ms {
		items[i] = PaletteItem{Label: msg.S(fmt.Sprintf("%s:%d %s", a.Rel(m.Path), m.at+1, Visible(m.Note)))}
	}
	return a.Pal.Pick(msg.T("mark.list.title"), items, func(i int) []Effect { return a.showMark(ms[i]) })
}

// ctlMark handles "mark" of the control socket: shj mark add <path> <line>
// <note>, shj mark list and shj mark clear [path].
func (a *Core) ctlMark(r ctl.Request) (CtlResponse, []Effect) {
	if a.single {
		return CtlResponse{Error: msg.T("ctl.mark.single")}, nil
	}
	switch r.Op {
	case "add":
		return a.ctlMarkAdd(r)
	case "list":
		var out []string
		for _, m := range a.placedMarks() {
			out = append(out, fmt.Sprintf("%s:%d: %s", a.Rel(m.Path), m.at+1, m.Note))
		}
		return CtlResponse{OK: true, Message: msg.S(strings.Join(out, "\n"))}, nil
	case "clear":
		path := ""
		if r.Path != "" {
			if !filepath.IsAbs(r.Path) {
				return CtlResponse{Error: msg.T("ctl.cantopen").Add(r.Path)}, nil
			}
			path = filepath.Clean(r.Path)
			if t := a.openTab(path); t != nil {
				path = t.Path() // the name the marks were put by when it is open through a symbolic link
			}
		}
		n := a.clearMarks(path)
		if n == 0 {
			return CtlResponse{OK: true}, nil
		}
		return CtlResponse{OK: true, Message: msg.T("mark.cleared", n)}, a.marksChanged()
	}
	return CtlResponse{Error: msg.T("ctl.unknowncmd").Add("mark " + r.Op)}, nil
}

// ctlMarkAdd puts a mark: the line (1-based, one line) of the file must be
// there, and the note must have words. A mark already on the line takes the
// new note.
func (a *Core) ctlMarkAdd(r ctl.Request) (CtlResponse, []Effect) {
	n, err := strconv.Atoi(strings.TrimSpace(r.Line))
	if err != nil || n < 1 {
		return CtlResponse{Error: msg.T("ctl.mark.badline", r.Line)}, nil
	}
	note := strings.Join(strings.Fields(r.Text), " ") // one line
	if note == "" {
		return CtlResponse{Error: msg.T("ctl.mark.nonote")}, nil
	}
	if !filepath.IsAbs(r.Path) {
		return CtlResponse{Error: msg.T("ctl.cantopen").Add(r.Path)}, nil
	}
	p, m := a.pointTarget(Pointer{Path: r.Path, Start: n - 1, End: n - 1})
	if !m.IsZero() {
		return CtlResponse{Error: m}, nil
	}
	lines, err := a.shownLines(p.Path)
	if err != nil {
		return CtlResponse{Error: msg.Cat(msg.T("ctl.cantopen"), a.Rel(p.Path), ": ", msg.Of(err))}, nil
	}
	mk := LineMark{Path: p.Path, Line: p.Start, Text: string(lines[p.Start]), Note: note}
	s := a.markList()
	if i := slices.IndexFunc(s.list, func(o LineMark) bool { return o.Path == mk.Path && placeMark(o, lines) == mk.Line }); i >= 0 {
		s.list[i] = mk
	} else {
		s.list = append(s.list, mk)
	}
	return CtlResponse{OK: true}, a.marksChanged()
}

// ---- the note rows of the plain editor ----
//
// The plain editor shows a note row under each line with a mark, so its rows
// are no longer its lines: these turn one into the other. The diff view has
// the note rows among its display rows (DiffView.build) and needs none of
// them.

// notesIn is how many of the lines [from, to) have a note row.
func notesIn(notes map[int]string, from, to int) int {
	n := 0
	for l := range notes {
		if l >= from && l < to {
			n++
		}
	}
	return n
}

// textRowOf is the row of line in a plain editor whose top line is top,
// counting the note rows between them (negative above the view).
func textRowOf(notes map[int]string, top, line int) int {
	if line >= top {
		return line - top + notesIn(notes, top, line)
	}
	return line - top - notesIn(notes, line, top)
}

// TextRowOf is the row (0 = the first row of the text) on which the plain
// editor shows line of t, counting the note rows above it; negative when it
// is above the view.
func (a *Core) TextRowOf(t *Tab, line int) int {
	return textRowOf(a.marksOn(t), t.Buf.ScrollRow, line)
}

// TextLineAt is the line of t that the plain editor shows on row (0 = the
// first row of the text), and whether the row is the note row under it
// rather than the line itself. Past the end of the file the line is past the
// last one, as without note rows.
func (a *Core) TextLineAt(t *Tab, row int) (line int, note bool) {
	top := t.Buf.ScrollRow
	notes := a.marksOn(t)
	if row <= 0 || len(notes) == 0 {
		return top + row, false
	}
	r := 0
	for line = top; ; line++ {
		if r == row {
			return line, false
		}
		r++
		if _, ok := notes[line]; ok {
			if r == row {
				return line, true
			}
			r++
		}
	}
}

// plainTab is the current text tab when b is its buffer and it is shown in
// the plain editor, whose rows have the note rows among its lines; nil in the
// diff view (which counts its display rows on its own) and elsewhere.
func (a *Core) plainTab(b *buffer.Buffer) *Tab {
	if t := a.CurText(); t != nil && t.Buf == b && a.DiffFor(t) == nil {
		return t
	}
	return nil
}

// screenLine is the line of b the editor shows on row (0 = the first row of
// the text), counting the note rows of the plain editor (TextLineAt).
func (a *Core) screenLine(b *buffer.Buffer, row int) int {
	if t := a.plainTab(b); t != nil {
		l, _ := a.TextLineAt(t, row)
		return l
	}
	return b.ScrollRow + row
}

// keepCursorAboveNotes scrolls the plain editor of t, h rows high, further
// down when the note rows above the cursor push it below the margin that
// EnsureCursorVisible keeps.
func (a *Core) keepCursorAboveNotes(t *Tab, h int) {
	notes := a.marksOn(t)
	if len(notes) == 0 || h <= 0 {
		return
	}
	b := t.Buf
	margin := min(3, (h-1)/2)
	for b.ScrollRow < b.Cur.Row && textRowOf(notes, b.ScrollRow, b.Cur.Row) >= h-margin {
		b.ScrollRow++
	}
}

// maxScrollNotes is MaxScrollRow for n lines of which those in notes have a
// note row: the first line that puts the last line (and its note) on the
// bottom row of a view h rows high.
func maxScrollNotes(n, h int, notes map[int]string) int {
	if len(notes) == 0 {
		return MaxScrollRow(n, h)
	}
	rows, s := 0, n
	for s > 0 {
		add := 1
		if _, ok := notes[s-1]; ok {
			add = 2
		}
		if rows+add > max(1, h) {
			break
		}
		rows += add
		s--
	}
	return max(0, min(s, n-1))
}
