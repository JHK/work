package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/JHK/work-cli/internal/config"
	"github.com/JHK/work-cli/internal/git"
	"github.com/JHK/work-cli/internal/shim"
	"github.com/JHK/work-cli/internal/testenv"
	"github.com/JHK/work-cli/internal/wiring"
	"github.com/JHK/work-cli/internal/worktree"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == workUnderTest {
		logLevel := DefaultLogLevel()
		slog.SetDefault(jsonLogger(os.Stderr, logLevel))
		os.Exit(Execute(stubVersion, wiring.Wire, os.Args[2:], os.Stdout, logLevel))
	}
	testenv.Main(m)
}

const stubVersion = "v0.0.0-test"

var versionLine = "work version " + stubVersion + " (" + runtime.Version() + ")\n"

func defaultWorktreesDir(repo string) string {
	return config.Default().Worktree.Dir(worktree.Repo(repo))
}

// An argument and not a variable, which the command a handoff execs would inherit.
const workUnderTest = "--work-under-test"

// session runs git for real; every other tool stands in.
type session struct {
	t        *testing.T
	Repo     string // symlinks resolved, as git reports a worktree
	Origin   string // empty where the case gave none
	Dir      string // where the shell stands
	ShimFile string // empty for a shell that never sourced the integration

	asked              func() []string
	askedByEarlierRuns int
}

func withoutSymlinks(t *testing.T, path string) string {
	t.Helper()
	out, err := filepath.EvalSymlinks(path)
	require.NoError(t, err, "resolve %s", path)
	return out
}

// A stub in answering takes the place of the one that only fails.
func repository(t *testing.T, answering ...testenv.Stub) *session {
	t.Helper()
	repo := withoutSymlinks(t, testenv.InitRepo(t))
	return &session{
		t:        t,
		Repo:     repo,
		Dir:      repo,
		ShimFile: filepath.Join(t.TempDir(), "answer"),
		asked:    testenv.Stubs(t, slices.Concat(testenv.Tools(), answering)...),
	}
}

type result struct {
	Code     int
	Answered string // what the run wrote into the file the shell named
	Out      string // empty where the case named a writer of its own
	Errored  []string
	Warned   []string
	Informed []string
	Debugged []string
	Asked    []string

	records []record
}

var ignoringWhatWasSaid = ignoring("Errored", "Warned", "Informed", "Debugged")

// came holds the run to want whole: a part left unset is one the run must leave
// empty.
func (r result) came(t *testing.T, want result, opts ...cmp.Option) {
	t.Helper()
	testenv.Equal(t, want, r, "what the run came to", append(opts, ignoringRecords)...)
}

var ignoringRecords = cmpopts.IgnoreUnexported(result{})

func ignoring(fields ...string) cmp.Option { return cmpopts.IgnoreFields(result{}, fields...) }

var askedInAnyOrder = cmp.FilterPath(
	func(p cmp.Path) bool { return p.Last().String() == ".Asked" },
	cmpopts.SortSlices(func(a, b string) bool { return a < b }),
)

// refused is for a refusal in a tool's words: one of work's own is named whole
// with [result.came].
func (r result) refused(t *testing.T, names string, alongside ...string) {
	t.Helper()
	r.came(t, result{Code: 1}, ignoring("Errored"))
	r.refusedOnceNaming(t, append([]string{names}, alongside...)...)
}

func (r result) refusedOnceNaming(t *testing.T, names ...string) {
	t.Helper()
	require.Len(t, r.Errored, 1, "work said %q; want the one refusal", r.Errored)
	for _, want := range names {
		require.Contains(t, r.Errored[0], want, "the refusal does not name %s", want)
	}
}

// A worktree that opens on a command would replace the test binary: type that one
// through [session.hands].
func (s *session) run(args ...string) result { return s.runPrintingTo(nil, args...) }

