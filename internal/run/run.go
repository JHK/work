// Package run spawns the command-line tools work reaches.
package run

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
)

// Output trims the trailing newlines. A failure names the command as it was run,
// with the first line of its stderr.
func Output(dir, bin string, args ...string) (string, error) {
	return output(dir, false, bin, args...)
}

func OutputInEnglish(dir, bin string, args ...string) (string, error) {
	return output(dir, true, bin, args...)
}

func output(dir string, english bool, bin string, args ...string) (string, error) {
	cmd := Command(dir, bin, args...)
	if english {
		cmd.Env = append(os.Environ(), "LC_ALL=C")
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		what := CommandLine(bin, args...)
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("%s: %s is not on PATH", what, bin)
		}
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			return "", fmt.Errorf("%s: %s", what, msg)
		}
		return "", fmt.Errorf("%s: %w", what, err)
	}
	return strings.TrimRight(stdout.String(), "\n"), nil
}

// Command also logs the command line.
func Command(dir, bin string, args ...string) *exec.Cmd {
	slog.Info(CommandLine(bin, args...))
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	return cmd
}

func OutputJSON[T any](dir, bin string, args ...string) (T, error) {
	var v T
	out, err := Output(dir, bin, args...)
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return v, fmt.Errorf("%s: %w", CommandLine(bin, args...), err)
	}
	return v, nil
}

func CommandLine(bin string, args ...string) string {
	if len(args) == 0 {
		return bin
	}
	return bin + " " + strings.Join(args, " ")
}
