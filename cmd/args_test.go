package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStartArgs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		args    []string
		want    startArgs
		wantErr bool
	}{
		{"file", []string{file}, startArgs{path: file}, false},
		{"directory", []string{dir}, startArgs{path: dir}, false},
		{"preview file", []string{"--preview", file}, startArgs{path: file, preview: true}, false},
		{"preview then --", []string{"--preview", "--", "-x.md"}, startArgs{path: "-x.md", preview: true}, false},
		{"-- then a dash name", []string{"--", "-x.md"}, startArgs{path: "-x.md"}, false},
		{"after -- an option is a file", []string{"--", "--preview"}, startArgs{path: "--preview"}, false},
		{"preview a missing file", []string{"--preview", filepath.Join(dir, "new.md")}, startArgs{path: filepath.Join(dir, "new.md"), preview: true}, false},
		{"unknown option", []string{"-x"}, startArgs{}, true},
		{"unknown option before file", []string{"--nope", file}, startArgs{}, true},
		{"preview alone", []string{"--preview"}, startArgs{}, true},
		{"preview and --", []string{"--preview", "--"}, startArgs{}, true},
		{"preview a directory", []string{"--preview", dir}, startArgs{}, true},
	}
	for _, c := range cases {
		got, err := parseStartArgs(c.args)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, want error %v", c.name, err, c.wantErr)
			continue
		}
		if !c.wantErr && got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
