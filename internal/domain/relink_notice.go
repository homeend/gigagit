package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/homeend/gigagit/internal/model"
)

// The notices about a repository whose folder went, as both frontends name
// them: a dismissal in one silences the other. PERMANENT ids.
const (
	RepoMissingNoticePrefix = "repo_missing_"
	RepoMovedFromNoticeID   = "repo_moved_from"
)

// RepoMissingNoticeID names the notice about the repository at main.
func RepoMissingNoticeID(main string) string {
	sum := sha256.Sum256([]byte(model.KeyOf(main)))
	return RepoMissingNoticePrefix + hex.EncodeToString(sum[:4])
}

// RepoMissingKey is the dismissal scope of a repository that is not there:
// the spelling of its git dir that needs no git to know.
func RepoMissingKey(main string) string { return filepath.ToSlash(filepath.Join(main, ".git")) }
