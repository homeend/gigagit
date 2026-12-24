// Package agentskill carries the skills that teach AI coding agents to drive gg:
// "using-gg" (the git CLI surface), "reviewing-with-gg" (the review-notes
// lane), "gg-delegate" (overseeing worker agents; the worker protocol),
// "gg-review" (the user's /gg-review <gg-link> command), "gg-cross-review"
// (/gg-cross-review: several models review, the agent merges and settles) and
// "gg-overview" (presenting a result in gg: line notes + an overview tour).
// The content is compiled into the binary (go:embed); installed copies are
// derived artifacts that change only when a newer binary's init runs.
package agentskill

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
)

//go:embed using-gg.md
var usingBody string

//go:embed reviewing-with-gg.md
var reviewBody string

//go:embed gg-delegate.md
var delegateBody string

//go:embed gg-review.md
var ggReviewBody string

//go:embed gg-cross-review.md
var ggCrossReviewBody string

//go:embed gg-overview.md
var ggOverviewBody string

//go:embed gg-overview-v2.md
var ggOverviewV2Body string

//go:embed gg-review-v2.md
var ggReviewV2Body string

//go:embed gg-cross-review-v2.md
var ggCrossReviewV2Body string

// Version is bumped whenever using-gg.md (or the rendered wrappers) change.
// Installed copies carry it so init can tell new/outdated/up-to-date apart.
const Version = 190

// ReviewVersion is the same counter for reviewing-with-gg, which starts at 1
// and moves independently of Version.
const ReviewVersion = 22

// DelegateVersion is the counter for the gg-delegate skill (named delegate
// through v3).
const DelegateVersion = 13

// GGReviewVersion is the counter for the gg-review skill.
const GGReviewVersion = 9

// GGCrossReviewVersion is the counter for the gg-cross-review skill.
const GGCrossReviewVersion = 10

// GGOverviewVersion is the counter for the gg-overview skill.
const GGOverviewVersion = 21

// GGOverviewV2Version, GGReviewV2Version and GGCrossReviewV2Version count the
// experimental v2 skills (Experimental), each from 1.
const (
	GGOverviewV2Version    = 7
	GGReviewV2Version      = 3
	GGCrossReviewV2Version = 4
)

// Skill is one embedded skill: its identity, its own version counter, and the
// rendered forms init installs. Markers are per-skill ("gg:<name>:v<N>"), so
// two skills in one shared file never overwrite each other and each is
// recognised only by itself.
type Skill struct {
	Name        string
	Description string
	Version     int

	// front is extra frontmatter for the SKILL.md form, each line ending in
	// "\n" (gg-review's argument hint and user-only invocation).
	front   string
	body    string
	verRe   *regexp.Regexp
	blockRe *regexp.Regexp
}

func newSkill(name, description string, version int, body string) Skill {
	return Skill{
		Name: name, Description: description, Version: version, body: body,
		verRe:   regexp.MustCompile(`gg:` + regexp.QuoteMeta(name) + `:v(\d+)`),
		blockRe: regexp.MustCompile(`(?s)<!-- gg:` + regexp.QuoteMeta(name) + `:v\d+:begin -->.*?<!-- gg:` + regexp.QuoteMeta(name) + `:end -->`),
	}
}

// UsingGG teaches the gg CLI. Its marker text is unchanged from before the
// two-skill split so copies installed by older binaries stay recognised.
var UsingGG = newSkill("using-gg",
	"Use when performing git operations (status, commit, pull, push, branch switch, stash, worktrees) in a repository where the gg CLI is available.",
	Version, usingBody)

// ReviewingWithGG teaches the review-notes lane (gg diff --hunks, gg note …).
//
// The description is rendered as a PLAIN (unquoted) YAML scalar, so it must
// not contain ": " — that is a mapping indicator and would make the whole
// frontmatter unparseable, which strict skill loaders treat as no skill at
// all. TestRenderedFrontmatterIsPlainScalarSafe enforces it for every skill.
var ReviewingWithGG = newSkill("reviewing-with-gg",
	"Use when reviewing code changes in a repository where the gg CLI is available — inspect diffs and leave anchored review notes with gg note.",
	ReviewVersion, reviewBody)

// GGDelegate is the playbook for handing work to worker agents through gg's
// agent tools (the overseer's loop) and the protocol a worker follows; gg's
// kickoff line points every spawned worker at it. Users type it
// (/gg-delegate <task>); it was named delegate until gg skills took the gg-
// prefix (see Retired).
var GGDelegate = newSkill("gg-delegate",
	"Use when the user asks you to delegate a task to worker agents through gg — prepare a worktree, brief a worker and start it (it shows its instructions and result in its own console; wait for it and check its result only when asked); also the protocol a worker started by gg follows.",
	DelegateVersion, delegateBody)

// GGReview is the user-invoked /gg-review <gg-link> [focus]: review the change
// a link names and store ONE review document with `gg review save`. Never
// loaded on the model's own initiative (disable-model-invocation); installed
// wherever delegate is, and its body reads as plain instructions where there
// are no slash commands.
var GGReview = func() Skill {
	s := newSkill("gg-review",
		"Review the change a gg:// link names and store the review in gg — a summary plus per-file remarks — with gg review save.",
		GGReviewVersion, ggReviewBody)
	s.front = "argument-hint: \"<gg-link> [what to focus on]\"\n" + "disable-model-invocation: true\n"
	return s
}()

