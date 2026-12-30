package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/clock"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/theme"
)

// StartOptions is what the start screen needs to know: the folder gg was
// started in (absolute) and the known-repositories file.
type StartOptions struct{ Dir, StatePath string }

// RunStart shows the start screen — gg started outside any repository — and
// returns the repository the user picked, or "" when they quit. It is a small
// program of its own: the main Model assumes a repository throughout, so it
// starts only once there is one (spec 2026-12-30-start-screen-design).
func RunStart(opts StartOptions) (string, error) {
	applyStartConfig()
	var final tea.Model
	err := autowrapOff(os.Stdout, func() error {
		var rerr error
		final, rerr = tea.NewProgram(newStartScreen(opts), tea.WithAltScreen()).Run()
		return rerr
	})
	if s, ok := final.(startScreen); ok && err == nil {
		return s.chosen, nil
	}
	return "", err
}

// applyStartConfig puts on the global config's theme and language.
func applyStartConfig() {
	cfg, err := config.Load(config.DefaultGlobalPath(), "")
	if err != nil {
		cfg = config.Defaults() // the main screen reports a broken config
	}
	th, _ := theme.Lookup(cfg.UI.Theme)
	th, _ = theme.Overlay(th, cfg.Themes[th.Name])
	setTheme(th)
	if err := i18n.SetLanguage(cfg.UI.Language, config.LangDir()); err != nil {
		_ = i18n.SetLanguage("", "")
	}
}

type startPage int

const (
	startMenu startPage = iota
	startRecent
	startPath
	startExplore
)

// startScreen is the start screen's model: a menu, and one page per choice.
type startScreen struct {
	opts    StartOptions
	w, h    int
	page    startPage
	menuSel int
	chosen  string // the picked repository's root; "" = none
	errText string // shown above the key hints of the current page
	// gen tags the running request; whatever replaces or abandons it raises
	// gen, so a late answer is dropped. busy = one is running.
	gen  int
	busy bool

	list   startList // the current list page's cursor and filter
	recent []repos.Entry
	input  textfield

	exPath   string // the folder on screen; "" = the Windows drives list
	exDirs   []startDir
	exHidden bool // list dot folders too
	// exAhead holds the keys typed while a folder loads: they are meant for
	// the folder that is coming, and are played to it.
	exAhead []tea.KeyMsg
}

func newStartScreen(opts StartOptions) startScreen {
	return startScreen{opts: opts, w: 80, h: 24}
}

func (s startScreen) Init() tea.Cmd { return nil }

// startList is the cursor and `/` filter of a list page. The filter works as
// the commit filter does: arrows move while typing, enter locks it.
type startList struct {
	sel    int
	query  string
	typing bool
}

// handleKey applies a movement or filter key to a list of n rows. It reports
// whether the key was used: enter and esc are not once no filter is in the way.
func (l *startList) handleKey(msg tea.KeyMsg, n int) bool {
	move := func(d int) { l.sel = max(0, min(l.sel+d, n-1)) }
	if filterMotion(msg, move, popupFilterPage) {
		return true
	}
	switch msg.Type {
	case tea.KeyHome:
		l.sel = 0
		return true
	case tea.KeyEnd:
		move(n)
		return true
	case tea.KeyEsc:
		if !l.typing && l.query == "" {
			return false
		}
		*l = startList{}
		return true
	}
	if !l.typing {
		switch msg.String() {
		case "/":
			l.typing = true
		case "j":
			move(1)
		case "k":
			move(-1)
		default:
			return false
		}
		return true
	}
	switch msg.Type {
	case tea.KeyEnter:
		l.typing = false
	case tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete:
		if r := []rune(l.query); len(r) > 0 {
			l.query, l.sel = string(r[:len(r)-1]), 0
		}
	case tea.KeySpace:
		l.query, l.sel = l.query+" ", 0
	case tea.KeyRunes:
		if !msg.Alt {
			l.query, l.sel = l.query+string(msg.Runes), 0
		}
	}
	return true // typing owns every other key
}

