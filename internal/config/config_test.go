package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.Worktree.PathTemplate != "../<repo>.worktrees/<branch>" {
		t.Errorf("path default = %q", d.Worktree.PathTemplate)
	}
	if d.Worktree.DefaultBranchTemplate != "<parent-branch>-<date:yyyy-MM-dd_HH-mm>" {
		t.Errorf("branch default = %q", d.Worktree.DefaultBranchTemplate)
	}
}

func TestDefaultGlobalPathXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got := DefaultGlobalPath(); got != filepath.Join("/xdg", "gg", "config.toml") {
		t.Errorf("xdg path = %q", got)
	}
}

func TestDefaultGlobalPathHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/u")
	t.Setenv("USERPROFILE", "/home/u") // os.UserHomeDir reads this on Windows
	if got := DefaultGlobalPath(); got != filepath.Join("/home/u", ".config", "gg", "config.toml") {
		t.Errorf("home path = %q", got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingFilesYieldDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(filepath.Join(dir, "nope-global.toml"), filepath.Join(dir, "nope-repo.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// Config has a slice field and is not comparable with ==; check the fields
	// that Defaults() populates.
	if cfg.Worktree.PathTemplate != Defaults().Worktree.PathTemplate {
		t.Errorf("missing files should yield default path, got %q", cfg.Worktree.PathTemplate)
	}
}

func TestLoadGlobalOnly(t *testing.T) {
	dir := t.TempDir()
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[worktree]\npath_template = \"G/<branch>\"\n")
	cfg, err := Load(g, filepath.Join(dir, "missing-repo.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Worktree.PathTemplate != "G/<branch>" {
		t.Errorf("global path not applied: %q", cfg.Worktree.PathTemplate)
	}
	// Field the global did not set falls back to default.
	if cfg.Worktree.DefaultBranchTemplate != Defaults().Worktree.DefaultBranchTemplate {
		t.Errorf("unset field should keep default, got %q", cfg.Worktree.DefaultBranchTemplate)
	}
}

func TestLoadRepoWinsFieldLevel(t *testing.T) {
	dir := t.TempDir()
	g := filepath.Join(dir, "global.toml")
	r := filepath.Join(dir, "repo.toml")
	// Global sets BOTH scalar fields; repo overrides only path_template.
	writeFile(t, g, "[worktree]\npath_template = \"G/<branch>\"\ndefault_branch_template = \"g-default\"\n")
	writeFile(t, r, "[worktree]\npath_template = \"R/<branch>\"\n")
	cfg, err := Load(g, r)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Worktree.PathTemplate != "R/<branch>" {
		t.Errorf("repo should win path_template, got %q", cfg.Worktree.PathTemplate)
	}
	// CRITICAL: repo setting one field must NOT wipe the global's other field.
	if cfg.Worktree.DefaultBranchTemplate != "g-default" {
		t.Errorf("global default_branch_template should survive, got %q", cfg.Worktree.DefaultBranchTemplate)
	}
}

func TestLoadRepoBranchTemplates(t *testing.T) {
	dir := t.TempDir()
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[worktree]\nbranch_templates = [\"issue/<user:id>\", \"b/<parent-branch>\"]\n")
	cfg, err := Load(filepath.Join(dir, "missing.toml"), r)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Worktree.BranchTemplates) != 2 || cfg.Worktree.BranchTemplates[0] != "issue/<user:id>" {
		t.Errorf("branch_templates not loaded: %v", cfg.Worktree.BranchTemplates)
	}
}

func TestLoadMalformedTOMLErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.toml")
	writeFile(t, bad, "this is not = = valid toml [[[")
	if _, err := Load(bad, filepath.Join(dir, "missing.toml")); err == nil {
		t.Fatal("malformed global TOML should error")
	}
}

func TestUICommitSortLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	// Default (key missing): date-order.
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitSort != "date-order" {
		t.Errorf("default commit_sort = %q, want date-order", cfg.UI.CommitSort)
	}

	// Repo sets plain (opt down on a big repo).
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\ncommit_sort = \"plain\"\n")
	cfg, err = Load(missing, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitSort != "plain" {
		t.Errorf("repo commit_sort = %q, want plain", cfg.UI.CommitSort)
	}

	// Repo wins over global.
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\ncommit_sort = \"date-order\"\n")
	writeFile(t, r, "[ui]\ncommit_sort = \"plain\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitSort != "plain" {
		t.Errorf("repo-over-global commit_sort = %q, want plain", cfg.UI.CommitSort)
	}

	// Empty string is unset: cannot reset a lower layer to empty (falls back to default).
	writeFile(t, r, "[ui]\ncommit_sort = \"\"\n")
	cfg, err = Load(missing, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitSort != "date-order" {
		t.Errorf("empty commit_sort must be ignored, got %q, want default date-order", cfg.UI.CommitSort)
	}
}

func TestUIWheelStepLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	// Default.
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.WheelStep != 3 {
		t.Errorf("default wheel_step = %d, want 3", cfg.UI.WheelStep)
	}

	// Global only.
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\nwheel_step = 5\n")
	cfg, err = Load(g, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.WheelStep != 5 {
		t.Errorf("global wheel_step = %d, want 5", cfg.UI.WheelStep)
	}

	// Repo wins over global.
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\nwheel_step = 7\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.WheelStep != 7 {
		t.Errorf("repo wheel_step = %d, want 7", cfg.UI.WheelStep)
	}

	// Repo only (no global file).
	cfg, err = Load(missing, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.WheelStep != 7 {
		t.Errorf("repo-only wheel_step = %d, want 7", cfg.UI.WheelStep)
	}

	// Zero and negative are unset: the repo layer cannot reset the global's.
	writeFile(t, r, "[ui]\nwheel_step = -2\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.WheelStep != 5 {
		t.Errorf("negative wheel_step must be ignored, got %d, want global 5", cfg.UI.WheelStep)
	}
}

func TestUIDiffSyntaxLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.DiffSyntax != "auto" || !cfg.UI.SyntaxOn() {
		t.Errorf("default diff_syntax = %q (on=%v), want auto/on", cfg.UI.DiffSyntax, cfg.UI.SyntaxOn())
	}

	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\ndiff_syntax = \"off\"\n")
	cfg, err = Load(g, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.SyntaxOn() {
		t.Error("global off must turn highlighting off")
	}

	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\ndiff_syntax = \"auto\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.UI.SyntaxOn() {
		t.Error("repo auto must win over global off")
	}

	// An empty repo value is unset and keeps the global.
	writeFile(t, r, "[ui]\ndiff_syntax = \"\"\n")
	cfg, _ = Load(g, r)
	if cfg.UI.SyntaxOn() {
		t.Error("empty repo value must not reset the global off")
	}
}

func TestHScrollStepDefaultAndOverlay(t *testing.T) {
	if got := Defaults().UI.HScrollStep; got != 8 {
		t.Fatalf("default hscroll_step = %d, want 8", got)
	}
	dst := Defaults().UI
	overlayUI(&dst, UIConfig{HScrollStep: 12})
	if dst.HScrollStep != 12 {
		t.Fatalf("overlay set hscroll_step = %d, want 12", dst.HScrollStep)
	}
	overlayUI(&dst, UIConfig{HScrollStep: 0}) // <=0 is unset, must not clobber
	if dst.HScrollStep != 12 {
		t.Fatalf("unset (0) must not overwrite; got %d", dst.HScrollStep)
	}
}

func TestOverlaySearchHistorySize(t *testing.T) {
	dst := UIConfig{SearchHistorySize: 0}
	overlayUI(&dst, UIConfig{SearchHistorySize: 50})
	if dst.SearchHistorySize != 50 {
		t.Fatalf("SearchHistorySize = %d, want 50", dst.SearchHistorySize)
	}
	// <= 0 in src must not reset a set dst (unset rule).
	overlayUI(&dst, UIConfig{SearchHistorySize: 0})
	if dst.SearchHistorySize != 50 {
		t.Fatalf("zero src must not reset, got %d", dst.SearchHistorySize)
	}
}

func TestOverlayReflogLimit(t *testing.T) {
	dst := UIConfig{ReflogLimit: 0}
	overlayUI(&dst, UIConfig{ReflogLimit: 42})
	if dst.ReflogLimit != 42 {
		t.Fatalf("ReflogLimit = %d, want 42", dst.ReflogLimit)
	}
	// <= 0 in src must not reset a set dst (unset rule).
	overlayUI(&dst, UIConfig{ReflogLimit: 0})
	if dst.ReflogLimit != 42 {
		t.Fatalf("zero src must not reset, got %d", dst.ReflogLimit)
	}
}

