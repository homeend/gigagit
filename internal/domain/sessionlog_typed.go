package domain

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/exttool"
	"github.com/homeend/gigagit/internal/progresume"
	"github.com/homeend/gigagit/internal/termprocs"
)

// Agents typed into a gg terminal. gg did not write their command line, so
// it reads what each agent publishes about its running program: Claude and
// Junie a file per process, Codex the first line of its session files. Pi
// tells the terminal (sessionlog_pi.go).

// typedPoll is how often a terminal is looked at.
var typedPoll = 2 * time.Second

// agentHomes is where the agents keep their own files.
type agentHomes struct{ claude, junie, codex, pi string }

func currentAgentHomes() agentHomes {
	home, _ := os.UserHomeDir()
	h := agentHomes{claude: filepath.Join(home, ".claude"), junie: filepath.Join(home, ".junie"), codex: codexHomeDir(os.Getenv), pi: filepath.Join(home, ".pi", "agent")}
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		h.claude = d
	}
	return h
}

// progAgent names the agent a program is (only those whose conversation gg
// can learn: for the others it cannot tell a conversation from `kimi login`).
// script: an interpreter runs the agent's launcher.
func progAgent(args []string) (agent string, script bool) {
	if len(args) == 0 {
		return "", false
	}
	base := func(p string) string { return strings.TrimSuffix(filepath.Base(p), ".js") }
	id := func(name string) string {
		for _, tl := range exttool.Builtins() {
			if exttool.CanResume(tl.ID) && slices.Contains(tl.Bins, name) {
				return tl.ID
			}
		}
		return ""
	}
	if a := id(base(args[0])); a != "" {
		return a, false
	}
	switch base(args[0]) {
	case "sh", "bash", "dash", "zsh", "node", "bun":
		if len(args) > 1 {
			return id(base(args[1])), true
		}
	}
	return "", false
}

// typedAgent is the agent the user has on a terminal's screen.
func typedAgent(ps []termprocs.Proc) (string, termprocs.Proc, bool) {
	byPID := map[int]termprocs.Proc{}
	for _, p := range ps {
		byPID[p.PID] = p
	}
	for _, p := range ps {
		agent, script := progAgent(p.Args)
		if agent == "" || !p.Foreground || startedByProgram(byPID, p) {
			continue
		}
		if script { // Junie's launcher: the program is its child
			for _, c := range ps {
				if a, s := progAgent(c.Args); c.PPID == p.PID && a == agent && !s {
					return agent, c, true
				}
			}
		}
		return agent, p, true
	}
	return "", termprocs.Proc{}, false
}

// startedByProgram: gg or another agent started this one, not the user.
func startedByProgram(byPID map[int]termprocs.Proc, p termprocs.Proc) bool {
	for n := 0; n < len(byPID); n++ {
		up, ok := byPID[p.PPID]
		if !ok {
			return false
		}
		if a, _ := progAgent(up.Args); a != "" || (len(up.Args) > 0 && filepath.Base(up.Args[0]) == "gg") {
			return true
		}
		p = up
	}
	return false
}

// typedState is what an agent's own files say about its program now. Used is
// the last prompt, zero before the first one.
type typedState struct {
	Conv, Title string
	Used        time.Time
	OneShot     bool            // answers once and exits: not a session
	Place       agenthist.Place // where the agent says Conv belongs; zero = it does not say
	Sub         string          // … and the folder in it
	Left        bool            // Conv is not on the screen any more
}

func flagSet(args []string, names ...string) bool {
	return slices.ContainsFunc(args[min(1, len(args)):], func(a string) bool {
		name, _, _ := strings.Cut(a, "=")
		return slices.Contains(names, name)
	})
}

func millis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

// sameProgram: a process file written by this program, not by an earlier one
// whose process id came round again.
func sameProgram(startedAt int64, p termprocs.Proc) bool {
	return startedAt == 0 || !millis(startedAt).Before(p.Started.Add(-5*time.Second))
}

