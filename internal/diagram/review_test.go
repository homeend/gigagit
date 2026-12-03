package diagram

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain lets this test binary play the child drawer: drawMermaidChild
// starts it with GG_DIAGRAM_TEST_CHILD=1.
func TestMain(m *testing.M) {
	if os.Getenv("GG_DIAGRAM_TEST_CHILD") == "1" {
		os.Exit(MermaidChild(os.Stdin, os.Stdout))
	}
	os.Exit(m.Run())
}

// hostileGraph is the review's finding: 1000 crossing edges, ~14 KB. Drawn
// in-process it ran half a minute past its "time limit" and reached 34 GB.
func hostileGraph() string {
	var b strings.Builder
	b.WriteString("graph TD\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&b, "N%d --> N%d\n", i, (i*7+3)%1000)
	}
	return b.String()
}

func withChild(t *testing.T) {
	t.Helper()
	t.Setenv("GG_DIAGRAM_TEST_CHILD", "1")
	old := mermaidChild
	mermaidChild = []string{os.Args[0]}
	t.Cleanup(func() { mermaidChild = old })
}

func TestMermaidChildDrawsAndEndsAHostileGraph(t *testing.T) {
	withChild(t)
	d := draw(context.Background(), Mermaid, "graph LR\nChild --> Drawn\n", Options{Width: 80})
	if !d.OK() || !strings.Contains(strings.Join(d.Lines, "\n"), "Child") {
		t.Fatalf("the child did not draw: %+v", d)
	}
	if u := draw(context.Background(), Mermaid, "classDiagram\nA <|-- B\n", Options{}); u.Reason != Unsupported {
		t.Fatalf("a refusal did not come back through the child: %+v", u)
	}
	start := time.Now()
	h := draw(context.Background(), Mermaid, hostileGraph(), Options{Width: 80})
	if h.OK() || (h.Reason != TooLarge && h.Reason != TimedOut) {
		t.Fatalf("the hostile graph: %+v", h.Reason)
	}
	if took := time.Since(start); took > mermaidLimit+3*time.Second {
		t.Fatalf("the hostile graph held gg for %s", took)
	}
	// and nothing of it is left running in THIS process
	if n := mermaidRunning.Load(); n != 0 {
		t.Fatalf("%d in-process drawings in flight", n)
	}
}

func TestMermaidSourceHasItsOwnSmallerCap(t *testing.T) {
	t.Parallel()
	src := "graph LR\nA --> B\n" + strings.Repeat("%% pad\n", MaxMermaid/7+1)
	if d := draw(context.Background(), Mermaid, src, Options{}); d.Reason != TooLarge {
		t.Fatalf("a Mermaid source past its cap: %+v", d.Reason)
	}
}

// A pass reads its own results even when the cache is full of other things
// (review: a full cache was wiped mid-pass and the pass lost 6 of 24).
func TestAPassKeepsItsResultsWhateverTheCacheHolds(t *testing.T) {
	for i := 0; i < cacheMaxEntries+40; i++ {
		remember(cacheKey{kind: Mermaid, src: fmt.Sprintf("filler %d", i)}, Drawn{Lines: []string{"x"}})
	}
	var fences []Fence
	for i := 0; i < MaxPerDoc; i++ {
		fences = append(fences, Fence{Kind: Mermaid, Src: fmt.Sprintf("graph LR\nPass%d --> Keeps", i)})
	}
	res := DrawAll(context.Background(), fences, Options{}, nil)
	p := &Picked{Results: res}
	for _, f := range fences {
		p.Pick(f)
	}
	if p.Missed != 0 || len(p.Notes) != 0 {
		t.Fatalf("the pass lost %d of %d (notes %v)", p.Missed, len(fences), p.Notes)
	}
	cacheMu.Lock()
	n, bytes := cacheOrder.Len(), cacheBytes
	cacheMu.Unlock()
	if n > cacheMaxEntries || bytes > cacheMaxBytes {
		t.Fatalf("cache holds %d entries, %d bytes", n, bytes)
	}
}

func TestTheCacheIsBoundedByBytes(t *testing.T) {
	big := strings.Repeat("s", 1<<20)
	for i := 0; i < 80; i++ {
		remember(cacheKey{kind: PlantUML, format: Picture, src: fmt.Sprintf("big %d", i)}, Drawn{SVG: big})
	}
	cacheMu.Lock()
	bytes := cacheBytes
	cacheMu.Unlock()
	if bytes > cacheMaxBytes {
		t.Fatalf("cache holds %d bytes, over the %d budget", bytes, cacheMaxBytes)
	}
	huge := cacheKey{kind: PlantUML, format: Picture, src: "huge"}
	remember(huge, Drawn{SVG: strings.Repeat("s", cacheMaxBytes/4+1)})
	if _, ok := Lookup(PlantUML, "huge", Options{Format: Picture}); ok {
		t.Fatal("a drawing a quarter of the budget was remembered")
	}
}

