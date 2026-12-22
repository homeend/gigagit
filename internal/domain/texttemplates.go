package domain

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/template"
	"github.com/homeend/gigagit/internal/texttmpl"
	"github.com/homeend/gigagit/internal/worktree"
)

// MaxTextTemplateTitle (runes) and MaxTextTemplateBody (bytes) bound a stored
// text template.
const (
	MaxTextTemplateTitle = 80
	MaxTextTemplateBody  = 64 << 10
)

// TextTemplateStatePath overrides the text-template root dir. "" uses the
// default XDG location. cmd/gg leaves it ""; tests point it at a temp dir.
var TextTemplateStatePath string

// SetTextTemplateStores injects both scope stores (tests).
func (s *Service) SetTextTemplateStores(global, repo texttmpl.Store) {
	s.mu.Lock()
	s.textGlobal = global
	s.textRepo = repo
	s.mu.Unlock()
}

func (s *Service) textTemplateStores(ctx context.Context) (global, repo texttmpl.Store) {
	s.mu.Lock()
	if s.textGlobal != nil || s.textRepo != nil {
		g, r := s.textGlobal, s.textRepo
		s.mu.Unlock()
		return g, r
	}
	s.mu.Unlock()

	base := TextTemplateStatePath
	if base == "" {
		base = stateBaseDir("texttemplates")
	}
	if base == "" {
		return nil, nil // text templates disabled (no state dir)
	}
	g := texttmpl.NewFileStore(filepath.Join(base, "global"), model.ProfileScopeGlobal)
	key := "unknown"
	if cd, err := s.GitCommonDir(ctx); err == nil {
		key = repoKey(strings.TrimSpace(cd))
	}
	r := texttmpl.NewFileStore(filepath.Join(base, key), model.ProfileScopeRepo)

	s.mu.Lock()
	s.textGlobal, s.textRepo = g, r
	s.mu.Unlock()
	return g, r
}

// TextTemplates lists global rows then repo rows, each tagged with its scope
// and alphabetical by title within it. A scope whose store cannot be read
// (a damaged file) is reported in the error WITHOUT hiding the other scope:
// the rows that could be read are returned beside it.
func (s *Service) TextTemplates(ctx context.Context) ([]model.TextTemplate, error) {
	global, repo := s.textTemplateStores(ctx)
	var out []model.TextTemplate
	var errs []error
	for _, st := range []texttmpl.Store{global, repo} {
		if st == nil {
			continue
		}
		ts, err := st.List()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, ts...)
	}
	return out, errors.Join(errs...)
}

func (s *Service) textStore(ctx context.Context, scope model.ProfileScope) (texttmpl.Store, error) {
	global, repo := s.textTemplateStores(ctx)
	st := global
	if scope == model.ProfileScopeRepo {
		st = repo
	}
	if st == nil {
		return nil, os.ErrInvalid
	}
	return st, nil
}

// trimTextTemplate normalises what is stored: the title without surrounding
// space, the body without trailing whitespace.
func trimTextTemplate(t model.TextTemplate) model.TextTemplate {
	t.Title, t.Body = strings.TrimSpace(t.Title), strings.TrimRight(t.Body, " \t\r\n")
	return t
}

// AddTextTemplate validates t, then stores it in t.Scope's store. A title
// already used in that scope is refused (IsTextTemplateDuplicate).
func (s *Service) AddTextTemplate(ctx context.Context, t model.TextTemplate) (model.TextTemplate, error) {
	t = trimTextTemplate(t)
	if err := ValidateTextTemplate(t.Title, t.Body); err != nil {
		return model.TextTemplate{}, err
	}
	st, err := s.textStore(ctx, t.Scope)
	if err != nil {
		return model.TextTemplate{}, err
	}
	return st.Add(t)
}

// UpdateTextTemplate replaces the template stored under id in scope's store.
// The id follows the title, so the returned row may carry a new one.
func (s *Service) UpdateTextTemplate(ctx context.Context, scope model.ProfileScope, id string, t model.TextTemplate) (model.TextTemplate, error) {
	t = trimTextTemplate(t)
	if err := ValidateTextTemplate(t.Title, t.Body); err != nil {
		return model.TextTemplate{}, err
	}
	st, err := s.textStore(ctx, scope)
	if err != nil {
		return model.TextTemplate{}, err
	}
	return st.Update(id, t)
}

