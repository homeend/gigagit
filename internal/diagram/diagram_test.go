package diagram

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/homeend/gigagit/internal/markdown"
)

const flow = "graph LR\nA[Start] --> B[Done]\n"

func TestKindIsTheOneRule(t *testing.T) {
	t.Parallel()
	for lang, want := range map[string]string{
		"mermaid": Mermaid, "Mermaid": Mermaid, "mmd": Mermaid,
		"plantuml": PlantUML, "PUML": PlantUML,
		"go": "", "": "", "uml": "", "mermaidx": "",
	} {
		if got := Kind(lang); got != want {
			t.Errorf("Kind(%q) = %q, want %q", lang, got, want)
		}
	}
}

func TestMermaidFlowchartAndSequenceAreDrawnAsText(t *testing.T) {
	t.Parallel()
	d := Draw(context.Background(), Mermaid, flow, Options{})
	if !d.OK() || !strings.Contains(strings.Join(d.Lines, "\n"), "Start") || !strings.Contains(strings.Join(d.Lines, "\n"), "Done") {
		t.Fatalf("flowchart not drawn: %+v", d)
	}
	for _, l := range d.Lines {
		if strings.ContainsAny(l, "\x1b\t\r") || l != strings.TrimRight(l, " ") {
			t.Fatalf("row not clean: %q", l)
		}
	}
	s := Draw(context.Background(), Mermaid, "sequenceDiagram\nAlice->>Bob: Hello\n", Options{})
	if !s.OK() || !strings.Contains(strings.Join(s.Lines, "\n"), "Hello") {
		t.Fatalf("sequence not drawn: %+v", s)
	}
}

