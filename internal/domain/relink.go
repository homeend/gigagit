package domain

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/homeend/gigagit/internal/agentinit"
	"github.com/homeend/gigagit/internal/bookmark"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/exttool"
	"github.com/homeend/gigagit/internal/filelock"
	"github.com/homeend/gigagit/internal/linkhist"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/notes"
	"github.com/homeend/gigagit/internal/prefix"
	"github.com/homeend/gigagit/internal/profile"
	"github.com/homeend/gigagit/internal/promptstate"
	"github.com/homeend/gigagit/internal/repogate"
	"github.com/homeend/gigagit/internal/repoid"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/savedcompare"
	"github.com/homeend/gigagit/internal/searchhist"
	"github.com/homeend/gigagit/internal/shelf"
	"github.com/homeend/gigagit/internal/taskhist"
	"github.com/homeend/gigagit/internal/texttmpl"
	"github.com/homeend/gigagit/internal/workspace"
)

// Reconnecting a renamed or moved repository (spec 2026-12-29-repo-relink):
// everything gg keeps by a repository's path is carried to the new one.

// RelinkRequest names the main checkouts. ReposState is the frontend's recent
// list ("" = the machine's own); workspaces and answers lie beside it.
type RelinkRequest struct{ OldMain, NewMain, ReposState string }

// RelinkReason says why something was not carried over.
type RelinkReason string

const (
	RelinkConfigKept     RelinkReason = "config-kept"     // the new path has a private config of its own
	RelinkConfigShared   RelinkReason = "config-shared"   // another repository uses the old file too: copied
	RelinkUnreadable     RelinkReason = "unreadable"      // it could not be read or written
	RelinkNewerGG        RelinkReason = "newer-gg"        // a newer gg wrote it
	RelinkDocsShared     RelinkReason = "docs-shared"     // another repository keeps its documents in the same folder
	RelinkSubmodules     RelinkReason = "submodules"      // what was saved for them as repositories of their own
	RelinkWorktreeRepair RelinkReason = "worktree-repair" // git could not repair a worktree's link
)

// RelinkLeft is one thing that stayed behind. Detail is the error's text.
type RelinkLeft struct {
	What, Path string
	Reason     RelinkReason
	Detail     string
}

// RelinkReport is what a reconnect did: how many records of each kind moved,
// and what stayed behind.
type RelinkReport struct {
	Move   repoid.Move
	Counts map[string]int
	Left   []RelinkLeft
}

var (
	ErrRelinkOpenElsewhere = errors.New("another running gg has this repository open")
	ErrRelinkOldPathTaken  = errors.New("another repository is at the old path now")
	ErrRelinkBusy          = errors.New("an operation or another reconnect is running")
	ErrRelinkNotRepo       = errors.New("not the main folder of a git repository")
)

// relinkStore is one kind of per-repository store: a folder of its own per
// repository under base.
type relinkStore struct {
	kind, base string
	adopt      func(from, to string, mv repoid.Move) (int, error)
	count      func(root string) int // nil = not worth naming in the question
}

