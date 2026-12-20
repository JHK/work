// Package shim is the shell function work is called through, and the file that
// function reads the worktree back from.
package shim

import (
	_ "embed"
	"fmt"
	"io"
	"os"
)

const CDFileEnv = "WORK_CD_FILE"

//go:embed work.fish
var Fish string

//go:embed work.bash
var BashAndZsh string

func Answer(dir string, stdout io.Writer) (intoShimFile bool, _ error) {
	if file := os.Getenv(CDFileEnv); file != "" {
		return true, os.WriteFile(file, []byte(dir+"\n"), 0o600)
	}
	_, err := fmt.Fprintln(stdout, dir)
	return false, err
}

func UnsetCDFile() error { return os.Unsetenv(CDFileEnv) }
