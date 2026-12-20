package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/JHK/work-cli/internal/run"
	"github.com/JHK/work-cli/internal/worktree"
)

// Root is the main worktree even where dir is in a linked one, and a bare
// repository's own directory.
func Root(dir worktree.Path) (worktree.Repo, error) {
	out, err := git(dir, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--is-bare-repository")
	if err != nil {
		// Any other failure keeps git's words, which name the way out.
		noRepository := strings.Contains(err.Error(), "not a git repository")
		if !noRepository {
			return "", err
		}
		return "", errors.New("no git repository here")
	}
	gitDir, rest, _ := strings.Cut(out, "\n")
	commonDir, bare, _ := strings.Cut(rest, "\n")
	commonDir = filepath.Clean(commonDir)

	if bare == "true" {
		return worktree.Repo(commonDir), nil
	}
	inLinkedWorktree := filepath.Clean(gitDir) != commonDir
	if inLinkedWorktree {
		if filepath.Base(commonDir) == ".git" {
			return worktree.Repo(filepath.Dir(commonDir)), nil
		}
		return worktree.Repo(commonDir), nil
	}
	// A main worktree's git directory need not be the .git beside it.
	top, err := git(dir, "rev-parse", "--show-toplevel")
	return worktree.Repo(top), err
}

func SameDir(a, b worktree.Path) bool {
	return realPath(a) == realPath(b)
}

// Inside is true of dir itself too.
func Inside(path, dir worktree.Path) bool {
	_, ok := RelativeTo(path, dir)
	return ok
}

// RelativeTo is "." where path is dir.
func RelativeTo(path, dir worktree.Path) (rel string, inside bool) {
	rel, err := filepath.Rel(realPath(dir), realPath(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// git reports a worktree with its symlinks resolved, so paths compare by the real one.
func realPath(path worktree.Path) string {
	if p, err := filepath.EvalSymlinks(string(path)); err == nil {
		return p
	}
	return filepath.Clean(string(path))
}

type Worktree struct {
	Path   worktree.Path
	Branch worktree.Branch // empty where the worktree is detached
	Bare   bool            // the row a bare repository lists for itself, with no working tree
	Main   bool
}

// Worktrees lists the main worktree first.
func Worktrees(repo worktree.Repo) ([]Worktree, error) {
	out, err := inRepo(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []Worktree
	for line := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			list = append(list, Worktree{Path: worktree.Path(p)})
			continue
		}
		if len(list) == 0 {
			continue
		}
		at := &list[len(list)-1]
		if ref, ok := strings.CutPrefix(line, "branch "); ok {
			at.Branch = worktree.Branch(strings.TrimPrefix(ref, "refs/heads/"))
		} else if line == "bare" {
			at.Bare = true
		}
	}
	return mainFirst(repo, list), nil
}

func mainFirst(repo worktree.Repo, list []Worktree) []Worktree {
	for i := range list {
		list[i].Main = SameDir(list[i].Path, worktree.Path(repo))
	}
	at := slices.IndexFunc(list, func(w Worktree) bool { return w.Main })
	if at > 0 {
		main := list[at]
		list = slices.Insert(slices.Delete(list, at, at+1), 0, main)
	}
	return list
}

func HasBranch(repo worktree.Repo, branch worktree.Branch) bool {
	_, err := inRepo(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+string(branch))
	return err == nil
}

const origin = "origin"

// OriginURL is empty where the repository has no origin.
func OriginURL(repo worktree.Repo) string {
	url, err := inRepo(repo, "remote", "get-url", origin)
	if err != nil {
		return ""
	}
	return url
}

func FetchFromOrigin(repo worktree.Repo, refspec string) error {
	_, err := inRepo(repo, "fetch", origin, refspec)
	return err
}

func TrackOriginRef(repo worktree.Repo, branch worktree.Branch, ref string) error {
	section := "branch." + string(branch)
	if _, err := inRepo(repo, "config", section+".remote", origin); err != nil {
		return err
	}
	_, err := inRepo(repo, "config", section+".merge", ref)
	return err
}

func AddWorktreeOnExistingBranch(repo worktree.Repo, path worktree.Path, branch worktree.Branch) error {
	return addWorktree(worktree.Path(repo), path, string(branch))
}

func AddWorktreeOnNewBranch(forkFrom, path worktree.Path, branch worktree.Branch) error {
	return addWorktree(forkFrom, path, "-b", string(branch))
}

func CheckVacant(path worktree.Path) error {
	if _, err := os.Lstat(string(path)); err == nil {
		return fmt.Errorf("%s is already there; take that directory away first", path)
	}
	return nil
}

func MoveWorktree(repo worktree.Repo, from, to worktree.Path) error {
	// git would nest the worktree inside a destination already there.
	if err := CheckVacant(to); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(string(to)), 0o755); err != nil {
		return err
	}
	_, err := inRepo(repo, "worktree", "move", string(from), string(to))
	return err
}

func RenameBranch(repo worktree.Repo, from, to worktree.Branch) error {
	_, err := inRepo(repo, "branch", "--move", string(from), string(to))
	return err
}

// Dirty asks as git's own removal does. A worktree it cannot read counts as clean.
func Dirty(path worktree.Path) bool {
	out, err := git(path, "status", "--porcelain", "--ignore-submodules=none")
	return err == nil && out != ""
}

func Stash(dir worktree.Path) (saved bool, _ error) {
	before := countStashEntries(dir)
	if _, err := git(dir, "stash", "push", "--include-untracked"); err != nil {
		return false, err
	}
	return countStashEntries(dir) > before, nil
}

// Unstash keeps the entry where it will not apply, and may leave dir part-written.
func Unstash(dir worktree.Path) error {
	_, err := git(dir, "stash", "pop", "--index")
	return err
}

// Comparing refs/stash would miss a save: two of the same state within a second
// make the one commit.
func countStashEntries(dir worktree.Path) int {
	out, err := git(dir, "rev-list", "--walk-reflogs", "--count", "refs/stash")
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0
	}
	return n
}

func RemoveWorktree(repo worktree.Repo, path worktree.Path, force bool) error {
	args := []string{"worktree", "remove", string(path)}
	if force {
		args = append(args, "--force")
	}
	_, err := inRepo(repo, args...)
	return err
}

func RemoveEmptyParents(path, upTo worktree.Path) {
	rel, inside := RelativeTo(path, upTo)
	if !inside {
		return
	}
	parent := string(path)
	for rel = filepath.Dir(rel); rel != "."; rel = filepath.Dir(rel) {
		parent = filepath.Dir(parent)
		if os.Remove(parent) != nil {
			return
		}
	}
}

// ForceDeleteBranch is refused while a worktree has the branch checked out.
func ForceDeleteBranch(repo worktree.Repo, branch worktree.Branch) error {
	_, err := inRepo(repo, "branch", "--delete", "--force", string(branch))
	return err
}

// -q leaves the progress line off stderr, where a failure's message is read from.
func addWorktree(dir, path worktree.Path, args ...string) error {
	_, err := git(dir, append([]string{"worktree", "add", "-q", string(path)}, args...)...)
	return err
}

// git translates its refusals, and [Root] reads one of them.
func git(dir worktree.Path, args ...string) (string, error) {
	return run.OutputInEnglish(string(dir), "git", args...)
}

func inRepo(repo worktree.Repo, args ...string) (string, error) {
	return git(worktree.Path(repo), args...)
}