func (s *session) runPrintingTo(out io.Writer, args ...string) result {
	t := s.t
	t.Helper()
	t.Chdir(s.Dir)
	s.resetShimFile()

	var printed bytes.Buffer
	if out == nil {
		out = &printed
	}
	logLevel := DefaultLogLevel()
	var stream bytes.Buffer
	defer redirectLog(&stream, logLevel)()

	code := Execute(stubVersion, wiring.Wire, args, out, logLevel)

	return s.outcome(code, printed.String(), decodeLog(t, stream.String()))
}

func redirectLog(stream *bytes.Buffer, level *slog.LevelVar) (restore func()) {
	was := slog.Default()
	slog.SetDefault(jsonLogger(stream, level))
	return func() { slog.SetDefault(was) }
}

func (s *session) outcome(code int, out string, records []record) result {
	return result{Code: code, Answered: s.readShimFile(), Out: out,
		Errored: messagesAt(records, slog.LevelError), Warned: messagesAt(records, slog.LevelWarn),
		Informed: messagesAt(records, slog.LevelInfo), Debugged: messagesAt(records, slog.LevelDebug),
		Asked: s.askedByThisRun(), records: records}
}

func messagesAt(records []record, want slog.Level) []string {
	var out []string
	for _, one := range records {
		if one.Level == want {
			out = append(out, one.Message)
		}
	}
	return out
}

type record struct {
	Level   slog.Level
	Message string
	Values  map[string]string
}

func jsonLogger(w io.Writer, from slog.Leveler) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: from}))
}

func decodeLog(t *testing.T, stream string) []record {
	t.Helper()
	var records []record
	for line := range strings.SplitSeq(strings.TrimSpace(stream), "\n") {
		if line != "" {
			records = append(records, decodeRecord(t, line))
		}
	}
	return records
}

func decodeRecord(t *testing.T, line string) record {
	t.Helper()
	var said struct {
		Level   slog.Level `json:"level"`
		Message string     `json:"msg"`
	}
	var fields map[string]json.RawMessage
	raw := []byte(line)
	if err := errors.Join(json.Unmarshal(raw, &said), json.Unmarshal(raw, &fields)); err != nil {
		t.Fatalf("read what a run said: %v", err)
	}
	for _, own := range []string{slog.TimeKey, slog.LevelKey, slog.MessageKey} {
		delete(fields, own)
	}
	return record{Level: said.Level, Message: said.Message, Values: unquoted(fields)}
}

func unquoted(fields map[string]json.RawMessage) map[string]string {
	out := make(map[string]string, len(fields))
	for key, raw := range fields {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			text = string(raw)
		}
		out[key] = text
	}
	return out
}

func (s *session) resetShimFile() {
	t := s.t
	t.Helper()
	t.Setenv(shim.CDFileEnv, s.ShimFile)
	if err := os.Remove(s.ShimFile); err != nil && !os.IsNotExist(err) {
		t.Fatalf("empty %s: %v", s.ShimFile, err)
	}
}

func (s *session) askedByThisRun() []string {
	was := s.askedByEarlierRuns
	all := s.asked()
	s.askedByEarlierRuns = len(all)
	return all[was:]
}

func (s *session) readShimFile() string {
	t := s.t
	t.Helper()
	dir, err := os.ReadFile(s.ShimFile)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatalf("read %s: %v", s.ShimFile, err)
	}
	return strings.TrimSuffix(string(dir), "\n")
}

// hands types the command in a child, which a worktree opening on a command may
// replace.
func (s *session) hands(args ...string) result {
	t := s.t
	t.Helper()
	s.resetShimFile()
	// A child in a directory of its own would read a relative os.Args[0] against it.
	binary, err := os.Executable()
	if err != nil {
		t.Fatalf("find the test binary: %v", err)
	}
	child := exec.Command(binary, append([]string{workUnderTest}, args...)...)
	child.Dir = s.Dir
	child.Env = os.Environ()
	var out, stream bytes.Buffer
	child.Stdout, child.Stderr = &out, &stream

	code := 0
	if err := child.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("work %s: %v", strings.Join(args, " "), err)
		}
		code = exit.ExitCode()
	}
	return s.outcome(code, out.String(), decodeLog(t, stream.String()))
}

