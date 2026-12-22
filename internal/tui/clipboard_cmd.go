package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
)

// absFilePath joins a repo-relative path onto base, defaulting to the current
// worktree when base is empty. It is the single source of truth for the
// "Copy absolute file path" actions so every surface agrees byte-for-byte.
func (m Model) absFilePath(base, rel string) string {
	if base == "" {
		base = m.currentWorktree
	}
	return filepath.Join(base, rel)
}

// errNoClipboardWriter is what a Model built without New (a test literal)
// reports instead of reaching for the real clipboard.
var errNoClipboardWriter = errors.New("no clipboard writer")

// clipboardCopiedMsg reports the outcome of a copy action. ok is the success
// status line; err (when non-nil) becomes a "copy failed: …" status.
type clipboardCopiedMsg struct {
	ok  string
	err error
}

// copyToClipboardCmd writes text to the system clipboard and reports the
// outcome. clipboard.Copy prefers a native OS clipboard command (clip.exe on
// WSL, pbcopy on macOS, wl-copy/xclip/xsel on Linux) and falls back to the
// OSC 52 escape for remote/SSH sessions. The OSC 52 fallback needs a tty, so
// os.Stderr is passed only when it is one — the same tty as the renderer's
// stdout but a separate stream, so the escape never interleaves inside a
// rendered frame; a redirected stderr is omitted instead of dumping escape
// bytes into a file.
//
// THIS IS THE TUI'S ONE CLIPBOARD WRITER, and that is what lets it keep spec
// §5's rule — every copied gg:// link appends to the history — without any
// producer having to remember: text that is a link is recorded here. It is
// recorded BEFORE the write and whatever the write's outcome, because a broken
// clipboard (WSL interop down) is exactly when the history is the only place
// the link survives. TestTheTUIHasOneClipboardWriter keeps "one" true.
//
// The write goes through Model.clipWrite (New sets the real one) so a test
// can run this command without touching the user's clipboard.
func (m Model) copyToClipboardCmd(ok, text string) tea.Cmd {
	svc, write := m.svc, m.clipWrite
	return func() tea.Msg {
		if svc != nil && isLinkText(text) {
			svc.RecordCopiedLink(context.Background(), text)
		}
		if write == nil {
			return clipboardCopiedMsg{err: errNoClipboardWriter}
		}
		var tty io.Writer
		if isatty.IsTerminal(os.Stderr.Fd()) {
			tty = os.Stderr
		}
		if _, err := write(tty, text); err != nil {
			return clipboardCopiedMsg{err: err}
		}
		return clipboardCopiedMsg{ok: ok}
	}
}

// copyFileChoice maps a copy-chooser option to its status line and clipboard
// text. p is the repo-relative path; abs is the absolute path (precomputed by
// copyFilePrompt). ok is false for Cancel or an unknown option. The okMsg
// routes through the SAME i18n keys as the Files-panel copy rows
// (fileCopyPathName), so both surfaces render identically — including under
// an active translation, not just in the English fallback.
func copyFileChoice(option, p, abs string) (okMsg, text string, ok bool) {
	switch option {
	case "Copy file path":
		return i18n.T("Copied path: %s", p), p, true
	case "Copy absolute file path":
		return i18n.T("Copied absolute path: %s", abs), abs, true
	case "Copy file name":
		return i18n.T("Copied file name: %s", path.Base(p)), path.Base(p), true
	}
	return "", "", false
}

// copyFilePrompt opens the path/name copy chooser for a repo-relative file
// path. base is the worktree the file belongs to (empty → current worktree),
// used to build the absolute-path option. The modal renders above the calling
// popup (which stays on the layer stack); Cancel — kept last so esc maps to it
// — reveals it unchanged. copyTexts records each option's resolved clipboard
// text so tests can pin the captured value (esp. the base-anchored absolute
// path) without running the clipboard cmd.
func (m Model) copyFilePrompt(base, p string) (Model, tea.Cmd) {
	abs := m.absFilePath(base, p)
	opts := []string{"Copy file path", "Copy absolute file path", "Copy file name", "Cancel"}
	texts := map[string]string{}
	for _, o := range opts {
		if _, text, ok := copyFileChoice(o, p, abs); ok {
			texts[o] = text
		}
	}
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "copy-file",
			Prompt:  i18n.T("Copy — %s", p),
			Options: opts,
		},
		copyTexts: texts,
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if okMsg, text, ok := copyFileChoice(opt, p, abs); ok {
				return m, m.copyToClipboardCmd(okMsg, text)
			}
			return m, nil
		},
	}
	return m, nil
}
