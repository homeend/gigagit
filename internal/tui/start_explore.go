package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/i18n"
)

// startDir is one folder of the start screen's Explore page.
type startDir struct {
	name, path string
	repo       bool // holds a .git: enter opens it in gg
}

// startProbeWait bounds the look into each folder: one on a dead network
// mount must cost its own mark, not the whole list.
const startProbeWait = 2 * time.Second

// probeStart runs probe for 0…n-1 side by side and returns what answered
// within wait; the rest is the zero value.
func probeStart[T any](n int, wait time.Duration, probe func(int) T) []T {
	type answer struct {
		i int
		v T
	}
	ch := make(chan answer, n) // never blocks a probe that outlives the wait
	slots := make(chan struct{}, 32)
	stop := make(chan struct{})
	defer close(stop)
	for i := range n {
		go func() {
			select {
			case slots <- struct{}{}:
			case <-stop:
				return
			}
			defer func() { <-slots }()
			ch <- answer{i, probe(i)}
		}()
	}
	out := make([]T, n)
	deadline := time.After(wait)
	for range n {
		select {
		case a := <-ch:
			out[a.i] = a.v
		case <-deadline:
			return out
		}
	}
	return out
}

func hasGitEntry(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// readStartDirs lists the folders in dir, links to folders included, by name
// ignoring case. Hidden ones are in the list; the page filters them.
func readStartDirs(dir string) ([]startDir, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cand []startDir
	var link []bool
	for _, e := range ents {
		// Anything that is not plainly a file may lead to a folder: a link,
		// and a Windows junction (reported as irregular).
		isLink := e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0
		if e.IsDir() || isLink {
			cand = append(cand, startDir{name: e.Name(), path: filepath.Join(dir, e.Name())})
			link = append(link, isLink)
		}
	}
	type verdict struct{ answered, dir, repo bool }
	got := probeStart(len(cand), startProbeWait, func(i int) verdict {
		v := verdict{answered: true, dir: true}
		if link[i] {
			fi, err := os.Stat(cand[i].path)
			v.dir = err == nil && fi.IsDir()
		}
		v.repo = v.dir && hasGitEntry(cand[i].path)
		return v
	})
	var out []startDir
	for i, c := range cand {
		c.repo = got[i].repo
		if got[i].dir || (!got[i].answered && !link[i]) { // a silent link is left out
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		return strings.ToLower(out[a].name) < strings.ToLower(out[b].name)
	})
	return out, nil
}

// startParent is the folder above dir; ok is false at the top. On Windows
// the drives list, "", is above a drive's or a share's root. It works on the
// text, not through filepath, so both systems' rules hold (and are tested)
// everywhere.
func startParent(goos, dir string) (parent string, ok bool) {
	if goos != "windows" {
		if dir == "/" || dir == "" {
			return "", false
		}
		if i := strings.LastIndexByte(strings.TrimRight(dir, "/"), '/'); i > 0 {
			return dir[:i], true
		}
		return "/", true
	}
	if dir == "" {
		return "", false
	}
	d := strings.TrimRight(dir, `\/`)
	if unc := strings.HasPrefix(d, `\\`); unc && strings.Count(d[2:], `\`) <= 1 {
		return "", true
	}
	i := strings.LastIndexAny(d, `\/`)
	if i < 0 { // C:
		return "", true
	}
	if d = d[:i]; strings.HasSuffix(d, ":") {
		d += `\`
	}
	return d, true
}

// startDrives lists the Windows drives that answer.
func startDrives() []startDir {
	root := func(i int) string { return string(rune('A'+i)) + `:\` }
	there := probeStart(26, startProbeWait, func(i int) bool {
		_, err := os.Stat(root(i))
		return err == nil
	})
	var out []startDir
	for i, ok := range there {
		if ok {
			out = append(out, startDir{name: root(i), path: root(i)})
		}
	}
	return out
}

// startDirsMsg answers listCmd and enterCmd.
type startDirsMsg struct {
	gen    int
	path   string
	dirs   []startDir
	cursor string // the folder to put the cursor on; "" = the top
	err    error
}

// listCmd reads a folder ("" = the drives) for the page.
func (s startScreen) listCmd(dir, cursor string) tea.Cmd {
	gen := s.gen
	return func() tea.Msg { return listStart(gen, dir, cursor) }
}

func listStart(gen int, dir, cursor string) startDirsMsg {
	msg := startDirsMsg{gen: gen, path: dir, cursor: cursor}
	if dir == "" {
		msg.dirs = startDrives()
	} else {
		msg.dirs, msg.err = readStartDirs(dir)
	}
	return msg
}

// enterCmd goes into a folder, or opens it when it is a repository. It looks
// again instead of trusting the row's mark, which a slow probe may have missed.
// A .git that makes no repository (an empty folder) does not bar the way in.
func (s startScreen) enterCmd(dir string) tea.Cmd {
	gen := s.gen
	return func() tea.Msg {
		if hasGitEntry(dir) {
			if msg := resolveStart(gen, dir, dir); !domain.OutsideRepository(msg.err) {
				return msg
			}
		}
		return listStart(gen, dir, "")
	}
}

// applyDirs shows a listing, then plays the keys typed while it loaded. A
// failed one leaves the page where it was and drops them.
func (s startScreen) applyDirs(msg startDirsMsg) (tea.Model, tea.Cmd) {
	if msg.gen != s.gen {
		return s, nil
	}
	ahead := s.exAhead
	s.busy, s.exAhead = false, nil
	if msg.err != nil {
		reason := msg.err
		var pe *fs.PathError
		if errors.As(reason, &pe) {
			reason = pe.Err
		}
		s.errText = i18n.T("cannot open folder: %s", msg.path+" ("+reason.Error()+")")
		return s, nil
	}
	s.exPath, s.exDirs, s.list = msg.path, msg.dirs, startList{}
	s = s.cursorOn(msg.cursor)
	for i, k := range ahead {
		u, cmd := s.exploreKey(k)
		s = u.(startScreen)
		if cmd != nil { // it went on to another folder: the rest is for that one
			s.exAhead = ahead[i+1:]
			return s, cmd
		}
	}
	return s, nil
}

// cursorOn puts the cursor on the folder at path, if it is listed.
func (s startScreen) cursorOn(path string) startScreen {
	for i, d := range s.exVisible() {
		if path != "" && d.path == path {
			s.list.sel = i
		}
	}
	return s
}

// exVisible is the rows on screen. The way up is the first; a filter hides
// it, so that enter never goes up when a search was meant.
func (s startScreen) exVisible() []startDir {
	var out []startDir
	if parent, ok := startParent(runtime.GOOS, s.exPath); ok && s.list.query == "" {
		out = append(out, startDir{name: "..", path: parent})
	}
	for _, d := range s.exDirs {
		if (s.exHidden || !strings.HasPrefix(d.name, ".")) && s.list.matches(d.name) {
			out = append(out, d)
		}
	}
	return out
}

func (s startScreen) exploreKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if s.busy {
		if msg.Type == tea.KeyEsc {
			return s.toMenu(), nil
		}
		s.exAhead = append(slices.Clip(s.exAhead), msg)
		return s, nil
	}
	vis := s.exVisible()
	if s.list.handleKey(msg, len(vis)) {
		return s, nil
	}
	up := false
	switch msg.String() {
	case "esc":
		return s.toMenu(), nil
	case ".":
		at := ""
		if s.list.sel < len(vis) {
			at = vis[s.list.sel].path
		}
		s.exHidden, s.list.sel = !s.exHidden, 0
		return s.cursorOn(at), nil
	case "left", "backspace", "ctrl+h":
		up = true
	case "enter":
		if s.list.sel >= len(vis) {
			return s, nil
		}
		d := vis[s.list.sel]
		if d.name != ".." {
			s = s.request()
			return s, s.enterCmd(d.path)
		}
		up = true
	}
	if parent, ok := startParent(runtime.GOOS, s.exPath); up && ok {
		s = s.request()
		return s, s.listCmd(parent, s.exPath)
	}
	return s, nil
}

func (s startScreen) exploreTitle(w int) string {
	head := i18n.T("Explore folders")
	if s.exPath == "" {
		return head
	}
	head += " — "
	if s.list.typing || s.list.query != "" {
		w -= lipgloss.Width("  /█" + startLine(s.list.query))
	}
	return head + elidePath(startLine(s.exPath), max(1, w-lipgloss.Width(head)))
}

func (s startScreen) exploreRows(w int) []string {
	vis := s.exVisible()
	mark := i18n.T("git repository")
	names := make([]string, len(vis))
	nameW := 0
	for i, d := range vis {
		names[i] = startLine(d.name)
		if d.name != ".." && !strings.HasSuffix(d.name, `:\`) {
			names[i] += "/"
		}
		if d.repo {
			nameW = max(nameW, lipgloss.Width(names[i]))
		}
	}
	nameW = min(nameW, max(1, w-lipgloss.Width(mark)-2))
	for i, d := range vis {
		if d.repo {
			names[i] = padRight(elidePath(names[i], nameW), nameW) + "  " + mark
		} else {
			names[i] = elidePath(names[i], w)
		}
	}
	return names
}