// RemoveTextTemplate removes id from the store matching scope.
func (s *Service) RemoveTextTemplate(ctx context.Context, scope model.ProfileScope, id string) error {
	st, err := s.textStore(ctx, scope)
	if err != nil {
		return err
	}
	return st.Remove(id)
}

// IsTextTemplateNotFound / IsTextTemplateDuplicate classify store errors for
// frontends, which must not import internal/texttmpl.
func IsTextTemplateNotFound(err error) bool  { return errors.Is(err, texttmpl.ErrNotFound) }
func IsTextTemplateDuplicate(err error) bool { return errors.Is(err, texttmpl.ErrDuplicate) }

// errTextTemplateAmbiguous: an id prefix that names several templates.
var errTextTemplateAmbiguous = errors.New("gives too little of the id")

// IsTextTemplateAmbiguous reports FindTextTemplate's "several ids match" —
// like an unknown id the caller's mistake, unlike a store that cannot be read.
func IsTextTemplateAmbiguous(err error) bool { return errors.Is(err, errTextTemplateAmbiguous) }

// ValidateTextTemplate checks the limits and proves the body's known tokens
// well-formed by a dry resolve (placeholder inputs, zero counters). An
// unknown <…> is literal text and passes.
func ValidateTextTemplate(title, body string) error {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return fmt.Errorf("invalid text template: the title is empty")
	case strings.ContainsAny(title, "\r\n"):
		return fmt.Errorf("invalid text template: the title must be one line")
	case strings.ContainsFunc(title, unicode.IsControl):
		// A TAB would break the CLI's id<TAB>scope<TAB>title rows.
		return fmt.Errorf("invalid text template: the title holds a tab or another control character")
	case utf8.RuneCountInString(title) > MaxTextTemplateTitle:
		return fmt.Errorf("invalid text template: the title is longer than %d characters", MaxTextTemplateTitle)
	case texttmpl.ID(title) == "":
		return fmt.Errorf("invalid text template: the title needs a letter or a digit")
	case strings.TrimSpace(body) == "":
		return fmt.Errorf("invalid text template: the text is empty")
	case len(body) > MaxTextTemplateBody:
		return fmt.Errorf("invalid text template: the text is larger than %d KiB", MaxTextTemplateBody>>10)
	}
	inputs := map[string]string{}
	for _, v := range template.TextTokens(body).UserVars {
		inputs[v.Label] = "x"
	}
	tctx := template.Ctx{
		ParentBranch: "parent", Repo: "repo", Branch: "branch",
		Seqs: map[string]int{}, Now: time.Now, Rand: rand.New(rand.NewPCG(1, 2)),
	}
	if _, err := template.ResolveText(body, inputs, tctx); err != nil {
		return fmt.Errorf("invalid text template: %w", err)
	}
	if err := template.ValidateTextDefaults(body); err != nil {
		return fmt.Errorf("invalid text template: %w", err)
	}
	return nil
}

// TextTemplateVar is one <user:LABEL> or <user:LABEL=default> variable.
type TextTemplateVar = template.TextVar

// TextTemplateTokens returns a body's <user:…> variables and its other tokens
// as written — what a frontend prompts for and what it lists as automatic.
// Frontends route through domain because internal/template is a layering
// detail (the PrefixUserLabels pattern).
func TextTemplateTokens(body string) (vars []TextTemplateVar, automatic []string) {
	set := template.TextTokens(body)
	return set.UserVars, set.Automatic
}

// TextTemplateSeqNames returns the <seq:…> counters a body consumes when its
// rendered text is taken.
func TextTemplateSeqNames(body string) []string {
	return template.TextTokens(body).SeqNames
}

// TextTemplateID is the id a title is stored under ("" when the title has no
// letter or digit) — what makes two titles the same template in a scope.
func TextTemplateID(title string) string { return texttmpl.ID(title) }

// textCtx is the resolve context for this repo: <branch> and <parent-branch>
// are the current branch ("" when detached), <repo> the main worktree's
// directory name. It also returns the git common dir the counters live in.
func (s *Service) textCtx(ctx context.Context) (template.Ctx, string) {
	branch, err := s.CurrentBranch(ctx)
	if err != nil {
		branch = ""
	}
	repo := ""
	if wts, werr := s.Worktrees(ctx); werr == nil && len(wts) > 0 && wts[0].Path != "" {
		repo = worktree.RepoName(wts[0].Path)
	}
	gitDir := ""
	if cd, cerr := s.GitCommonDir(ctx); cerr == nil {
		gitDir = strings.TrimSpace(cd)
		if repo == "" {
			repo = filepath.Base(filepath.Dir(gitDir))
		}
	}
	return template.Ctx{
		ParentBranch: branch,
		Repo:         repo,
		Branch:       branch,
		Now:          clock.Now,
		Rand:         rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
	}, gitDir
}

