package domain

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/gitcmd"
	"github.com/homeend/gigagit/internal/gitexec"
	"github.com/homeend/gigagit/internal/observ"
)

// RepoRoot is the top level of the working tree dir is in, asked of a git
// that speaks English whatever the user's language: OutsideRepository reads
// the wording of the error, and git translates it.
func RepoRoot(ctx context.Context, dir string) (string, error) {
	return repoRoot(ctx, gitexec.NewExecRunner("git", dir, observ.NewRing(1)))
}

func repoRoot(ctx context.Context, r gitexec.Runner) (string, error) {
	argv := gitcmd.New("rev-parse").Arg("--show-toplevel").ToArgv()
	res, err := r.RunEnv(ctx, "git rev-parse (toplevel)", argv, []string{"LC_ALL=C"})
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimRight(res.Stdout, "\r\n")), nil
}

// OutsideRepository reports whether err — from RepoRoot — is git saying that
// the folder is in no repository at all ("not a git repository (or any of the
// parent directories)", "(or any parent up to mount point …)"). A linked
// worktree whose repository is gone is NOT one: git names the broken path
// there, and that message must reach the user.
func OutsideRepository(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "not a git repository (or any")
}
