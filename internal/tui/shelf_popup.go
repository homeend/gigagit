package tui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/homeend/gigagit/internal/engine"
	"github.com/homeend/gigagit/internal/i18n"
	"github.com/homeend/gigagit/internal/model"
)

// shelfPopup is the centered shelf quick-switcher (G): a type-to-filter list of
// the repo's shelved files. Mirrors bookmarkPopup.
type shelfPopup struct {
	popupMax
	items     []model.ShelfEntry
	rows      []string // e.Origin.Display(), parallel to items
	sel       int
	filter    string
	filtering bool
	markID    string   // first mark for a two-entry compare ("" = none)
	mode      dispMode // text display mode; z cycles (cutoff default)
	hscroll   int      // modeScroll horizontal offset

	compareRef   *model.FileRef // compare mode: enter diffs compareRef (left) vs the picked entry (right)
	compareEntry *entrySide     // commit-entry compare mode: the first pick (nil = none)
	compareLabel string
	compareLink  string // the first pick's gg:// link when it came from the bookmark switcher (the cross flow); "" otherwise
}

// inCompareMode reports whether this switcher was opened to pick the second
// side of a comparison (file- or commit-flavored); action keys are inert then.
func (p *shelfPopup) inCompareMode() bool { return p.compareRef != nil || p.compareEntry != nil }

// shelfEntryDisplay is the switcher row text: the address, plus " — <label>"
// when the entry carries a human name (mirrors bookmarkDisplay).
func shelfEntryDisplay(e model.ShelfEntry) string {
	s := e.Origin.Display()
	if e.Label != "" {
		s += " — " + e.Label
	}
	return s
}

// openShelfSwitcher opens the global shelf quick-switcher (G). Wired into every
// navigable surface like g; render+routing hoisted above content surfaces.
func (m Model) openShelfSwitcher() (Model, tea.Cmd) {
	if m.opsIdle() && m.shelfSwitcher() == nil {
		return m, m.loadShelfCmd(true)
	}
	return m, nil
}

func newShelfPopup(items []model.ShelfEntry) *shelfPopup {
	p := &shelfPopup{items: items}
	for _, e := range items {
		p.rows = append(p.rows, shelfEntryDisplay(e))
	}
	return p
}

// visibleIdx returns item indices matching the filter (case-insensitive).
func (p *shelfPopup) visibleIdx() []int {
	var idx []int
	q := strings.ToLower(p.filter)
	for i, row := range p.rows {
		if q == "" || strings.Contains(strings.ToLower(row), q) {
			idx = append(idx, i)
		}
	}
	return idx
}

func (p *shelfPopup) selected() (model.ShelfEntry, bool) {
	vis := p.visibleIdx()
	if p.sel < 0 || p.sel >= len(vis) {
		return model.ShelfEntry{}, false
	}
	return p.items[vis[p.sel]], true
}

