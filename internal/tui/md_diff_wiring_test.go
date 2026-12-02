package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestMKeyOpensRenderedViewOrSaysWhy(t *testing.T) {
	t.Parallel()
	nm, _ := mdModelFor("spec.md", "old\n", "new\n", 100, 30).updateDiffViewKey(keyMsg("M"))
	if _, ok := nm.(Model).topLayer().(*mdDiffLayer); !ok {
		t.Fatalf("M on spec.md: top layer %T", nm.(Model).topLayer())
	}
	nm, _ = mdModelFor("a.go", "old\n", "new\n", 100, 30).updateDiffViewKey(keyMsg("M"))
	m := nm.(Model)
	if _, ok := m.topLayer().(*diffView); !ok || m.diffNotice == "" {
		t.Fatalf("M on a.go: top layer %T, notice %q", m.topLayer(), m.diffNotice)
	}
}

func TestRenderedMarkdownMenuRow(t *testing.T) {
	t.Parallel()
	m := mdModelFor("spec.md", "old\n", "new\n", 100, 30)
	row, ok := rowByID(availableActions(m), "diff-rendered")
	if !ok || row.key != "M" {
		t.Fatalf("no Rendered markdown row on a markdown diff (%+v)", row)
	}
	nm, _ := row.run(m)
	if _, ok := nm.(Model).topLayer().(*mdDiffLayer); !ok {
		t.Fatalf("the row opened %T", nm.(Model).topLayer())
	}
	if _, ok := rowByID(availableActions(mdModelFor("a.go", "old\n", "new\n", 100, 30)), "diff-rendered"); ok {
		t.Fatal("the row is offered on a.go")
	}
}

func TestRenderedViewWheelScrolls(t *testing.T) {
	t.Parallel()
	m, l := mdLayerFor(t, paras(60)+"old\n", paras(60)+"new\n", 100, 20)
	nm, _ := m.handleMouse(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if l.offset != m.wheelStep() {
		t.Fatalf("offset = %d, want %d", l.offset, m.wheelStep())
	}
	nm.(Model).handleMouse(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	if l.offset != 0 {
		t.Fatalf("offset = %d after wheel up", l.offset)
	}
}

func TestRenderedViewRemembersChoices(t *testing.T) {
	t.Parallel()
	m := tempPromptStore(t, mdModelFor("spec.md", "old\n", "new\n", 100, 30))
	m, _ = m.openMdDiff()
	l := m.topLayer().(*mdDiffLayer)
	if l.pref.Single || l.pref.Marks || l.pref.Partial {
		t.Fatalf("first open: %+v", l.pref)
	}
	m = mdKey(m, l, "tab", "m", "esc")
	m, _ = m.openMdDiff()
	l = m.topLayer().(*mdDiffLayer)
	if !l.pref.Single || !l.pref.Marks || l.pref.Partial {
		t.Fatalf("reopened: %+v", l.pref)
	}
}

func TestHelpNamesTheRenderedView(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for _, ln := range helpContent() {
		b.WriteString(ln.text + "\n")
	}
	for _, want := range []string{"Rendered markdown diff (M)", "\nM  "} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
