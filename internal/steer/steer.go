// Package steer carries gg's live-steering protocol: the on-disk inbox a
// `gg session …` command uses to reach a running TUI or `gg web` page.
//
// The channel is deliberately a directory of small JSON files, not a loopback
// control server: no port to discover, no handshake, and a crashed session
// leaves nothing but files the next session sweeps. One inbox per WORKTREE
// (the caller computes the path — this package never touches the environment)
// holds three kinds of file:
//
//	tui.json / web.json     presence; liveness is a FRESH MTIME, not a pid probe
//	ide.json                an IDE plugin's presence (its files live in ide/, below)
//	cmd-<id>.json           one command, written temp+rename, unlinked by the consumer
//	reply-<id>.json         the consumer's answer, unlinked by the CLI that read it
//	ide/cmd-… ide/reply-…   the IDE's own queue (IDEDir): never drained or swept by a TUI
//
// Every exported function takes the inbox dir explicitly, which is also the
// test seam: a test passes t.TempDir() and needs no environment variable.
package steer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/filelock"
)

const (
	// TUIPresence and WebPresence name the two presence files in an inbox.
	TUIPresence = "tui.json"
	WebPresence = "web.json"

	// IDEPresence names an IDE plugin's presence file (spec
	// 2026-10-15-gg-steer-ide-consumer §2.2). Its commands and replies do
	// NOT share the TUI's top-level files: the TUI drains and unlinks every
	// cmd-*.json it sees, so the IDE's live in the IDEInbox sub-directory,
	// which listPrefixed skips and Discard never enters.
	IDEPresence = "ide.json"
	IDEInbox    = "ide"

	// DocsInbox is the sub-directory of session documents (spec
	// 2026-10-18-gg-session-docs §2): <id>.md overviews and <id>.toml notes
	// an agent writes and every reader of the worktree shows.
	DocsInbox = "docs"

	// MaxCommandBytes caps one command file. A larger file is deleted unread:
	// the largest legitimate command is an overview (64 KiB of markdown, at
	// worst six bytes a rune once JSON-escaped), and parsing an unbounded file
	// a stranger dropped in the state dir is not worth the risk.
	MaxCommandBytes = 512 << 10

	// LiveWindow is how fresh a presence file's mtime must be to count as a
	// live session. Sessions re-touch theirs on a 1 s tick, so five seconds is
	// four missed ticks of slack.
	LiveWindow = 5 * time.Second

	cmdPrefix   = "cmd-"
	replyPrefix = "reply-"
	jsonSuffix  = ".json"
	tmpPattern  = "steer-*.tmp" // never matches cmd-*.json / reply-*.json
)

// Target names where a file lives: the working tree (unstaged/untracked), the
// index (staged), one commit, one MERGE PREVIEW, a branch/tag TIP, or a
// bounded CHANGE-SET. Values are protocol strings, always English.
type Target struct {
	State  string `json:"state,omitempty"`  // "unstaged" | "staged" | "untracked" | "commit" | "preview" | "ref" | "pair"
	Commit string `json:"commit,omitempty"` // full 40-hex sha when State == "commit"
	// Source and Target are the preview's branch NAMES, set iff State ==
	// "preview" (git's <target>...<source> order). Commit stays EMPTY for a
	// preview: which commit it shows is the CONSUMER's question — it resolves
	// the tip itself, so a tip that moved between post and apply is honoured.
	Source string `json:"source,omitempty"`
	Target string `json:"target,omitempty"`
	// Ref is set iff State == "ref": the branch or tag NAME. The NAME rides
	// the wire, never a frozen tip — the consumer resolves it itself, the
	// same rule Source/Target already follow for a preview.
	Ref string `json:"ref,omitempty"`
	// A and B are set iff State == "pair": the change-set's two halves.
	A string `json:"a,omitempty"`
	B string `json:"b,omitempty"`
}

// Line is a landing point in a diff: a 1-based number on one of its two sides.
type Line struct {
	Side string `json:"side"` // "new" | "old"
	No   int    `json:"no"`
	// End is the last line of a RANGE on that side (> No): the consumer marks
	// No..End as a selection. 0 = a single line.
	End int `json:"end,omitempty"`
	// Asked / Anchor / Matches describe a FINGERPRINTED link's line: No is
	// where its text is now, Asked the line the link named, Anchor "same" |
	// "moved" | "changed". Empty for every other command.
	Asked   int    `json:"asked,omitempty"`
	Anchor  string `json:"anchor,omitempty"`
	Matches int    `json:"matches,omitempty"`
}

