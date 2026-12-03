package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gg web's one-file rendered view, run: the functions of mddiff.js that
// follow the file under the view, find where the reader is, and act on the
// file's notes, lifted by name and driven under node against a stand-in for
// the page (a host, a few elements with boxes). What this cannot show — and
// the browser probes do — is the real layout: rows that wrap, scrolling into
// view, the viewer's and the preview's own paints reaching gg:filepaint, and
// the box a note is drawn as.

// jsConst lifts one top-level `const name = …;` line of a static module.
func jsConst(t *testing.T, file, name string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("static", file))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const ` + regexp.QuoteMeta(name) + ` = .*;$`).Find(src)
	if m == nil {
		t.Fatalf("%s: const %s is gone", file, name)
	}
	return string(m)
}

// mdFilePage is the script every test here starts from: the lifted functions
// over a stand-in page. `log` collects what the view did.
func mdFilePage(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`import { unitSpan } from "./mdunits.js";
const log = [];
let view = null;
// --- a stand-in for the page ---
// el: classes, data-* and a box; sel: ".a.b", "[data-k]", "[data-k=\"v\"]"
// and a descendant step ("a b") — what the lifted functions ask for.
function el(cls, data = {}, top = 0, bottom = 0) {
  const e = { cls: cls.split(" "), dataset: data, kids: [], parentElement: null, nextElementSibling: null, top, bottom };
  e.classList = { contains: (c) => e.cls.includes(c) };
  e.getBoundingClientRect = () => ({ top: e.top, bottom: e.bottom });
  e.scrollIntoView = () => log.push("scroll " + e.cls[0] + (e.dataset.i ?? ""));
  e.add = (...kids) => {
    kids.forEach((k, i) => { k.parentElement = e; k.nextElementSibling = kids[i + 1] || null; });
    e.kids.push(...kids);
    return e;
  };
  const one = (x, s) => {
    const m = /^((?:\.[\w-]+)*)(?:\[data-([\w-]+)(?:="([^"]*)")?\])?$/.exec(s);
    if (!m) throw new Error("selector " + s);
    return m[1].split(".").filter(Boolean).every((c) => x.cls.includes(c)) && (!m[2] || (m[2] in x.dataset && (m[3] === undefined || String(x.dataset[m[2]]) === m[3])));
  };
  const under = (x) => x.kids.flatMap((k) => [k, ...under(k)]);
  e.querySelectorAll = (s) => {
    const steps = s.split(" ");
    return under(e).filter((x) => {
      if (!one(x, steps[steps.length - 1])) return false;
      let up = x.parentElement;
      for (let i = steps.length - 2; i >= 0; i--) {
        while (up && up !== e && !one(up, steps[i])) up = up.parentElement;
        if (!up || up === e) return false;
        up = up.parentElement;
      }
      return true;
    });
  };
  e.querySelector = (s) => e.querySelectorAll(s)[0] || null;
  e.closest = (s) => { for (let x = e; x; x = x.parentElement) if (one(x, s)) return x; return null; };
  return e;
}
let body = el("mdd-body");
const title = { textContent: "" };
const $ = () => title;
const bodyEl = () => body;
const flash = (text, isErr = false) => log.push((isErr ? "err: " : "flash: ") + text);
const reload = (diff) => log.push("reload " + diff.rows.map((r) => r.right_no + "=" + r.right).join(","));
const paint = (fresh) => log.push("paint " + fresh);
const landRow = (row, side) => { log.push("land " + row + " " + side); view.at = { row, side }; };
let cur = null; // the cursor's unit: {u, side}
const curUnit = () => cur;
const frames = [];
const requestAnimationFrame = (fn) => frames.push(fn);
const host = (o) => ({ live: () => o.live, del: (n) => log.push("del " + n.id), ref: (n) => log.push("ref " + n.id) });
`)
	for _, c := range []string{"fileLive", "sameText", "fileDiff"} {
		b.WriteString(jsConst(t, "mddiff.js", c) + "\n")
	}
	b.WriteString("let filePending = false;\n")
	for _, f := range []string{"lineOnScreen", "fileNotes", "followFile", "setTitle", "onFilePaint", "fileNoteAt", "stepFileNote", "onFileNote", "fileKey", "fileNoteClick"} {
		b.WriteString(jsFunc(t, "mddiff.js", f) + "\n")
	}
	return b.String()
}

func runMdFile(t *testing.T, script, want string) {
	t.Helper()
	got := strings.TrimSpace(string(nodeModules(t, mdFilePage(t)+script, "markdown.js", "mdunits.js")))
	if got != strings.TrimSpace(want) {
		t.Fatalf("got\n%s\nwant\n%s", got, strings.TrimSpace(want))
	}
}

// The view opens where the reader is: the cursor's line while its row is on
// screen, else the first row on screen.
func TestLineOnScreenJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
const box = el("viewer", {}, 100, 200);
// ten rows of 30px, the first at 10: rows 3..6 cross the box (100..200)
box.add(...Array.from({ length: 10 }, (_, i) => el("vline", { i }, 10 + 30 * i, 40 + 30 * i)));
console.log([
  lineOnScreen(box, ".vline", 5),   // the cursor's row is on screen
  lineOnScreen(box, ".vline", 9),   // scrolled away from the cursor: the top row
  lineOnScreen(box, ".vline", 1),
  lineOnScreen(box, ".vline"),      // no cursor (blame)
  lineOnScreen(el("viewer", {}, 100, 200), ".vline", 7), // nothing painted yet
  lineOnScreen(null, ".vline", 0),
].join(" "));`, `5 4 4 4 7 1`)
}

