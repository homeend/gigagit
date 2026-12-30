package main

import (
	"context"
	"os"

	"github.com/mattn/go-isatty"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/tui"
)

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
			_, err := domain.OpenTUI(".").TopLevel(context.Background())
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