func TestOverlayUIActionLists(t *testing.T) {
	dst := Defaults().UI
	overlayUI(&dst, UIConfig{FooterActions: []string{"pull", "commit"}, MenuActions: []string{"pull"}})
	if len(dst.FooterActions) != 2 || dst.FooterActions[0] != "pull" {
		t.Fatalf("FooterActions = %v, want [pull commit]", dst.FooterActions)
	}
	// A non-empty list overrides; an empty/nil list is unset and must not clobber.
	overlayUI(&dst, UIConfig{FooterActions: []string{"push"}})
	if len(dst.FooterActions) != 1 || dst.FooterActions[0] != "push" {
		t.Fatalf("non-empty list must override; got %v", dst.FooterActions)
	}
	overlayUI(&dst, UIConfig{}) // empty lists = unset
	if len(dst.FooterActions) != 1 || len(dst.MenuActions) != 1 {
		t.Fatalf("empty lists must not clobber; got footer=%v menu=%v", dst.FooterActions, dst.MenuActions)
	}
}

func TestUIDefaultsCommitGraph(t *testing.T) {
	d := Defaults().UI
	if d.CommitGraphLanes != 8 || d.CommitGraphMinLanes != 2 || d.CommitGraphStep != 4 {
		t.Fatalf("defaults = %+v, want lanes 8 / min 2 / step 4", d)
	}
}

