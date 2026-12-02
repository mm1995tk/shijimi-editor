package core

import "testing"

func TestVisibleRune(t *testing.T) {
	for in, want := range map[rune]rune{'a': 'a', '\t': '\t', 0x1b: '␛', 0x00: '␀', 0x7f: '␡', 0x9b: '␦', 'あ': 'あ'} {
		if got := VisibleRune(in); got != want {
			t.Errorf("VisibleRune(%U) = %U, want %U", in, got, want)
		}
	}
	if got := Visible("a\x1b[8mb"); got != "a␛[8mb" {
		t.Errorf("Visible = %q", got)
	}
	// a byte that is not UTF-8 does not reach the terminal as it is
	if got := Visible("a\x9bb"); got != "a\uFFFDb" {
		t.Errorf("Visible(invalid UTF-8) = %q", got)
	}
}