// "Busy now" is not a fact about the diagram: it must not be remembered
// (review: an ordinary two-node graph stayed "took too long").
func TestARefusalForBeingBusyIsNotRemembered(t *testing.T) {
	mermaidRunning.Add(mermaidMax)
	src := "graph LR\nBusy --> Now\n"
	d := Draw(context.Background(), Mermaid, src, Options{})
	mermaidRunning.Add(-mermaidMax)
	if d.Reason != TimedOut {
		t.Fatalf("over the in-flight cap: %+v", d)
	}
	if got, ok := Lookup(Mermaid, src, Options{}); ok {
		t.Fatalf("the busy refusal was remembered: %+v", got)
	}
	if again := Draw(context.Background(), Mermaid, src, Options{}); !again.OK() {
		t.Fatalf("not drawn once there was room: %+v", again)
	}
}

func TestTwoCallersForOneDrawingShareOneRun(t *testing.T) {
	count := filepath.Join(t.TempDir(), "runs")
	standIn(t, "1.2026.10", `cat >/dev/null; echo run >> "`+count+`"; sleep 0.4; echo "A -> B"`)
	PlantUMLTool(context.Background()) // the version probe is not a drawing run
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Draw(context.Background(), PlantUML, "Shared -> Run: once", Options{})
		}()
	}
	wg.Wait()
	b, _ := os.ReadFile(count)
	if n := strings.Count(string(b), "run"); n != 1 {
		t.Fatalf("%d runs for one drawing asked four times at once", n)
	}
}

func TestPlantUMLGetsASmallEnvironmentAndTheProfileTwice(t *testing.T) {
	t.Setenv("GG_TEST_SECRET_TOKEN", "hunter2")
	standIn(t, "1.2026.10", `cat >/dev/null; echo "secret=[$GG_TEST_SECRET_TOKEN]"; echo "jto=$JAVA_TOOL_OPTIONS"; echo "profile=$PLANTUML_SECURITY_PROFILE"; echo "path=${PATH:+set}"`)
	d := Draw(context.Background(), PlantUML, "Env -> Small: check", Options{})
	got := strings.Join(d.Lines, "\n")
	for _, want := range []string{"secret=[]", "-DPLANTUML_SECURITY_PROFILE=SANDBOX", "profile=SANDBOX", "path=set"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPlantUMLTimeoutKillsTheWrappersChildToo(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "survived")
	// a wrapper that does NOT exec: the "JVM" is its child
	standIn(t, "1.2026.10", `cat >/dev/null; (sleep 2; echo late > "`+marker+`") & wait`)
	PlantUMLTool(context.Background())
	old := plantumlLimit
	plantumlLimit = 300 * time.Millisecond
	t.Cleanup(func() { plantumlLimit = old })
	if d := Draw(context.Background(), PlantUML, "Kill -> Group: now", Options{}); d.Reason != TimedOut {
		t.Fatalf("want TimedOut, got %+v", d)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the wrapper's child outlived the kill")
	}
}

func TestRecheckLooksForTheToolAgain(t *testing.T) {
	old := plantumlProgram
	plantumlProgram = filepath.Join(t.TempDir(), "plantuml")
	Reset()
	t.Cleanup(func() { plantumlProgram = old; Reset() })
	src := "Later -> Installed: yes"
	if d := Draw(context.Background(), PlantUML, src, Options{}); d.Reason != ToolMissing {
		t.Fatalf("want ToolMissing, got %+v", d)
	}
	script := "#!/bin/sh\nif [ \"$1\" = \"-version\" ]; then echo \"PlantUML version 1.2026.10 (x)\"; exit 0; fi\ncat\n"
	if err := os.WriteFile(plantumlProgram, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if d := Draw(context.Background(), PlantUML, src, Options{}); d.Reason != ToolMissing {
		t.Fatalf("without Recheck the old answer stands, got %+v", d)
	}
	Recheck()
	if d := Draw(context.Background(), PlantUML, src, Options{}); !d.OK() {
		t.Fatalf("after Recheck: %+v", d)
	}
}

func TestAComponentDiagramIsNotASequenceDiagram(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]bool{
		"[Comp1] --> [Comp2]":      false,
		"[*] --> Idle":             false,
		"Alice -> Bob: hi":         true,
		"\"Web App\" ->> DB: read": true,
	} {
		if got := plantumlSequence(src); got != want {
			t.Errorf("plantumlSequence(%q) = %v, want %v", src, got, want)
		}
	}
}