func TestLoadOverlaysCommitGraphFields(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo.toml")
	if err := os.WriteFile(repo, []byte("[ui]\ncommit_graph_lanes = 20\ncommit_graph_step = 6\ncommit_graph_max_lanes = 100\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load("", repo)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitGraphLanes != 20 {
		t.Errorf("lanes = %d, want 20 (repo overrides default)", cfg.UI.CommitGraphLanes)
	}
	if cfg.UI.CommitGraphStep != 6 {
		t.Errorf("step = %d, want 6", cfg.UI.CommitGraphStep)
	}
	if cfg.UI.CommitGraphMaxLanes != 100 {
		t.Errorf("max = %d, want 100", cfg.UI.CommitGraphMaxLanes)
	}
	if cfg.UI.CommitGraphMinLanes != 2 {
		t.Errorf("min = %d, want default 2 (unset field keeps default)", cfg.UI.CommitGraphMinLanes)
	}
}

func TestOverlayDisableSlowOpConfirm(t *testing.T) {
	// Default zero value: confirmation enabled (field false).
	var def UIConfig
	if def.DisableSlowOpConfirm {
		t.Fatal("zero UIConfig should leave slow-op confirm enabled (DisableSlowOpConfirm=false)")
	}
	// A true in a higher layer overlays up to disable.
	dst := UIConfig{}
	overlayUI(&dst, UIConfig{DisableSlowOpConfirm: true})
	if !dst.DisableSlowOpConfirm {
		t.Fatal("overlayUI did not propagate DisableSlowOpConfirm=true")
	}
	// A false in a higher layer does NOT clear a true already set (OR-only).
	dst2 := UIConfig{DisableSlowOpConfirm: true}
	overlayUI(&dst2, UIConfig{DisableSlowOpConfirm: false})
	if !dst2.DisableSlowOpConfirm {
		t.Fatal("overlayUI must not clear an existing true (OR-only semantics)")
	}
}

// p and P follow the cursor by default; each is switched off on its own, by
// either file, and a writer flips the global one back.
func TestFollowsCursorLayers(t *testing.T) {
	dir := t.TempDir()
	missing, g, r := filepath.Join(dir, "missing.toml"), filepath.Join(dir, "global.toml"), filepath.Join(dir, "repo.toml")
	check := func(global, repo string, pull, push bool) {
		t.Helper()
		cfg, err := Load(global, repo)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.UI.DisablePullFollowsCursor != pull || cfg.UI.DisablePushFollowsCursor != push {
			t.Errorf("pull off=%v push off=%v, want %v %v", cfg.UI.DisablePullFollowsCursor, cfg.UI.DisablePushFollowsCursor, pull, push)
		}
	}
	check(missing, missing, false, false)
	if err := SetGlobalDisablePullFollowsCursor(g, true); err != nil {
		t.Fatal(err)
	}
	check(g, missing, true, false)
	writeFile(t, r, "[ui]\ndisable_push_follows_cursor = true\n")
	check(g, r, true, true)
	if err := SetGlobalDisablePullFollowsCursor(g, false); err != nil {
		t.Fatal(err)
	}
	check(g, r, false, true)
}

func TestCommitPageSizeDefaultsAndOverlay(t *testing.T) {
	// Defaults.
	d := Defaults().UI
	if d.CommitInitialCount != 300 || d.CommitBatchSize != 300 || d.CommitSearchMaxPages != 50 {
		t.Fatalf("defaults = %d/%d/%d, want 300/300/5",
			d.CommitInitialCount, d.CommitBatchSize, d.CommitSearchMaxPages)
	}
	// Repo file overrides; a 0 in a higher layer does NOT reset a lower layer.
	dir := t.TempDir()
	repo := filepath.Join(dir, ".gg.toml")
	if err := os.WriteFile(repo, []byte("[ui]\ncommit_initial_count = 25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(filepath.Join(dir, "no-global.toml"), repo)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CommitInitialCount != 25 {
		t.Fatalf("initial = %d, want 25 (repo override)", cfg.UI.CommitInitialCount)
	}
	if cfg.UI.CommitBatchSize != 300 {
		t.Fatalf("batch = %d, want 300 (default kept)", cfg.UI.CommitBatchSize)
	}
}

func TestOverlayRefreshMinSeconds(t *testing.T) {
	dst := RefreshConfig{}
	overlayRefresh(&dst, RefreshConfig{MinSeconds: 20})
	if dst.MinSeconds != 20 {
		t.Fatalf("MinSeconds should overlay, got %d", dst.MinSeconds)
	}
	overlayRefresh(&dst, RefreshConfig{MinSeconds: 0}) // zero-is-unset
	if dst.MinSeconds != 20 {
		t.Fatalf("zero must not reset, got %d", dst.MinSeconds)
	}
}

func TestRefreshConfigDefaultsOff(t *testing.T) {
	c := Defaults()
	if c.Refresh.Enabled {
		t.Error("refresh must default disabled")
	}
	if c.Refresh.Status != 0 || c.Refresh.Fetch != 0 {
		t.Error("refresh intervals must default 0 (off)")
	}
}

func TestOverlayRefreshRemoteTags(t *testing.T) {
	dst := RefreshConfig{}
	overlayRefresh(&dst, RefreshConfig{RemoteTags: 30})
	if dst.RemoteTags != 30 {
		t.Fatalf("RemoteTags should overlay, got %d", dst.RemoteTags)
	}
	overlayRefresh(&dst, RefreshConfig{RemoteTags: 0}) // zero-is-unset
	if dst.RemoteTags != 30 {
		t.Fatalf("zero must not reset, got %d", dst.RemoteTags)
	}
}

func TestRefreshConfigOverlayAndParse(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, ".gg.toml")
	if err := os.WriteFile(repo, []byte("[refresh]\nenabled = true\nstatus = 30\nfetch = 300\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load("", repo)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Refresh.Enabled || c.Refresh.Status != 30 || c.Refresh.Fetch != 300 {
		t.Fatalf("parsed/overlaid refresh wrong: %+v", c.Refresh)
	}
}

// TestDisableRemoteTagsAutoDefault asserts the zero/default value is false
// (auto-refresh ON — inverted polarity).
func TestDisableRemoteTagsAutoDefault(t *testing.T) {
	if Defaults().Refresh.DisableRemoteTagsAuto {
		t.Fatal("default must be false (auto remote-tag refresh on)")
	}
}

// TestOverlayRefreshDisableRemoteTagsAutoInverted tests the inverted-polarity
// overlay: a global file with the key set to true propagates, and a missing
// key in the repo file does NOT reset it back to false.
func TestOverlayRefreshDisableRemoteTagsAutoInverted(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global.toml")
	missing := filepath.Join(dir, "missing.toml")

	// default: false (auto on)
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Refresh.DisableRemoteTagsAuto {
		t.Fatal("default must be false (auto remote-tag refresh on)")
	}

	// global file with disable_remote_tags_auto = true → merged config has it true
	writeFile(t, global, "[refresh]\ndisable_remote_tags_auto = true\n")
	cfg, err = Load(global, missing)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Refresh.DisableRemoteTagsAuto {
		t.Fatal("global true should propagate to merged config")
	}

	// repo file with the key absent does NOT reset a true global back to false
	repo := filepath.Join(dir, "repo.toml")
	writeFile(t, repo, "[refresh]\nstatus = 30\n")
	cfg, err = Load(global, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Refresh.DisableRemoteTagsAuto {
		t.Fatal("absent repo key must not reset a true global back to false (OR-only semantics)")
	}
}

func TestOverlayRefreshWatchBools(t *testing.T) {
	base := Defaults()
	layer := Config{Refresh: RefreshConfig{WorktreesWatch: true, ReflogWatch: true}}
	overlayRefresh(&base.Refresh, layer.Refresh)
	if !base.Refresh.WorktreesWatch || !base.Refresh.ReflogWatch {
		t.Fatal("watch bools should overlay when true")
	}
	if base.Refresh.BranchesWatch || base.Refresh.RemotesWatch {
		t.Fatal("unset watch bools must stay false")
	}
}

func TestLoadPostCreateHookMultiline(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, ".gg.toml")
	body := "[worktree]\npost_create_hook = '''\ncp \"$GG_MAIN_WORKTREE/.env\" .\nmake setup\n'''\n"
	if err := os.WriteFile(repo, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(filepath.Join(dir, "none-global.toml"), repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := "cp \"$GG_MAIN_WORKTREE/.env\" .\nmake setup\n"
	if cfg.Worktree.PostCreateHook != want {
		t.Fatalf("PostCreateHook = %q, want %q", cfg.Worktree.PostCreateHook, want)
	}
}

func TestOverlayPostCreateHookRepoWins(t *testing.T) {
	dst := WorktreeConfig{PostCreateHook: "global-hook"}
	overlayWorktree(&dst, WorktreeConfig{PostCreateHook: "repo-hook"})
	if dst.PostCreateHook != "repo-hook" {
		t.Fatalf("overlay = %q, want repo-hook", dst.PostCreateHook)
	}
	overlayWorktree(&dst, WorktreeConfig{}) // empty = unset, must not clear
	if dst.PostCreateHook != "repo-hook" {
		t.Fatalf("empty src cleared hook: %q", dst.PostCreateHook)
	}
}

func TestEncodeRepoKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/mnt/t/others/gigagit", "-mnt-t-others-gigagit"},
		{"/mnt/t/others/gigagit/", "-mnt-t-others-gigagit"}, // trailing slash cleaned
		{`C:\src\repo`, "C--src-repo"},                      // drive colon + backslashes
		{"", ""},                                            // empty in, empty out
	}
	for _, c := range cases {
		if got := EncodeRepoKey(c.in); got != c.want {
			t.Errorf("EncodeRepoKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPrivateRepoPathXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	got := PrivateRepoPath("/mnt/t/others/gigagit")
	want := filepath.Join("/xdg", "gg", "projects", "-mnt-t-others-gigagit", "config.toml")
	if got != want {
		t.Errorf("PrivateRepoPath = %q, want %q", got, want)
	}
}

func TestPrivateRepoPathEmptyAnchor(t *testing.T) {
	if got := PrivateRepoPath(""); got != "" {
		t.Errorf("empty anchor should yield empty path, got %q", got)
	}
}

func TestFileUILanguage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".gg.toml")
	if err := os.WriteFile(p, []byte("[ui]\nlanguage = \"ja\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := FileUILanguage(p); got != "ja" {
		t.Fatalf("got %q, want ja", got)
	}
	if got := FileUILanguage(filepath.Join(dir, "missing.toml")); got != "" {
		t.Fatalf("missing file must yield empty, got %q", got)
	}
	if got := FileUILanguage(""); got != "" {
		t.Fatalf("empty path must yield empty, got %q", got)
	}
}

func TestSessionSnapshotPath(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/xdg-state")
	got := SessionSnapshotPath("/mnt/repo/.git")
	want := filepath.Join("/xdg-state", "gg", "sessions", EncodeRepoKey("/mnt/repo/.git"), "ui-state.json")
	if got != want {
		t.Fatalf("SessionSnapshotPath = %q, want %q", got, want)
	}
	if SessionSnapshotPath("") != "" {
		t.Fatal("empty commonDir must disable the snapshot (empty path)")
	}
	other := SessionSnapshotPath("/mnt/other/.git")
	if other == got {
		t.Fatal("distinct repos must map to distinct snapshot paths")
	}
}

func TestUIDiffCursorLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.DiffCursor != "row" || cfg.UI.CursorStyle() != "row" {
		t.Errorf("default diff_cursor = %q (style %q), want row", cfg.UI.DiffCursor, cfg.UI.CursorStyle())
	}

	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\ndiff_cursor = \"off\"\n")
	cfg, err = Load(g, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CursorStyle() != "off" {
		t.Errorf("global off: style = %q", cfg.UI.CursorStyle())
	}

	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\ndiff_cursor = \"number\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.CursorStyle() != "number" {
		t.Errorf("repo number must win over global off, got %q", cfg.UI.CursorStyle())
	}
	if (UIConfig{DiffCursor: "bogus"}).CursorStyle() != "row" {
		t.Error("unknown value must fall back to row")
	}
}

func TestNotesLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Notes.MaxAgeDays != 30 || cfg.Notes.MaxEntries != 2000 {
		t.Errorf("defaults = %+v, want {30 2000}", cfg.Notes)
	}

	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[notes]\nmax_age_days = 7\nmax_entries = 50\n")
	cfg, err = Load(g, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Notes.MaxAgeDays != 7 || cfg.Notes.MaxEntries != 50 {
		t.Errorf("global layer = %+v, want {7 50}", cfg.Notes)
	}

	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[notes]\nmax_age_days = -1\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	// -1 is the ONLY way a layer can say "keep forever" under the
	// zero-is-unset overlay (the versions.max_age_days precedent).
	if cfg.Notes.MaxAgeDays != -1 {
		t.Errorf("repo -1 must win over global 7, got %d", cfg.Notes.MaxAgeDays)
	}
	if cfg.Notes.MaxEntries != 50 {
		t.Errorf("an unset repo key must not clear the global one, got %d", cfg.Notes.MaxEntries)
	}
}

func TestOverlayTheme(t *testing.T) {
	t.Parallel()
	if def := Defaults(); def.UI.Theme != "terminal" {
		t.Fatalf("default theme = %q, want terminal", def.UI.Theme)
	}
	dst := UIConfig{Theme: "terminal"}
	overlayUI(&dst, UIConfig{Theme: "dark"})
	if dst.Theme != "dark" {
		t.Fatalf("overlayUI did not propagate Theme, got %q", dst.Theme)
	}
	overlayUI(&dst, UIConfig{})
	if dst.Theme != "dark" {
		t.Fatalf("empty Theme must not clear an existing value, got %q", dst.Theme)
	}
}

func TestUIAgentSteeringLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")

	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.AgentSteering != "on" || !cfg.UI.SteeringOn() {
		t.Errorf("default agent_steering = %q, want on", cfg.UI.AgentSteering)
	}

	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\nagent_steering = \"off\"\n")
	cfg, err = Load(g, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.SteeringOn() {
		t.Error("a global off must turn steering off")
	}

	// A repo can turn it back ON over a global off — the whole reason the key
	// is a string and not a bool.
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\nagent_steering = \"on\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.UI.SteeringOn() {
		t.Error("a repo on must beat a global off")
	}

	// An empty value is unset and cannot reset the global.
	writeFile(t, r, "[ui]\nagent_steering = \"\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.SteeringOn() {
		t.Error("an empty agent_steering must be ignored, leaving the global off")
	}
}

func TestConsoleKeysLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Console.StepOutKey != "ctrl+]" || cfg.Console.SessionsKey != "ctrl+\\" {
		t.Fatalf("defaults = %+v", cfg.Console)
	}
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[console]\nstep_out_key = \"ctrl+q\"\n")
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[console]\nsessions_key = \"ctrl+g\"\nstep_out_key = \"\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Console.StepOutKey != "ctrl+q" { // the repo's empty value is ignored
		t.Fatalf("step_out_key = %q", cfg.Console.StepOutKey)
	}
	if cfg.Console.SessionsKey != "ctrl+g" {
		t.Fatalf("sessions_key = %q", cfg.Console.SessionsKey)
	}
}

func TestConsoleShellOverlay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	global := filepath.Join(dir, "global.toml")
	if err := os.WriteFile(global, []byte("[console]\nshell = \"/bin/zsh\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(global, "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Console.Shell != "/bin/zsh" {
		t.Fatalf("shell = %q", cfg.Console.Shell)
	}
	if def := Defaults().Console.Shell; def != "" {
		t.Fatalf("default shell = %q, want empty (auto-detect)", def)
	}
}

func TestTasksMaxParallel(t *testing.T) {
	t.Parallel()
	if n, w := Defaults().Tasks.Parallel(); n != 3 || w != "" {
		t.Fatalf("default = %d %q, want 3 and no warning", n, w)
	}
	dir := t.TempDir()
	global := filepath.Join(dir, "global.toml")
	if err := os.WriteFile(global, []byte("[tasks]\nmax_parallel = 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(global, "")
	if err != nil {
		t.Fatal(err)
	}
	if n, w := cfg.Tasks.Parallel(); n != 5 || w != "" {
		t.Fatalf("configured = %d %q, want 5", n, w)
	}
	for _, tc := range []struct{ in, want int }{{-2, 1}, {11, 10}, {99, 10}} {
		n, w := TasksConfig{MaxParallel: tc.in}.Parallel()
		if n != tc.want || w == "" {
			t.Errorf("Parallel(%d) = %d %q, want %d with a warning", tc.in, n, w, tc.want)
		}
	}
	if !strings.Contains(Template(), "max_parallel") {
		t.Error("the config template does not document [tasks] max_parallel")
	}
}

func TestWebLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Web.Serve || cfg.Web.Addr != "" {
		t.Fatalf("defaults = %+v, want off + random port", cfg.Web)
	}
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[web]\nserve = true\naddr = \"127.0.0.1:7777\"\n")
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[web]\naddr = \"127.0.0.1:8888\"\n")
	cfg, err = Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Web.Serve || cfg.Web.Addr != "127.0.0.1:8888" {
		t.Fatalf("repo over global = %+v", cfg.Web)
	}
}