func (l startList) matches(texts ...string) bool {
	q := strings.ToLower(l.query)
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// errNoFolder: a typed or remembered path is no folder.
var errNoFolder = errors.New("no such folder")

// startResolvedMsg answers resolveCmd: top is the repository's root.
type startResolvedMsg struct {
	gen  int
	path string // as the user gave it, for the message
	top  string
	err  error
}

// request starts a new request, abandoning a running one.
func (s startScreen) request() startScreen {
	s.gen++
	s.busy, s.errText = true, ""
	return s
}

// resolveCmd finds the repository path is in. path may be relative to the
// folder gg was started in, or start with ~.
func (s startScreen) resolveCmd(path string) tea.Cmd {
	gen, dir := s.gen, expandHome(path)
	switch {
	case filepath.IsAbs(dir) || dir == "":
	case filepath.VolumeName(dir) != "" || os.IsPathSeparator(dir[0]):
		// Windows' half-absolute forms, `D:` and `\work`: they go by the
		// current drive or that drive's current folder, not by opts.Dir.
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	default:
		dir = filepath.Join(s.opts.Dir, dir)
	}
	return func() tea.Msg { return resolveStart(gen, path, dir) }
}

func resolveStart(gen int, path, dir string) startResolvedMsg {
	msg := startResolvedMsg{gen: gen, path: path}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		msg.err = errNoFolder
		return msg
	}
	msg.top, msg.err = domain.RepoRoot(context.Background(), dir)
	return msg
}

// startErrText words a failed resolve. Anything but the two plain cases is
// git's own message (unsafe ownership, a broken linked worktree).
func startErrText(path string, err error) string {
	switch {
	case errors.Is(err, errNoFolder):
		return i18n.T("no such folder: %s", path)
	case domain.OutsideRepository(err):
		return i18n.T("not a git repository: %s", path)
	}
	text := err.Error()
	if i := strings.Index(text, "): "); i >= 0 && strings.Contains(text[:i], "failed (exit") {
		text = text[i+len("): "):] // the runner's own prefix
	}
	return strings.TrimSpace(text)
}

func (s startScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.w, s.h = msg.Width, msg.Height
	case startResolvedMsg:
		if msg.gen != s.gen {
			return s, nil
		}
		s.busy, s.exAhead = false, nil
		if msg.err != nil {
			s.errText = startErrText(msg.path, msg.err)
			return s, nil
		}
		s.chosen = msg.top
		return s, tea.Quit
	case startRecentMsg:
		if msg.gen == s.gen {
			s.busy, s.recent = false, msg.entries
		}
	case startDirsMsg:
		return s.applyDirs(msg)
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return s, tea.Quit
		}
		switch s.page {
		case startMenu:
			return s.menuKey(msg)
		case startRecent:
			return s.recentKey(msg)
		case startPath:
			return s.pathKey(msg)
		case startExplore:
			return s.exploreKey(msg)
		}
	}
	return s, nil
}

// toMenu goes back, dropping whatever the page was waiting for.
func (s startScreen) toMenu() startScreen {
	s.gen++
	s.page, s.busy, s.errText, s.exAhead = startMenu, false, "", nil
	return s
}

func startMenuRows() []string {
	return []string{i18n.T("Open recent"), i18n.T("Open a path"), i18n.T("Explore folders"), i18n.T("Quit")}
}

func (s startScreen) menuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return s, tea.Quit
	case "enter":
	default:
		l := startList{sel: s.menuSel}
		if msg.String() != "/" && l.handleKey(msg, len(startMenuRows())) {
			s.menuSel = l.sel
		}
		return s, nil
	}
	s.list, s.errText = startList{}, ""
	switch s.menuSel {
	case 0:
		s.page, s.recent = startRecent, nil
		s = s.request()
		return s, s.recentCmd()
	case 1:
		s.page, s.input = startPath, newTextField("")
	case 2:
		s.page, s.exPath, s.exDirs = startExplore, s.opts.Dir, nil
		s = s.request()
		return s, s.listCmd(s.opts.Dir, "")
	default:
		return s, tea.Quit
	}
	return s, nil
}