// relinkStores lists every per-repository store. TestEveryRepoStoreIsRelinked
// fails for one that is missing here.
func relinkStores() []relinkStore {
	scope := model.ProfileScopeRepo
	return []relinkStore{
		{"notes", stateBaseDir("notes"),
			func(from, to string, mv repoid.Move) (int, error) { return notes.NewFileStore(to).Adopt(from, mv.Path) },
			func(root string) int { return counted(notes.NewFileStore(root).LoadAll()) }},
		{"bookmark", stateBaseDir("bookmark"),
			func(from, to string, mv repoid.Move) (int, error) {
				return bookmark.NewFileStore(to).Adopt(from, mv.Path)
			},
			func(root string) int { return counted(bookmark.NewFileStore(root).List(0, 0)) }},
		{"shelf", stateBaseDir("shelf"),
			func(from, to string, mv repoid.Move) (int, error) { return shelf.NewFileStore(to).Adopt(from, mv.Path) },
			shelved},
		{"previews", stateBaseDir("previews"),
			func(from, to string, mv repoid.Move) (int, error) {
				return savedcompare.NewFileStore(to).Adopt(from, mv.Path)
			},
			func(root string) int { return counted(savedcompare.NewFileStore(root).List()) }},
		{"prefix", overridden(PrefixStatePath, stateBaseDir("prefix")),
			func(from, to string, mv repoid.Move) (int, error) {
				return prefix.NewFileStore(to, scope).Adopt(from, mv.Path)
			},
			func(root string) int { return counted(prefix.NewFileStore(root, scope).List()) }},
		{"profile", overridden(ProfileStatePath, stateBaseDir("profile")),
			func(from, to string, mv repoid.Move) (int, error) {
				return profile.NewFileStore(to, scope).Adopt(from, mv.Path)
			},
			func(root string) int { return counted(profile.NewFileStore(root, scope).List()) }},
		{"texttemplates", overridden(TextTemplateStatePath, stateBaseDir("texttemplates")),
			func(from, to string, mv repoid.Move) (int, error) {
				return texttmpl.NewFileStore(to, scope).Adopt(from, mv.Path)
			},
			func(root string) int { return counted(texttmpl.NewFileStore(root, scope).List()) }},
		{"search", stateBaseDir("search"),
			func(from, to string, mv repoid.Move) (int, error) {
				return searchhist.NewFileStore(to).Adopt(from, mv.Path)
			}, nil},
		{"linkhist", stateBaseDir("linkhist"),
			func(from, to string, mv repoid.Move) (int, error) {
				return linkhist.NewFileStore(to).Adopt(from, func(l string) string { return model.MoveLinkText(l, mv.Path) })
			}, nil},
		{"prcache", stateBaseDir("prcache"), adoptPRCache, nil},
	}
}

func overridden(path, def string) string {
	if path != "" {
		return path
	}
	return def
}

func counted[T any](vs []T, _ error) int { return len(vs) }

func shelved(root string) int {
	st := shelf.NewFileStore(root)
	bs, _ := st.Buckets()
	n := 0
	for _, b := range bs {
		n += counted(st.List(b.Name, 0, 0))
	}
	return n
}

// adoptPRCache moves the pull-request cache whole. It is only a cache: one
// already at the new path stands and the old one goes.
func adoptPRCache(from, to string, _ repoid.Move) (int, error) {
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return 0, nil
	}
	if _, err := os.Stat(to); err == nil {
		return 0, os.RemoveAll(from)
	}
	return 0, filelock.Rename(from, to)
}

// relinkCommon is the git common dir gg knew oldMain by.
func relinkCommon(oldMain string) string {
	if rs, err := repoid.Load(RepoIDsPath()); err == nil {
		if r, ok := repoid.ByPath(rs, oldMain); ok && r.Common != "" {
			return r.Common
		}
	}
	return filepath.ToSlash(filepath.Join(oldMain, ".git"))
}

// RelinkSummary counts what is saved under oldMain, by kind. Read-only.
func RelinkSummary(ctx context.Context, oldMain string) (map[string]int, error) {
	out := map[string]int{}
	key := repoKey(relinkCommon(oldMain))
	for _, st := range relinkStores() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if st.base == "" || st.count == nil {
			continue
		}
		root := filepath.Join(st.base, key)
		if _, err := os.Stat(root); err != nil {
			continue
		}
		if n := st.count(root); n > 0 {
			out[st.kind] = n
		}
	}
	if pathExists(config.PrivateRepoPath(oldMain)) {
		out["config"] = 1
	}
	if st := sessionLogStore(); st != nil {
		if _, cs, err := st.Load(); err == nil {
			for _, c := range cs {
				if model.SamePath(c.Place.RepoPath, oldMain) {
					out["agents"]++
				}
			}
		}
	}
	return out, nil
}

