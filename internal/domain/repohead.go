package domain

import (
	"github.com/homeend/gigagit/internal/git"
	"github.com/homeend/gigagit/internal/model"
)

// RepoHead reports what HEAD points to in the checkout at dir (a short
// branch name, a 7-char sha for a detached HEAD, "" when unreadable), from
// file stats alone — no git process. For repo pickers that list every
// registered checkout; the served repo's branch is CurrentBranch.
func RepoHead(dir string) string { return git.HeadAt(dir) }

// WorktreeAt is a linked worktree's list entry read from its files, for a
// worktree the list at hand does not hold yet. No git process.
func WorktreeAt(dir string) model.Worktree { return git.WorktreeAt(dir) }
