package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/exttool"
	"github.com/homeend/gigagit/internal/termprocs"
)

// The history of agent sessions (alt+r; spec 2026-12-23-agent-session-
// history): what Start agent launches is recorded here. Nothing in this file
// may fail a start — a history that cannot be written is skipped.

func sessionLogStore() *agenthist.FileStore {
	root := sessionLogRoot(os.Getenv)
	if root == "" {
		return nil
	}
	return agenthist.NewFileStore(root)
}

// AddsHook reports a command gg adds its hook to when it is started with
// Start agent; an approval says so.
func AddsHook(tc config.ToolCommand) bool { return exttool.AddsHook(ToolAgentID(tc)) }

// launchLog is one recorded launch on its way: made before the program
// starts, so a hook that fires at once finds it.
type launchLog struct {
	store  *agenthist.FileStore
	launch agenthist.Launch
	follow bool                    // no hook, but gg finds the conversation itself (codex, pi)
	was    *agenthist.Conversation // a resume: the row before it
}

// beginLaunch records the launch of tc in worktree dir; nil = not recorded.
// The switch is read here, from the files: it counts from the next start on,
// whichever window or gg turned it. A resume is always written down, or a
// second agent could open the same conversation.
func (s *Service) beginLaunch(ctx context.Context, tc config.ToolCommand, dir string, rec SpawnRecord) *launchLog {
	store := sessionLogStore()
	if store == nil || rec.resume == nil && s.sessionHistoryOff(ctx) {
		return nil
	}
	agent := ToolAgentID(tc)
	l := &launchLog{store: store, launch: agenthist.Launch{
		ID: newLaunchID(), Agent: agent, Label: tc.Name, Name: rec.Name, Command: tc.Command,
		Yolo: exttool.HasYolo(agent, tc.Command), Place: s.sessionPlaceOf(ctx, dir), Started: clock.Now(),
	}}
	if p := rec.resume; p != nil {
		l.launch.Agent, l.launch.Conv, l.launch.Command, l.launch.Yolo = p.agent, p.conv, p.Approve, p.yolo
	}
	return l
}

// amend is the command line and environment the program starts with: the
// agent's hook added where gg knows how, else the line as it is and the
// launch itself as the row. ok=false: the launch could not be stored, the
// program starts without it. An error refuses the start: the conversation to
// resume is open in another session, or gg cannot make sure that it is not.
func (l *launchLog) amend(line string) (out string, env []string, ok bool, err error) {
	out, hooked := instrumentLaunch(l.launch.Agent, line)
	env = []string{LaunchIDEnv + "=" + l.launch.ID}
	if l.launch.Agent == "pi" { // it says itself which conversation it holds
		l.follow, l.launch.Typed, l.launch.OwnPlace = true, true, true
	}
	if l.launch.Conv != "" {
		was, err := l.store.ClaimResume(l.launch, launchAlive)
		l.was = was
		switch {
		case errors.Is(err, agenthist.ErrRunning):
			return "", nil, false, ErrSessionRunning
		case errors.Is(err, agenthist.ErrNoRow):
			return "", nil, false, errors.New("that session is no longer in the list")
		case err != nil:
			return "", nil, false, fmt.Errorf("the session history cannot be written, try again: %w", err)
		}
		return out, env, true, nil
	}
	switch {
	case hooked, l.follow:
	case l.launch.Agent == "codex" && !slices.ContainsFunc(strings.Fields(line), func(f string) bool {
		return slices.Contains([]string{"resume", "fork", "exec", "e", "review"}, f)
	}):
		l.follow, l.launch.Typed = true, true // found as a typed one's is
	default:
		l.launch.NoResume = agenthist.NoResumeAgent
	}
	if l.store.PutLaunch(l.launch) != nil {
		return line, nil, false, nil
	}
	return out, env, true, nil
}

// started binds the launch to its session; a failed start is forgotten.
func (l *launchLog) started(sess *AgentSession, err error) {
	if err != nil {
		_ = l.store.DropLaunches(func(o agenthist.Launch) bool { return o.ID == l.launch.ID })
		_ = l.store.Forget("launch/" + l.launch.ID)
		l.undo()
		return
	}
	l.launch.Session = FullSessionID(sess.Info().ID)
	_ = l.store.PutLaunch(l.launch)
	titles.bind(sess.Info().ID, l.launch.ID)
	begun := time.Now()
	followSession(func() {
		if launches, _, err := l.store.Load(); err == nil {
			sweepLaunches(l.store, launches, readLive(SessionRegistryDir()))
		}
		if l.follow {
			l.followOwn(sess)
		}
		<-sess.Done()
		// The shell starts even when the agent does not: a quick failure is
		// a program that never came up. One gg ended, or a signal (-1), was
		// running.
		if i := sess.Info(); i.ExitCode > 0 && !i.Killed && time.Since(begun) < resumeFailed {
			l.undo()
		}
		_ = l.store.DropLaunches(func(o agenthist.Launch) bool { return o.ID == l.launch.ID })
	})
}