// readTyped reads a claude or junie program's state (a codex one only as far
// as its arguments tell: see codexState). ok=false = nothing is known yet.
func readTyped(agent string, h agentHomes, p termprocs.Proc) (typedState, bool) {
	oneShot := typedState{OneShot: true}
	switch agent {
	case "claude":
		if flagSet(p.Args, "-p", "--print") {
			return oneShot, true
		}
		var f struct {
			SessionID  string `json:"sessionId"`
			Entrypoint string `json:"entrypoint"`
			Name       string `json:"name"`
			StartedAt  int64  `json:"startedAt"`
			PromptedAt int64  `json:"promptedAt"`
		}
		data, err := os.ReadFile(filepath.Join(h.claude, "sessions", strconv.Itoa(p.PID)+".json"))
		if err != nil || json.Unmarshal(data, &f) != nil || !agenthist.ValidConvID(f.SessionID) || !sameProgram(f.StartedAt, p) {
			return typedState{}, false
		}
		if f.Entrypoint != "" && f.Entrypoint != "cli" {
			return oneShot, true
		}
		st := typedState{Conv: f.SessionID, Used: millis(f.PromptedAt)}
		if f.PromptedAt != 0 {
			st.Title = f.Name // before the first prompt it is the cleared conversation's
		}
		return st, true
	case "junie":
		if flagSet(p.Args, "--task") {
			return oneShot, true
		}
		files, _ := filepath.Glob(filepath.Join(h.junie, "processes", strconv.Itoa(p.PID)+"-*.json"))
		for _, name := range files {
			var f struct {
				SessionID string `json:"sessionId"`
				StartedAt int64  `json:"startedAt"`
			}
			data, err := os.ReadFile(name)
			if err != nil || json.Unmarshal(data, &f) != nil || !agenthist.ValidConvID(f.SessionID) || !sameProgram(f.StartedAt, p) {
				continue
			}
			st := typedState{Conv: f.SessionID}
			if m := lastJSONObject(filepath.Join(h.junie, "sessions", "index.jsonl"), "sessionId", f.SessionID); m != nil {
				st.Title, _ = m["taskName"].(string)
				ms, _ := m["lastPromptAt"].(float64)
				st.Used = millis(int64(ms))
			}
			return st, true
		}
	case "codex":
		for _, a := range p.Args[min(1, len(p.Args)):] {
			if a == "exec" || a == "e" || a == "review" {
				return oneShot, true
			}
			if !strings.HasPrefix(a, "-") {
				break
			}
		}
	}
	return typedState{}, false
}

// codexThreads are the user's conversations started in p's folder since p
// started: id → session file.
func codexThreads(home string, p termprocs.Proc) map[string]string {
	out := map[string]string{}
	for _, day := range []time.Time{p.Started, p.Started.AddDate(0, 0, 1)} {
		files, _ := filepath.Glob(filepath.Join(home, "sessions", filepath.FromSlash(day.Local().Format("2006/01/02")), "rollout-*.jsonl"))
		for _, name := range files {
			m, ok := readCodexMeta(name)
			if ok && !m.subagent() && m.Originator == "codex-tui" && agenthist.ValidConvID(m.ID) &&
				SameCheckout(m.Cwd, p.Cwd) && !m.Timestamp.Before(p.Started.Add(-2*time.Second)) {
				out[m.ID] = name
			}
		}
	}
	return out
}

// typedPlace is where a program runs: the worktree around its folder;
// ok=false outside a repository.
func typedPlace(ctx context.Context, cwd string) (agenthist.Place, bool) {
	if cwd == "" {
		return agenthist.Place{}, false
	}
	svc := Open(cwd)
	wts, err := svc.Worktrees(ctx)
	if err != nil {
		return agenthist.Place{}, false
	}
	best, at := "", CheckoutKey(cwd)+"/"
	for _, w := range wts {
		if !w.Bare && strings.HasPrefix(at, CheckoutKey(w.Path)+"/") && len(w.Path) > len(best) {
			best = w.Path
		}
	}
	if best == "" {
		return agenthist.Place{}, false
	}
	return svc.sessionPlaceOf(ctx, best), true
}

func placeOf(cwd string) (agenthist.Place, bool) { return typedPlace(context.Background(), cwd) }

// typedWatch follows the agents typed into one terminal.
type typedWatch struct {
	store   *agenthist.FileStore
	homes   agentHomes
	session string // the terminal's full session id
	list    func() ([]termprocs.Proc, error)
	place   func(cwd string) (agenthist.Place, bool)
	alive   func(agenthist.Launch) bool
	resume  func() (last, gone progresume.Command) // the resume reports of the session's programs
	run     *typedRun
	own     *agenthist.Launch // a session gg started itself: its launch, stored already
}

// typedRun is one agent program.
type typedRun struct {
	prog   termprocs.Proc
	agent  string
	launch agenthist.Launch
	ignore bool // not a session, or nowhere to list it
	last   typedState
	file   string // codex: the session file of the id it was given
	pi     piFile
}

// step looks once; false = this system cannot tell.
func (w *typedWatch) step() bool {
	ps, err := w.list()
	if errors.Is(err, termprocs.ErrUnsupported) {
		return false
	}
	if w.run != nil && !slices.ContainsFunc(ps, func(p termprocs.Proc) bool {
		return p.PID == w.run.prog.PID && p.Started.Equal(w.run.prog.Started)
	}) {
		w.end()
	}
	if agent, p, ok := typedAgent(ps); ok && (w.run == nil || w.run.prog.PID != p.PID) {
		w.end()
		w.begin(agent, p)
	}
	if w.run != nil && !w.run.ignore {
		w.read()
	}
	return true
}

func (w *typedWatch) end() {
	if w.run != nil && w.run.agent == "pi" && !w.run.ignore {
		w.read() // what it wrote since the last look
	}
	if w.run != nil && w.run.launch.ID != "" {
		_ = w.store.DropLaunches(func(l agenthist.Launch) bool { return l.ID == w.run.launch.ID })
	}
	w.run = nil
}