// RelinkRepository carries everything gg saved for the repository at OldMain
// to NewMain. A store that fails is reported and the rest goes on; the
// repository's ID record is moved last and only when nothing failed, so an
// unfinished reconnect stays on offer and can be run again. progress (may be
// nil) is told each kind before it is moved.
func RelinkRepository(ctx context.Context, req RelinkRequest, progress func(kind string)) (RelinkReport, error) {
	if progress == nil {
		progress = func(string) {}
	}
	if req.ReposState == "" {
		req.ReposState = repos.DefaultStatePath()
	}
	unlock, err := relinkLock()
	if err != nil {
		return RelinkReport{}, err
	}
	defer unlock()

	r := relinker{req: req, rep: RelinkReport{Counts: map[string]int{}}, progress: progress}
	if err := r.check(ctx); err != nil {
		return RelinkReport{}, err
	}
	release, err := relinkGate(ctx, r.mv.OldCommon, r.mv.NewCommon)
	if err != nil {
		return RelinkReport{}, err
	}
	defer release()

	r.stores()
	r.answers()
	r.config()
	r.documents()
	r.histories()
	r.lists()
	release() // git's own repair reserves the new path itself
	r.worktrees(ctx)
	if pathExists(filepath.Join(r.mv.NewMain, ".gitmodules")) {
		r.rep.Left = append(r.rep.Left, RelinkLeft{What: "submodules", Path: r.mv.NewMain, Reason: RelinkSubmodules})
	}
	if !r.failed {
		if err := repoid.Put(RepoIDsPath(), repoid.Record{ID: r.id, Path: r.mv.NewMain, Common: r.mv.NewCommon}); err != nil {
			r.fail("repo-ids", RepoIDsPath(), err)
		}
	}
	return r.rep, nil
}

// relinkLock is held for the whole reconnect, by one gg on the machine. A
// lock file counts as abandoned after filelock.Stale: it is kept fresh.
func relinkLock() (func(), error) {
	path := stateBaseDir("relink.lock")
	if path == "" {
		return nil, errors.New("no state directory")
	}
	unlock, err := filelock.AcquireWithin(path, 0)
	if errors.Is(err, filelock.ErrHeld) {
		return nil, ErrRelinkBusy
	}
	if err != nil {
		return nil, err
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(filelock.Stale / 3)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			case <-stop:
				return
			}
		}
	}()
	return func() { close(stop); unlock() }, nil
}

// relinkGateWait lets reads that are just failing on the gone folder finish.
const relinkGateWait = 2 * time.Second

// relinkGate reserves the repository under both paths; release may be called
// twice. An operation running there is a refusal, not a queue.
func relinkGate(ctx context.Context, commons ...string) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, relinkGateWait)
	defer cancel()
	var held []*repogate.Reservation
	release = func() {
		for _, h := range held {
			h.Release()
		}
		held = nil
	}
	for _, c := range commons {
		res, err := repogate.For(c).Acquire(ctx, repogate.TreeWrite, "reconnect")
		if err != nil {
			release()
			return nil, ErrRelinkBusy
		}
		held = append(held, res)
	}
	return release, nil
}

type relinker struct {
	req      RelinkRequest
	rep      RelinkReport
	mv       repoid.Move
	id       string
	name     string   // the repository's name at the new path
	wts      []string // the linked worktrees and the main checkout, as they are now
	progress func(string)
	failed   bool
}

func (r *relinker) fail(what, path string, err error) {
	reason := RelinkUnreadable
	for _, newer := range []error{notes.ErrNewerFormat, workspace.ErrNewerFormat, repoid.ErrNewerFormat} {
		if errors.Is(err, newer) {
			reason = RelinkNewerGG
		}
	}
	r.rep.Left = append(r.rep.Left, RelinkLeft{What: what, Path: path, Reason: reason, Detail: err.Error()})
	r.failed = true
}

// check refuses what must not be moved, and fills in the move.
func (r *relinker) check(ctx context.Context) error {
	common, linked := workspace.CommonDirOf(r.req.NewMain)
	if common == "" || linked {
		return ErrRelinkNotRepo
	}
	svc := Open(r.req.NewMain)
	main, common, ok := svc.repoPlace(ctx)
	if !ok {
		return ErrRelinkNotRepo
	}
	if _, there := repoIDAt(r.req.OldMain); there {
		return ErrRelinkOldPathTaken
	}
	id, err := repoid.Ensure(common)
	if err != nil {
		return err
	}
	r.id = id
	r.mv = repoid.Move{OldMain: r.req.OldMain, NewMain: main, OldCommon: relinkCommon(r.req.OldMain), NewCommon: common}
	r.rep.Move = r.mv
	// Every git read happens here: later the repository is reserved, and a
	// read of ours would wait for ourselves.
	r.name = svc.sessionRepo(ctx, main)
	wts, err := svc.Worktrees(ctx)
	if err != nil {
		return err
	}
	for _, w := range wts {
		p := w.Path
		if to, ok := r.mv.Path(p); ok {
			p = to
		}
		r.wts = append(r.wts, p)
	}
	if openElsewhere(r.mv) {
		return ErrRelinkOpenElsewhere
	}
	return nil
}

