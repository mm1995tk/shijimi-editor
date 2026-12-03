package core

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Only regular files are read: a device or a FIFO, also behind a symlink, is
// refused instead of read without end or waited on.
func TestReadOnlyRegularFiles(t *testing.T) {
	dir := t.TempDir()
	zero := filepath.Join(dir, "zero")
	if err := os.Symlink("/dev/zero", zero); err != nil {
		t.Fatal(err)
	}
	if _, ok := readTextLines(zero); ok {
		t.Error("/dev/zero behind a symlink was read")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err == nil {
		// with no writer, opening it would wait for ever
		done := make(chan bool)
		go func() {
			_, ok := readTextLines(fifo)
			done <- ok
		}()
		select {
		case ok := <-done:
			if ok {
				t.Error("a FIFO was read")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("reading a FIFO waited for a writer")
		}
	}
	text := filepath.Join(dir, "a.txt")
	os.WriteFile(text, []byte("hello\n"), 0o644)
	if lines, ok := readTextLines(text); !ok || lines[0] != "hello" {
		t.Errorf("a regular file: %q, %v", lines, ok)
	}
}

// A symlink that points out of the folder is neither searched nor replaced.
func TestSearchSkipsSymlinksOutOfTheFolder(t *testing.T) {
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("needle\n"), 0o644)
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "in.txt"), []byte("needle\n"), 0o644)
	os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "out.txt"))
	os.Symlink(filepath.Join(root, "in.txt"), filepath.Join(root, "alias.txt"))
	res := SearchProject(root, SearchOpts{Query: "needle"}, nil, func() bool { return false })
	var got []string
	for _, h := range res.Hits {
		got = append(got, filepath.Base(h.Path))
	}
	joined := strings.Join(got, ",")
	if strings.Contains(joined, "out.txt") || !strings.Contains(joined, "in.txt") || !strings.Contains(joined, "alias.txt") {
		t.Fatalf("hits = %v", got)
	}
}

// An image whose header claims more pixels than the limit is not decoded.
func TestDecodeImageChecksTheSize(t *testing.T) {
	pngOf := func(w, h uint32) []byte {
		var b bytes.Buffer
		b.Write([]byte("\x89PNG\r\n\x1a\n"))
		ihdr := make([]byte, 13)
		binary.BigEndian.PutUint32(ihdr[0:], w)
		binary.BigEndian.PutUint32(ihdr[4:], h)
		ihdr[8], ihdr[9] = 8, 6 // 8 bits, RGBA
		binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
		chunk := append([]byte("IHDR"), ihdr...)
		b.Write(chunk)
		binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
		return b.Bytes()
	}
	v := NewImageViewFromData("big.png", pngOf(100000, 100000))
	if v.Img != nil || v.Err == nil {
		t.Fatalf("a huge image was decoded: %v", v.Err)
	}
}
