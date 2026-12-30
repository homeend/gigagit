// Package repos maintains gigagit's machine-local registry of recently opened
// repositories — the data behind the repo switcher. The registry is state, not
// config: it lives under the user's state dir and is never committed.
package repos

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/homeend/gigagit/internal/filelock"
)

// NoRemote is Entry.Remote's "this checkout has no remote" sentinel. It is
// deliberately a value no useful remote name would collide with in practice,
// and it is stored (rather than left empty) so a remoteless repository is not
// re-probed — two git invocations — on every single link resolution. Touch's
// empty-remote rule keeps it: an empty value never overwrites a stored one.
const NoRemote = "-"

// Entry is one known repository.
type Entry struct {
	Path       string    `toml:"path"`        // absolute top-level path
	LastOpened time.Time `toml:"last_opened"` // MRU sort key
	// Remote is the repository name of the entry's default remote ("gigagit"),
	// as computed BY THE CALLER — this package stays a DAG leaf and knows
	// nothing about git. "" means unknown (an entry written by an older gg);
	// the link resolver fills it in lazily via SetRemote. NoRemote ("-") is
	// the memoised answer "this checkout HAS no remote", so the resolver
	// probes such an entry once instead of on every resolve forever; it is a
	// sentinel and never matches a link's repository name.
	Remote string `toml:"remote"`
}

// Name is an Entry's display name.
func Name(e Entry) string { return filepath.Base(e.Path) }

// registry is the on-disk shape of repos.toml.
type registry struct {
	Repos []Entry `toml:"repos"`
}

// DefaultStatePath resolves the platform-appropriate registry location:
// $XDG_STATE_HOME/gg/repos.toml when set, else %LocalAppData%/gg/repos.toml on Windows,
// else ~/.local/state/gg/repos.toml. "" (recording disabled) if no home exists.
func DefaultStatePath() string {
	// An explicitly-set $XDG_STATE_HOME wins on every platform (it is a
	// deliberate override — and the only way tests can isolate state on
	// Windows); %LocalAppData% is the ambient Windows default.
	if s := os.Getenv("XDG_STATE_HOME"); s != "" {
		return filepath.Join(s, "gg", "repos.toml")
	}
	if runtime.GOOS == "windows" {
		if lad := os.Getenv("LocalAppData"); lad != "" {
			return filepath.Join(lad, "gg", "repos.toml")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "state", "gg", "repos.toml")
}

// read loads the raw registry. A missing or corrupt file acts as empty — the
// registry is best-effort history and must never block gg.
func read(statePath string) registry {
	var reg registry
	data, err := filelock.ReadFile(statePath)
	if err != nil {
		return reg
	}
	if err := toml.Unmarshal(data, &reg); err != nil {
		return registry{}
	}
	return reg
}

// alive reports whether an entry's path still exists.
func alive(e Entry) bool {
	_, err := os.Stat(e.Path)
	return err == nil
}

// prune drops entries whose path no longer exists.
func prune(reg registry) registry {
	kept := reg.Repos[:0]
	for _, e := range reg.Repos {
		if alive(e) {
			kept = append(kept, e)
		}
	}
	reg.Repos = kept
	return reg
}

// Load returns the known repos MRU-first (most recently opened first), with
// dead paths dropped. An empty statePath, or a missing/corrupt file, yields an
// empty list. Pruning here is in-memory only; the file is rewritten on the
// next Touch/Remove.
func Load(statePath string) []Entry {
	if statePath == "" {
		return nil
	}
	return newestFirst(prune(read(statePath)))
}

// LoadAll is Load with the entries whose folder is gone still in it: it
// touches no repository, so one on a dead network mount cannot hang it. The
// caller checks the folders its own way.
func LoadAll(statePath string) []Entry {
	if statePath == "" {
		return nil
	}
	return newestFirst(read(statePath))
}

func newestFirst(reg registry) []Entry {
	sort.SliceStable(reg.Repos, func(a, b int) bool {
		return reg.Repos[a].LastOpened.After(reg.Repos[b].LastOpened)
	})
	return reg.Repos
}

// Touch records repoPath with now as its LastOpened and remote as its remote
// repository name, deduplicating by cleaned absolute path and pruning dead
// entries, then persists atomically. An empty statePath disables recording (a
// silent no-op) — production entry points wire the real path; tests and bare
// constructors stay hermetic.
//
// An EMPTY remote leaves any stored name in place. Computing the name costs
// two git invocations, which the one-shot CLI must not pay on every command;
// it passes "" and lets the longer-lived frontends (and the link resolver's
// lazy backfill) supply the value.
func Touch(statePath, repoPath, remote string, now time.Time) error {
	if statePath == "" {
		return nil
	}
	if abs, err := filepath.Abs(repoPath); err == nil {
		repoPath = abs
	}
	repoPath = filepath.Clean(repoPath)

	reg := prune(read(statePath))
	found := false
	for i := range reg.Repos {
		if reg.Repos[i].Path == repoPath {
			reg.Repos[i].LastOpened = now
			if remote != "" {
				reg.Repos[i].Remote = remote
			}
			found = true
			break
		}
	}
	if !found {
		reg.Repos = append(reg.Repos, Entry{Path: repoPath, LastOpened: now, Remote: remote})
	}
	return write(statePath, reg)
}

// SetRemote records repoPath's remote repository name WITHOUT touching its
// LastOpened — the link resolver's lazy backfill for entries an older gg
// wrote. Resolving a link is not opening a repository, so it must not reorder
// the switcher's MRU. An absent entry (or an empty statePath) is a no-op, not
// an error.
func SetRemote(statePath, repoPath, remote string) error {
	if statePath == "" {
		return nil
	}
	if abs, err := filepath.Abs(repoPath); err == nil {
		repoPath = abs
	}
	repoPath = filepath.Clean(repoPath)
	reg := read(statePath)
	for i := range reg.Repos {
		if reg.Repos[i].Path == repoPath {
			if reg.Repos[i].Remote == remote {
				return nil // nothing to write
			}
			reg.Repos[i].Remote = remote
			return write(statePath, reg)
		}
	}
	return nil
}

// Remove forgets repoPath. Removing an absent entry is not an error. The repo
// on disk is never touched — only the registry entry.
func Remove(statePath, repoPath string) error {
	if statePath == "" {
		return nil
	}
	repoPath = filepath.Clean(repoPath)
	reg := read(statePath)
	kept := reg.Repos[:0]
	for _, e := range reg.Repos {
		if e.Path != repoPath {
			kept = append(kept, e)
		}
	}
	reg.Repos = kept
	return write(statePath, reg)
}

// write persists reg via a temp file + rename in the target directory, so a
// concurrent reader never sees a half-written file (the seq-state pattern).
func write(statePath string, reg registry) error {
	dir := filepath.Dir(statePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := toml.Marshal(reg)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "repos-*.toml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := filelock.Rename(tmpName, statePath); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