func TestMermaidTypeTheLibraryLacksKeepsItsSource(t *testing.T) {
	t.Parallel()
	d := Draw(context.Background(), Mermaid, "classDiagram\nA <|-- B\n", Options{})
	if d.OK() || d.Reason != Unsupported {
		t.Fatalf("want Unsupported, got %+v", d)
	}
	if Note(d) == "" {
		t.Fatal("a refusal has a note")
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()
	if d := Draw(context.Background(), Mermaid, "graph LR\n"+strings.Repeat("%% x\n", MaxSource/5+1), Options{}); d.Reason != TooLarge {
		t.Fatalf("an oversized source: %+v", d)
	}
	if d := Draw(context.Background(), Mermaid, "  \n", Options{}); d.OK() {
		t.Fatalf("an empty fence drew: %+v", d)
	}
	if d := textDrawing(strings.Repeat("x\n", MaxRows+1)); d.Reason != TooLarge {
		t.Fatalf("too many rows: %+v", d.Reason)
	}
	if d := textDrawing(strings.Repeat("x", MaxCols+1)); d.Reason != TooLarge {
		t.Fatalf("too many columns: %+v", d.Reason)
	}
}

func TestTextDrawingCleansWhatADrawerPrints(t *testing.T) {
	t.Parallel()
	d := textDrawing("\n\n   \x1b[31mA\x1b[0m──B  \r\n   │\x07\n\n")
	if got := strings.Join(d.Lines, "|"); got != "A──B|│" {
		t.Fatalf("rows = %q", got)
	}
}

func TestADrawingIsRemembered(t *testing.T) {
	t.Parallel()
	src := "graph LR\nRemember --> Me\n"
	if _, ok := Lookup(Mermaid, src, Options{Width: 77}); ok {
		t.Fatal("known before it was drawn")
	}
	Draw(context.Background(), Mermaid, src, Options{Width: 77})
	if d, ok := Lookup(Mermaid, src, Options{Width: 77}); !ok || !d.OK() {
		t.Fatalf("not remembered: %+v %v", d, ok)
	}
}

func TestACancelledDrawIsNotRemembered(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := "graph LR\nCancelled --> Draw\n"
	Draw(ctx, Mermaid, src, Options{})
	if d, ok := Lookup(Mermaid, src, Options{}); ok && !d.OK() {
		t.Fatalf("a cancelled draw left a refusal behind: %+v", d)
	}
}

const mdDoc = "# T\n\n```mermaid\ngraph LR\nA --> B\n```\n\n- item\n\n  ```mermaid\n  graph LR\n  C --> D\n  ```\n\n> ```go\n> x := 1\n> ```\n"

func TestFencesFindsNestedDiagramsAndReplaceDrawsThem(t *testing.T) {
	t.Parallel()
	doc := markdown.ParseWith(mdDoc, markdown.Options{Lines: true})
	fs := Fences(doc)
	if len(fs) != 2 || fs[0].Src != "graph LR\nA --> B" || fs[1].Src != "graph LR\nC --> D" {
		t.Fatalf("fences = %+v", fs)
	}
	if fs[0].Line != 3 || fs[0].End != 6 {
		t.Fatalf("first fence lines %d-%d, want 3-6", fs[0].Line, fs[0].End)
	}
	DrawAll(context.Background(), fs, Options{}, nil)
	p := &Picked{}
	out := Replace(doc, p.Pick)
	if p.Missed != 0 || len(p.Notes) != 0 {
		t.Fatalf("picked: %+v", p)
	}
	got := Fences(out)
	if len(got) != 0 {
		t.Fatalf("drawn fences still listed: %+v", got)
	}
	b := out.Blocks[1]
	if b.Diagram != Mermaid || b.Lang != "" || len(b.Lines) == 0 || len(b.RowLines) != len(b.Lines) {
		t.Fatalf("block = %+v", b)
	}
	for _, sp := range b.RowLines {
		if sp.Line != 3 || sp.End != 6 {
			t.Fatalf("a drawn row names %d-%d, want the fence 3-6", sp.Line, sp.End)
		}
	}
	// the doc handed in is untouched
	if doc.Blocks[1].Diagram != "" || doc.Blocks[1].Lang != "mermaid" {
		t.Fatal("Replace changed its input")
	}
	if nested := doc.Blocks[2].Items[0].Blocks; nested[len(nested)-1].Diagram != "" {
		t.Fatal("Replace changed a nested block of its input")
	}
	if nested := out.Blocks[2].Items[0].Blocks; nested[len(nested)-1].Diagram != Mermaid {
		t.Fatal("the nested fence was not drawn")
	}
}

func TestPickedStopsAtTheLimitAndCountsWhatIsNotDrawnYet(t *testing.T) {
	t.Parallel()
	p := &Picked{Options: Options{Width: 3}}
	for i := 0; i < MaxPerDoc+2; i++ {
		p.Pick(Fence{Kind: Mermaid, Src: "graph LR\nNever --> Drawn"})
	}
	if p.Missed != MaxPerDoc || len(p.Notes) != 2 || p.Notes[0].Reason != TooMany {
		t.Fatalf("picked = missed %d notes %+v", p.Missed, p.Notes)
	}
}

// ---- PlantUML, against a stand-in program ----

// standIn writes a shell script that plays plantuml: it reports version, and
// on -pipe writes what it was run with (profile, directory listing, args) and
// its stdin back as "text".
func standIn(t *testing.T, version, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "plantuml")
	script := "#!/bin/sh\nif [ \"$1\" = \"-version\" ]; then echo \"PlantUML version " + version + " (x)\"; exit 0; fi\n" + body
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := plantumlProgram
	plantumlProgram = p
	Reset()
	t.Cleanup(func() { plantumlProgram = old; Reset() })
}

