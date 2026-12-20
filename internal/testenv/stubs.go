package testenv

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/run"
)

// Tools are the stand-ins for everything work reaches beyond git, each failing
// where it is reached at all, so a question put to one is recorded rather than
// answered.
func Tools() []Stub {
	return []Stub{
		{Name: "bd", Exits: 1},
		{Name: "gh", Exits: 1},
		{Name: "mise", Exits: 1},
		{Name: "claude", Exits: 1},
		{Name: "fzf", Exits: 1},
	}
}

// Stub is a stand-in for one tool: the name it answers to, and either the one
// answer it gives whatever it is asked or the [Reply] list it answers each
// question with. One that names replies refuses a question none of them matches.
type Stub struct {
	Name     string
	Says     string // on stdout
	Grumbles string // on stderr
	Exits    int    // the exit status
	Shell    string // run after recording and before answering; a failure takes the stand-in down
	Replies  []Reply
}

// Reply is one answer a stand-in has ready for a question carrying every word in
// To, said the way a [Stub] says its own. The first reply naming a question
// answers it, however often it is asked.
type Reply struct {
	To       []string
	Says     string
	Grumbles string
	Exits    int
	Shell    string
}

// Stubs puts a stand-in for each tool on PATH ahead of the machine's own, and
// hands back what they were asked to run. Where two name one tool the last
// stands. A stand-in is this test binary under the tool's name, so only a reply
// naming a Shell needs anything else on PATH.
func Stubs(t *testing.T, stubs ...Stub) func() []string {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}
	dir := t.TempDir()
	for _, s := range stubs {
		at := filepath.Join(dir, s.Name)
		// A stub naming the same tool has linked it already.
		if err := os.Symlink(binary, at); err != nil && !os.IsExist(err) {
			t.Fatalf("stand in for %s: %v", s.Name, err)
		}
		Write(t, at+repliesSuffix, encodedReplies(t, s))
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return func() []string { return questionsAsked(t, dir) }
}

func questionsAsked(t *testing.T, dir string) []string {
	out, err := os.ReadFile(filepath.Join(dir, questionLog))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read %s: %v", questionLog, err)
	}
	var ran []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			ran = append(ran, line)
		}
	}
	return ran
}

const (
	repliesSuffix = ".replies"
	questionLog   = "log"

	exitOfNoTool = 2 // no tool work reaches answers with it
)

func encodedReplies(t *testing.T, s Stub) string {
	t.Helper()
	replies := s.Replies
	if len(replies) == 0 {
		replies = []Reply{{Says: s.Says, Grumbles: s.Grumbles, Exits: s.Exits, Shell: s.Shell}}
	} else if s.Says != "" || s.Grumbles != "" || s.Exits != 0 || s.Shell != "" {
		t.Fatalf("stub %s answers both the same way and by question; want that one answer put in a reply of its own", s.Name)
	}
	body, _ := json.Marshal(replies)
	return string(body)
}

func exitIfStandIn() {
	at, err := exec.LookPath(os.Args[0])
	if err != nil {
		return
	}
	body, err := os.ReadFile(at + repliesSuffix)
	if err != nil {
		return
	}
	var replies []Reply
	must(json.Unmarshal(body, &replies))
	dir, name, args := filepath.Dir(at), filepath.Base(at), os.Args[1:]
	recordQuestion(dir, name, args)
	for _, r := range replies {
		if r.matches(args) {
			os.Exit(r.say(name, args))
		}
	}
	fmt.Fprintf(os.Stderr, "%s: no reply to: %s\n", name, strings.Join(args, " "))
	os.Exit(exitOfNoTool)
}

func recordQuestion(dir, name string, args []string) {
	log, err := os.OpenFile(filepath.Join(dir, questionLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	must(err)
	_, err = fmt.Fprintln(log, run.CommandLine(name, args...))
	must(err)
	must(log.Close())
}

func (r Reply) matches(args []string) bool {
	return !slices.ContainsFunc(r.To, func(word string) bool { return !slices.Contains(args, word) })
}

func (r Reply) say(name string, args []string) int {
	if r.Shell != "" {
		// sh takes the word after its script as $0, so the question starts at $1.
		cmd := exec.Command("sh", append([]string{"-c", r.Shell, name}, args...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if cmd.ProcessState == nil {
				must(err)
			}
			return cmd.ProcessState.ExitCode()
		}
	}
	_, _ = io.WriteString(os.Stdout, r.Says)
	_, _ = io.WriteString(os.Stderr, r.Grumbles)
	return r.Exits
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