// RenderTextTemplate previews body against this repo. <seq:…> counters are
// PEEKED, never consumed; the returned names are the counters to bump
// (TakeTextTemplateSeqs) once the rendered text is actually taken.
func (s *Service) RenderTextTemplate(ctx context.Context, body string, inputs map[string]string) (string, []string, error) {
	tctx, gitDir := s.textCtx(ctx)
	names := template.TextTokens(body).SeqNames
	tctx.Seqs = worktree.PeekSeqs(gitDir, names)
	out, err := template.ResolveText(body, inputs, tctx)
	if err != nil {
		return "", nil, err
	}
	return out, names, nil
}

// TakeTextTemplate consumes the body's <seq:…> counters and resolves with the
// numbers THIS call was handed (another process may bump between a peek and
// here — the gg prefix resolve --bump rule). A body that cannot resolve
// consumes nothing, and several counters advance together or not at all.
func (s *Service) TakeTextTemplate(ctx context.Context, body string, inputs map[string]string) (string, error) {
	tctx, gitDir := s.textCtx(ctx)
	names := template.TextTokens(body).SeqNames
	tctx.Seqs = worktree.PeekSeqs(gitDir, names)
	out, err := template.ResolveText(body, inputs, tctx)
	if err != nil || len(names) == 0 {
		return out, err
	}
	taken, berr := config.BumpSeqs(gitDir, names)
	if berr != nil {
		return "", fmt.Errorf("could not advance the <seq> counters: %w", berr)
	}
	tctx.Seqs = taken
	return template.ResolveText(body, inputs, tctx)
}

// TakeTextTemplateSeqs consumes the named counters of a rendered text that
// was just taken (copied): one write, so they advance together or not at
// all, and a name listed twice is consumed once.
func (s *Service) TakeTextTemplateSeqs(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	gitDir, err := s.GitCommonDir(ctx)
	if err != nil {
		return err
	}
	_, err = config.BumpSeqs(strings.TrimSpace(gitDir), names)
	return err
}

// FindTextTemplate resolves an id or a unique id prefix. An exact id beats a
// prefix; with scope nil the repo row wins when both scopes hold the one id
// the argument names. Several distinct ids are an ambiguity.
func (s *Service) FindTextTemplate(ctx context.Context, idPrefix string, scope *model.ProfileScope) (model.TextTemplate, error) {
	// A scope that cannot be read does not hide the other one; it is the
	// answer only when the id was not found in what could be read — and only
	// a scope the search covers counts.
	global, repo := s.textTemplateStores(ctx)
	var all []model.TextTemplate
	var errs []error
	for _, in := range []struct {
		st    texttmpl.Store
		scope model.ProfileScope
	}{{global, model.ProfileScopeGlobal}, {repo, model.ProfileScopeRepo}} {
		if in.st == nil || (scope != nil && in.scope != *scope) {
			continue
		}
		ts, err := in.st.List()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		all = append(all, ts...)
	}
	listErr := errors.Join(errs...)
	var exact, pre []model.TextTemplate
	for _, t := range all {
		if t.ID == idPrefix {
			exact = append(exact, t)
		} else if idPrefix != "" && strings.HasPrefix(t.ID, idPrefix) {
			pre = append(pre, t)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = pre
	}
	if len(pick) == 0 {
		if listErr != nil {
			return model.TextTemplate{}, listErr
		}
		return model.TextTemplate{}, fmt.Errorf("%w: %q", texttmpl.ErrNotFound, idPrefix)
	}
	ids := map[string]bool{}
	found := pick[0]
	for _, t := range pick {
		ids[t.ID] = true
		if t.Scope == model.ProfileScopeRepo {
			found = t
		}
	}
	if len(ids) > 1 {
		return model.TextTemplate{}, ambiguousTextTemplate{prefix: idPrefix, n: len(ids)}
	}
	return found, nil
}

// ambiguousTextTemplate is the error for an id prefix several templates share.
type ambiguousTextTemplate struct {
	prefix string
	n      int
}

func (e ambiguousTextTemplate) Error() string {
	return fmt.Sprintf("%q matches %d text templates — give more of the id", e.prefix, e.n)
}

func (ambiguousTextTemplate) Is(target error) bool { return target == errTextTemplateAmbiguous }