// startRecentMsg answers recentCmd.
type startRecentMsg struct {
	gen     int
	entries []repos.Entry
}

// recentCmd reads the known repositories, without those whose folder is gone.
// One that does not answer in time (a dead network mount) stays in the list.
func (s startScreen) recentCmd() tea.Cmd {
	gen, statePath := s.gen, s.opts.StatePath
	return func() tea.Msg {
		all := repos.LoadAll(statePath)
		gone := probeStart(len(all), startProbeWait, func(i int) bool {
			_, err := os.Stat(all[i].Path)
			return err != nil
		})
		msg := startRecentMsg{gen: gen}
		for i, e := range all {
			if !gone[i] {
				msg.entries = append(msg.entries, e)
			}
		}
		return msg
	}
}

func (s startScreen) recentVisible() []repos.Entry {
	names := &repoPopup{entries: s.recent}
	var out []repos.Entry
	for _, e := range s.recent {
		if s.list.matches(names.name(e), e.Path) {
			out = append(out, e)
		}
	}
	return out
}

func (s startScreen) recentKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	vis := s.recentVisible()
	if s.list.handleKey(msg, len(vis)) {
		return s, nil
	}
	switch msg.Type {
	case tea.KeyEsc:
		return s.toMenu(), nil
	case tea.KeyEnter:
		if s.list.sel < len(vis) {
			s = s.request()
			return s, s.resolveCmd(vis[s.list.sel].Path)
		}
	}
	return s, nil
}

func (s startScreen) pathKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		return s.toMenu(), nil
	case tea.KeyEnter:
		raw := strings.TrimSpace(s.input.Value())
		if raw == "" {
			return s, nil
		}
		s = s.request()
		return s, s.resolveCmd(raw)
	}
	if s.input.HandleEditKey(msg) {
		s.gen++ // a check of the old text no longer counts
		s.busy, s.errText = false, ""
	}
	return s, nil
}

// startLine makes text fit one screen line: no control bytes, no line break.
func startLine(text string) string {
	return strings.ReplaceAll(sanitizeForDisplay(text), "\n", " ")
}

// The start windows' text sizes. A list window keeps its size whatever it
// lists, so walking from folder to folder does not make it jump.
const (
	startMenuW = 40
	startPageW = 110
	startListH = 16
)