func TestUIReadingWidthLayers(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.ReadingWidth != 120 {
		t.Errorf("default reading_width = %d, want 120", cfg.UI.ReadingWidth)
	}
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\nreading_width = 90\n")
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, r, "[ui]\nreading_width = 0\n")
	if cfg, err = Load(g, missing); err != nil || cfg.UI.ReadingWidth != 90 {
		t.Errorf("global reading_width = %d (%v), want 90", cfg.UI.ReadingWidth, err)
	}
	if cfg, err = Load(g, r); err != nil || cfg.UI.ReadingWidth != 90 {
		t.Errorf("a zero repo value is unset: got %d (%v), want 90", cfg.UI.ReadingWidth, err)
	}
}

func TestAgentsLayers(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	global := filepath.Join(d, "g.toml")
	repo := filepath.Join(d, "r.toml")
	os.WriteFile(global, []byte("[agents]\nstale_after = \"7d\"\nreserved = [\"a\"]\n"), 0o644)
	os.WriteFile(repo, []byte("[agents]\nreserved = [\"b\", \"c\"]\nallow_main = true\n"), 0o644)
	c, err := Load(global, repo)
	if err != nil {
		t.Fatal(err)
	}
	if c.Agents.StaleAfter != "7d" || !c.Agents.AllowMain || len(c.Agents.Reserved) != 2 || c.Agents.Reserved[0] != "b" {
		t.Fatalf("Agents = %+v", c.Agents)
	}
	os.WriteFile(repo, []byte("[agents]\nallow_main = true\n"), 0o644)
	c, _ = Load(global, repo)
	if len(c.Agents.Reserved) != 0 {
		t.Fatalf("a GLOBAL reserved list must be ignored, got %q", c.Agents.Reserved)
	}
	if Defaults().Agents.StaleAfter != "14d" {
		t.Fatalf("default stale_after = %q", Defaults().Agents.StaleAfter)
	}
}

