// Package diagram draws the diagram blocks of a markdown file: a fenced block
// written in Mermaid or PlantUML becomes the picture a reader expects — text
// for a terminal, SVG for a browser when the tool has one.
//
// Kind is the ONE rule for which fences are diagrams. Draw draws one (and
// remembers the result), Lookup reads a remembered one, Fences lists a doc's
// diagram fences and Replace puts the drawings in their place.
//
// Mermaid is drawn in-process (github.com/AlexanderGrooff/mermaid-ascii:
// flowcharts, sequence and ER diagrams). PlantUML is a separate program, run
// sandboxed (plantuml.go) — a repository's file must never make gg read
// another file or fetch a URL.
//
// The source is untrusted: every limit below is a hard one, and a diagram
// that cannot be drawn keeps its source and carries the reason.
package diagram

import (
	"container/list"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mdiagram "github.com/AlexanderGrooff/mermaid-ascii/pkg/diagram"
	"github.com/AlexanderGrooff/mermaid-ascii/pkg/render"
	"github.com/mattn/go-runewidth"
	"github.com/sirupsen/logrus"

	"github.com/homeend/gigagit/internal/markdown"
)

// The diagram languages.
const (
	Mermaid  = "mermaid"
	PlantUML = "plantuml"
)

// Limits. A fence past one stays source, with the reason.
const (
	MaxSource  = 64 << 10 // bytes of one fence
	MaxMermaid = 16 << 10 // bytes of one Mermaid fence (its drawer's cost grows fast)
	MaxPerDoc  = 24       // diagrams drawn per text
	MaxRows    = 400      // rows of a text drawing
	MaxCols    = 400      // columns of a text drawing
	MaxPicture = 2 << 20  // bytes of an SVG
)

var mermaidLimit = 3 * time.Second

// Kind names the diagram language of a fence's info word, "" when the fence
// is ordinary code.
func Kind(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "mermaid", "mmd":
		return Mermaid
	case "plantuml", "puml":
		return PlantUML
	}
	return ""
}

// Format is what a drawing is for.
type Format int

const (
	// Text is a drawing in characters (a terminal).
	Text Format = iota
	// Picture is an SVG when the tool has one, else text (a browser).
	Picture
)

// Reason says why a fence was not drawn.
type Reason int

const (
	Drew         Reason = iota
	Unsupported         // a diagram type the drawer does not know
	Failed              // the drawer refused the source (Detail: its first line)
	TooLarge            // past a limit
	TooMany             // past MaxPerDoc
	ToolMissing         // PlantUML is not installed
	ToolOld             // a PlantUML too old to run sandboxed
	TimedOut            // the drawer took too long
	SequenceOnly        // PlantUML draws only sequence diagrams as text
)

// String is the reason in English (gg web's prose; the TUI translates its
// own).
func (r Reason) String() string {
	switch r {
	case Unsupported:
		return "this diagram type cannot be drawn"
	case Failed:
		return "the diagram has an error"
	case TooLarge:
		return "the diagram is too large"
	case TooMany:
		return "too many diagrams in this file"
	case ToolMissing:
		return "PlantUML is not installed"
	case ToolOld:
		return "this PlantUML is too old to run safely"
	case TimedOut:
		return "drawing took too long"
	case SequenceOnly:
		return "PlantUML draws only sequence diagrams as text"
	}
	return ""
}

// Drawn is one fence's result: Lines (text) or SVG, or the Reason it has
// neither.
type Drawn struct {
	Lines  []string
	SVG    string
	Reason Reason
	Detail string
	// transient: the refusal says "busy now", not something about this
	// diagram — it is not remembered.
	transient bool
}

// OK reports a drawing.
func (d Drawn) OK() bool { return d.Reason == Drew && (len(d.Lines) > 0 || d.SVG != "") }

// Options are how one drawing is asked for. Width (columns, 0 = any) is a
// hint: Mermaid fits a flowchart to it when it can.
type Options struct {
	Format Format
	Width  int
}

// Fence is one diagram fence of a doc.
type Fence struct {
	Kind      string
	Src       string
	Line, End int
}

// Source is the text between a code block's fences.
func Source(b markdown.Block) string {
	lines := make([]string, len(b.Lines))
	for i, l := range b.Lines {
		lines[i] = strings.TrimSuffix(l.Text, "\r")
	}
	return strings.Join(lines, "\n")
}

// Fences lists doc's diagram fences in reading order, nested ones included.
func Fences(doc markdown.Doc) []Fence {
	var out []Fence
	walk(doc.Blocks, func(b *markdown.Block) {
		out = append(out, Fence{Kind: Kind(b.Lang), Src: Source(*b), Line: b.Line, End: b.End})
	})
	return out
}