// Command is one steering command. The consumer sees only file + target +
// side + line — the CLI has already resolved --hunk N into a line number, so
// there is exactly one landing path.
type Command struct {
	ID     string  `json:"id"`
	Cmd    string  `json:"cmd"`            // "navigate" | "reload" | "focus" | "highlight" | "highlight_clear" | "files" | "file_focus" | "serve" (TUI only: serve its web page; Reply.Detail = the URL) | "memdoc_*" (memory documents: IsMemdocVerb); note_*/overview_* are RETIRED (RetiredVerb): the fields below that carried them stay so an old CLI's command still decodes
	File   string  `json:"file,omitempty"` // repo-relative, git slash form
	Target *Target `json:"target,omitempty"`
	Commit string  `json:"commit,omitempty"` // navigate: reveal this commit, no file
	// Line is where to land inside the file. NIL means "open File and leave
	// the cursor alone" — the shape `gg link <path>` produces, which every
	// consumer already honours (tui.steerNavigateStatusFile,
	// tui.drainPendingLoad, live.js steerNavigate). A navigate naming a file
	// is never refused for want of a line.
	Line    *Line    `json:"line,omitempty"`
	Step    string   `json:"step,omitempty"`    // "next_note" | "prev_note"
	Sources []string `json:"sources,omitempty"` // reload: a TUI source name ("notes", "status", "branches", "commits", "worktrees", …) or "all"
	// Dir (reload): the worktree an agent's gg verb changed. Set, the reload
	// is that change's notice, and the TUI skips "status" for another tree.
	Dir   string `json:"dir,omitempty"`
	Panel string `json:"panel,omitempty"` // focus: a protocol panel name
	Side  string `json:"side,omitempty"`  // highlight: "new" | "old"
	Start int    `json:"start,omitempty"`
	End   int    `json:"end,omitempty"`
	Tone  string `json:"tone,omitempty"` // "info" | "warn" | "error"
	Wait  bool   `json:"wait,omitempty"`
	// Background (navigate, a content link only): load the file into the
	// TUI's open-files list without showing it — nothing on screen moves.
	Background bool `json:"background,omitempty"`
	// FileID names an open file for file_focus by its id ("f<n>", as
	// `gg session files` lists it); File names one by path instead. Not
	// ID: that is the command's own id.
	FileID string `json:"file_id,omitempty"`
	// NoteID names a temporary open-file note ("t<n>") for note_show and
	// note_rm. Summary/Rationale/Author are note_add's text; File/FileID
	// name its file and Start/End its 1-based line range.
	NoteID    string `json:"note_id,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Rationale string `json:"rationale,omitempty"`
	Author    string `json:"author,omitempty"`
	// Meta and Display are note_add's free meta and its display
	// declaration (raw JSON: steer knows no gg type).
	Meta    map[string]string `json:"meta,omitempty"`
	Display json.RawMessage   `json:"display,omitempty"`
	// Title and Text are an overview's (overview_add, overview_set): a one-line
	// name and its markdown. FileID names the overview for set/show/rm.
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Plain (memdoc_add, memdoc_set): whether the text is plain. nil keeps what
	// it is on a set.
	Plain *bool `json:"plain,omitempty"`
	// HintKind/HintID name the UI surface a navigate's link was copied from
	// ("bookmark", "shelf", "stash", "preview", "version" or "view" —
	// model.LinkHint's closed set, spec
	// §3.3/§3.4). They never change WHERE a navigate lands — only which
	// surface a consumer reveals once it has landed — and a consumer that
	// cannot show the kind (today: "stash", which has no producer) lands
	// anyway and degrades with a notice (spec §3.3 rule 3: the hint
	// degrades, it never fails). The one exception is a hint-only navigate —
	// no File, no Commit, no Target, a link with no address at all — whose
	// landing IS the reveal.
	HintKind string `json:"hint_kind,omitempty"`
	HintID   string `json:"hint_id,omitempty"`
	// Worktree is the checkout the sender runs in (or a link's checkout).
	// A consumer showing another worktree must not apply a worktree-bound
	// command (a file navigate, a highlight) to its own checkout. "" = an
	// older sender, or a local landing: applied as always.
	Worktree string `json:"worktree,omitempty"`
	// From is the inbox Drain read this command from — where its reply goes.
	// Never on the wire: a consumer may drain more than one inbox.
	From string `json:"-"`
}

// Reply is the consumer's answer to one command. Detail and Error are English
// protocol prose an agent parses — never translated.
type Reply struct {
	ID     string `json:"id"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error,omitempty"`
	// Files is the files command's answer: the TUI's open files, most
	// recently shown first.
	Files []OpenFile `json:"files,omitempty"`
	// Notes is the note verbs' answer: the note added, the notes listed, or
	// the one shown (with Text).
	Notes []FileNote `json:"notes,omitempty"`
	// Overviews is the overview verbs' answer: the one added, set or shown
	// (Text only on show), or every one listed.
	Overviews []Overview `json:"overviews,omitempty"`
}