type ticket struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Status string   `json:"status"`
	Type   string   `json:"issue_type"`
	Labels []string `json:"labels,omitempty"`
	Parent string   `json:"parent,omitempty"`
}

var doable = ticket{ID: "bd-1", Title: "Do a thing", Status: "open", Type: "task", Labels: []string{"ready-for-agent"}}

func with(t ticket, f func(*ticket)) ticket {
	f(&t)
	return t
}

func ticketListing(list ...ticket) string {
	out, err := json.Marshal(list)
	if err != nil {
		panic(err)
	}
	return string(out)
}

func integrationsOn(integrations ...string) string {
	return "integrations = [\"" + strings.Join(integrations, "\", \"") + "\"]\n"
}

const literalQuotes = "'''"

func commandBlock(lines ...string) string {
	return "[claude]\ncommand = " + literalQuotes + "\n" + strings.Join(lines, "\n") + "\n" + literalQuotes + "\n"
}

func defaultSessionOnTicket(id, title string) string {
	return "claude --permission-mode=auto '--name=" + id + ": " + title + "' '/implement " + id + "'"
}

const fzfPutUp = "fzf --height 40% --reverse --prompt 'work> '"

const pickerPutUp = fzfPutUp + " --ansi --delimiter '\t' --with-nth 2.."

const (
	askedForEveryTicket  = "bd list --all --limit 0 --json"
	askedForReadyTickets = "bd ready --limit 0 --exclude-label needs-triage --exclude-label needs-info --json"
)

var awaitingTriageLabels = []string{"needs-triage", "needs-info"}

func askedToCreate(path, branch string) string {
	return "bd worktree create " + path + " --branch " + branch
}

func askedToClaim(id string) string { return "bd update " + id + " --claim" }

func askedToWorkFromScratch(id, path, branch string) []string {
	return []string{askedForEveryTicket, askedForReadyTickets, askedToCreate(path, branch), askedToClaim(id)}
}

const githubOrigin = "https://github.com/o/r"

func askedForPullRequests(origin string) string {
	return "gh pr list --repo " + origin + " --state open --limit 200 --json number,title"
}

// As bd does, the readiness listing leaves out what the query excludes by label.
func tracker(all string, ready ...ticket) testenv.Stub {
	excluding := []string{"ready"}
	for _, label := range awaitingTriageLabels {
		excluding = append(excluding, "--exclude-label", label)
	}
	triaged := slices.DeleteFunc(slices.Clone(ready), func(b ticket) bool {
		return slices.ContainsFunc(b.Labels, func(l string) bool { return slices.Contains(awaitingTriageLabels, l) })
	})
	return testenv.Stub{Name: "bd", Replies: []testenv.Reply{
		{To: []string{"list"}, Says: all},
		{To: excluding, Says: ticketListing(triaged...)},
		{To: []string{"worktree", "create"}, Shell: `git worktree add -q "$3" -b "$5"`},
		{To: []string{"update"}},
	}}
}

func tracking(t *testing.T, all, ready []ticket, otherIntegrations []string, otherSettings string, answering ...testenv.Stub) *session {
	t.Helper()
	s := repository(t, append([]testenv.Stub{tracker(ticketListing(all...), ready...)}, answering...)...)
	s.writeSettings(integrationsOn(append([]string{"beads"}, otherIntegrations...)...) + otherSettings)
	return s
}

const pullRequest7HeadSubject = "the pull request's head"

func reviewingPullRequest7(t *testing.T, otherIntegrations []string, answering ...testenv.Stub) *session {
	t.Helper()
	s := repository(t, answering...)
	s.Origin = testenv.InitRepo(t)
	testenv.Git(t, s.Origin, "commit", "--allow-empty", "-m", pullRequest7HeadSubject)
	testenv.Git(t, s.Origin, "update-ref", "refs/pull/7/head", "HEAD")
	testenv.Git(t, s.Repo, "remote", "add", "origin", s.Origin)
	s.writeSettings(integrationsOn(append([]string{"github"}, otherIntegrations...)...))
	return s
}