// presenceWindow is steer.LiveWindow: how fresh a presence file is while its
// gg runs. (domain does not import steer.)
const presenceWindow = 5 * time.Second

// openElsewhere reports another process showing the repository under its old
// path: it would go on writing there. Two repositories can share the folder
// name, so a presence that is plainly another one's does not count.
func openElsewhere(mv repoid.Move) bool {
	root := filepath.Dir(config.SessionSteerDir(mv.OldCommon, mv.OldMain))
	inboxes, _ := os.ReadDir(root) // no Glob: a folder name may hold [ and Windows has no escape for it
	for _, name := range []string{"tui.json", "web.json"} {
		for _, inbox := range inboxes {
			f := filepath.Join(root, inbox.Name(), name)
			st, err := os.Stat(f)
			if err != nil || time.Since(st.ModTime()) > presenceWindow {
				continue
			}
			var p struct {
				PID      int    `json:"pid"`
				Worktree string `json:"worktree"`
			}
			data, err := filelock.ReadFile(f)
			if err != nil || json.Unmarshal(data, &p) != nil || p.PID == os.Getpid() {
				continue
			}
			if c, _ := workspace.CommonDirOf(p.Worktree); c != "" && !model.SamePath(c, mv.OldCommon) && !model.SamePath(c, mv.NewCommon) {
				continue
			}
			return true
		}
	}
	return false
}

func (r *relinker) stores() {
	from, to := repoKey(r.mv.OldCommon), repoKey(r.mv.NewCommon)
	if from == to {
		return
	}
	for _, st := range relinkStores() {
		if st.base == "" {
			continue
		}
		r.progress(st.kind)
		old := filepath.Join(st.base, from)
		n, err := st.adopt(old, filepath.Join(st.base, to), r.mv)
		if n > 0 {
			r.rep.Counts[st.kind] = n
		}
		if err != nil {
			r.fail(st.kind, old, err)
		}
	}
}

func (r *relinker) beside(name string) string {
	if r.req.ReposState == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(r.req.ReposState), name)
}

func (r *relinker) answers() {
	if p := r.beside("prompts.toml"); p != "" {
		r.progress("answers")
		if err := promptstate.NewFileStore(p).MoveRepo(r.mv.OldCommon, r.mv.NewCommon); err != nil {
			r.fail("answers", p, err)
		}
	}
	if p := r.beside("agent-targets.toml"); p != "" {
		if err := agentinit.MoveCustomTargets(p, r.mv.Path); err != nil {
			r.fail("agent-targets", p, err)
		}
	}
}

func (r *relinker) config() {
	r.progress("config")
	shared := r.configShared()
	moved, left, err := config.MovePrivateConfig(r.mv.OldMain, r.mv.NewMain, shared)
	if moved {
		r.rep.Counts["config"] = 1
	}
	switch {
	case err != nil:
		r.fail("config", left, err)
	case left == "":
	case moved:
		r.rep.Left = append(r.rep.Left, RelinkLeft{What: "config", Path: left, Reason: RelinkConfigShared})
	default:
		r.rep.Left = append(r.rep.Left, RelinkLeft{What: "config", Path: left, Reason: RelinkConfigKept})
	}
}

// configShared reports another known repository whose private config has the
// same file: /a/b-c and /a/b/c do.
func (r *relinker) configShared() bool {
	for _, p := range knownRepos(r.req.ReposState) {
		if config.EncodeRepoKey(p) == config.EncodeRepoKey(r.mv.OldMain) && !model.SamePath(p, r.mv.OldMain) && !model.SamePath(p, r.mv.NewMain) && pathExists(p) {
			return true
		}
	}
	return false
}

