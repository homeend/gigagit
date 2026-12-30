package domain

import "strings"

// OutsideRepository reports whether err is git saying that the folder is in
// no repository at all ("not a git repository (or any of the parent
// directories)", "(or any parent up to mount point …)"). A linked worktree
// whose repository is gone is NOT one: git names the broken path there, and
// that message must reach the user.
func OutsideRepository(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "not a git repository (or any")
}