func TestPlantUMLRunsSandboxedInAnEmptyDirectory(t *testing.T) {
	standIn(t, "1.2026.10", `echo "profile=$PLANTUML_SECURITY_PROFILE"; echo "files=$(ls -A | wc -l | tr -d ' ')"; echo "args=$*"; cat`)
	d := Draw(context.Background(), PlantUML, "Alice -> Bob: hi", Options{})
	got := strings.Join(d.Lines, "\n")
	for _, want := range []string{"profile=SANDBOX", "files=0", "args=-pipe -charset UTF-8 -tutxt", "@startuml", "Alice -> Bob: hi", "@enduml"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPlantUMLOlderThanTheFloorIsRefusedNotRun(t *testing.T) {
	standIn(t, "1.2020.02", `echo ran > "`+filepath.Join(t.TempDir(), "ran")+`"; cat`)
	d := Draw(context.Background(), PlantUML, "Alice -> Bob: hi", Options{})
	if d.Reason != ToolOld || d.Detail != "1.2020.2" {
		t.Fatalf("want ToolOld 1.2020.2, got %+v", d)
	}
}

func TestPlantUMLMissing(t *testing.T) {
	old := plantumlProgram
	plantumlProgram = filepath.Join(t.TempDir(), "no-such-plantuml")
	Reset()
	t.Cleanup(func() { plantumlProgram = old; Reset() })
	if d := Draw(context.Background(), PlantUML, "Alice -> Bob: hi", Options{}); d.Reason != ToolMissing {
		t.Fatalf("want ToolMissing, got %+v", d)
	}
}

func TestPlantUMLErrorKeepsTheSourceAndSaysWhy(t *testing.T) {
	standIn(t, "1.2026.10", `cat >/dev/null; echo ERROR >&2; echo 2 >&2; echo "Syntax Error?" >&2; echo "an error picture"; exit 200`)
	d := Draw(context.Background(), PlantUML, "Alice -> Bob: hi", Options{})
	if d.OK() || d.Reason != Failed || d.Detail != "line 2: Syntax Error?" {
		t.Fatalf("got %+v", d)
	}
}

func TestPlantUMLAsTextIsSequenceDiagramsOnly(t *testing.T) {
	standIn(t, "1.2026.10", `cat`)
	for src, seq := range map[string]bool{
		"Alice -> Bob: hi":                            true,
		"@startuml\nparticipant A\nA -> B\n@enduml":   true,
		"' note\nskinparam x y\nactor U\nU --> S: go": true,
		"class A\nclass B\nA <|-- B":                  false,
		"start\n:step;\nstop":                         false,
		"@startmindmap\n* root\n@endmindmap":          false,
		"[*] --> State1":                              false,
	} {
		d := Draw(context.Background(), PlantUML, src, Options{Format: Text})
		if got := d.Reason != SequenceOnly; got != seq {
			t.Errorf("%q: drawn as text = %v, want %v (%+v)", src, got, seq, d.Reason)
		}
	}
}

func TestPlantUMLPictureMustBeAPlainSVG(t *testing.T) {
	standIn(t, "1.2026.10", `cat >/dev/null; case "$*" in *tsvg*) echo '<svg xmlns="http://www.w3.org/2000/svg"><script>x</script></svg>';; esac`)
	if d := Draw(context.Background(), PlantUML, "class A", Options{Format: Picture}); d.OK() {
		t.Fatalf("a picture with a script was accepted: %+v", d)
	}
	standIn(t, "1.2026.10", `cat >/dev/null; echo '<svg xmlns="http://www.w3.org/2000/svg"><text>A</text></svg>'`)
	d := Draw(context.Background(), PlantUML, "class A", Options{Format: Picture})
	if !d.OK() || !strings.HasPrefix(d.SVG, "<svg") {
		t.Fatalf("a plain picture was refused: %+v", d)
	}
}

func TestPlantUMLOutputIsCapped(t *testing.T) {
	standIn(t, "1.2026.10", `cat >/dev/null; head -c 3000000 /dev/zero | tr '\0' 'x'`)
	if d := Draw(context.Background(), PlantUML, "class A", Options{Format: Picture}); d.Reason != TooLarge {
		t.Fatalf("want TooLarge, got %+v", d.Reason)
	}
}

func TestParseVersion(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][3]int{
		"PlantUML version 1.2020.02 (Sun Mar 01)": {1, 2020, 2},
		"1:1.2020.2+ds-6build1":                   {1, 2020, 2},
		"PlantUML version 1.2026.10 (x)":          {1, 2026, 10},
	} {
		if got, ok := parseVersion(in); !ok || got != want {
			t.Errorf("parseVersion(%q) = %v %v", in, got, ok)
		}
	}
	if _, ok := parseVersion("no version here"); ok {
		t.Error("a version out of nothing")
	}
	if !versionLess([3]int{1, 2020, 2}, plantumlFloor) || versionLess([3]int{1, 2020, 26}, plantumlFloor) || versionLess([3]int{1, 2026, 1}, plantumlFloor) {
		t.Error("the floor compares wrong")
	}
}

func TestInstallCommandOffersOnlyWhatWouldWork(t *testing.T) {
	oldLook, oldOS, oldWSL, oldApt, oldScoop := lookPath, goos, isWSL, aptCandidate, scoopExtras
	t.Cleanup(func() { lookPath, goos, isWSL, aptCandidate, scoopExtras = oldLook, oldOS, oldWSL, oldApt, oldScoop })
	with := func(os string, tools string, wsl bool, apt string, extras bool) string {
		goos = os
		lookPath = func(name string) (string, error) {
			if strings.Contains(" "+tools+" ", " "+name+" ") {
				return "/x/" + name, nil
			}
			return "", os2err
		}
		isWSL = func() bool { return wsl }
		aptCandidate = func(context.Context) string { return apt }
		scoopExtras = func() bool { return extras }
		argv, err := InstallCommand(context.Background())
		if err != nil {
			return ""
		}
		return strings.Join(argv, " ")
	}
	cases := []struct {
		name, os, tools string
		wsl             bool
		apt             string
		extras          bool
		want            string
	}{
		{"mac brew", "darwin", "brew", false, "", false, "brew install plantuml"},
		{"mac bare", "darwin", "", false, "", false, ""},
		{"linux brew wins", "linux", "brew apt-get apt-cache", false, "1:1.2026.1", false, "brew install plantuml"},
		{"linux apt new enough", "linux", "apt-get apt-cache", false, "1:1.2024.6+ds-1", false, "sudo apt-get install plantuml"},
		{"linux apt too old", "linux", "apt-get apt-cache", false, "1:1.2020.2+ds-6build1", false, ""},
		{"wsl never scoop", "linux", "scoop", true, "", true, ""},
		{"windows scoop with extras", "windows", "scoop", false, "", true, "scoop install extras/plantuml"},
		{"windows scoop without extras", "windows", "scoop", false, "", false, ""},
	}
	for _, c := range cases {
		if got := with(c.os, c.tools, c.wsl, c.apt, c.extras); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

var os2err = os.ErrNotExist

func FuzzDrawMermaid(f *testing.F) {
	for _, s := range []string{flow, "sequenceDiagram\nA->>B: x\n", "erDiagram\nA ||--o{ B : has\n", "graph TD\nsubgraph s\nA\nend\n", "---\ntitle: t\n---\ngraph LR\nA-->A\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 2000 {
			return
		}
		d := draw(context.Background(), Mermaid, src, Options{Width: 60})
		if d.OK() {
			for _, l := range d.Lines {
				if strings.ContainsAny(l, "\x1b\n\r\t") {
					t.Fatalf("unclean row %q", l)
				}
			}
		} else if d.Reason == Drew {
			t.Fatalf("neither drawn nor refused: %+v", d)
		}
	})
}

// TestRealPlantUML runs the real program when GG_PLANTUML_REAL names it (a
// wrapper around the jar): the sandbox must hold against a file include.
func TestRealPlantUML(t *testing.T) {
	prog := os.Getenv("GG_PLANTUML_REAL")
	if prog == "" {
		t.Skip("set GG_PLANTUML_REAL to a plantuml program to run this")
	}
	old := plantumlProgram
	plantumlProgram = prog
	Reset()
	t.Cleanup(func() { plantumlProgram = old; Reset() })
	secret := filepath.Join(t.TempDir(), "part.puml")
	if err := os.WriteFile(secret, []byte("Zed -> Yan: secret-from-file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := PlantUMLTool(context.Background())
	t.Logf("tool: %+v", tool)
	inc := Draw(context.Background(), PlantUML, "!include "+secret+"\nAlice -> Bob: hi", Options{})
	if strings.Contains(strings.Join(inc.Lines, "\n"), "secret-from-file") {
		t.Fatalf("the sandbox let an include through:\n%s", strings.Join(inc.Lines, "\n"))
	}
	if !tool.Usable {
		if inc.Reason != ToolOld {
			t.Fatalf("an unusable tool ran: %+v", inc)
		}
		return
	}
	seq := Draw(context.Background(), PlantUML, "Alice -> Bob: hello", Options{})
	if !seq.OK() || !strings.Contains(strings.Join(seq.Lines, "\n"), "hello") {
		t.Fatalf("sequence as text: %+v", seq)
	}
	pic := Draw(context.Background(), PlantUML, "class A\nclass B\nA <|-- B", Options{Format: Picture})
	if !pic.OK() || !strings.Contains(pic.SVG, "<svg") {
		t.Fatalf("class as a picture: %+v", pic.Reason)
	}
	bad := Draw(context.Background(), PlantUML, "Alice -> : broken ((\nclass", Options{})
	if bad.OK() {
		t.Fatalf("a broken source drew: %v", bad.Lines)
	}
	t.Logf("error note: %s", Note(bad))
}
