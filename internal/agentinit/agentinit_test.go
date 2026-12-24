package agentinit

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/agentskill"
)

// fixture creates proj+home dirs with the named agent-detect paths present.
func fixture(t *testing.T, projPaths, homePaths []string) (string, string) {
	t.Helper()
	proj, home := t.TempDir(), t.TempDir()
	for _, p := range projPaths {
		full := filepath.Join(proj, p)
		if filepath.Ext(p) == ".md" || strings.HasSuffix(p, "rules") {
			os.MkdirAll(filepath.Dir(full), 0o755)
			os.WriteFile(full, []byte("existing\n"), 0o644)
		} else {
			os.MkdirAll(full, 0o755)
		}
	}
	for _, p := range homePaths {
		full := filepath.Join(home, p)
		os.MkdirAll(full, 0o755)
	}
	return proj, home
}

func byID(dets []Detection, id string) (Detection, bool) {
	for _, d := range dets {
		if d.Agent.ID == id {
			return d, true
		}
	}
	return Detection{}, false
}

func TestDetectFindsOnlyPresentAgents(t *testing.T) {
	proj, home := fixture(t, []string{".claude", ".junie"}, []string{".claude"})
	dets := Detect(proj, home)
	for _, want := range []string{"claude-project", "claude-global", "junie"} {
		if _, ok := byID(dets, want); !ok {
			t.Errorf("missing detection %q in %+v", want, dets)
		}
	}
	if _, ok := byID(dets, "codex"); ok {
		t.Error("codex must not be detected without ~/.codex")
	}
	if _, ok := byID(dets, "cursor"); ok {
		t.Error("cursor must not be detected without .cursor")
	}
}

func TestDetectEmptyHomeSkipsHomeAgents(t *testing.T) {
	proj, _ := fixture(t, []string{".claude"}, nil)
	dets := Detect(proj, "")
	if _, ok := byID(dets, "claude-project"); !ok {
		t.Error("project agent should be detected")
	}
	if _, ok := byID(dets, "claude-global"); ok {
		t.Error("home agents must be skipped when homeDir is empty (hermeticity)")
	}
}