// The view follows the file its host shows: other lines are rendered again,
// a host with no text keeps the last one (said in the title, its notes
// gone), and a paint that changed nothing costs nothing.
func TestFollowFileJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
const o = { live: { lines: ["# a", "b"], notes: [] } };
view = { file: true, fhost: host(o), lines: ["# a", "b"], title: "doc.md", stale: false, loading: false, sig: "[]" };
const step = (what) => { followFile(); console.log(what + ": " + (log.splice(0).join(" | ") || "nothing") + " — " + title.textContent); };
step("same text");
o.live = { lines: ["# a", "b2", "c"], notes: [] };
step("edited");
console.log("lines " + view.lines.join("/"));
o.live = { lines: ["# a", "b2", "c"], notes: [{ id: "n1", start: 2, end: 2 }] };
step("a note came");
view.sig = JSON.stringify(fileNotes());
step("same notes");
o.live = { lines: [], notes: [{ id: "n1", start: 2, end: 2 }] }; // being read again / deleted
step("no text");
console.log("notes while stale: " + fileNotes().length + ", lines kept " + view.lines.length);
view.sig = "[]";
step("still none");
o.live = null; // another file in the host
step("host left");
o.live = { lines: ["# a", "b2", "c"], notes: [{ id: "n1", start: 2, end: 2 }] };
step("the same text back");
console.log("notes again: " + fileNotes().length);
o.live = { lines: ["z"], notes: [] };
view.stale = true; // a re-read that failed left it stale
step("new text after a failed read");
console.log("stale " + view.stale);
view.loading = true;
console.log("notes while reading: " + fileNotes().length);
view = { file: true, fhost: null, lines: ["x"] }; // blame: nothing to follow
step("no host");
`, `
same text: nothing — 
edited: reload 1=# a,2=b2,3=c — rendered: doc.md
lines # a/b2/c
a note came: paint false — rendered: doc.md
same notes: nothing — rendered: doc.md
no text: paint false — rendered: doc.md — the file changed: this is the last text read
notes while stale: 0, lines kept 3
still none: nothing — rendered: doc.md — the file changed: this is the last text read
host left: nothing — rendered: doc.md — the file changed: this is the last text read
the same text back: paint false — rendered: doc.md
notes again: 1
new text after a failed read: reload 1=z — rendered: doc.md
stale false
notes while reading: 0
no host: nothing — rendered: doc.md`)
}

// However many paints the host reports, the view follows once, on the next
// frame — and not at all when it is not a one-file view.
func TestFilePaintIsFollowedOncePerFrameJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
const o = { live: { lines: ["new"], notes: [] } };
onFilePaint(); // no view open
view = { file: false };
onFilePaint(); // a diff's view
console.log("frames asked without a file view: " + frames.length);
view = { file: true, fhost: host(o), lines: ["old"], title: "a.md", stale: false, sig: "[]" };
onFilePaint(); onFilePaint(); onFilePaint();
console.log("frames asked: " + frames.length + ", followed yet: " + log.length);
frames.splice(0).forEach((f) => f());
console.log(log.splice(0).join(" | "));
onFilePaint();
console.log("asks again after the frame: " + frames.length);`, `
frames asked without a file view: 0
frames asked: 1, followed yet: 0
reload 1=new
asks again after the frame: 1`)
}

