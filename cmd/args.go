package cmd

import (
	"os"

	"github.com/mm1995tk/shijimi-editor/core/msg"
)

// startArgs is what the arguments after the first one (or after a leading
// option) ask for: the path to open and whether to open it with the Markdown
// preview shown.
type startArgs struct {
	path    string
	preview bool
}

// parseStartArgs reads the arguments of a start that is not a subcommand,
// --help or --version. Options come before the path. "--" ends the options,
// so that a file name may begin with "-". An option it does not know is an
// error, not a file name, and so is --preview without a file. Arguments after
// the path are ignored, as before.
func parseStartArgs(args []string) (startArgs, error) {
	var s startArgs
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if len(a) < 2 || a[0] != '-' {
			break
		}
		if a == "--preview" {
			s.preview = true
			continue
		}
		return s, msg.Err("cli.arg.unknown", a)
	}
	if i < len(args) {
		s.path = args[i]
	}
	if s.preview {
		if s.path == "" {
			return s, msg.Err("cli.arg.previewfile")
		}
		if st, err := os.Stat(s.path); err == nil && st.IsDir() {
			return s, msg.Err("cli.arg.previewdir", s.path)
		}
	}
	return s, nil
}
