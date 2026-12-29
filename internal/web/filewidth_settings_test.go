package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
)

// Settings → file width: GET shows the width in effect, POST writes the
// GLOBAL [ui] file_width (refusing what the views cannot use) and tells a
// hosting terminal to re-read its config; health then carries the new width.
func TestSettingsFileWidth(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := New(domain.Open(newRepoDir(t, 1)))
	notified := 0
	srv.SetConfigChanged(func(relocated bool) {
		if !relocated {
			notified++
		}
	})
	ts := serve(t, srv)
	var got struct {
		FileWidth int `json:"file_width"`
	}
	if code := getJSON(t, ts, "/api/settings", &got); code != http.StatusOK || got.FileWidth != 200 {
		t.Fatalf("GET = %d, file_width %d; want 200", code, got.FileWidth)
	}
	for _, bad := range []string{"0", "7", "-2"} {
		if code := postJSON(t, ts, "/api/settings", `{"file_width":`+bad+`}`, "application/json", "", nil); code != http.StatusBadRequest {
			t.Errorf("file_width %s: POST = %d, want 400", bad, code)
		}
	}
	if code := postJSON(t, ts, "/api/settings", `{"file_width":120}`, "application/json", "", nil); code != http.StatusOK {
		t.Fatalf("POST 120 = %d", code)
	}
	if cfg, err := config.Load(config.DefaultGlobalPath(), ""); err != nil || cfg.UI.FileWidthCols() != 120 {
		t.Fatalf("global file_width = %d (%v), want 120", cfg.UI.FileWidthCols(), err)
	}
	if notified != 1 {
		t.Errorf("the hosting terminal was told %d times, want once", notified)
	}
	var h healthOut
	if getJSON(t, ts, "/api/health", &h); h.FileWidth != 120 {
		t.Errorf("health file_width = %d, want 120", h.FileWidth)
	}
	if code := getJSON(t, ts, "/api/settings", &got); code != http.StatusOK || got.FileWidth != 120 {
		t.Fatalf("GET after = %d, file_width %d; want 120", code, got.FileWidth)
	}
}

// The page's two follow-the-cursor switches reach the hosting terminal too.
func TestSettingsFollowsCursorTellsTheTerminal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := New(domain.Open(newRepoDir(t, 1)))
	notified := 0
	srv.SetConfigChanged(func(bool) { notified++ })
	ts := serve(t, srv)
	for i, key := range []string{"pull_follows_cursor", "push_follows_cursor"} {
		if code := postJSON(t, ts, "/api/settings", `{"`+key+`":false}`, "application/json", "", nil); code != http.StatusOK || notified != i+1 {
			t.Errorf("%s: POST = %d, told %d times", key, code, notified)
		}
	}
	h := struct {
		PullFollowsCursor bool `json:"pull_follows_cursor"`
		PushFollowsCursor bool `json:"push_follows_cursor"`
	}{true, true}
	if getJSON(t, ts, "/api/health", &h); h.PullFollowsCursor || h.PushFollowsCursor {
		t.Errorf("health = %v %v, want both off", h.PullFollowsCursor, h.PushFollowsCursor)
	}
}

func TestSettingsFileWidthPanel(t *testing.T) {
	t.Parallel()
	js := readStatic(t, "settings.js")
	for _, want := range []string{
		`id="s-file-width" value="${d.file_width}"`,
		`if (Number.isInteger(v) && v !== d.file_width) patch.file_width = v;`,
		`if ("file_width" in patch) fetchHealth();`,
		`inp.id === "s-retention" || inp.id === "s-file-width"`,
		"file width saved globally; this repo's settings set ${state.settings.file_width}",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings.js: missing %q", want)
		}
	}
}

// Rendered diffs switched off globally stay on while the repository's own
// settings turn them on: the answer after the save is what is in effect, and
// the page says why the row still reads "on".
func TestSettingsRenderedDiffOffWhileTheRepoTurnsItOn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := newRepoDir(t, 1)
	if err := os.WriteFile(filepath.Join(dir, ".gg.toml"), []byte("[ui]\nrendered_diff = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := serve(t, New(domain.Open(dir)))
	if code := postJSON(t, ts, "/api/settings", `{"rendered_diff":false}`, "application/json", "", nil); code != http.StatusOK {
		t.Fatalf("POST = %d", code)
	}
	if cfg, err := config.Load(config.DefaultGlobalPath(), ""); err != nil || cfg.UI.RenderedDiff {
		t.Fatalf("the global file was not written off: %v %v", cfg.UI.RenderedDiff, err)
	}
	var got struct {
		RenderedDiff bool `json:"rendered_diff"`
	}
	if getJSON(t, ts, "/api/settings", &got); !got.RenderedDiff {
		t.Fatal("GET after the save says off, yet the repository turns it on")
	}
	js := readStatic(t, "settings.js")
	for _, want := range []string{
		`if (patch.rendered_diff !== false || !state.settings || !state.settings.rendered_diff) return;`,
		`rendered diffs saved off globally; this repo's settings turn them on`,
		"  renderSettings();\n  renderedDiffNote(patch);", // the toggle's own save (setOpt), after its re-render
	} {
		if !strings.Contains(js, want) {
			t.Errorf("settings.js: missing %q", want)
		}
	}
	// the note itself, run: only for an "off" the repository overrules
	script := "const box = { textContent: \"\" };\nconst $ = () => ({ querySelector: () => box });\nlet state = { settings: { rendered_diff: true } };\n" + jsFunc(t, "settings.js", "renderedDiffNote") + `
const out = [];
const run = (patch, on) => { box.textContent = ""; state.settings = { rendered_diff: on }; renderedDiffNote(patch); out.push(box.textContent ? 1 : 0); };
run({ rendered_diff: false }, true);  // overruled: said
run({ rendered_diff: false }, false); // really off
run({ rendered_diff: true }, true);   // switched on
run({ file_width: 80 }, true);        // another setting
console.log(out.join(""));`
	if got := runNode(t, script); got != "1000" {
		t.Fatalf("note shown for %s, want 1000", got)
	}
}