// Overview is an agent's overview open in a live TUI: an in-memory markdown
// document whose links are anchors to files, lines and notes. Protocol data.
type Overview struct {
	ID         string   `json:"id"` // a document id (its file name); a memory overview's "f<n>"
	Title      string   `json:"title"`
	State      string   `json:"state,omitempty"` // "shown" | "background" — a reader's answer; the CLI's listing has none
	Anchors    int      `json:"anchors"`
	Unresolved []string `json:"unresolved,omitempty"` // destinations whose file or note was not found
	Text       string   `json:"text,omitempty"`
	Author     string   `json:"author,omitempty"`  // the document's front matter (session docs)
	Created    string   `json:"created,omitempty"` // RFC 3339 UTC
	Plain      bool     `json:"plain,omitempty"`
	Backing    string   `json:"backing,omitempty"` // "file" | "memory"
	Link       string   `json:"link,omitempty"`    // the CLI's add and set
}

// FileNote is one temporary note on a file open in a live TUI. It lives in
// that TUI's memory only and is gone when the file is closed. Protocol data.
type FileNote struct {
	ID        string   `json:"id"`      // "t<n>"
	FileID    string   `json:"file_id"` // the open file's "f<n>"
	Path      string   `json:"path"`
	Start     int      `json:"start"` // 1-based, as the lines sit NOW
	End       int      `json:"end"`
	Summary   string   `json:"summary"`
	Rationale string   `json:"rationale,omitempty"`
	Author    string   `json:"author,omitempty"`
	Created   string   `json:"created,omitempty"`  // the document's stamp, RFC 3339 UTC (session docs)
	Outdated  bool     `json:"outdated,omitempty"` // its lines are gone from the file
	Text      []string `json:"text,omitempty"`     // note_show only: the lines it sits on
	// Meta is the note's free meta; Display what to show for it (the
	// resolved display, raw JSON).
	Meta    map[string]string `json:"meta,omitempty"`
	Display json.RawMessage   `json:"display,omitempty"`
}

// OpenFile is one file open in a live TUI: a row of `gg session files` and of
// the session snapshot's open_files. Protocol data, never display text.
type OpenFile struct {
	ID     string `json:"id"`              // "f<n>" — what `gg session files focus` takes
	Path   string `json:"path"`            // repo-relative, git slash form
	Source string `json:"source"`          // "worktree" | "commit" | "shelf" | "result" | "review" | "overview"
	Title  string `json:"title,omitempty"` // an AI result's, a review's or an overview's name
	Rev    string `json:"rev,omitempty"`   // the commit sha / the shelf entry id
	Line   int    `json:"line,omitempty"`  // the cursor, 1-based; 0 = not loaded
	State  string `json:"state"`           // "shown" | "background"
	Notes  int    `json:"notes,omitempty"` // temporary notes an agent left on it
	// An overview document's front matter (session docs): who wrote it, when
	// (RFC 3339, UTC) and how many anchors it has. Empty on every other row.
	Author  string `json:"author,omitempty"`
	Created string `json:"created,omitempty"`
	Anchors int    `json:"anchors,omitempty"`
}

// Presence records a live session. PID is display-only: liveness is decided by
// the file's mtime, which costs one stat, needs no per-OS process API and
// cannot be fooled by pid reuse.
type Presence struct {
	PID      int    `json:"pid"`
	Worktree string `json:"worktree"`
	Started  string `json:"started,omitempty"` // RFC3339
	URL      string `json:"url,omitempty"`     // web.json only
	MCP      string `json:"mcp,omitempty"`     // tui.json: the agent channel URL (never a token)
	// Inactive: this side is blocked, the other interface of the process is
	// active. Still live, but a command is not for it (spec
	// 2026-10-31-one-active-interface §7).
	Inactive bool `json:"inactive,omitempty"`
	// IDE and Plugin are ide.json's: the product and plugin version, display
	// only (spec 2026-10-15-gg-steer-ide-consumer §2.2).
	IDE    string `json:"ide,omitempty"`
	Plugin string `json:"plugin,omitempty"`
}

