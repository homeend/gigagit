package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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
	type verdict struct {
		i         int
		dir, repo bool
	}
	ch := make(chan verdict, len(cand)) // never blocks a probe that outlives the wait
	slots := make(chan struct{}, 32)
	stop := make(chan struct{})
	defer close(stop)
	for i, c := range cand {
		go func() {
			select {
			case slots <- struct{}{}:
			case <-stop:
				return
			}
			defer func() { <-slots }()
			v := verdict{i: i, dir: true}
			if link[i] {
				fi, err := os.Stat(c.path)
				v.dir = err == nil && fi.IsDir()
			}
			v.repo = v.dir && hasGitEntry(c.path)
			ch <- v
		}()
	}
	isDir := make([]bool, len(cand))
	for i := range cand {
		isDir[i] = !link[i] // a link nobody answered for is left out
	}
	deadline := time.After(startProbeWait)
collect:
	for range cand {
		select {
		case v := <-ch:
			isDir[v.i], cand[v.i].repo = v.dir, v.repo
		case <-deadline:
			break collect
		}
	}
	out := cand[:0]
	for i, c := range cand {
		if isDir[i] {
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

// startDrives lists the Windows drives there are.
func startDrives() []startDir {
	var out []startDir
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if _, err := os.Stat(root); err == nil {
			out = append(out, startDir{name: root, path: root})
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
func (s startScreen) enterCmd(dir string) tea.Cmd {
	gen := s.gen
	return func() tea.Msg {
		if hasGitEntry(dir) {
			return resolveStart(gen, dir, dir)
		}
		return listStart(gen, dir, "")
	}
}

// applyDirs shows a listing. A failed one leaves the page where it was.
func (s startScreen) applyDirs(msg startDirsMsg) startScreen {
	if msg.gen != s.gen {
		return s
	}
	s.busy = false
	if msg.err != nil {
		reason := msg.err
		var pe *fs.PathError
		if errors.As(reason, &pe) {
			reason = pe.Err
		}
		s.errText = i18n.T("cannot open folder: %s", msg.path+" ("+reason.Error()+")")
		return s
	}
	s.exPath, s.exDirs, s.list = msg.path, msg.dirs, startList{}
	return s.cursorOn(msg.cursor)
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