// resumeFailed: how soon a resumed agent that ends with an error counts as
// one that did not start. A conversation used meanwhile is never put back.
const resumeFailed = 10 * time.Second

// undo gives a resumed conversation its row back.
func (l *launchLog) undo() {
	if l.was != nil {
		_ = l.store.UndoResume(l.launch.ID, *l.was)
	}
}

// sweepLaunches drops the launches whose session is gone and returns the
// others: a gg that was killed leaves its own behind.
func sweepLaunches(store *agenthist.FileStore, launches []agenthist.Launch, lv liveView) []agenthist.Launch {
	dead := map[string]bool{}
	live := launches[:0:0]
	for _, l := range launches {
		if launchAliveIn(l, lv) {
			live = append(live, l)
		} else {
			dead[l.ID] = true
		}
	}
	if len(dead) > 0 {
		_ = store.DropLaunches(func(l agenthist.Launch) bool { return dead[l.ID] })
	}
	return live
}

// followOwn finds the conversation of an agent that has no hook of gg's: a
// Codex with the user's own notify by its folder and start time (gg started
// it, so it knows both), a Pi by its reports.
func (l *launchLog) followOwn(sess *AgentSession) {
	p := termprocs.Proc{PID: sess.PID(), Args: []string{l.launch.Agent}, Cwd: l.launch.Worktree, Started: l.launch.Started, Foreground: true}
	w := &typedWatch{store: l.store, homes: currentAgentHomes(), own: &l.launch, alive: launchAlive, resume: resumeOf(sess), place: placeOf,
		list: func() ([]termprocs.Proc, error) { return []termprocs.Proc{p}, nil }}
	w.follow(sess)
}

// followers counts the goroutines that write the history when a session ends,
// and those that still hold it after a kill.
var followers atomic.Int32

func followSession(f func()) {
	followers.Add(1)
	go func() {
		defer followers.Add(-1)
		f()
	}()
}

var (
	// killHoldWait bounds how long a kill waits for the history: a kill may
	// come from a UI thread, and a hook writes for a few milliseconds.
	killHoldWait = 500 * time.Millisecond
	// killSettle: how long gg keeps the history after a kill. A signalled
	// process runs on for a moment, long enough to take a lock just let go.
	killSettle = 100 * time.Millisecond
)

// logHold is gg's own hold on the history, shared by kills that overlap.
var logHold struct {
	mu      sync.Mutex
	kills   int
	missed  bool // the last try was in vain: the next one does not wait
	release func()
}

// holdSessionLog runs around every kill of a session: the kill takes the
// agent's hooks along, and one caught while it writes would leave the history
// locked. No hook writes while gg holds the lock itself. A lock that cannot be
// had never stops a kill; done returns at once, the lock goes later.
func holdSessionLog() (done func()) {
	store := sessionLogStore()
	if store == nil {
		return func() {}
	}
	h := &logHold
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.kills == 0 {
		wait := killHoldWait
		if h.missed {
			wait = 0
		}
		release, ok := store.Hold(wait)
		if h.missed = !ok; !ok {
			return func() {}
		}
		h.release = release
	}
	h.kills++
	return func() {
		followSession(func() { // counted: quitting waits for it
			time.Sleep(killSettle)
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.kills--; h.kills == 0 {
				h.release()
			}
		})
	}
}

// EndSessions ends every session and waits until their ends are written down.
// gg quits through it: a process gone in the middle of a write leaves the
// history locked for the next one.
func EndSessions(ctx context.Context) {
	Sessions().KillAll(ctx)
	waitSessionLogs()
}

// waitSessionLogs waits, briefly, until ended sessions are written down.
func waitSessionLogs() {
	for i := 0; i < 600 && followers.Load() > 0; i++ {
		time.Sleep(5 * time.Millisecond)
	}
}

