// Package repoid gives a repository an identity of its own, so gg knows it
// again after its folder was renamed or moved (spec 2026-12-29-repo-relink):
// an ID file in the common git dir, a machine-local registry of the path each
// ID was last seen at, and Move, which rewrites paths from the old folder to
// the new one. Records only: it runs no git and searches nothing. DAG leaf:
// stdlib + go-toml + model + filelock.
package repoid

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/filelock"
)

// File is the ID file of the repository whose common git dir is commonDir,
// beside gg's counters. One repository, one file: every worktree shares it.
func File(commonDir string) string { return filepath.Join(commonDir, "gg", "repo-id") }

const idBytes = 16

func valid(id string) bool {
	b, err := hex.DecodeString(id)
	return err == nil && len(b) == idBytes
}

// Read is the repository's ID, "" when it has none (no file, or one that
// holds something else).
func Read(commonDir string) (string, error) {
	data, err := filelock.ReadFile(File(commonDir))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(data))
	if !valid(id) {
		return "", nil
	}
	return id, nil
}

// Ensure is Read, giving the repository an ID when it has none.
func Ensure(commonDir string) (string, error) {
	if id, err := Read(commonDir); id != "" || err != nil {
		return id, err
	}
	return mint(commonDir, false)
}

// Renew gives the repository a new ID: it is a copy, and carries the
// original's.
func Renew(commonDir string) (string, error) { return mint(commonDir, true) }

func mint(commonDir string, replace bool) (string, error) {
	// Never MkdirAll: a repository renamed at this moment would come back as
	// an empty folder, and look present.
	if err := os.Mkdir(filepath.Dir(File(commonDir)), 0o755); err != nil && !os.IsExist(err) {
		return "", err
	}
	unlock, err := filelock.AcquireExisting(File(commonDir) + ".lock")
	if err != nil {
		return "", err
	}
	defer unlock()
	if !replace { // another gg may have been first
		if id, err := Read(commonDir); id != "" || err != nil {
			return id, err
		}
	}
	b := make([]byte, idBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	return id, writeFile(File(commonDir), []byte(id+"\n"))
}

// writeFile replaces path whole (temp file + rename).
func writeFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = filelock.Rename(tmp.Name(), path)
	}
	if werr != nil {
		os.Remove(tmp.Name())
	}
	return werr
}