// walk calls fn on every diagram fence under blocks.
func walk(blocks []markdown.Block, fn func(*markdown.Block)) {
	for i := range blocks {
		b := &blocks[i]
		switch b.Kind {
		case markdown.KindCode:
			if b.Diagram == "" && Kind(b.Lang) != "" {
				fn(b)
			}
		case markdown.KindQuote:
			walk(b.Blocks, fn)
		case markdown.KindList:
			for j := range b.Items {
				walk(b.Items[j].Blocks, fn)
			}
		}
	}
}

// Replace returns doc with every diagram fence pick has a drawing for turned
// into a diagram block: its Lines are the drawing's rows, each carrying the
// fence's source lines, its SVG the picture. doc itself is not changed.
func Replace(doc markdown.Doc, pick func(Fence) (Drawn, bool)) markdown.Doc {
	doc.Blocks = replace(doc.Blocks, pick)
	return doc
}

func replace(blocks []markdown.Block, pick func(Fence) (Drawn, bool)) []markdown.Block {
	out := make([]markdown.Block, len(blocks))
	copy(out, blocks)
	for i := range out {
		b := &out[i]
		switch b.Kind {
		case markdown.KindCode:
			k := Kind(b.Lang)
			if b.Diagram != "" || k == "" {
				continue
			}
			d, ok := pick(Fence{Kind: k, Src: Source(*b), Line: b.Line, End: b.End})
			if !ok || !d.OK() {
				continue
			}
			lines := make([]markdown.CodeLine, len(d.Lines))
			spans := make([]markdown.LineSpan, len(d.Lines))
			for j, t := range d.Lines {
				lines[j] = markdown.CodeLine{Text: t}
				spans[j] = markdown.LineSpan{Line: b.Line, End: b.End}
			}
			b.Lang, b.Lines, b.RowLines, b.Diagram, b.SVG = "", lines, spans, k, d.SVG
		case markdown.KindQuote:
			b.Blocks = replace(b.Blocks, pick)
		case markdown.KindList:
			items := make([]markdown.Item, len(b.Items))
			copy(items, b.Items)
			for j := range items {
				items[j].Blocks = replace(items[j].Blocks, pick)
			}
			b.Items = items
		}
	}
	return out
}

// ---- the remembered drawings ----

type cacheKey struct {
	kind   string
	format Format
	width  int
	src    string
}

// The cache is bounded by entries AND by bytes (an SVG may be 2 MB); the
// least recently used drawing goes first. A drawing too big to be worth a
// quarter of the budget is not remembered at all.
const (
	cacheMaxEntries = 512
	cacheMaxBytes   = 32 << 20
)

type cacheEntry struct {
	key  cacheKey
	d    Drawn
	size int
}

var (
	cacheMu    sync.Mutex
	cacheOrder = list.New() // front: most recently used
	cacheAt    = map[cacheKey]*list.Element{}
	cacheBytes int
)

func keyOf(kind, src string, o Options) cacheKey {
	k := cacheKey{kind: kind, format: o.Format, width: o.Width, src: src}
	if kind == PlantUML {
		k.width = 0 // PlantUML has no width to fit
	}
	return k
}

func sizeOf(k cacheKey, d Drawn) int {
	n := 2*len(k.src) + len(d.SVG) + len(d.Detail) + 128
	for _, l := range d.Lines {
		n += len(l) + 16
	}
	return n
}

// Lookup is a drawing Draw already made, without drawing.
func Lookup(kind, src string, o Options) (Drawn, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	el, ok := cacheAt[keyOf(kind, src, o)]
	if !ok {
		return Drawn{}, false
	}
	cacheOrder.MoveToFront(el)
	return el.Value.(*cacheEntry).d, true
}

