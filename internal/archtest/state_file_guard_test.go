package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestStateFilesWaitForReaders: Windows refuses to replace a file someone is
// reading, and to read one being replaced, so a file gg replaces by a rename
// goes through filelock.Rename and filelock.ReadFile, which wait the moment
// out. A store that reads a refusal as "empty" would else drop its content
// with the next write.
func TestStateFilesWaitForReaders(t *testing.T) {
	t.Parallel()
	own := map[string]string{ // a plain os.Rename, each with its own answer to a refusal
		"filelock/inuse.go":       "the wait itself",
		"prcache/prcache.go":      "its own retry, with a test seam",
		"observ/rotate.go":        "retries the rollover later; logging never waits",
		"tui/session_snapshot.go": "UI thread; the next heartbeat writes again",
	}
	comment := regexp.MustCompile(`(?m)//.*$`)
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("..", path)
		rel = filepath.ToSlash(rel)
		src := comment.ReplaceAllString(string(data), "")
		if strings.Contains(src, "os.Rename") {
			if own[rel] == "" {
				t.Errorf("internal/%s calls os.Rename — use filelock.Rename", rel)
			}
			delete(own, rel)
		}
		if strings.Contains(src, "filelock.Rename(") && strings.Contains(src, "os.ReadFile(") {
			t.Errorf("internal/%s replaces its file with filelock.Rename but reads with os.ReadFile — use filelock.ReadFile", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f := range own {
		t.Errorf("internal/%s no longer calls os.Rename: drop it from the list", f)
	}
}