// launchGrace: how long a launch counts as alive before its session is known
// — a start in progress, or another gg that has not published it yet.
const launchGrace = 15 * time.Second

// launchAlive reports a launch whose session still runs, here or in another
// gg on this machine.
func launchAlive(l agenthist.Launch) bool { return launchAliveIn(l, readLive(SessionRegistryDir())) }

func launchAliveIn(l agenthist.Launch, lv liveView) bool {
	if l.Session != "" && !sessionDead(l.Session, lv) {
		return true
	}
	return localID(l.Session) == "" && clock.Now().Sub(l.Started) < launchGrace
}

func newLaunchID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// sessionPlaceOf names a worktree as the history groups it.
func (s *Service) sessionPlaceOf(ctx context.Context, dir string) agenthist.Place {
	p := agenthist.Place{RepoPath: dir, RepoName: s.sessionRepo(ctx, dir), Worktree: dir}
	if main, err := s.RepoMainPath(ctx); err == nil && main != "" {
		p.RepoPath = main
	}
	// The checkout's own files say its branch; the list, which looks into every
	// worktree, only when they do not.
	if w := WorktreeAt(dir); w.Branch != "" || w.Detached {
		p.Branch = w.HeldBranch()
	} else if wts, err := s.Worktrees(ctx); err == nil {
		for _, w := range wts {
			if SameCheckout(w.Path, dir) {
				p.Branch = w.HeldBranch()
			}
		}
	}
	return p
}

// instrumentLaunch adds the agent's hook to a resolved line and writes the
// hook files it reads. The directory is per gg binary: two of them (an
// installed one, a worktree build) must not rewrite each other's files.
func instrumentLaunch(agent, line string) (string, bool) {
	exe, err := os.Executable()
	base := stateBaseDir("session-hooks")
	if err != nil || base == "" || !filepath.IsAbs(exe) {
		return line, false
	}
	if agent == "codex" && codexNotifies(codexHomeDir(os.Getenv)) {
		return line, false // one notify only, and it is the user's
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(exe))
	dir := filepath.Join(base, strconv.FormatUint(uint64(h.Sum32()), 16))
	out, files, ok := exttool.Instrument(agent, line, exttool.HookSpec{Exe: exe, Dir: dir, Short: shortPath(exe)})
	if !ok {
		return line, false
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if old, err := os.ReadFile(path); err == nil && string(old) == body {
			continue
		}
		if os.MkdirAll(dir, 0o755) != nil || os.WriteFile(path, []byte(body), 0o600) != nil {
			return line, false
		}
	}
	return out, true
}

// codexNotifies reports a Codex config that sets notify itself; a file gg
// cannot read counts, so nothing of the user's is ever replaced.
func codexNotifies(home string) bool {
	data, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return !os.IsNotExist(err)
	}
	var c map[string]any
	if toml.Unmarshal(data, &c) != nil {
		return true
	}
	_, set := c["notify"]
	return set
}

var claudeTitleRe = regexp.MustCompile(`^(?:✳|[◐◑◒◓⠀-⣿]) (.+)$`)

// codexTitleState is what Codex puts before the name while it works (a
// spinner frame) or waits for the user.
var codexTitleState = regexp.MustCompile(`^(?:[⠀-⣿] |\[ . \] Action Required \| )`)

// agentTitle is the conversation's name in an agent's window title, "" when
// the title says something else (the program's own name, a shell's folder).
// reports: the agent reports its state itself. Claude then leaves the state
// glyph out of its title, and the bare title is the name.
func agentTitle(agent, raw string, reports bool) string {
	switch agent {
	case "claude":
		name := ""
		if m := claudeTitleRe.FindStringSubmatch(raw); m != nil {
			name = m[1]
		} else if reports {
			name = strings.TrimSpace(raw)
		}
		if name != "Claude Code" {
			return name
		}
	case "junie":
		if raw = strings.TrimSpace(raw); raw != "Junie" {
			return raw
		}
	case "codex": // "<name> | <folder>"; the folder alone before it has a name
		raw = codexTitleState.ReplaceAllString(raw, "")
		if i := strings.LastIndex(raw, " | "); i > 0 {
			return raw[:i]
		}
	}
	return ""
}

// titles keeps the conversations' names up to date from the window titles
// the state watcher reads. Writing waits on a file lock, so one goroutine
// does it, never the watcher itself.
var titles titleLog

type titleLog struct {
	mu      sync.Mutex
	launch  map[SessionID]string // sessions the history follows
	last    map[SessionID]string
	pending map[SessionID]string
	running bool
}