// View draws the current page as a window in the middle of the screen, in the
// frame every gg popup has.
func (s startScreen) View() string {
	bg, fg := st().frame()
	frame := st().modalStyle
	tight := s.w < 50 || s.h < 18
	if tight {
		frame = frame.Padding(0, 1)
	}
	w := startPageW
	if s.page == startMenu {
		w = startMenuW
	}
	margin := 4
	if tight {
		margin = 0
	}
	w = max(1, min(w, s.w-frame.GetHorizontalFrameSize()-margin))
	h := s.h - frame.GetVerticalFrameSize()
	var title, empty string
	var rows, hints []string
	sel := s.list.sel
	switch s.page {
	case startMenu:
		title, rows, sel = i18n.T("Open a repository"), startMenuRows(), s.menuSel
		hints = []string{i18n.T("[enter] select"), i18n.T("[q] quit")}
	case startRecent:
		title, rows, empty = i18n.T("Open recent"), s.recentRows(w-2), i18n.T("No known repositories yet")
		hints = []string{i18n.T("[enter] open"), i18n.T("[/] filter"), i18n.T("[esc] back")}
	case startPath:
		title = i18n.T("Open a path")
		hints = []string{i18n.T("[enter] open"), i18n.T("[esc] back")}
	case startExplore:
		title, rows, empty = s.exploreTitle(w), s.exploreRows(w-2), i18n.T("No folders here")
		hints = []string{i18n.T("[enter] open"), i18n.T("[←] up"), i18n.T("[/] filter"), i18n.T("[.] hidden folders"), i18n.T("[esc] back")}
	}
	if s.list.typing || s.list.query != "" {
		cursor := ""
		if s.list.typing {
			cursor = "█"
		}
		filter := "  /" + startLine(s.list.query) + cursor
		title = truncate(title, max(0, w-lipgloss.Width(filter))) + filter
		empty = strings.TrimSpace(i18n.T("  (no match)"))
	}

	foot := wrapParts(hints, w, "  ")
	if keep := max(1, h-2); len(foot) > keep { // the last one is the way out
		foot = foot[len(foot)-keep:]
	}
	var status []string
	if s.busy {
		status = []string{i18n.T("loading…")}
	} else if s.errText != "" {
		status = wrapWords(startLine(s.errText), w)
		if room := max(1, h-2-len(foot)); len(status) > room {
			status = status[:room]
		}
		for i := range status {
			status[i] = st().errorText.Render(status[i])
		}
	}
	// Blank lines go first when the terminal is short.
	gap := []string{""}
	if h < len(foot)+len(status)+8 {
		gap = nil
	} else if len(status) == 0 && s.page != startMenu {
		status = []string{""} // its place is kept: a message moves nothing
	}
	if len(status) > 0 {
		status = append(status, gap...)
	}
	room := max(1, h-1-2*len(gap)-len(status)-len(foot))

	var body []string
	switch {
	case s.page == startPath:
		body = strings.Split(viewFieldWindow(i18n.T("path: "), s.input, true, w, room, new(int)), "\n")
	case len(rows) == 0 && !s.busy:
		body = []string{empty}
	case len(rows) > 0:
		wr := make([]winRow, len(rows))
		for i, r := range rows {
			wr[i] = winRow{text: "  " + r}
			if i == sel {
				wr[i] = winRow{text: "> " + r, style: st().selectedRow}
			}
		}
		body = renderWindow(wr, winOpts{w: w, h: min(room, len(rows), startListH), anchor: sel})
	}
	if s.page == startRecent || s.page == startExplore {
		for len(body) < min(room, startListH) {
			body = append(body, "")
		}
	}

	lines := append([]string{st().titleStyle.Render(truncate(title, w))}, gap...)
	lines = append(lines, body...)
	lines = append(lines, gap...)
	lines = append(lines, status...)
	lines = append(lines, foot...)
	for i, l := range lines {
		lines[i] = truncate(l, w)
	}
	box := frame.Width(w + frame.GetHorizontalPadding()).Render(strings.Join(lines, "\n"))
	return paintFrame(overlayCenter("", box, s.w, s.h), s.w, s.h, bg, fg)
}

// recentRows is the table of known repositories: name, path, age.
func (s startScreen) recentRows(w int) []string {
	names, now := &repoPopup{entries: s.recent}, clock.Now()
	nameW, pathW, ageW := 0, 0, 0
	for _, e := range s.recent { // all of them, so filtering keeps the columns still
		nameW = max(nameW, lipgloss.Width(startLine(names.name(e))))
		pathW = max(pathW, lipgloss.Width(startLine(e.Path)))
		ageW = max(ageW, lipgloss.Width(startAge(now, e)))
	}
	nameW = min(nameW, max(1, w/3))
	pathW = min(pathW, max(1, w-nameW-ageW-4))
	var out []string
	for _, e := range s.recentVisible() {
		out = append(out, padRight(truncate(startLine(names.name(e)), nameW), nameW)+"  "+
			padRight(elidePath(startLine(e.Path), pathW), pathW)+"  "+startAge(now, e))
	}
	return out
}

func startAge(now time.Time, e repos.Entry) string {
	return "(" + ageString(now, e.LastOpened) + ")"
}