// IDEDir is the IDE's own command/reply directory inside inbox: what a
// `gg session … --to ide` posts to and awaits in (spec §2.1).
func IDEDir(inbox string) string { return filepath.Join(inbox, IDEInbox) }

// DocsDir is the worktree's session-documents directory, under its inbox
// ("" for no inbox: nothing to attach to).
func DocsDir(inbox string) string {
	if inbox == "" {
		return ""
	}
	return filepath.Join(inbox, DocsInbox)
}

// NewID returns a command id that sorts by post time: <unixnano>-<pid>.
func NewID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + strconv.Itoa(os.Getpid())
}

// Post writes c into dir's inbox and returns its id, filling in a generated one
// when c.ID is empty. The write is temp+rename, so a consumer draining the dir
// mid-write sees either nothing or the whole file.
func Post(dir string, c Command) (string, error) {
	if c.ID == "" {
		c.ID = NewID()
	}
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	if err := writeAtomic(dir, cmdPrefix+c.ID+jsonSuffix, data); err != nil {
		return "", err
	}
	return c.ID, nil
}

// Drain returns every well-formed command in dir, in name (= post) order, and
// unlinks every cmd-*.json it looked at. A file that is oversize, unparsable,
// carries no id, or whose id is not a single path component (it would let
// PostReply/AwaitReply write reply-<id>.json outside the inbox) is deleted and
// dropped: a reply file is named after the id, so an id-less or path-crossing
// command is unanswerable by construction.
func Drain(dir string) []Command {
	names := listPrefixed(dir, cmdPrefix)
	out := make([]Command, 0, len(names))
	for _, n := range names {
		p := filepath.Join(dir, n)
		st, err := os.Stat(p)
		if err != nil || st.Size() > MaxCommandBytes {
			os.Remove(p)
			continue
		}
		data, err := filelock.ReadFile(p)
		os.Remove(p)
		if err != nil {
			continue
		}
		var c Command
		if json.Unmarshal(data, &c) != nil || c.ID == "" || c.ID != filepath.Base(c.ID) {
			continue
		}
		c.From = dir
		out = append(out, c)
	}
	return out
}

// PostReply writes r as reply-<id>.json. A command posted with Wait false gets
// no reply — nothing would ever read it.
func PostReply(dir string, r Reply) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomic(dir, replyPrefix+r.ID+jsonSuffix, data)
}

// AwaitReply polls for reply-<id>.json every 25 ms until timeout, deleting the
// file it read. ok is false when the timeout expired with no answer (the
// command is still in the inbox and may yet be applied) or the file was
// unreadable.
func AwaitReply(dir, id string, timeout time.Duration) (Reply, bool) {
	p := filepath.Join(dir, replyPrefix+id+jsonSuffix)
	deadline := time.Now().Add(timeout)
	for {
		if data, err := filelock.ReadFile(p); err == nil {
			os.Remove(p)
			var r Reply
			if json.Unmarshal(data, &r) != nil {
				return Reply{}, false
			}
			return r, true
		}
		if !time.Now().Before(deadline) {
			return Reply{}, false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// Discard removes every command and reply file in dir. A session sweeps its
// inbox at startup so a crashed session's commands never replay, and a reply
// the CLI abandoned on timeout never outlives the session that wrote it.
// Presence files are NOT leftovers and are left alone.
func Discard(dir string) {
	for _, pfx := range []string{cmdPrefix, replyPrefix} {
		for _, n := range listPrefixed(dir, pfx) {
			os.Remove(filepath.Join(dir, n))
		}
	}
}

// listPrefixed returns the sorted names of dir's <prefix>*.json files.
func listPrefixed(dir, prefix string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(ents))
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, prefix) || !strings.HasSuffix(n, jsonSuffix) {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// writeAtomic creates dir if needed and lands data at dir/name via a temp file
// and a rename, so no reader ever sees a partial file.
func writeAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, tmpPattern)
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := filelock.Rename(tmp, filepath.Join(dir, name)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