func (s *session) worktreePath(name string) string {
	return filepath.Join(defaultWorktreesDir(s.Repo), name)
}

func (s *session) addWorktree(name string) string { return s.addWorktreeOnBranch(name, name) }

func (s *session) addWorktreeOnBranch(dir, branch string) string {
	s.t.Helper()
	path := s.worktreePath(dir)
	testenv.Git(s.t, s.Repo, "worktree", "add", "-b", branch, path)
	return path
}

func (s *session) addDetachedWorktree(name string) string {
	s.t.Helper()
	path := s.worktreePath(name)
	testenv.Git(s.t, s.Repo, "worktree", "add", "--detach", path)
	return path
}

func (s *session) writeSettings(body string) string {
	s.t.Helper()
	return testenv.Settings(s.t, body)
}

func (s *session) worktreesDirInRepo() string {
	s.t.Helper()
	rel, err := filepath.Rel(s.Repo, defaultWorktreesDir(s.Repo))
	require.NoError(s.t, err, "the worktree directory is not under the repository")
	return rel + "/"
}

func (s *session) makeEverySortOfChange() {
	s.t.Helper()
	testenv.Write(s.t, filepath.Join(s.Dir, "tracked"), "as committed")
	testenv.Write(s.t, filepath.Join(s.Dir, ".gitignore"), "ignored\n"+s.worktreesDirInRepo())
	testenv.Git(s.t, s.Dir, "add", "tracked", ".gitignore")
	testenv.Git(s.t, s.Dir, "commit", "-m", "a file to change")

	testenv.Write(s.t, filepath.Join(s.Dir, "staged"), "staged")
	testenv.Git(s.t, s.Dir, "add", "staged")
	testenv.Write(s.t, filepath.Join(s.Dir, "tracked"), "changed")
	testenv.Write(s.t, filepath.Join(s.Dir, "untracked"), "untracked")
	testenv.Write(s.t, filepath.Join(s.Dir, "ignored"), "ignored")
}

func (s *session) hasBranch(name string) bool {
	s.t.Helper()
	return git.HasBranch(worktree.Repo(s.Repo), worktree.Branch(name))
}

func (s *session) hasWorktree(path string) bool {
	s.t.Helper()
	list, err := git.Worktrees(worktree.Repo(s.Repo))
	if err != nil {
		s.t.Fatalf("read the repository's worktrees: %v", err)
	}
	return slices.ContainsFunc(list, func(w git.Worktree) bool { return git.SameDir(w.Path, worktree.Path(path)) })
}

type recordingPicker struct {
	t    *testing.T
	file string
}

func newRecordingPicker(t *testing.T) *recordingPicker {
	t.Helper()
	return &recordingPicker{t: t, file: filepath.Join(t.TempDir(), "screen")}
}

func (s *recordingPicker) dismissing() testenv.Stub {
	return testenv.Stub{Name: "fzf", Shell: "cat > " + s.file, Exits: 1}
}

func (s *recordingPicker) answering(row string) testenv.Stub {
	stub := s.dismissing()
	stub.Says, stub.Exits = row, 0
	return stub
}

func (s *recordingPicker) takeRows() []string {
	t := s.t
	t.Helper()
	out, err := os.ReadFile(s.file)
	require.NoError(t, err, "the picker was never put up")
	require.NoError(t, os.Remove(s.file), "the screen could not be cleared")
	var got []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			_, row, _ := strings.Cut(line, "\t")
			got = append(got, row)
		}
	}
	return got
}

func withoutHighlight(row string) string {
	return strings.NewReplacer(highlight, "", reset, "").Replace(row)
}

func nameAndWhere(row string) (name, where string) {
	head, _, _ := strings.Cut(withoutHighlight(row), "  ·  ")
	head, where, _ = strings.Cut(head, "(")
	where, _, _ = strings.Cut(where, ")")
	fields := strings.Fields(head)
	return fields[len(fields)-1], where
}

func namesOnScreen(rows []string) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i], _ = nameAndWhere(row)
	}
	return out
}