func TestStatusLifecycle(t *testing.T) {
	proj, home := fixture(t, []string{".claude"}, nil)
	dets := Detect(proj, home)
	d, ok := byID(dets, "claude-project")
	if !ok {
		t.Fatal("claude-project not detected")
	}
	if d.Status != StatusNew {
		t.Fatalf("fresh target should be StatusNew, got %v", d.Status)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	d2, _ := byID(Detect(proj, home), "claude-project")
	if d2.Status != StatusUpToDate {
		t.Fatalf("after install: %v, want StatusUpToDate", d2.Status)
	}
	// Simulate an older install: stamp v0… by writing an old marker.
	if err := os.WriteFile(d.Target, []byte("<!-- gg:using-gg:v0 -->\nold"), 0o644); err != nil {
		t.Fatal(err)
	}
	d3, _ := byID(Detect(proj, home), "claude-project")
	if d3.Status != StatusOutdated {
		t.Fatalf("old marker: %v, want StatusOutdated", d3.Status)
	}
}

func TestInstallWholeFileCreatesParents(t *testing.T) {
	proj, home := fixture(t, []string{".claude"}, nil)
	d, _ := byID(Detect(proj, home), "claude-project")
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(proj, ".claude", "skills", "using-gg", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: using-gg") {
		t.Error("SKILL.md missing frontmatter")
	}
}

func TestInstallBlockPreservesSurroundingContent(t *testing.T) {
	proj, home := fixture(t, []string{"AGENTS.md"}, nil)
	target := filepath.Join(proj, "AGENTS.md")
	if err := os.WriteFile(target, []byte("# My rules\n\nkeep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, ok := byID(Detect(proj, home), "agents-md")
	if !ok {
		t.Fatal("agents-md not detected")
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(target)
	s := string(data)
	if !strings.Contains(s, "keep me") {
		t.Error("surrounding content lost")
	}
	if agentskill.InstalledVersion(data) != agentskill.Version {
		t.Error("block not stamped with current version")
	}

	// Replace an OLD block in place: surrounding bytes stay identical.
	old := "# My rules\n\nkeep me\n\n<!-- gg:using-gg:v0:begin -->\n\nancient\n<!-- gg:using-gg:end -->\n\ntail stays\n"
	if err := os.WriteFile(target, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	d2, _ := byID(Detect(proj, home), "agents-md")
	if d2.Status != StatusOutdated {
		t.Fatalf("status = %v, want outdated", d2.Status)
	}
	if err := Install(d2); err != nil {
		t.Fatal(err)
	}
	data2, _ := os.ReadFile(target)
	s2 := string(data2)
	// The using-gg block is replaced WHERE IT STOOD, so every surrounding byte
	// survives — including the tail. It is no longer the end of the file:
	// Install appends the reviewing-with-gg block after the existing content.
	if !strings.HasPrefix(s2, "# My rules\n\nkeep me\n\n") || !strings.Contains(s2, "\n\ntail stays\n") {
		t.Errorf("surrounding bytes changed:\n%s", s2)
	}
	if strings.Contains(s2, "ancient") {
		t.Error("old block content not replaced")
	}
	if strings.Count(s2, "gg:using-gg") != 2 { // one begin + one end marker
		t.Errorf("expected exactly one using-gg block, got:\n%s", s2)
	}
	if strings.Count(s2, "gg:reviewing-with-gg") != 2 {
		t.Errorf("expected exactly one reviewing-with-gg block, got:\n%s", s2)
	}
	// Order: the tail the user wrote comes before the freshly appended block.
	if strings.Index(s2, "tail stays") > strings.Index(s2, "gg:reviewing-with-gg") {
		t.Error("the appended review block must land after the existing content")
	}
}

func TestInstallBlockCreatesMissingFile(t *testing.T) {
	proj, home := fixture(t, []string{".github"}, nil)
	d, ok := byID(Detect(proj, home), "copilot")
	if !ok {
		t.Fatal("copilot not detected")
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(proj, ".github", "copilot-instructions.md"))
	if err != nil {
		t.Fatal(err)
	}
	if agentskill.InstalledVersion(data) != agentskill.Version {
		t.Error("created file missing block")
	}
}

func TestJunieGlobalDetectedFromHome(t *testing.T) {
	proj, home := fixture(t, nil, []string{".junie"})
	d, ok := byID(Detect(proj, home), "junie-global")
	if !ok {
		t.Fatal("junie-global not detected from ~/.junie")
	}
	if d.Agent.Mode != ModeSkillFile {
		t.Fatalf("junie-global mode = %v, want ModeSkillFile", d.Agent.Mode)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".junie", "skills", "using-gg", "SKILL.md")); err != nil {
		t.Fatalf("global skill not installed: %v", err)
	}
}

func TestJunieInstallsSkillFile(t *testing.T) {
	proj, home := fixture(t, []string{".junie"}, nil)
	d, ok := byID(Detect(proj, home), "junie")
	if !ok {
		t.Fatal("junie not detected")
	}
	// Junie discovers Agent Skills from .junie/skills/<name>/SKILL.md — a
	// whole gg-owned skill file, not a guidelines.md block.
	if d.Agent.Mode != ModeSkillFile {
		t.Fatalf("junie mode = %v, want ModeSkillFile", d.Agent.Mode)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(proj, ".junie", "skills", "using-gg", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: using-gg") {
		t.Error("Junie SKILL.md missing frontmatter")
	}
	if agentskill.InstalledVersion(data) != agentskill.Version {
		t.Error("Junie SKILL.md missing version marker")
	}
}

func TestInstallIdempotent(t *testing.T) {
	proj, home := fixture(t, []string{"AGENTS.md"}, nil)
	d, _ := byID(Detect(proj, home), "agents-md")
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(d.Target)
	d2, _ := byID(Detect(proj, home), "agents-md")
	if err := Install(d2); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(d.Target)
	if string(first) != string(second) {
		t.Error("double install must be byte-identical")
	}
}

func TestInstallPlainFileForCursor(t *testing.T) {
	proj, home := fixture(t, []string{".cursor"}, nil)
	d, ok := byID(Detect(proj, home), "cursor")
	if !ok {
		t.Fatal("cursor not detected")
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(proj, ".cursor", "rules", "using-gg.mdc"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(data), "---\n") {
		t.Error("cursor rules must not carry Claude frontmatter")
	}
	if agentskill.InstalledVersion(data) != agentskill.Version {
		t.Error("cursor rules missing version marker")
	}
}

func TestCheckedDefaults(t *testing.T) {
	if StatusNew.Checked() {
		t.Error("new targets must default unchecked")
	}
	if !StatusUpToDate.Checked() || !StatusOutdated.Checked() {
		t.Error("installed targets must default checked")
	}
}

// TestKimiDetectedAndInstallsSkillFile: Kimi Code discovers Agent Skills
// from .kimi-code/skills/<name>/SKILL.md (project) and ~/.kimi-code/skills/
// (user) — the same frontmatter SKILL.md form as Claude, so ModeSkillFile.
func TestKimiDetectedAndInstallsSkillFile(t *testing.T) {
	proj, home := fixture(t, []string{".kimi-code"}, []string{".kimi-code"})
	dets := Detect(proj, home)
	for _, id := range []string{"kimi", "kimi-global"} {
		d, ok := byID(dets, id)
		if !ok {
			t.Fatalf("%s not detected", id)
		}
		if d.Agent.Mode != ModeSkillFile {
			t.Fatalf("%s mode = %v, want ModeSkillFile", id, d.Agent.Mode)
		}
		if err := Install(d); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(d.Target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "name: using-gg") {
			t.Errorf("%s SKILL.md missing frontmatter", id)
		}
		if agentskill.InstalledVersion(data) != agentskill.Version {
			t.Errorf("%s SKILL.md missing version marker", id)
		}
	}
}

// Pi reads <agent-dir>/skills (~/.pi/agent) and .pi/skills, the same SKILL.md
// form as Claude (its docs/skills.md; probed with pi 1.11.0).
func TestPiDetectedAndInstallsSkillFile(t *testing.T) {
	proj, home := fixture(t, []string{".pi"}, []string{".pi/agent"})
	dets := Detect(proj, home)
	for id, want := range map[string]string{
		"pi":        filepath.Join(proj, ".pi", "skills", "using-gg", "SKILL.md"),
		"pi-global": filepath.Join(home, ".pi", "agent", "skills", "using-gg", "SKILL.md"),
	} {
		d, ok := byID(dets, id)
		if !ok {
			t.Fatalf("%s not detected", id)
		}
		if err := Install(d); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(want)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "name: using-gg") || agentskill.InstalledVersion(data) != agentskill.Version {
			t.Errorf("%s: no frontmatter or version marker", id)
		}
	}
}

func TestAntigravityDetectedFromHome(t *testing.T) {
	// agy's home is the agy-specific ~/.gemini/antigravity-cli (created by
	// its install), NOT plain ~/.gemini — a dead gemini-cli install also
	// creates that. The skill lands under agy's documented global
	// customization root ~/.gemini/config/skills/.
	proj, home := fixture(t, nil, []string{".gemini/antigravity-cli"})
	d, ok := byID(Detect(proj, home), "antigravity")
	if !ok {
		t.Fatal("antigravity not detected from ~/.gemini/antigravity-cli")
	}
	if d.Agent.Mode != ModeSkillFile {
		t.Fatalf("antigravity mode = %v, want ModeSkillFile", d.Agent.Mode)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "skills", "using-gg", "SKILL.md"))
	if err != nil {
		t.Fatalf("global skill not installed: %v", err)
	}
	if !strings.Contains(string(data), "name: using-gg") {
		t.Error("antigravity SKILL.md missing frontmatter")
	}
}

func TestAntigravityNotDetectedFromBareGeminiDir(t *testing.T) {
	proj, home := fixture(t, nil, []string{".gemini"})
	if _, ok := byID(Detect(proj, home), "antigravity"); ok {
		t.Error("bare ~/.gemini (gemini-cli leftover) must not detect antigravity")
	}
}

func TestTargetForDerivesTheSecondSkillPath(t *testing.T) {
	t.Parallel()
	proj, home := fixture(t, []string{".claude", ".cursor", "AGENTS.md"}, nil)
	dets := Detect(proj, home)
	for _, c := range []struct {
		id       string
		wantTail string
	}{
		{"claude-project", filepath.Join(".claude", "skills", "reviewing-with-gg", "SKILL.md")},
		{"cursor", filepath.Join(".cursor", "rules", "reviewing-with-gg.mdc")},
		{"agents-md", "AGENTS.md"}, // block mode: the SAME file, a second block
	} {
		d, ok := byID(dets, c.id)
		if !ok {
			t.Errorf("%s not detected", c.id)
			continue
		}
		if !strings.HasSuffix(d.ReviewTarget, c.wantTail) {
			t.Errorf("%s ReviewTarget = %q, want it to end with %q", c.id, d.ReviewTarget, c.wantTail)
		}
	}
}

func TestInstallWritesBothSkillsInEveryMode(t *testing.T) {
	t.Parallel()
	proj, home := fixture(t, []string{".claude", ".cursor", "AGENTS.md"}, nil)
	for _, id := range []string{"claude-project", "cursor", "agents-md"} {
		d, ok := byID(Detect(proj, home), id)
		if !ok {
			t.Fatalf("%s not detected", id)
		}
		if err := Install(d); err != nil {
			t.Fatalf("%s install: %v", id, err)
		}
		using, err := os.ReadFile(d.Target)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if !agentskill.UsingGG.HasMarker(using) {
			t.Errorf("%s: using-gg not installed at %s", id, d.Target)
		}
		review, err := os.ReadFile(d.ReviewTarget)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if !agentskill.ReviewingWithGG.HasMarker(review) {
			t.Errorf("%s: reviewing-with-gg not installed at %s", id, d.ReviewTarget)
		}
		dt := d.TargetOf(agentskill.GGDelegate)
		del, err := os.ReadFile(dt)
		if err != nil || !agentskill.GGDelegate.HasMarker(del) {
			t.Errorf("%s: gg-delegate not installed at %s (%v)", id, dt, err)
		}
		ot := d.TargetOf(agentskill.GGOverview)
		if ov, err := os.ReadFile(ot); err != nil || !agentskill.GGOverview.HasMarker(ov) {
			t.Errorf("%s: gg-overview not installed at %s (%v)", id, ot, err)
		}
		gt := d.TargetOf(agentskill.GGReview)
		if gr, err := os.ReadFile(gt); err != nil || !agentskill.GGReview.HasMarker(gr) {
			t.Errorf("%s: gg-review not installed at %s (%v)", id, gt, err)
		}
		ct := d.TargetOf(agentskill.GGCrossReview)
		if cr, err := os.ReadFile(ct); err != nil || !agentskill.GGCrossReview.HasMarker(cr) {
			t.Errorf("%s: gg-cross-review not installed at %s (%v)", id, ct, err)
		}
		if id == "agents-md" {
			// Both blocks live in one file and neither may eat the other.
			if !agentskill.UsingGG.HasMarker(review) {
				t.Errorf("block mode must keep BOTH blocks in %s", d.Target)
			}
			if !strings.Contains(string(review), "existing") {
				t.Errorf("block mode must keep surrounding content in %s", d.Target)
			}
		}
	}
}

func TestStatusIsTheWorstOfTheTwoSkills(t *testing.T) {
	t.Parallel()
	proj, home := fixture(t, []string{".claude"}, nil)
	d, _ := byID(Detect(proj, home), "claude-project")
	if d.Status != StatusNew {
		t.Fatalf("fresh = %v, want StatusNew", d.Status)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	if got, _ := byID(Detect(proj, home), "claude-project"); got.Status != StatusUpToDate {
		t.Fatalf("after install = %v, want StatusUpToDate", got.Status)
	}
	// using-gg present but the review skill missing = outdated, not new: the
	// agent HAS gg's skill, it is just an older shape.
	if err := os.Remove(d.ReviewTarget); err != nil {
		t.Fatal(err)
	}
	if got, _ := byID(Detect(proj, home), "claude-project"); got.Status != StatusOutdated {
		t.Fatalf("review skill missing = %v, want StatusOutdated", got.Status)
	}
	// …and so is a missing gg-delegate skill (a refresh adds it).
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d.TargetOf(agentskill.GGDelegate)); err != nil {
		t.Fatal(err)
	}
	if got, _ := byID(Detect(proj, home), "claude-project"); got.Status != StatusOutdated {
		t.Fatalf("gg-delegate skill missing = %v, want StatusOutdated", got.Status)
	}
	// …and so is a copy left under a retired name (a refresh removes it).
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	old := d.TargetOf(agentskill.Retired()[0])
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("<!-- gg:delegate:v3 -->\n\nold"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := byID(Detect(proj, home), "claude-project"); got.Status != StatusOutdated {
		t.Fatalf("retired delegate copy present = %v, want StatusOutdated", got.Status)
	}
	// using-gg itself missing = new.
	if err := os.Remove(d.Target); err != nil {
		t.Fatal(err)
	}
	if got, _ := byID(Detect(proj, home), "claude-project"); got.Status != StatusNew {
		t.Fatalf("using-gg missing = %v, want StatusNew", got.Status)
	}
}

// delegate was renamed gg-delegate: a refresh removes gg's own copy under the
// old name in every mode — a whole file (and its emptied skill directory) or
// a block in a shared file — and never a file gg did not write.
func TestInstallRemovesRetiredSkillCopies(t *testing.T) {
	t.Parallel()
	oldBlock := "<!-- gg:delegate:v3:begin -->\n\nold delegate\n<!-- gg:delegate:end -->"
	proj, home := fixture(t, []string{".claude", ".cursor", "AGENTS.md"}, nil)
	if err := os.WriteFile(filepath.Join(proj, "AGENTS.md"), []byte("before\n\n"+oldBlock+"\n\nafter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	retired := agentskill.Retired()[0]
	for _, id := range []string{"claude-project", "cursor"} {
		d, _ := byID(Detect(proj, home), id)
		old := d.TargetOf(retired)
		if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(old, []byte("<!-- gg:delegate:v3 -->\n\nold"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"claude-project", "cursor", "agents-md"} {
		d, ok := byID(Detect(proj, home), id)
		if !ok {
			t.Fatalf("%s not detected", id)
		}
		if err := Install(d); err != nil {
			t.Fatalf("%s install: %v", id, err)
		}
		if id == "agents-md" {
			data, _ := os.ReadFile(d.Target)
			s := string(data)
			if strings.Contains(s, "old delegate") || retired.HasMarker(data) {
				t.Errorf("the retired block survived in %s:\n%s", d.Target, s)
			}
			if !strings.HasPrefix(s, "before\n\n") || !strings.Contains(s, "\n\nafter\n") || !agentskill.GGDelegate.HasMarker(data) {
				t.Errorf("block mode must keep the surroundings and add gg-delegate:\n%s", s)
			}
			continue
		}
		old := d.TargetOf(retired)
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Errorf("%s: retired copy %s survived (%v)", id, old, err)
		}
		if id == "claude-project" {
			if _, err := os.Stat(filepath.Dir(old)); !os.IsNotExist(err) {
				t.Errorf("the emptied %s directory survived", filepath.Dir(old))
			}
		}
	}
	// A file under the old name that gg did not write is the user's: kept.
	d, _ := byID(Detect(proj, home), "claude-project")
	mine := d.TargetOf(retired)
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("my own delegate skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(d); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(mine); err != nil || string(data) != "my own delegate skill" {
		t.Errorf("the user's own delegate skill was touched: %q %v", data, err)
	}
}

// The experimental skills land only on request (InstallExperimental); a plain
// Install leaves them out, but refreshes a copy that is already installed —
// in a whole-file target and in a shared file's block alike. They never make
// a row outdated unless an installed copy is behind.
func TestExperimentalSkillsAreOptIn(t *testing.T) {
	for _, id := range []string{"claude-project", "agents-md"} {
		t.Run(id, func(t *testing.T) {
			proj, home := fixture(t, []string{".claude", "AGENTS.md"}, nil)
			d, ok := byID(Detect(proj, home), id)
			if !ok {
				t.Fatalf("%s not detected", id)
			}
			if err := Install(d); err != nil {
				t.Fatal(err)
			}
			for _, sk := range agentskill.Experimental() {
				if data, err := os.ReadFile(d.TargetOf(sk)); err == nil && sk.HasMarker(data) {
					t.Fatalf("plain Install wrote %s", sk.Name)
				}
			}
			if d2, _ := byID(Detect(proj, home), id); d2.Status != StatusUpToDate {
				t.Fatalf("status without experimental skills = %v, want up to date", d2.Status)
			}
			if err := InstallExperimental(d); err != nil {
				t.Fatal(err)
			}
			for _, sk := range agentskill.Experimental() {
				data, err := os.ReadFile(d.TargetOf(sk))
				if err != nil || sk.InstalledVersion(data) != sk.Version {
					t.Fatalf("InstallExperimental did not write %s (%v)", sk.Name, err)
				}
			}
			// Age one experimental copy: the row turns outdated, and a plain
			// Install (gg init --update) brings it back to this version.
			sk := agentskill.Experimental()[0]
			target := d.TargetOf(sk)
			data, _ := os.ReadFile(target)
			stale := strings.ReplaceAll(string(data), sk.Marker(), "<!-- gg:"+sk.Name+":v0 -->")
			stale = strings.ReplaceAll(stale, "gg:"+sk.Name+":v"+itoa(sk.Version)+":begin", "gg:"+sk.Name+":v0:begin")
			os.WriteFile(target, []byte(stale), 0o644)
			if d3, _ := byID(Detect(proj, home), id); d3.Status != StatusOutdated {
				t.Fatalf("status with a stale experimental copy = %v, want outdated", d3.Status)
			}
			if err := Install(d); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(target); sk.InstalledVersion(data) != sk.Version {
				t.Fatalf("plain Install did not refresh the installed %s", sk.Name)
			}
		})
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