func TestAgentsSpawnIsGlobalOnly(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "global.toml")
	repo := filepath.Join(dir, "repo.toml")
	os.WriteFile(global, []byte("[agents]\nspawn = [\"Claude\"]\nmax_spawned = 2\n"), 0o644)
	os.WriteFile(repo, []byte("[agents]\nspawn = [\"Evil\"]\nmax_spawned = 16\nstale_after = \"7d\"\n"), 0o644)
	cfg, err := Load(global, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Agents.Spawn, []string{"Claude"}) || cfg.Agents.MaxSpawned != 2 {
		t.Fatalf("repo must not change spawn/max_spawned: %+v", cfg.Agents)
	}
	if cfg.Agents.StaleAfter != "7d" {
		t.Fatalf("other [agents] keys still overlay: %+v", cfg.Agents)
	}
	d, _ := Load("", "")
	if d.Agents.SpawnCap() != 4 || len(d.Agents.Spawn) != 0 {
		t.Fatalf("defaults: %+v cap %d", d.Agents, d.Agents.SpawnCap())
	}
	for in, want := range map[int]int{-3: 1, 0: 4, 1: 1, 9: 9, 99: 16} {
		if got := (AgentsConfig{MaxSpawned: in}).SpawnCap(); got != want {
			t.Errorf("SpawnCap(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestUIFileWidthLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	cfg, err := Load(missing, missing)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UI.FileWidth != 200 || cfg.UI.FileWidthCols() != 200 {
		t.Errorf("default file_width = %d (%d), want 200", cfg.UI.FileWidth, cfg.UI.FileWidthCols())
	}
	g := filepath.Join(dir, "global.toml")
	writeFile(t, g, "[ui]\nfile_width = -1\n")
	zero := filepath.Join(dir, "zero.toml")
	writeFile(t, zero, "[ui]\nfile_width = 0\n")
	narrow := filepath.Join(dir, "narrow.toml")
	writeFile(t, narrow, "[ui]\nfile_width = 7\n")
	if cfg, err = Load(g, missing); err != nil || cfg.UI.FileWidthCols() != -1 {
		t.Errorf("global -1 = %d (%v), want -1 (unlimited)", cfg.UI.FileWidthCols(), err)
	}
	if cfg, err = Load(g, zero); err != nil || cfg.UI.FileWidthCols() != -1 {
		t.Errorf("a zero repo value is unset: got %d (%v), want -1", cfg.UI.FileWidthCols(), err)
	}
	if cfg, err = Load(g, narrow); err != nil || cfg.UI.FileWidthCols() != 20 {
		t.Errorf("repo 7 over global -1 = %d (%v), want 20 (the floor)", cfg.UI.FileWidthCols(), err)
	}
	if got := (UIConfig{FileWidth: -5}).FileWidthCols(); got != -1 {
		t.Errorf("any negative = %d, want -1 (unlimited)", got)
	}
	if got := (UIConfig{}).FileWidthCols(); got != 200 {
		t.Errorf("unloaded (zero) config = %d, want 200", got)
	}
}

func TestSetGlobalUIFileWidth(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	writeFile(t, path, "[ui]\ntheme = \"dark\"\n")
	for _, n := range []int{120, -1} {
		if err := SetGlobalUIFileWidth(path, n); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path, filepath.Join(t.TempDir(), "none.toml"))
		if err != nil || cfg.UI.FileWidthCols() != n || cfg.UI.Theme != "dark" {
			t.Errorf("after writing %d: file_width = %d, theme %q (%v)", n, cfg.UI.FileWidthCols(), cfg.UI.Theme, err)
		}
	}
	for _, c := range []struct {
		n  int
		ok bool
	}{{-1, true}, {20, true}, {200, true}, {0, false}, {19, false}, {-2, false}} {
		if got := ValidFileWidth(c.n); got != c.ok {
			t.Errorf("ValidFileWidth(%d) = %v, want %v", c.n, got, c.ok)
		}
	}
}

