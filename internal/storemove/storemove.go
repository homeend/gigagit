// Package storemove is what the per-repository stores share when a repository
// was renamed or moved (spec 2026-12-29-repo-relink): each store merges the
// one kept under the old path into its own (its Adopt), reading strictly —
// a file it cannot read is an error, never an empty store — and removing the
// source only once the merged copy is written. DAG leaf: stdlib + go-toml +
// filelock.
package storemove

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	"github.com/homeend/gigagit/internal/filelock"
)

// Path answers where a path went, false when the move does not touch it
// (repoid.Move.Path).
type Path = func(string) (string, bool)

// ErrUnreadable: a store file is damaged; it was left where it is.
var ErrUnreadable = errors.New("the file is damaged")

// Read parses the TOML file at path into v; found is false when there is none.
func Read(path string, v any) (found bool, err error) {
	data, err := filelock.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := toml.Unmarshal(data, v); err != nil {
		return true, fmt.Errorf("%w: %s: %w", ErrUnreadable, path, err)
	}
	return true, nil
}

// Drop removes the given files of the old store and then root itself, the
// latter only when nothing else is left in it.
func Drop(root string, files ...string) error {
	var errs []error
	for _, f := range files {
		if err := os.Remove(filepath.Join(root, f)); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	_ = os.Remove(root) // refuses a folder that is not empty
	return errors.Join(errs...)
}

// Union is mine followed by the records of theirs whose key mine lacks, and
// how many those were.
func Union[T any, K comparable](mine, theirs []T, key func(T) K) ([]T, int) {
	have := make(map[K]bool, len(mine))
	for _, v := range mine {
		have[key(v)] = true
	}
	n := 0
	for _, v := range theirs {
		if k := key(v); !have[k] {
			have[k] = true
			mine = append(mine, v)
			n++
		}
	}
	return mine, n
}
