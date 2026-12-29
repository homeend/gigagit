package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/homeend/gigagit/internal/agentinit"
)

// User report 2026-12-29: rows were cut at 52 columns with half the screen
// free. The window is as wide as its longest row; a filter keeps the width; a
// terminal too narrow still gets a box that fits, its rows cut.
func TestSettingsMenuFitsItsRows(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 200, 60
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	box := ansi.Strip(p.box(m))
	for i := range settingsMenu {
		if row := settingsRow(settingsTitleWidth(), i, settingsMenuValue(m, i)); !strings.Contains(box, row) {
			t.Errorf("cut: %q", row)
		}
	}
	wide := lipgloss.Width(box)
	p.query = "theme"
	if got := lipgloss.Width(p.box(m)); got != wide {
		t.Errorf("a filter resized the box: %d, was %d", got, wide)
	}
	p.query = ""
	m.width = 60
	if got := lipgloss.Width(p.box(m)); got > 60 {
		t.Errorf("the box is %d wide on a 60-column terminal", got)
	}
}

func TestAgentPickerFitsItsRows(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 200, 50
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	d := agentinit.Detection{Agent: agentinit.Agent{Label: strings.Repeat("a long agent name ", 5) + "end"}}
	p.picker, p.dets, p.checked = true, []agentinit.Detection{d}, []bool{false}
	if row := agentPickerRow("[ ]", d); !strings.Contains(ansi.Strip(p.box(m)), row) {
		t.Errorf("cut: %q", row)
	}
}

// Every option is in exactly one group, "…" marks exactly those that leave the
// menu, and no heading is ever the cursor's.
func TestSettingsGroups(t *testing.T) {
	seen := map[string]bool{}
	for i, e := range settingsMenu {
		if seen[e] {
			t.Errorf("%q is listed twice", e)
		}
		seen[e] = true
		if got := strings.HasSuffix(settingsRowTitle(e), "…"); got != settingsOpensWindow[e] {
			t.Errorf("%q: … = %v", e, got)
		}
		if settingsGroupAt[i] == "" {
			t.Errorf("%q has no group", e)
		}
	}
	m := loadedModel(t)
	m.width, m.height = 200, 60
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	box := ansi.Strip(p.box(m))
	at := -1
	for _, g := range settingsGroups {
		i := strings.Index(box, "║  "+g.name+" ")
		if i <= at {
			t.Errorf("heading %q missing or out of order", g.name)
		}
		at = i
	}
	if !strings.Contains(box, "> Theme ") {
		t.Errorf("the cursor starts on the first option:\n%s", box)
	}
}

// A group's name keeps the whole group; the cursor goes to the option that
// matches by itself.
func TestSettingsFilterByGroup(t *testing.T) {
	_, p := settingsType(t, "log")
	vis := visibleEntries(p)
	if len(vis) != 3 || vis[p.menuSel] != settingsMenuOpLog {
		t.Fatalf("visible %v, cursor %d", vis, p.menuSel)
	}
}

// A terminal too short scrolls the list: the box fits and the cursor's row and
// the footer stay in view.
func TestSettingsMenuScrolls(t *testing.T) {
	m := loadedModel(t)
	m.width, m.height = 120, 24
	m, _ = m.openSettings()
	p := layerOf[*settingsPopup](m)
	for i := range settingsMenu {
		p.menuSel = i
		box := ansi.Strip(p.box(m))
		if pos := fmt.Sprintf("%d/%d", i+1, len(settingsMenu)); !strings.Contains(box, pos) {
			t.Fatalf("no position %s", pos)
		}
		if h := lipgloss.Height(box); h > 24 {
			t.Fatalf("the box is %d rows high", h)
		}
		if !strings.Contains(box, "> "+settingsRowTitle(settingsMenu[i])) || !strings.Contains(box, "[esc]") {
			t.Fatalf("row %q or the footer is out of view:\n%s", settingsMenu[i], box)
		}
	}
}

// User report 2026-12-30: "/" went into the filter as text and matched
// nothing. It opens the filter, as everywhere else, and is not part of it.
func TestSettingsSlashOpensTheFilter(t *testing.T) {
	m, p := settingsType(t, "/")
	if p.query != "" || len(p.visibleMenu()) != len(settingsMenu) || !strings.Contains(ansi.Strip(p.box(m)), "Settings  █") {
		t.Fatalf("query %q", p.query)
	}
	m, _ = send(m, keyType(tea.KeyEsc))
	if p.filterOpen || layerOf[*settingsPopup](m) == nil {
		t.Fatal("esc closes the filter first")
	}
	if _, p = settingsType(t, "/theme"); p.query != "theme" || len(p.visibleMenu()) != 2 {
		t.Fatalf("query %q, %v", p.query, visibleEntries(p))
	}
}
