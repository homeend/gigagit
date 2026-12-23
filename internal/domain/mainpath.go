package domain

import (
	"context"
	"path/filepath"
	"strings"
)

// mainPath is the path of the first entry of git's worktree list (the main
// checkout; "" when it cannot be read) without reading that list, which looks
// into every worktree: git names the entry by the common git dir, so a ".git"
// directory's parent is it. Any other common dir — a bare repository, a
// submodule, a separate git dir — is left to the list. Unlike RepoMainPath it
// is git's own answer, also where that is a git dir and no checkout.
func (s *Service) mainPath(ctx context.Context) string {
	if common, err := s.GitCommonDir(ctx); err == nil && filepath.IsAbs(common) && strings.EqualFold(filepath.Base(common), ".git") {
		return filepath.Dir(common)
	}
	if wts, err := s.Worktrees(ctx); err == nil && len(wts) > 0 {
		return wts[0].Path
	}
	return ""
}