func (t *titleLog) bind(id SessionID, launch string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.launch == nil {
		t.launch, t.last, t.pending = map[SessionID]string{}, map[SessionID]string{}, map[SessionID]string{}
	}
	t.launch[id] = launch
	delete(t.last, id)
}

// see takes a session's window title.
func (t *titleLog) see(id SessionID, agent, raw string, reports bool) {
	title := agentTitle(agent, raw, reports)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.launch[id] == "" || t.last[id] == title {
		return
	}
	t.last[id] = title // "" too: after /clear the same title may come back
	if title == "" {
		return
	}
	t.pending[id] = title
	if !t.running {
		t.running = true
		go t.drain()
	}
}

func (t *titleLog) drain() {
	for {
		t.mu.Lock()
		todo := map[string]string{}
		for id, title := range t.pending {
			todo[t.launch[id]] = title
		}
		clear(t.pending)
		t.running = len(todo) > 0
		t.mu.Unlock()
		if len(todo) == 0 {
			return
		}
		if store := sessionLogStore(); store != nil {
			for launch, title := range todo {
				_ = store.Apply(launch, agenthist.Event{Title: title, At: clock.Now()})
			}
		}
	}
}

// SessionRun says whether a listed session runs.
type SessionRun int

const (
	SessionNotRunning SessionRun = iota
	SessionHere                  // in this gg
	SessionElsewhere             // in another gg on this machine
)

// SessionLogRow is one conversation of the history.
type SessionLogRow struct {
	Key, Agent, Title, Label, Name, NoResume string // NoResume: why it cannot be resumed ("" = it can)
	Yolo, Typed                              bool
	Repo, RepoPath, Worktree, Branch         string
	LastUsed                                 time.Time
	Run                                      SessionRun
	Live                                     SessionID // the console or terminal it runs in, SessionHere only

	conv agenthist.Conversation // for PlanResume
}

// The reasons a SessionLogRow gives in NoResume.
const (
	NoResumeAgent     = agenthist.NoResumeAgent
	NoResumeAmbiguous = agenthist.NoResumeAmbiguous
)

// SessionLog reads every recorded conversation, last used first, and which
// of them run now.
func SessionLog(ctx context.Context) ([]SessionLogRow, error) { return SessionLogIn(ctx, "") }

// sessionLogStoreIn is the store in dir, "" = the machine's own. Only a
// headless test run names a directory.
func sessionLogStoreIn(dir string) *agenthist.FileStore {
	if dir == "" {
		return sessionLogStore()
	}
	return agenthist.NewFileStore(dir)
}

// SessionLogIn is SessionLog over the store in dir ("" = the machine's own).
func SessionLogIn(ctx context.Context, dir string) ([]SessionLogRow, error) {
	store := sessionLogStoreIn(dir)
	if store == nil {
		return nil, nil
	}
	launches, convs, err := store.Load()
	if err != nil {
		return nil, err
	}
	running := map[string]agenthist.Launch{}
	for _, l := range sweepLaunches(store, launches, readLive(SessionRegistryDir())) {
		switch {
		case l.NoResume != "":
			running["launch/"+l.ID] = l
		case l.Conv != "":
			running[l.Agent+"/"+l.Conv] = l
		}
	}
	rows := make([]SessionLogRow, 0, len(convs))
	for _, c := range convs {
		r := SessionLogRow{
			Key: c.Key(), Agent: c.Agent, Title: c.Title, Label: c.Label, Name: c.Name, NoResume: c.NoResume,
			Yolo: c.Yolo, Typed: c.Typed, Repo: c.RepoName, RepoPath: c.RepoPath, Worktree: c.Worktree, Branch: c.Branch, LastUsed: c.LastUsed,
			conv: c,
		}
		if l, ok := running[r.Key]; ok {
			r.Run = SessionElsewhere
			if id := localID(l.Session); id != "" {
				r.Run, r.Live = SessionHere, id
			}
		}
		rows = append(rows, r)
	}
	return rows, ctx.Err()
}

// ForgetSession takes a conversation off the list; the agent keeps it.
func ForgetSession(key string) error { return ForgetSessionIn("", key) }

// ForgetSessionIn is ForgetSession over the store in dir ("" = the machine's own).
func ForgetSessionIn(dir, key string) error {
	store := sessionLogStoreIn(dir)
	if store == nil {
		return nil
	}
	return store.Forget(key)
}
