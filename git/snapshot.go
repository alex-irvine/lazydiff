package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alex-irvine/lazydiff/diff"
)

type Snapshot struct {
	ID          string
	Mode        Mode
	Base        string
	RawDiff     string
	Files       []diff.File
	StatusError error
}

func (s Snapshot) Target(fileID string) (*diff.File, bool) {
	for i := range s.Files {
		if s.Files[i].ID == fileID {
			return &s.Files[i], true
		}
	}
	return nil, false
}

func (r Repository) Snapshot(ctx context.Context, mode Mode) (Snapshot, error) {
	args := []string{"diff", "--no-color", "--binary"}
	base := "HEAD"
	switch mode {
	case WorkingTree:
		args = append(args, "HEAD")
	case Staged:
		args = append(args, "--cached")
	case Branch:
		branch, err := r.DefaultBranch(ctx)
		if err != nil {
			return Snapshot{}, err
		}
		base = branch + "...HEAD"
		args = append(args, base)
	default:
		return Snapshot{}, fmt.Errorf("unsupported diff mode %d", mode)
	}
	raw, err := r.run(ctx, args...)
	if err != nil && len(raw) == 0 {
		return Snapshot{}, fmt.Errorf("collect %s diff: %w", mode, err)
	}
	rawText := string(raw)
	if mode == WorkingTree {
		untracked, untrackedErr := r.untrackedDiffs(ctx)
		if untrackedErr != nil {
			return Snapshot{}, untrackedErr
		}
		rawText += untracked
	}
	files, parseErr := diff.Parse(rawText)
	if parseErr != nil {
		return Snapshot{}, fmt.Errorf("parse %s diff: %w", mode, parseErr)
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s", mode, base, rawText)))
	return Snapshot{ID: fmt.Sprintf("%x", hash[:]), Mode: mode, Base: base, RawDiff: rawText, Files: files}, nil
}

// SnapshotBranch diffs branch against base from the point where branch left
// it (base...branch). An empty base means the repository's default branch.
func (r Repository) SnapshotBranch(ctx context.Context, branch, base string) (Snapshot, error) {
	base, err := r.resolveBase(ctx, base)
	if err != nil {
		return Snapshot{}, err
	}
	ref := base + "..." + branch
	raw, err := r.run(ctx, "diff", "--no-color", "--binary", ref)
	if err != nil && len(raw) == 0 {
		return Snapshot{}, fmt.Errorf("diff %s: %w", ref, err)
	}
	rawText := string(raw)
	files, parseErr := diff.Parse(rawText)
	if parseErr != nil {
		return Snapshot{}, fmt.Errorf("parse %s diff: %w", ref, parseErr)
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s", Branch, ref, rawText)))
	return Snapshot{ID: fmt.Sprintf("%x", hash[:]), Mode: Branch, Base: ref, RawDiff: rawText, Files: files}, nil
}

// resolveBase picks the ref a branch or worktree diff is taken against. An
// empty base means the default branch. A named branch that exists only on
// origin (a ticket branch never checked out here) is used as origin/<name>.
func (r Repository) resolveBase(ctx context.Context, base string) (string, error) {
	if base == "" {
		branch, err := r.DefaultBranch(ctx)
		if err != nil {
			return "", fmt.Errorf("resolve base for branch diff: %w", err)
		}
		return branch, nil
	}
	if _, err := r.run(ctx, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err == nil {
		return base, nil
	}
	remote := "origin/" + base
	if _, err := r.run(ctx, "rev-parse", "--verify", "--quiet", remote+"^{commit}"); err == nil {
		return remote, nil
	}
	return "", fmt.Errorf("base branch %s not found locally or on origin", base)
}

// WorktreeBranch is the branch checked out in the worktree at worktreePath,
// or "" when its HEAD is detached.
func (r Repository) WorktreeBranch(ctx context.Context, worktreePath string) (string, error) {
	if r.runner == nil {
		r.runner = ExecRunner{}
	}
	out, err := r.runner.Run(ctx, "git", "-C", worktreePath, "branch", "--show-current")
	if err != nil {
		return "", fmt.Errorf("branch of worktree %s: %w", worktreePath, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// WorktreeSnapshot diffs the worktree at worktreePath, including uncommitted
// and untracked files, against the point where its HEAD left base. An empty
// base means the default branch.
func (r Repository) WorktreeSnapshot(ctx context.Context, worktreePath, base string) (Snapshot, error) {
	if _, err := os.Stat(worktreePath); os.IsNotExist(err) {
		return Snapshot{}, fmt.Errorf("worktree directory not found: %s", worktreePath)
	}
	var against string
	var err error
	if base == "" {
		against, err = r.DefaultBranch(ctx)
		if err != nil {
			against = "main"
		}
	} else if against, err = r.resolveBase(ctx, base); err != nil {
		return Snapshot{}, err
	}

	if r.runner == nil {
		r.runner = ExecRunner{}
	}

	var raw []byte

	// Diff from the merge-base of the base and the worktree's HEAD, so commits
	// that landed on the base after the branch left it do not show as reverse
	// changes.
	mbOut, mbErr := r.runner.Run(ctx, "git", "-C", worktreePath, "merge-base", against, "HEAD")
	if mbErr == nil && len(bytes.TrimSpace(mbOut)) > 0 {
		mb := string(bytes.TrimSpace(mbOut))
		base = against
		raw, err = r.runner.Run(ctx, "git", "-C", worktreePath, "diff", "--no-color", "--binary", mb)
	} else {
		// Fallback if merge-base fails (e.g. detached / shallow / no shared history)
		base = against + "...HEAD"
		raw, err = r.runner.Run(ctx, "git", "-C", worktreePath, "diff", "--no-color", "--binary", base)
		if err != nil || len(raw) == 0 {
			base = "HEAD"
			raw, err = r.runner.Run(ctx, "git", "-C", worktreePath, "diff", "--no-color", "--binary", "HEAD")
		}
	}
	if err != nil && len(raw) == 0 {
		return Snapshot{}, fmt.Errorf("worktree diff at %s: %w", worktreePath, err)
	}
	rawText := string(raw)
	untracked, untrackedErr := r.untrackedDiffsIn(ctx, worktreePath)
	if untrackedErr != nil {
		return Snapshot{}, untrackedErr
	}
	rawText += untracked

	files, parseErr := diff.Parse(rawText)
	if parseErr != nil {
		return Snapshot{}, fmt.Errorf("parse worktree diff at %s: %w", worktreePath, parseErr)
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("worktree\x00%s\x00%s\x00%s", worktreePath, base, rawText)))
	return Snapshot{ID: fmt.Sprintf("%x", hash[:]), Mode: WorkingTree, Base: base, RawDiff: rawText, Files: files}, nil
}

func (r Repository) untrackedDiffs(ctx context.Context) (string, error) {
	return r.untrackedDiffsIn(ctx, r.Root)
}

func (r Repository) untrackedDiffsIn(ctx context.Context, dir string) (string, error) {
	if r.runner == nil {
		r.runner = ExecRunner{}
	}
	output, err := r.runner.Run(ctx, "git", "-C", dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", fmt.Errorf("list untracked files: %w", err)
	}
	var builder strings.Builder
	for _, name := range strings.Split(string(output), "\x00") {
		if name == "" {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		info, statErr := os.Stat(path)
		if statErr != nil || info.IsDir() || info.Size() > 1024*1024 {
			continue
		}
		content, diffErr := r.runner.Run(ctx, "git", "-C", dir, "diff", "--no-index", "--no-color", "--binary", "/dev/null", name)
		if diffErr != nil && len(content) == 0 {
			return "", fmt.Errorf("diff untracked file %s: %w", name, diffErr)
		}
		builder.Write(content)
	}
	return builder.String(), nil
}