// GGCrossReview is the user-invoked /gg-cross-review <gg-link> [2|3] [focus]:
// run 2–3 headless copies of yourself on different models (gg review
// --model … --no-save), merge their reviews, rule on every disagreement and
// store ONE review. User-invoked like gg-review and installed beside it.
var GGCrossReview = func() Skill {
	s := newSkill("gg-cross-review",
		"Review the change a gg:// link names with 2–3 copies of yourself on different models, settle their disagreements, and store one merged review in gg.",
		GGCrossReviewVersion, ggCrossReviewBody)
	s.front = "argument-hint: \"<gg-link> [2|3] [what to focus on]\"\n" + "disable-model-invocation: true\n"
	return s
}()

// GGOverview is how an agent presents a result in gg — temporary notes on the
// lines plus an overview document whose links are anchors into the code. The
// name is the phrase users say ("use gg-overview to visualise the result"),
// so the model may load it on its own; users may also type /gg-overview.
var GGOverview = func() Skill {
	s := newSkill("gg-overview",
		"Use when the user says gg-overview, or asks to visualise, present or walk them through a result in gg — temporary notes on the exact lines plus an overview whose links open the code.",
		GGOverviewVersion, ggOverviewBody)
	s.front = "argument-hint: \"[what to present]\"\n"
	return s
}()

// All is the install set, in a stable order.
func All() []Skill {
	return []Skill{UsingGG, ReviewingWithGG, GGDelegate, GGReview, GGCrossReview, GGOverview}
}

// GGOverviewV2, GGReviewV2 and GGCrossReviewV2 are the experimental second
// versions of gg-overview, gg-review and gg-cross-review: the same commands
// read the change first (intent, the old code, callers) and the overview
// gains before → after, new terms, contracts and a size rule. The user
// compares them with v1 before v1 is replaced, so each is user-invoked only —
// the model must never load a v2 when the user asked for v1.
var (
	GGOverviewV2 = func() Skill {
		s := newSkill("gg-overview-v2",
			"Experimental v2 of gg-overview — present a result in gg as notes plus an overview whose links open the code. Only when the user types /gg-overview-v2.",
			GGOverviewV2Version, ggOverviewV2Body)
		s.front = "argument-hint: \"[what to present]\"\n" + "disable-model-invocation: true\n"
		return s
	}()
	GGReviewV2 = func() Skill {
		s := newSkill("gg-review-v2",
			"Experimental v2 of gg-review — review the change a gg:// link names and store the review in gg with gg review save.",
			GGReviewV2Version, ggReviewV2Body)
		s.front = "argument-hint: \"<gg-link> [what to focus on]\"\n" + "disable-model-invocation: true\n"
		return s
	}()
	GGCrossReviewV2 = func() Skill {
		s := newSkill("gg-cross-review-v2",
			"Experimental v2 of gg-cross-review — 2–3 copies of yourself on different models review a gg:// link, you settle their disagreements and store one merged review.",
			GGCrossReviewV2Version, ggCrossReviewV2Body)
		s.front = "argument-hint: \"<gg-link> [2|3] [what to focus on]\"\n" + "disable-model-invocation: true\n"
		return s
	}()
)

// Experimental is the opt-in install set (`gg init --experimental`), in a
// stable order. Init installs it only when asked and afterwards refreshes a
// copy that is already there; it never makes an agent row outdated.
func Experimental() []Skill { return []Skill{GGOverviewV2, GGReviewV2, GGCrossReviewV2} }

// Retired are names gg once installed skills under. Only their name and
// markers matter: init removes gg's own copies under them (a marked file or
// block, never a file without the marker).
func Retired() []Skill { return []Skill{newSkill("delegate", "", 0, "")} }

// Body is the canonical markdown body — no frontmatter, no markers.
func (s Skill) Body() string { return s.body }

// Marker is the version stamp embedded in every rendered form.
func (s Skill) Marker() string { return fmt.Sprintf("<!-- gg:%s:v%d -->", s.Name, s.Version) }

// SkillFile renders the Claude Code SKILL.md form: YAML frontmatter + version
// marker + body. The whole file is gg-owned and safe to overwrite.
func (s Skill) SkillFile() string {
	return "---\n" +
		"name: " + s.Name + "\n" +
		"description: " + s.Description + "\n" +
		s.front +
		"---\n\n" +
		s.Marker() + "\n\n" + s.body
}

// PlainFile renders a frontmatter-free whole file (e.g. Cursor rules).
func (s Skill) PlainFile() string { return s.Marker() + "\n\n" + s.body }

// Block renders the managed-block form for shared files (AGENTS.md, …): the
// body wrapped in begin/end markers so init can replace it without touching
// surrounding content — including a second skill's block in the same file.
func (s Skill) Block() string {
	return fmt.Sprintf("<!-- gg:%s:v%d:begin -->\n\n%s\n<!-- gg:%s:end -->", s.Name, s.Version, s.body, s.Name)
}

// BlockRe matches a previously installed block of THIS skill, any version.
func (s Skill) BlockRe() *regexp.Regexp { return s.blockRe }

// HasMarker reports whether content carries this skill's marker (any version,
// any rendered form).
func (s Skill) HasMarker(content []byte) bool { return s.verRe.Match(content) }

// InstalledVersion extracts the version stamped into previously installed
// content of this skill. 0 means no marker present.
func (s Skill) InstalledVersion(content []byte) int {
	m := s.verRe.FindSubmatch(content)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0
	}
	return n
}

// The package-level forms are using-gg's, kept so existing callers and tests
// keep compiling unchanged.
func Body() string                        { return UsingGG.Body() }
func SkillFile() string                   { return UsingGG.SkillFile() }
func PlainFile() string                   { return UsingGG.PlainFile() }
func Block() string                       { return UsingGG.Block() }
func HasMarker(content []byte) bool       { return UsingGG.HasMarker(content) }
func InstalledVersion(content []byte) int { return UsingGG.InstalledVersion(content) }
