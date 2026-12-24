// Package progstatus is the Program Status Protocol (OSC 7501, revision
// 0.4): a program tells its terminal what it is doing — idle, working,
// blocked and on what, done, failed. Parse reads one report, Records keeps
// the current picture of a terminal. Pure: no I/O, no clock. DAG leaf,
// stdlib only.
package progstatus

import (
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The states a record can have, and "clear", which removes records.
const (
	Idle    = "idle"
	Working = "working"
	Blocked = "blocked"
	Done    = "done"
	Failed  = "error"
	cleared = "clear"
)

// What a blocked record waits for.
const (
	Permission = "permission"
	Question   = "question"
	Auth       = "auth"
)

const (
	// Query is the payload a program asks for support with.
	Query = "?"
	// Reply is the terminal's answer, a whole sequence.
	Reply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"

	// MaxPayload bounds what follows "7501;" in one sequence of 4096 bytes.
	MaxPayload = 4096 - len("\x1b]7501;") - len("\x1b\\")

	maxKey, maxApp                  = 16, 32
	maxID, maxSegment, maxDepth     = 128, 32, 8
	maxMsgEncoded, maxMsgDecoded    = 2732, 2048
	maxTitleEncoded, maxTitleDecode = 256, 192
	maxRecords                      = 256
)

// Report is one report, and the record it leaves behind.
type Report struct {
	ID    string // "" = the root record: the program itself
	State string
	Kind  string // with Blocked only, "" when not said
	App   string // the program's stable name ("claude-code")
	Title string // a child record's label
	Msg   string // one line, untrusted text
	// Progress is 0–100, −1 when the program gives none.
	Progress int
}

// Parse reads the payload after "7501;". ok is false for the support
// question and for a report the protocol says to discard.
func Parse(payload string) (r Report, ok bool) {
	if len(payload) > MaxPayload || payload == Query {
		return Report{}, false
	}
	r.Progress = -1
	kind, progress := "", ""
	for _, pair := range strings.Split(payload, ":") {
		key, value, found := strings.Cut(pair, "=")
		key, value = strings.Trim(key, " \t"), strings.Trim(value, " \t")
		if len(key) > maxKey {
			return Report{}, false
		}
		if !found || key == "" || strings.ContainsFunc(value, func(c rune) bool { return !valueRune(c) }) {
			continue // a malformed pair is skipped, the rest still counts
		}
		switch key {
		case "state":
			r.State = value
		case "kind":
			kind = value
		case "progress":
			progress = value
		case "app":
			if len(value) > maxApp {
				return Report{}, false
			}
			r.App = value
		case "id":
			r.ID = value
			if !validID(value) {
				return Report{}, false
			}
		case "msg":
			if r.Msg, ok = text(value, maxMsgEncoded, maxMsgDecoded); !ok {
				return Report{}, false
			}
		case "title":
			if r.Title, ok = text(value, maxTitleEncoded, maxTitleDecode); !ok {
				return Report{}, false
			}
		}
	}
	switch r.State {
	case Idle, Working, Blocked, Done, Failed, cleared:
	default:
		return Report{}, false
	}
	if r.App != "" && !nameOK(r.App) {
		r.App = ""
	}
	if r.State == Blocked {
		switch kind {
		case Permission, Question, Auth:
			r.Kind = kind
		}
	}
	if r.State == Blocked || r.State == Working {
		if n, err := strconv.ParseUint(progress, 10, 8); err == nil && n <= 100 {
			r.Progress = int(n)
		}
	}
	return r, true
}

func valueRune(c rune) bool { return nameRune(c) || c == ',' || c == '/' || c == '=' }

func nameRune(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '+' || c == '-'
}

func nameOK(s string) bool {
	return s != "" && len(s) <= maxSegment && !strings.ContainsFunc(s, func(c rune) bool { return !nameRune(c) })
}

func validID(id string) bool {
	if len(id) > maxID {
		return false
	}
	segs := strings.Split(id, "/")
	if len(segs) > maxDepth {
		return false
	}
	for _, s := range segs {
		if !nameOK(s) {
			return false
		}
	}
	return true
}

// text decodes a base64 value; padding is optional.
func text(v string, encoded, decoded int) (string, bool) {
	if len(v) > encoded {
		return "", false
	}
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "="))
	if err != nil || len(b) > decoded || !utf8.Valid(b) {
		return "", false
	}
	s := string(b)
	if strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	return s, true
}

// Records is what one terminal's programs last said. The zero value is ready.
type Records struct {
	list    []Report // least recently updated first
	rootSeq uint64
	askSeq  uint64
}

// Apply takes one parsed report: it replaces its record whole, or clears it
// and everything beneath it.
func (r *Records) Apply(rep Report) {
	if rep.ID == "" {
		r.rootSeq++
	}
	if rep.State == cleared {
		r.drop(func(o Report) bool {
			return rep.ID == "" || o.ID == rep.ID || strings.HasPrefix(o.ID, rep.ID+"/")
		})
		return
	}
	asked := slices.ContainsFunc(r.list, func(o Report) bool { return o.ID == rep.ID && o.State == Blocked })
	if rep.State == Blocked && !asked {
		r.askSeq++
	}
	r.drop(func(o Report) bool { return o.ID == rep.ID })
	if len(r.list) >= maxRecords {
		r.list = append(r.list[:0], r.list[1:]...)
	}
	r.list = append(r.list, rep)
}

// Reset removes every record: a terminal reset, a new shell prompt, a
// program that is gone.
func (r *Records) Reset() {
	if len(r.list) > 0 {
		r.list, r.rootSeq = r.list[:0], r.rootSeq+1
	}
}

func (r *Records) drop(gone func(Report) bool) {
	keep := r.list[:0]
	for _, o := range r.list {
		if !gone(o) {
			keep = append(keep, o)
		}
	}
	r.list = keep
}

// Set is a snapshot of the records.
type Set struct {
	Root     Report   // State "" = no root record
	Children []Report // least recently updated first
	// RootSeq counts what was said about the root, a clear included: a new
	// number is a new word from the program.
	RootSeq uint64
	// AskSeq counts the times a record became blocked: a new number is a new
	// question, also one that reads like the last.
	AskSeq uint64
}

// Any reports whether a record exists.
func (s Set) Any() bool { return s.Root.State != "" || len(s.Children) > 0 }

// Set copies the current records.
func (r *Records) Set() Set {
	s := Set{RootSeq: r.rootSeq, AskSeq: r.askSeq}
	for _, o := range r.list {
		if o.ID == "" {
			s.Root = o
		} else {
			s.Children = append(s.Children, o)
		}
	}
	return s
}