// d and r act on the note under the cursor — the one on the cursor's lines,
// else the one whose box hangs under the cursor's row — through the host;
// with no note there the key is not the view's.
func TestFileNoteKeysJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
const notes = [{ id: "on", start: 3, end: 4 }, { id: "ro", start: 7, end: 7, readonly: true }, { id: "blank", start: 9, end: 9 }];
const o = { live: { lines: Array(12).fill("x"), notes } };
view = { file: true, fhost: host(o), lines: o.live.lines, stale: false, loading: false, maps: { new: Array.from({ length: 12 }, (_, i) => i + 1) }, at: { row: 0, side: "new" } };
const at = (l, e) => { cur = { u: { k: "p", l, e }, side: "new" }; };
const key = (k) => { const took = fileKey(k); console.log(k + " → " + took + ": " + (log.splice(0).join(" | ") || "nothing")); };
at(1, 2); key("d"); key("r");             // no note on lines 1–2
at(4, 5); key("d"); key("r");             // lines 4–5 touch the note on 3–4
at(7, 7); key("d");                       // a review's remark
// line 9 renders nothing: its note hangs under the unit of line 8
const row = el("mdd-row").add(el("mdd-cell at"));
const boxes = el("mdd-notes", { i: 5 }).add(el("vnote", { note: "blank" }));
body = el("mdd-body").add(row, boxes);
at(8, 8); key("r");
view.stale = true; at(4, 5); key("d");    // the text is not the notes' text
view.stale = false; view.loading = true; key("d");
view.loading = false; cur = null; body = el("mdd-body"); key("d"); // no cursor
key("x");`, `
d → false: nothing
r → false: nothing
d → true: del on
r → true: ref on
d → true: err: review remarks are read-only
r → true: ref blank
d → false: nothing
d → false: nothing
d → false: nothing
x → false: nothing`)
}

// } and { walk the file's noted blocks and stay in the file.
func TestFileNoteStepJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
view = { file: true, at: { row: 4, side: "new" } };
const key = (k) => { const took = fileKey(k); console.log(k + " → " + took + ": " + log.splice(0).join(" | ") + " (row " + view.at.row + ")"); };
key("}");
body = el("mdd-body").add(el("mdd-notes", { i: 2 }), el("mdd-notes", { i: 4 }), el("mdd-notes", { i: 9 }));
key("}"); key("}"); key("{"); key("{"); key("{");
view.at = null; key("}");`, `
} → true: flash: no notes in this file (row 4)
} → true: land 9 new | scroll mdd-notes9 (row 9)
} → true: flash: no more notes (row 9)
{ → true: land 4 new | scroll mdd-notes4 (row 4)
{ → true: land 2 new | scroll mdd-notes2 (row 2)
{ → true: flash: no more notes (row 2)`+"\n"+`} → true: land 2 new | scroll mdd-notes2 (row 2)`)
}

// A note box's own buttons run through the host: delete, else the reference.
func TestFileNoteButtonsJS(t *testing.T) {
	t.Parallel()
	runMdFile(t, `
const o = { live: { lines: ["x"], notes: [{ id: "n1", start: 1, end: 1 }, { id: "n2", start: 1, end: 1 }] } };
view = { file: true, fhost: host(o), lines: ["x"], stale: false, loading: false };
const del = el("btn", { nact: "delete" }), ref = el("btn", { nact: "ref" }), gone = el("btn", { nact: "delete" });
el("mdd-notes").add(el("vnote", { note: "n1" }).add(del), el("vnote", { note: "n2" }).add(ref), el("vnote", { note: "old" }).add(gone));
fileNoteClick(del); fileNoteClick(ref); fileNoteClick(gone); // the last: a box of a note the host no longer has
view.stale = true; fileNoteClick(del);                        // the boxes are of another text
console.log(log.join(" | "));`, `del n1 | ref n2`)
}
