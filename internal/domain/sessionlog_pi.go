package domain

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/progresume"
)

// Pi tells its terminal the command that reopens its conversation (OSC 7577):
// at the first prompt and whenever another conversation comes on screen. gg
// takes the id and the folders from it and never runs it; the title and the
// last prompt are in the conversation's file.

func resumeOf(sess *AgentSession) func() (last, gone progresume.Command) {
	return func() (progresume.Command, progresume.Command) {
		s := sess.Signals()
		return s.Resume, s.ResumeGone
	}
}

// piFlag is the word behind a flag of a reported command.
func piFlag(c progresume.Command, flag string) string {
	if i := slices.Index(c.Argv, flag); i > 0 && i+1 < len(c.Argv) {
		return c.Argv[i+1]
	}
	return ""
}

// piConversation is the id a reported command names. A conversation kept
// outside Pi's folders is named by its path: gg cannot resume that one.
func piConversation(c progresume.Command) (string, bool) {
	id := piFlag(c, "--session")
	return id, agenthist.ValidConvID(id)
}

// piSessionFile finds the conversation's file, "" while there is none. home is
// Pi's own folder, for a command that names no other.
func piSessionFile(home string, c progresume.Command, id string) string {
	dir := piFlag(c, "--session-dir")
	if dir == "" {
		if d := piFlag(c, "--agent-dir"); d != "" {
			home = d
		}
		cwd := c.Cwd
		if cwd != "" && strings.ContainsRune(`/\`, rune(cwd[0])) {
			cwd = cwd[1:]
		}
		dir = filepath.Join(home, "sessions", "--"+strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(cwd)+"--")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_"+id+".jsonl") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// piFile reads a conversation's file on from where it stopped: Pi only adds
// lines, and the file is looked at every few seconds.
type piFile struct {
	cmd         progresume.Command
	id, path    string
	off         int64
	name, first string // the name it was given; its first prompt
	used        time.Time
	place       agenthist.Place // zero: outside every repository
	sub         string
}

func (f *piFile) title() string {
	if f.name != "" {
		return f.name
	}
	return f.first
}

func (f *piFile) read() {
	fi, err := os.Stat(f.path)
	if err != nil || fi.Size() == f.off {
		return
	}
	if fi.Size() < f.off { // written anew
		*f = piFile{cmd: f.cmd, id: f.id, path: f.path, place: f.place, sub: f.sub}
	}
	file, err := os.Open(f.path)
	if err != nil {
		return
	}
	defer file.Close()
	if _, err := file.Seek(f.off, io.SeekStart); err != nil {
		return
	}
	for r := bufio.NewReader(file); ; {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return // the end, or half a line: read again next time
		}
		f.off += int64(len(line))
		f.line(line)
	}
}

func (f *piFile) line(line []byte) {
	// Most lines are answers and tool output: only those that can matter are
	// decoded (a quoted text has its quotes escaped).
	if !bytes.Contains(line, []byte(`"type":"session_info"`)) && !bytes.Contains(line, []byte(`"role":"user"`)) {
		return
	}
	var e struct {
		Type      string    `json:"type"`
		Name      string    `json:"name"`
		Timestamp time.Time `json:"timestamp"`
		Message   struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &e) != nil {
		return
	}
	switch {
	case e.Type == "session_info":
		f.name = agenthist.CleanTitle(e.Name)
	case e.Type == "message" && e.Message.Role == "user":
		f.used = e.Timestamp
		if f.first == "" {
			f.first = agenthist.CleanTitle(piText(e.Message.Content))
		}
	}
}

// piText is a message's text: one string, or a list of parts.
func piText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &parts)
	for _, p := range parts {
		if p.Text != "" {
			return p.Text
		}
	}
	return ""
}

// piState is the conversation the program holds. In a terminal several Pis may
// come and go: only the one on the screen counts there.
func (w *typedWatch) piState() (typedState, bool) {
	r, f := w.run, &w.run.pi
	if w.resume == nil {
		return typedState{}, false
	}
	says := func(c progresume.Command) bool { return c.PID != 0 && (w.own != nil || c.PID == r.prog.PID) }
	cmd, gone := w.resume()
	id, named := piConversation(cmd)
	if says(cmd) && named && id != f.id {
		if !w.putNoResume("") { // it showed one gg cannot name before
			return typedState{}, false
		}
		*f = piFile{cmd: cmd, id: id}
		f.place, f.sub = w.piPlace(cmd.Cwd)
	}
	left := says(gone) || (says(cmd) && !named)
	if f.id == "" {
		// One gg cannot name, or a command Pi cannot say: it takes back then
		// what it never reported (a flag too long for it, or of several lines).
		if (says(cmd) || says(gone)) && r.launch.Conv == "" {
			w.putNoResume(agenthist.NoResumeAgent)
		}
		return typedState{}, false
	}
	if left && r.last.Left && r.last.Conv == f.id {
		return r.last, true // another Pi may have it by now
	}
	if f.path == "" {
		f.path = piSessionFile(w.homes.pi, f.cmd, f.id)
	}
	if f.path != "" {
		f.read()
	}
	return typedState{Conv: f.id, Title: f.title(), Used: f.used, Place: f.place, Sub: f.sub, Left: left}, true
}

// putNoResume stores why the launch itself is the row, "" = it is not.
func (w *typedWatch) putNoResume(why string) bool {
	l := w.run.launch
	if l.NoResume == why {
		return true
	}
	l.NoResume = why
	if w.store.PutLaunch(l) != nil {
		return false
	}
	w.run.launch = l
	return true
}

// piPlace is the worktree a conversation belongs to and the folder in it: Pi
// keeps its conversations by folder and reopens one only in its own.
func (w *typedWatch) piPlace(cwd string) (agenthist.Place, string) {
	if w.place == nil {
		return agenthist.Place{}, ""
	}
	p, ok := w.place(cwd)
	if !ok {
		return agenthist.Place{}, ""
	}
	sub, err := filepath.Rel(filepath.FromSlash(p.Worktree), filepath.FromSlash(cwd))
	if err != nil || sub == "." || !filepath.IsLocal(sub) {
		sub = ""
	}
	return p, filepath.ToSlash(sub)
}