// shelfIndexByID finds id's index in a freshly loaded list, BEFORE a popup
// exists to search — the reveal (Task 6) sets p.sel to it directly, which is
// safe only because a fresh popup's filter is empty (visibleIdx() is then
// the identity permutation over items).
func shelfIndexByID(items []model.ShelfEntry, id string) int {
	for i, e := range items {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// render composites the switcher box over `below` (the overlay-stack contract).
func (p *shelfPopup) render(m Model, below string) string {
	w, h := m.overlayDims()
	return overlayCenter(clipToHeight(below, h), m.renderShelfPopupBox(p), w, h)
}

func (m Model) renderShelfPopupBox(p *shelfPopup) string {
	w, termH := m.overlayDims()
	inner := popupResolveWidth(w, p.maximized, popupWideInnerWidth(w))
	textW := popupTextWidth(inner)

	header := i18n.T("Shelf")
	if p.inCompareMode() {
		header = i18n.T("Compare %s against:", p.compareLabel)
	}
	if p.filtering {
		header += "  /" + p.filter + "█"
	} else if p.filter != "" {
		header += "  /" + p.filter
	}

	vis := p.visibleIdx()
	var bodyLines []string
	if len(vis) == 0 {
		bodyLines = []string{padRight(i18n.T("  (none)"), textW)}
	} else {
		wr := make([]winRow, len(vis))
		s := st()
		for n, i := range vis {
			prefix := "  "
			var st lipgloss.Style
			if n == p.sel {
				prefix, st = "> ", s.selectedRow
			}
			mark := " "
			if p.items[i].ID == p.markID {
				mark = "•"
			}
			// A file entry keeps its file name: the path loses its middle.
			wr[n] = winRow{text: prefix + mark + " " + p.rows[i] + noteBadge(m.shelfNoteCount(p.items[i].ID)), style: st, elide: p.items[i].Origin.Path != "", elideHead: 4}
		}
		// Wrap mode: hang-indent continuations at the row text (intrinsic to wrap
		// the height budget counts display lines, not rows.
		capRows := popupResolveRowCap(p.maximized, termH, 12)
		o := winOpts{w: textW, mode: p.mode, anchor: p.sel, hscroll: p.hscroll}
		o.h = wrapContentLines(wr, o, capRows)
		bodyLines = renderWindow(wr, o)
	}

	parts := []string{header, ""}
	parts = append(parts, bodyLines...)
	// Wrap the hint to the text width so [ctrl+w] mode / [esc] close stay visible even
	// on a narrow terminal, where a single-line footer would truncate them off
	// (the reason z went undiscovered).
	hint := []string{i18n.T("[?] keys"), i18n.T("[enter] diff/browse")}
	if e, ok := p.selected(); ok && !p.inCompareMode() && m.shelfNoteCount(e.ID) > 0 {
		hint = append(hint, i18n.T("[n] note"))
	}
	hint = append(hint, i18n.T("[e] editor"), i18n.T("[p] restore"), i18n.T("[t] temp dir"), i18n.T("[a] cherry-pick"), i18n.T("[y] copy"), i18n.T("[m] mark/compare"), i18n.T("[x] remove"), i18n.T("[c] vs bookmark"), i18n.T("[/] filter"), i18n.T("[ctrl+w] mode"), i18n.T("[ctrl+t] full"), i18n.T("[esc] close"))
	parts = append(parts, "")
	parts = append(parts, wrapParts(hint, textW, "  ")...)
	return popupBox(inner, strings.Join(parts, "\n"))
}

func (p *shelfPopup) moveSel(d int) {
	n := p.sel + d
	if hi := len(p.visibleIdx()) - 1; n > hi {
		n = hi
	}
	if n < 0 {
		n = 0
	}
	p.sel = n
}

// update handles one key while the shelf switcher is open (the overlay contract).
// Navigation-first; `/` enters a filter sub-mode (mirrors bookmarkPopup).

func (p *shelfPopup) update(m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	if m.running {
		// B1: the switcher stays visible during a restore WriteFile op but must be
		// inert — a keypress here must not launch a second op.
		return m, nil
	}
	if p.filtering {
		if nm, nq, handled, commit := m.recallUpdate(scopeShelf, msg, p.filter); handled {
			m = nm
			p.filter, p.sel = nq, 0
			if commit {
				p.filtering = false
				return m.recordSearch(scopeShelf, p.filter)
			}
			return m, nil
		} else {
			m = nm
		}
		// Arrows/pages move the selection live while typing (no cursor reset),
		// like the commit filter; j/k stay query text.
		if filterMotion(msg, p.moveSel, popupFilterPage) {
			return m, nil
		}
		switch msg.Type {
		case tea.KeyEsc:
			p.filtering, p.filter, p.sel = false, "", 0
		case tea.KeyEnter:
			p.filtering = false
			return m.recordSearch(scopeShelf, p.filter)
		case tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete:
			if r := []rune(p.filter); len(r) > 0 {
				p.filter = string(r[:len(r)-1])
				p.sel = 0
			}
		case tea.KeyRunes:
			p.filter += string(msg.Runes)
			p.sel = 0
		}
		return m, nil
	}
	switch msg.String() {
	case "ctrl+w":
		p.mode = p.mode.next()
		p.hscroll = 0
		return m, nil
	case "shift+left":
		if p.mode == modeScroll && p.hscroll > 0 {
			if p.hscroll -= m.hscrollStep(); p.hscroll < 0 {
				p.hscroll = 0
			}
		}
		return m, nil
	case "shift+right":
		if p.mode == modeScroll {
			p.hscroll += m.hscrollStep()
		}
		return m, nil
	}
	switch msg.Type {
	case tea.KeyEsc:
		m.pickGen++         // invalidate an in-flight cherry-pick probe
		m.entryCompareGen++ // invalidate an in-flight commit-entry compare resolve
		m = m.popLayer()
	case tea.KeyEnter:
		m.pickGen++         // every enter path leaves or re-stacks the switcher; drop an in-flight probe
		m.entryCompareGen++ // ditto for a commit-entry compare resolve
		e, ok := p.selected()
		if !ok {
			return m, nil
		}
		if p.compareEntry != nil || p.compareRef != nil {
			if nm, blocked := m.fileSetCompareNotice(e); blocked {
				return nm, nil
			}
		}
		if p.compareEntry != nil {
			if second, ok := m.shelfEntryLink(e); ok && p.compareLink != "" {
				// The cross flow, on links — see the bookmark switcher's twin.
				commits := []entrySide{*p.compareEntry}
				if e.IsCommit() {
					if sameEntryCommit(*p.compareEntry, shelfEntrySide(e)) {
						m.statusMsg = i18n.T("select a different commit to compare against")
						return m, nil
					}
					commits = append(commits, shelfEntrySide(e))
				}
				return m.startCrossCompare(p.compareLink, second, commits...)
			}
			if !e.IsCommit() {
				m.statusMsg = i18n.T("cannot compare a commit against a file")
				return m, nil
			}
			return m.startEntryCompare(*p.compareEntry, shelfEntrySide(e))
		}
		if p.compareRef != nil {
			if e.IsCommit() {
				if second, ok := m.shelfEntryLink(e); ok && p.compareLink != "" {
					return m.startCrossCompare(p.compareLink, second, shelfEntrySide(e))
				}
				m.statusMsg = i18n.T("cannot compare a file against a shelved commit")
				return m, nil
			}
			return m.openCompareFocusedVsShelf(*p.compareRef, p.compareLabel, e)
		}
		if e.IsArchive() {
			// Browse the shelved commit's / file set's frozen files in the
			// files view; each row diffs/copies against the working tree from
			// there. The files view is not a layer, so the switcher is parked
			// (not cleared) and esc/l on the tree returns to it.
			return m.handOffToFilesView(func(m Model) (Model, tea.Cmd) {
				return m.openShelfCommitFiles(e)
			})
		}
		return m.openShelfCompareEntry(e)
	case tea.KeyUp:
		p.moveSel(-1)
	case tea.KeyDown:
		p.moveSel(1)
	case tea.KeyPgUp:
		p.moveSel(-popupFilterPage)
	case tea.KeyPgDown:
		p.moveSel(popupFilterPage)
	case tea.KeyRunes:
		switch msg.String() {
		case "?":
			// Open the compact cheat sheet over the still-open switcher; esc
			// closes it and returns here (contentPopup's esc just nils itself).
			m = m.pushLayer(newContentPopup(shelfSwitcherHelpTitle(), shelfSwitcherHelp(p.inCompareMode())))
			return m, nil
		case "/":
			p.filtering = true
			m = m.recallReset()
		case "k":
			p.moveSel(-1)
		case "j":
			p.moveSel(1)
		case "x":
			if p.inCompareMode() {
				return m, nil
			}
			return m.shelfPopupRemovePrompt()
		case "p":
			if p.inCompareMode() {
				return m, nil
			}
			if nm, blocked := m.commitShelfNotice(p); blocked {
				return nm, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			return m.openShelfRestore(e)
		case "n":
			if p.inCompareMode() {
				return m, nil
			}
			return m, m.shelfNotesCmd(p)
		case "m":
			if p.inCompareMode() {
				return m, nil
			}
			return m.shelfPopupMark()
		case "c":
			if p.inCompareMode() {
				return m, nil
			}
			return m.shelfCompareAgainstBookmark()
		case "e":
			if p.inCompareMode() {
				return m, nil
			}
			if nm, blocked := m.commitShelfNotice(p); blocked {
				return nm, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			svc, id, name := m.svc, e.ID, e.Origin.Path
			return m, m.openInEditorCmd(name, func(ctx context.Context) ([]byte, error) {
				return svc.ShelfBlob(ctx, id)
			})
		case "t":
			if p.inCompareMode() {
				return m, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			return m.startTempExportShelf(e)
		case "a":
			if p.inCompareMode() {
				return m, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			if !e.IsCommit() {
				m.statusMsg = i18n.T("cherry-pick: only for a shelved commit")
				return m, nil
			}
			return m.startPickCommit(pickTarget{
				sha:     e.Origin.Commit,
				shelfID: e.ID, hasPatch: e.PatchSHA != "",
			})
		case "L":
			// Copy this row's gg:// link: the entry's ORIGIN address plus ?shelf=<id>; for a file captured
			// from the working tree that hint is the only content source (spec §3.3).
			// Inert while picking a compare target, like every other action key.
			if p.inCompareMode() {
				return m, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			text, ok := m.shelfEntryLink(e)
			if !ok {
				m.statusMsg = i18n.T("▸ no gg link for this place")
				return m, nil
			}
			return m, m.copyToClipboardCmd(i18n.T("Copied link: %s", text), text)
		case "y":
			if p.inCompareMode() {
				return m, nil
			}
			if nm, blocked := m.commitShelfNotice(p); blocked {
				return nm, nil
			}
			e, ok := p.selected()
			if !ok {
				return m, nil
			}
			return m.copyFilePrompt(e.Origin.Worktree, e.Origin.Path)
		}
	}
	return m, nil
}

// commitShelfNotice sets a "not for a shelved commit / file set" status and
// reports true when the highlighted entry is an archive (a path-less tar
// payload), so the caller can no-op a file-only key (diff / restore / editor /
// mark / vs-bookmark) instead of treating the tar as a file — the empty origin
// path would otherwise resolve to the worktree root ("is a directory").
// Mirrors commitBookmarkNotice; [t] temp export and [x] remove stay available.
func (m Model) commitShelfNotice(p *shelfPopup) (Model, bool) {
	if e, ok := p.selected(); ok && e.IsArchive() {
		m.statusMsg = i18n.T("not available for a shelved commit or file set — enter browses its files, [t] copies them to a temp dir")
		return m, true
	}
	return m, false
}

// fileSetCompareNotice refuses the sha-based compare lanes for a shelved FILE
// SET: those are defined over commit entries (a sha on each side) or single
// file blobs, and a set is neither. enter still diffs its members against the
// working tree.
func (m Model) fileSetCompareNotice(es ...model.ShelfEntry) (Model, bool) {
	for _, e := range es {
		if e.IsArchive() && !e.IsCommit() {
			m.statusMsg = i18n.T("compare is not available for a shelved file set — enter browses its files against the working tree")
			return m, true
		}
	}
	return m, false
}

func (m Model) shelfPopupRemovePrompt() (Model, tea.Cmd) {
	p := m.shelfSwitcher()
	if p == nil {
		return m, nil
	}
	e, ok := p.selected()
	if !ok {
		return m, nil
	}
	// Leave the switcher on the stack: the modal renders above it; Cancel reveals
	// it, Remove refreshes it in place via the shelf-loaded reload.
	m.modal = &decisionState{
		repo: "", // not repository state
		req: engine.DecisionRequest{
			ID:      "shelf-remove",
			Prompt:  i18n.T("Remove %s from the shelf? (the frozen copy is destroyed)", e.Origin.Path),
			Options: []string{"Remove", "Cancel"},
		},
		sel: 1, // default highlight = Cancel
		onResolve: func(m Model, opt string) (tea.Model, tea.Cmd) {
			if opt == "Remove" {
				return m, m.shelfRemoveCmd(e.ID)
			}
			return m, nil
		},
	}
	return m, nil
}

// shelfPopupMark records the first mark, or diffs the two entries on the second
// press on a different entry (mirrors bookmarkMark).
func (m Model) shelfPopupMark() (Model, tea.Cmd) {
	p := m.shelfSwitcher()
	if p == nil {
		return m, nil
	}
	e, ok := p.selected()
	if !ok {
		return m, nil
	}
	if p.markID == "" || p.markID == e.ID {
		if p.markID == e.ID {
			p.markID = ""
		} else {
			p.markID = e.ID
		}
		return m, nil
	}
	a, okA := m.shelfEntryByID(p.markID)
	b, okB := m.shelfEntryByID(e.ID)
	if !okA || !okB {
		return m, nil
	}
	if nm, blocked := m.fileSetCompareNotice(a, b); blocked {
		return nm, nil
	}
	switch {
	case a.IsCommit() && b.IsCommit():
		return m.startEntryCompare(shelfEntrySide(a), shelfEntrySide(b))
	case a.IsCommit() != b.IsCommit():
		m.statusMsg = i18n.T("marked entries are different kinds — mark two files or two commits")
		return m, nil
	}
	return m.openShelfCompareTwoEntries(a, b)
}

// shelfCompareAgainstBookmark: the highlighted entry becomes the left side, then
// the bookmark popup opens in compare mode to pick the right side.
func (m Model) shelfCompareAgainstBookmark() (Model, tea.Cmd) {
	p := m.shelfSwitcher()
	if p == nil {
		return m, nil
	}
	e, ok := p.selected()
	if !ok {
		return m, nil
	}
	if nm, blocked := m.fileSetCompareNotice(e); blocked {
		return nm, nil
	}
	link, _ := m.shelfEntryLink(e) // "" = no link form: the second pick keeps the endpoint flow
	if e.IsCommit() {
		side := shelfEntrySide(e)
		m.pendingCompare = &pendingCompare{entry: &side, link: link, label: side.label, target: compareBookmark}
		return m, m.loadBookmarksCmd()
	}
	ref := model.FileRef{Source: model.SourceShelf, Locator: e.ID, Path: e.Origin.Path}
	// Keep this switcher on the stack: the bookmark picker is pushed on top so esc
	// in it returns here (the diff on a pick clears both via openPickerDiff).
	m.pendingCompare = &pendingCompare{ref: ref, link: link, label: i18n.T("shelf #%s", shortShelf(e)), target: compareBookmark}
	return m, m.loadBookmarksCmd()
}
