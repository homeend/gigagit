package filelock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func inUsePair(t *testing.T) (from, to string) {
	t.Helper()
	dir := t.TempDir()
	from, to = filepath.Join(dir, "new"), filepath.Join(dir, "state")
	for p, body := range map[string]string{from: "new", to: "old"} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return from, to
}

// A reader that lets go in time never costs the write (on Windows the plain
// os.Rename fails here).
func TestRenameWaitsForAReader(t *testing.T) {
	t.Parallel()
	from, to := inUsePair(t)
	f, err := os.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { f.Close() })
	if err := Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadFile(to); err != nil || string(b) != "new" {
		t.Errorf("read %q, %v", b, err)
	}
}

// A handle that never lets go is an error within the budget, not a hang.
func TestRenameGivesUp(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to replace an open file")
	}
	from, to := inUsePair(t)
	f, err := os.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	start := time.Now()
	if err := Rename(from, to); err == nil {
		t.Error("replaced a file that is open")
	}
	if d := time.Since(start); d < inUseWait || d > 3*inUseWait {
		t.Errorf("gave up after %v", d)
	}
}

// Nothing to wait for: the ordinary "no such file" is answered at once.
func TestMissingFileIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	start := time.Now()
	_, err := ReadFile(filepath.Join(t.TempDir(), "none"))
	if !errors.Is(err, fs.ErrNotExist) || time.Since(start) > inUseWait/2 {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}
