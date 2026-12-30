package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/mattn/go-isatty"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/tui"
)

// exitNoRepo is launchTUI's "no working tree here, nothing reported yet"; it
// never leaves the process.
const exitNoRepo = -1

// absFlagPath makes a path given on the command line survive a chdir.
func absFlagPath(p string) string {
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// writeCwdFile tells the wrapping shell where to go: the worktree the session
// switched to, else the repository picked on the start screen. With neither
// nothing is written and the shell stays put.
func writeCwdFile(file, switched, picked string) {
	if switched == "" {
		switched = picked
	}
	if file != "" && switched != "" {
		_ = os.WriteFile(file, []byte(switched), 0o644)
	}
}

// pickStart decides where a plain `gg` opens. In a repository — and in every
// case the start screen is not for: no terminal, --workspace, any other git
// failure — it returns ("", false, nil) and the launch goes on in the current
// folder. Outside one, run shows the start screen; "" from it means quit.
func pickStart(wsName string, tty bool, top func() error, run func() (string, error)) (dir string, quit bool, err error) {
	if !tty || wsName != "" || !domain.OutsideRepository(top()) {
		return "", false, nil
	}
	dir, err = run()
	return dir, dir == "", err
}

// startFolder is pickStart over the real terminal, git and start screen.
func startFolder(wsName string) (dir string, quit bool, err error) {
	return pickStart(wsName, isTerminal(os.Stdin) && isTerminal(os.Stdout),
		func() error {
			_, err := domain.RepoRoot(context.Background(), ".")
			return err
		},
		func() (string, error) {
			cwd, err := os.Getwd()
			if err != nil {
				return "", err
			}
			return tui.RunStart(tui.StartOptions{Dir: cwd, StatePath: repos.DefaultStatePath()})
		})
}

func isTerminal(f *os.File) bool {
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}