// knownRepos is every repository path gg has on this machine.
func knownRepos(reposState string) []string {
	seen := map[model.CheckoutKey]string{}
	add := func(p string) {
		if p != "" {
			seen[model.KeyOf(p)] = p
		}
	}
	if reposState != "" {
		for _, e := range repos.Load(reposState) {
			add(e.Path)
		}
		for _, w := range workspace.Load(filepath.Join(filepath.Dir(reposState), "workspaces.toml")) {
			for _, p := range w.Repos {
				add(p)
			}
		}
	}
	if rs, err := repoid.Load(RepoIDsPath()); err == nil {
		for _, rec := range rs {
			add(rec.Path)
		}
	}
	return slices.Sorted(maps.Values(seen))
}

// sessionDocsFolder is steer.DocsInbox.
const sessionDocsFolder = "docs"

// documents moves each worktree's session documents. They lie in a folder
// named after the worktree, inside one named after the repository; one that
// is at the new path already stands.
func (r *relinker) documents() {
	r.progress("documents")
	shared := r.configShared()
	back := repoid.Move{OldMain: r.mv.NewMain, NewMain: r.mv.OldMain, OldCommon: r.mv.NewCommon, NewCommon: r.mv.OldCommon}
	for _, now := range r.wts {
		was := now
		if p, ok := back.Path(now); ok {
			was = p
		}
		from := filepath.Join(config.SessionSteerDir(r.mv.OldCommon, was), sessionDocsFolder)
		to := filepath.Join(config.SessionSteerDir(r.mv.NewCommon, now), sessionDocsFolder)
		files, err := os.ReadDir(from)
		if err != nil || from == to {
			continue
		}
		if shared { // nothing in a document says which of the two it is about
			if len(files) > 0 {
				r.rep.Left = append(r.rep.Left, RelinkLeft{What: "documents", Path: from, Reason: RelinkDocsShared})
			}
			continue
		}
		if err := os.MkdirAll(to, 0o755); err != nil {
			r.fail("documents", from, err)
			continue
		}
		for _, f := range files {
			dst := filepath.Join(to, f.Name())
			if pathExists(dst) {
				continue
			}
			if err := filelock.Rename(filepath.Join(from, f.Name()), dst); err != nil {
				r.fail("documents", from, err)
				break
			}
			r.rep.Counts["documents"]++
		}
		_ = os.Remove(from)
	}
}

func (r *relinker) histories() {
	r.progress("agents")
	if st := sessionLogStore(); st != nil {
		tied := func(agent string) bool { return exttool.CanResume(agent) && !exttool.ResumesElsewhere(agent) }
		n, err := st.MoveRepo(r.mv.Path, r.name, tied)
		if n > 0 {
			r.rep.Counts["agents"] = n
		}
		if err != nil {
			r.fail("agents", sessionLogRoot(os.Getenv), err)
		}
	}
	if root := stateBaseDir("tasks"); root != "" {
		n, err := taskhist.NewFileStore(root).MoveRepo(r.mv.Path, filepath.Base(r.mv.OldMain), filepath.Base(r.mv.NewMain))
		if n > 0 {
			r.rep.Counts["tasks"] = n
		}
		if err != nil {
			r.fail("tasks", root, err)
		}
	}
}

func (r *relinker) lists() {
	r.progress("lists")
	if p := r.beside("workspaces.toml"); p != "" {
		if err := workspace.MoveRepo(p, r.mv.Path); err != nil {
			r.fail("workspaces", p, err)
		}
	}
	if p := r.req.ReposState; p != "" {
		if err := repos.MoveRepo(p, r.mv.Path); err != nil {
			r.fail("recent", p, err)
		}
	}
}

// worktrees has git rebind the linked worktrees: theirs and the repository's
// links to each other are absolute paths. One whose folder is gone was gone
// before.
func (r *relinker) worktrees(ctx context.Context) {
	r.progress("worktrees")
	svc := Open(r.mv.NewMain)
	for _, p := range r.wts {
		if model.SamePath(p, r.mv.NewMain) || !pathExists(p) {
			continue
		}
		if _, err := svc.Execute(ctx, engine.RepairWorktree{Path: p}, nil, nil); err != nil {
			r.rep.Left = append(r.rep.Left, RelinkLeft{What: "worktree", Path: p, Reason: RelinkWorktreeRepair, Detail: err.Error()})
		}
	}
}