// A cloned repo's .gg.toml must not put commands one click from the user.
func TestLoadToolbarIsGlobalOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.toml")
	g := filepath.Join(dir, "global.toml")
	r := filepath.Join(dir, "repo.toml")
	writeFile(t, g, "[web]\ntoolbar = [\"a\"]\n")
	writeFile(t, r, "[web]\ntoolbar = [\"b\"]\n")
	cfg, err := Load(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Web.Toolbar) != 1 || cfg.Web.Toolbar[0] != "a" {
		t.Fatalf("global + repo: Toolbar = %q, want [a]", cfg.Web.Toolbar)
	}
	if cfg, err = Load(missing, r); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Web.Toolbar) != 0 {
		t.Fatalf("repo alone: Toolbar = %q, want none", cfg.Web.Toolbar)
	}
}

// Fetch on start is ON by default (inverted key); a true in any layer turns
// it off and a layer without the key cannot turn it back on.
func TestDisableFetchOnStartLayers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	global := filepath.Join(dir, "global.toml")
	repo := filepath.Join(dir, "repo.toml")
	missing := filepath.Join(dir, "missing.toml")

	if Defaults().Refresh.DisableFetchOnStart {
		t.Fatal("default must be false (fetch on start on)")
	}
	writeFile(t, global, "[refresh]\ndisable_fetch_on_start = true\n")
	cfg, err := Load(global, missing)
	if err != nil || !cfg.Refresh.DisableFetchOnStart {
		t.Fatalf("global true must propagate: %v %+v", err, cfg.Refresh)
	}
	writeFile(t, repo, "[refresh]\nstatus = 30\n")
	if cfg, err = Load(global, repo); err != nil || !cfg.Refresh.DisableFetchOnStart {
		t.Fatalf("a repo file without the key must not reset it: %v", err)
	}
	writeFile(t, repo, "[refresh]\ndisable_fetch_on_start = true\n")
	if cfg, err = Load(missing, repo); err != nil || !cfg.Refresh.DisableFetchOnStart {
		t.Fatalf("a repo file alone must be able to turn it off: %v", err)
	}
}