func remember(k cacheKey, d Drawn) {
	size := sizeOf(k, d)
	if size > cacheMaxBytes/4 {
		return
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if el, ok := cacheAt[k]; ok {
		forgetLocked(el)
	}
	cacheAt[k] = cacheOrder.PushFront(&cacheEntry{key: k, d: d, size: size})
	cacheBytes += size
	for cacheOrder.Len() > cacheMaxEntries || cacheBytes > cacheMaxBytes {
		forgetLocked(cacheOrder.Back())
	}
}

func forgetLocked(el *list.Element) {
	e := cacheOrder.Remove(el).(*cacheEntry)
	delete(cacheAt, e.key)
	cacheBytes -= e.size
}

// Reset forgets every remembered drawing and what is known about the
// installed tools.
func Reset() {
	cacheMu.Lock()
	cacheOrder.Init()
	cacheAt = map[cacheKey]*list.Element{}
	cacheBytes = 0
	cacheMu.Unlock()
	forgetTool()
}

// Recheck forgets what is known about the installed tools and every refusal
// that came from a missing or too-old tool: the next Draw looks again (the
// reader installed PlantUML). It never blocks.
func Recheck() {
	cacheMu.Lock()
	for el := cacheOrder.Front(); el != nil; {
		next := el.Next()
		if r := el.Value.(*cacheEntry).d.Reason; r == ToolMissing || r == ToolOld {
			forgetLocked(el)
		}
		el = next
	}
	cacheMu.Unlock()
	forgetTool()
}

// flight is one drawing in progress: a second caller for the same drawing
// waits for it instead of starting the tool again.
type flight struct {
	done chan struct{}
	d    Drawn
}

var (
	flightMu sync.Mutex
	flights  = map[cacheKey]*flight{}
)

// Draw draws one fence, or says why not. The result is remembered — unless
// ctx cut it short, or it only says "busy now". Two callers asking for the
// same drawing at once share one run.
func Draw(ctx context.Context, kind, src string, o Options) Drawn {
	if d, ok := Lookup(kind, src, o); ok {
		return d
	}
	k := keyOf(kind, src, o)
	flightMu.Lock()
	if f, ok := flights[k]; ok {
		flightMu.Unlock()
		select {
		case <-f.done:
			return f.d
		case <-ctx.Done():
			return Drawn{Reason: TimedOut, transient: true}
		}
	}
	f := &flight{done: make(chan struct{})}
	flights[k] = f
	flightMu.Unlock()

	d := draw(ctx, kind, src, o)
	if ctx.Err() == nil && !d.transient {
		remember(k, d)
	}
	f.d = d
	flightMu.Lock()
	delete(flights, k)
	flightMu.Unlock()
	close(f.done)
	return d
}

// Results are the drawings one DrawAll made, kept apart from the cache: a
// pass reads its own results even when the cache had no room for them.
type Results struct {
	o Options
	m map[cacheKey]Drawn
}

func (r *Results) get(f Fence) (Drawn, bool) {
	if r == nil {
		return Drawn{}, false
	}
	d, ok := r.m[keyOf(f.Kind, f.Src, r.o)]
	return d, ok
}

// DrawAll draws every fence of the list (the first MaxPerDoc; the rest are
// TooMany), in order, stopping when ctx ends. into, when not nil, is added
// to (the two sides of one comparison share a Results).
func DrawAll(ctx context.Context, fences []Fence, o Options, into *Results) *Results {
	if into == nil {
		into = &Results{o: o, m: map[cacheKey]Drawn{}}
	}
	for i, f := range fences {
		if ctx.Err() != nil || i >= MaxPerDoc {
			break
		}
		into.m[keyOf(f.Kind, f.Src, o)] = Draw(ctx, f.Kind, f.Src, o)
	}
	return into
}

// Picked is Replace's pick: the first MaxPerDoc fences of a doc, each as
// Results (when given) or the cache has it. Missed counts the fences not
// drawn yet; Notes collects why others were not.
type Picked struct {
	Options Options
	Results *Results
	n       int
	Missed  int
	Notes   []Drawn
}

// Pick is the function to hand to Replace.
func (p *Picked) Pick(f Fence) (Drawn, bool) {
	p.n++
	if p.n > MaxPerDoc {
		p.Notes = append(p.Notes, Drawn{Reason: TooMany})
		return Drawn{}, false
	}
	d, ok := p.Results.get(f)
	if !ok {
		d, ok = Lookup(f.Kind, f.Src, p.Options)
	}
	switch {
	case !ok:
		p.Missed++
	case !d.OK():
		p.Notes = append(p.Notes, d)
	}
	return d, ok
}

func draw(ctx context.Context, kind, src string, o Options) Drawn {
	if len(src) > MaxSource {
		return Drawn{Reason: TooLarge}
	}
	if strings.TrimSpace(src) == "" {
		return Drawn{Reason: Failed, Detail: "empty diagram"}
	}
	switch kind {
	case Mermaid:
		return drawMermaid(ctx, src, o)
	case PlantUML:
		return drawPlantUML(ctx, src, o)
	}
	return Drawn{Reason: Unsupported}
}

// ---- Mermaid ----
//
// The library cannot be cancelled, and a small hostile graph makes it
// allocate without end (a 14 KB graph of 1000 crossing edges: 34 GB in half
// a minute — found in review). So gg draws Mermaid in a CHILD PROCESS (gg
// itself, mermaid_child.go) that watches its own memory and clock and exits
// past either; the parent kills it at the time limit. Only a host that
// cannot start a child (a test binary) draws in-process, with the same
// source cap and a cap on drawings in flight.

func init() {
	// The library logs through logrus's standard logger; a line on stderr
	// would land in the middle of the TUI's screen.
	logrus.SetOutput(io.Discard)
}

// mermaidChild is the argv that starts the child drawer; nil draws
// in-process.
var mermaidChild []string

// SetMermaidChild names the command that draws Mermaid out of process:
// the host's own executable and the argument its main routes to
// MermaidChild. Called once at startup by cmd/gg.
func SetMermaidChild(argv ...string) { mermaidChild = argv }

// mermaidSlots bounds the child drawers running at once.
var mermaidSlots = make(chan struct{}, 2)

// mermaidRunning counts the IN-PROCESS drawings in flight (no child): one
// that timed out keeps running until it ends, so past mermaidMax no new one
// starts.
var mermaidRunning atomic.Int32

const mermaidMax = 4

func drawMermaid(ctx context.Context, src string, o Options) Drawn {
	if len(src) > MaxMermaid {
		return Drawn{Reason: TooLarge}
	}
	if len(mermaidChild) > 0 {
		select {
		case mermaidSlots <- struct{}{}:
			defer func() { <-mermaidSlots }()
		case <-ctx.Done():
			return Drawn{Reason: TimedOut, transient: true}
		}
		return drawMermaidChild(ctx, src, o)
	}
	if mermaidRunning.Add(1) > mermaidMax {
		mermaidRunning.Add(-1)
		return Drawn{Reason: TimedOut, transient: true} // busy now, not this diagram's fault
	}
	res := make(chan Drawn, 1)
	go func() {
		defer mermaidRunning.Add(-1)
		res <- renderMermaid(src, o)
	}()
	select {
	case d := <-res:
		return d
	case <-ctx.Done():
		return Drawn{Reason: TimedOut}
	case <-time.After(mermaidLimit):
		return Drawn{Reason: TimedOut}
	}
}

// renderMermaid is the library call itself, a crash turned into a refusal.
func renderMermaid(src string, o Options) (d Drawn) {
	defer func() {
		if r := recover(); r != nil {
			d = Drawn{Reason: Failed, Detail: "the drawer crashed on this diagram"}
		}
	}()
	cfg := mdiagram.DefaultConfig()
	if o.Width > 0 {
		cfg.MaxWidth = o.Width
	}
	out, err := render.RenderDiagram(src, cfg)
	if err != nil {
		return mermaidError(err)
	}
	return textDrawing(out)
}

func mermaidError(err error) Drawn {
	msg := err.Error()
	if strings.Contains(msg, "unsupported") || strings.Contains(msg, "detect diagram type") {
		return Drawn{Reason: Unsupported, Detail: firstLine(msg)}
	}
	return Drawn{Reason: Failed, Detail: firstLine(msg)}
}

var ansiSeq = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")

// textDrawing turns a drawer's text output into rows: escape sequences and
// control characters out, trailing blanks and blank edge rows trimmed, the
// common left margin removed, the limits applied.
func textDrawing(out string) Drawn {
	out = ansiSeq.ReplaceAllString(out, "")
	out = strings.ReplaceAll(out, "\r", "")
	raw := strings.Split(out, "\n")
	lines := make([]string, 0, len(raw))
	for _, l := range raw {
		l = strings.Map(func(r rune) rune {
			switch {
			case r == '\t':
				return ' '
			case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
				return -1
			}
			return r
		}, l)
		lines = append(lines, strings.TrimRight(l, "  "))
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return Drawn{Reason: Failed, Detail: "the drawing is empty"}
	}
	if len(lines) > MaxRows {
		return Drawn{Reason: TooLarge}
	}
	margin := -1
	for _, l := range lines {
		if l == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " "))
		if margin < 0 || n < margin {
			margin = n
		}
	}
	for i, l := range lines {
		if len(l) >= margin && margin > 0 {
			l = l[margin:]
		}
		if runewidth.StringWidth(l) > MaxCols {
			return Drawn{Reason: TooLarge}
		}
		lines[i] = l
	}
	return Drawn{Lines: lines}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 160 {
		s = string(r[:160]) + "…"
	}
	return s
}

// Note is a Drawn's reason as one English line: the reason, and the drawer's
// own word when it gave one.
func Note(d Drawn) string {
	if d.Detail == "" || d.Reason == ToolMissing || d.Reason == SequenceOnly || d.Reason == Unsupported {
		return d.Reason.String()
	}
	return fmt.Sprintf("%s: %s", d.Reason.String(), d.Detail)
}