func (w *typedWatch) begin(agent string, p termprocs.Proc) {
	w.run = &typedRun{prog: p, agent: agent}
	if w.own != nil {
		w.run.launch = *w.own
		return
	}
	place, ok := w.place(p.Cwd)
	if st, known := readTyped(agent, w.homes, p); !ok || (known && st.OneShot) {
		w.run.ignore = true
		return
	}
	label := agent
	for _, tl := range exttool.Builtins() {
		if tl.ID == agent {
			label = tl.Label
		}
	}
	w.run.launch = agenthist.Launch{ID: newLaunchID(), Session: w.session, Agent: agent, Label: label,
		Yolo: exttool.HasYoloArgs(agent, p.Args), Typed: true, OwnPlace: agent == "pi", Place: place, Started: p.Started}
	_ = w.store.PutLaunch(w.run.launch)
}

func (w *typedWatch) read() {
	r := w.run
	st, ok := readTyped(r.agent, w.homes, r.prog)
	if r.agent == "codex" && !ok {
		st, ok = w.codexState()
	}
	if r.agent == "pi" {
		st, ok = w.piState()
	}
	switch {
	case !ok || st == r.last:
		return
	case st.OneShot:
		w.end()
		w.run = &typedRun{prog: r.prog, agent: r.agent, ignore: true}
		return
	}
	err := w.store.Apply(r.launch.ID, agenthist.Event{Conv: st.Conv, Title: st.Title, Used: !st.Used.IsZero(), At: st.Used, Place: st.Place, Sub: st.Sub, Left: st.Left})
	switch {
	case err == nil:
		r.last = st
	case errors.Is(err, agenthist.ErrNoLaunch): // another gg took this one for dead
		_ = w.store.PutLaunch(r.launch)
	}
}

// codexState finds which conversation a codex program holds. Codex does not
// say, so gg takes the one its folder and start time leave — and says
// "ambiguous" rather than guess between two.
func (w *typedWatch) codexState() (typedState, bool) {
	r := w.run
	if r.launch.NoResume != "" {
		return typedState{}, false
	}
	if r.last.Conv == "" {
		if i := slices.Index(r.prog.Args, "resume"); i > 0 {
			for _, a := range r.prog.Args[i+1:] {
				if agenthist.ValidConvID(a) && codexUserThread(w.homes.codex, a) {
					return typedState{Conv: a, Title: codexTitle(w.homes.codex, a), Used: r.prog.Started}, true
				}
			}
			return typedState{}, false // picked from codex's own list
		}
		found := codexThreads(w.homes.codex, r.prog)
		if len(found) == 0 {
			return typedState{}, false
		}
		launches, _, err := w.store.Load()
		if err != nil {
			return typedState{}, false
		}
		rival := false
		for _, l := range launches {
			if l.ID == r.launch.ID || l.Agent != "codex" || !w.alive(l) {
				continue
			}
			if l.Conv != "" {
				delete(found, l.Conv)
			} else if SameCheckout(l.Worktree, r.launch.Worktree) {
				if !l.Typed && l.NoResume == "" {
					return typedState{}, false // its hook will name it: wait
				}
				rival = true
			}
		}
		if len(found) == 0 {
			return typedState{}, false
		}
		if rival || len(found) > 1 {
			r.launch.NoResume = agenthist.NoResumeAmbiguous
			_ = w.store.PutLaunch(r.launch)
			return typedState{}, false
		}
		for id, file := range found {
			r.file = file
			return typedState{Conv: id, Title: codexTitle(w.homes.codex, id), Used: fileTime(file)}, true
		}
	}
	st := r.last
	st.Title = codexTitle(w.homes.codex, st.Conv)
	if t := fileTime(r.file); t.After(st.Used) {
		st.Used = t
	}
	return st, true
}

func fileTime(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// watchTyped follows a terminal until it ends.
func (s *Service) watchTyped(sess *AgentSession) {
	store := sessionLogStore()
	if store == nil || s.sessionHistoryOff(context.Background()) {
		return
	}
	w := &typedWatch{store: store, homes: currentAgentHomes(), session: FullSessionID(sess.Info().ID),
		list:  func() ([]termprocs.Proc, error) { return termprocs.List(sess.PID()) },
		place: placeOf,
		alive: launchAlive, resume: resumeOf(sess),
	}
	w.follow(sess)
}

// follow looks at the session until it ends.
func (w *typedWatch) follow(sess *AgentSession) {
	defer w.end()
	tick := time.NewTicker(typedPoll)
	defer tick.Stop()
	for {
		select {
		case <-sess.Done():
			return
		case <-tick.C:
			if !w.step() {
				return
			}
		}
	}
}

// sessionHistoryOff reads the switch from the config files. A file gg cannot
// read counts as off: the user may have said so in it, and a session without
// a history starts all the same.
func (s *Service) sessionHistoryOff(ctx context.Context) bool {
	repo := ""
	if main := s.mainPath(ctx); main != "" {
		repo = config.ActiveRepoConfigPath(filepath.Join(main, ".gg.toml"), config.PrivateRepoPath(main))
	}
	cfg, err := config.Load(config.DefaultGlobalPath(), repo)
	return err != nil || cfg.Console.DisableSessionHistory
}
