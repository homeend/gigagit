package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// staticJS is every module of the page, by file name.
func staticJS(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("static", "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = string(b)
	}
	return out
}

var confirmCall = regexp.MustCompile(`\bshow(?:Repo|Local)Confirm\(`)

// confirmOptions is the option array of the confirm call that starts at src:
// the first bracketed list that opens with a string or the name `yes`.
var confirmOptions = regexp.MustCompile(`\[\s*("[^"]*"|yes)( \+ \w+)?,[^\]]*\]`)

// The page's modal opens on the first option, so a confirm that deletes or
// discards must not list that first: enter would do it.
func TestWebDestructiveConfirmsSafeFirst(t *testing.T) {
	t.Parallel()
	destructive := regexp.MustCompile(`(?i)^(yes|"(delete|drop|discard|reset|remove|forget|kill|kill and remove|release|replace|quit|force|abort )")`)
	seen := 0
	for name, src := range staticJS(t) {
		for _, at := range confirmCall.FindAllStringIndex(src, -1) {
			if strings.HasSuffix(src[:at[0]], "function ") {
				continue
			}
			opts := confirmOptions.FindString(src[at[1]:min(len(src), at[1]+700)])
			if opts == "" {
				// showRepoConfirm forwards its own options.
				if strings.HasPrefix(src[at[1]:], "repoTag() + prompt, options, cb)") {
					continue
				}
				t.Errorf("%s: no literal option list after %q", name, src[at[0]:min(len(src), at[0]+80)])
				continue
			}
			seen++
			if first := strings.TrimSpace(strings.TrimPrefix(opts, "[")); destructive.MatchString(first) {
				t.Errorf("%s: %s opens on a destructive option; put the way out first", name, opts)
			}
		}
	}
	if seen < 40 {
		t.Fatalf("only %d confirms found: the scan is broken", seen)
	}
}

// Every confirm decides about the repository tag. showRepoConfirm adds it; a
// direct showLocalConfirm says here why it goes without.
func TestEveryLocalConfirmDecidesRepoTag(t *testing.T) {
	t.Parallel()
	allowed := map[string]struct {
		n   int
		why string
	}{
		"allnotes.js":   {1, "a review note, not repository state"},
		"commits.js":    {1, "search deeper: changes nothing"},
		"console.js":    {1, "an agent session"},
		"launch.js":     {1, "the text typed in the message box"},
		"live.js":       {1, "names the other checkout itself"},
		"mddiff.js":     {1, "whether to draw diagrams"},
		"openfiles.js":  {1, "an agent's overview or notes"},
		"ops.js":        {2, "askRepair tags the target's member; showRepoConfirm itself"},
		"overviews.js":  {1, "an overview, not repository state"},
		"palette.js":    {1, "quits gg"},
		"reviews.js":    {2, "review notes"},
		"sessionlog.js": {3, "a row of the agent sessions list, often of a repository that is not open"},
		"sidebar.js":    {2, "bookmarks and the shelf are machine-wide"},
		"tasks.js":      {1, "the text typed in the message box"},
		"uiblock.js":    {1, "switches the interface"},
		"viewer.js":     {3, "an agent's notes and overview"},
		"previews.js":   {2, "a saved comparison"},
	}
	for name, src := range staticJS(t) {
		n := strings.Count(src, "showLocalConfirm(") - strings.Count(src, "function showLocalConfirm(")
		// A mention in a comment is written without the parenthesis.
		if want := allowed[name].n; n != want {
			t.Errorf("%s calls showLocalConfirm %d times, want %d: use showRepoConfirm for anything about a repository, or add it here with the reason", name, n, want)
		}
		delete(allowed, name)
	}
	for name := range allowed {
		t.Errorf("%s is on the list but is no longer a module", name)
	}
}

// The settings-location popup draws its own overwrite question: only y (or
// the button) overwrites, enter does not.
func TestRepoLocationOverwriteNeedsY(t *testing.T) {
	t.Parallel()
	if src := staticJS(t)["repoloc.js"]; !strings.Contains(src, `if (e.key === "y" || e.key === "Y") run(confirm.action, true);`) {
		t.Fatal("repoloc.js: only y may answer the overwrite question")
	}
}

// The workspace picker takes a repository's label from the one registry list,
// so an open "api" and a recent one are told apart the same way.
func TestWorkspacePickerUsesRegistryLabels(t *testing.T) {
	t.Parallel()
	if src := staticJS(t)["workspacewin.js"]; !strings.Contains(src, `label: names.get(m.path) || m.label`) {
		t.Fatal("openPicker must prefer the registry's label")
	}
}
