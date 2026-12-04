// mddiff.js — the rendered view of a markdown or HTML file's diff: the TUI's M in a
// diff (internal/tui/md_diff.go), as an overlay over the diff pane.
//
// The page sends the server the lines of the diff it is ALREADY showing
// (POST /api/mddiff) and gets both versions back as rendered units, aligned
// and with the changed words marked (internal/mddiff). So the view is of
// exactly the bytes the diff shows, whatever diff that is — a commit, the
// working tree, a merge preview, a review, a stack's file.
//
// Two layouts, tab between them: two columns (old │ new, rows aligned) and
// one column (a changed stretch as its old units, then its new ones). h takes
// the marks on the changes away in two columns and brings them back (they are
// on at first; one column always marks them), f shows only the
// changed rows with three around each. The three choices are remembered
// (/api/uistate). The browser wraps the text, so what is compared is whole
// paragraphs, not the TUI's wrapped rows: "change X/N" counts the same
// changes, a "row" here is a paragraph.
//
// A LINE CURSOR sits on one unit (and, in two columns, one side): the header
// names the source lines it was written on, : lands a line, and the diff's
// review notes are drawn under the unit that holds their line. The view stores
// no notes and writes none: it reads the diff under it and acts through that
// diff's own note code (the host files.js hands in) — c E R z Z a } { are the
// diff pane's keys. Before every write the file under the view is checked to
// be the one it was opened on, and its diff the one that was rendered.
//
// mdunits.js is the pure half (what a layout shows, where a note sits, how a
// unit is painted).
import { $, esc, postJSON, state } from "./core.js";
import { closeLayer, copyText, pushLayer, scrollLayerKey } from "./layers.js";
import { opLine, showLocalConfirm } from "./ops.js";
import { registerHelp } from "./menus.js";
import { saveUI } from "./uistate.js";
import { openGotoLine } from "./gotoline.js";
import { Search } from "./inviewsearch.js";
import { bindSearchBar } from "./searchbar.js";
import { docSearchHost } from "./docsearch.js";
import { anchorLine, isDiagramKind, lineMaps, placeNotes, planRows, renderedKind, rowForLine, sideLines, unitCol, unitPlace, unitHTML, unitSpan } from "./mdunits.js";

// The view on screen: the comparison (res) of one diff object (diff) of one
// file (path), the folds the reader opened (true: all), the change the reader
// is on (cur, -1: none yet), the line cursor (at: {row, side}; col: the side
// the reader chose), the thread } { last landed on (noteId), and gone: the
// diff under the view is no longer this file's.
let view = null;
let gen = 0; // a newer open (or a close) makes an older answer stale

const bodyEl = () => $("mdd-body");
const prefs = () => {
  const ui = state.ui && state.ui.saved ? state.ui : {};
  const diagrams = ui.md_diagrams === "on" || ui.md_diagrams === "off" ? ui.md_diagrams : "";
  // one file's text (openRenderedFile): always one whole column, nothing marked
  if (view && view.file) return { single: true, marks: false, partial: false, diagrams };
  return { single: !!ui.md_single, marks: !ui.md_plain, partial: !!ui.md_partial, diagrams };
};
const mddHome = document.createComment("mdd"); // the layer's own place in the page
$("mdd").before(mddHome);
const DIFF_HINT = "tab columns · h highlight · f changes only · g diagrams · n / p change · N / P file · / find · : line (or line:column) · c note · E edit · R reply · z fold · } { notes · esc back";
const FILE_HINT = "g diagrams · / find · : line (or line:column) · ↑ ↓ cursor · esc back";
const FILE_NOTE_HINT = "} { notes · d delete / r reference the note under the cursor · g diagrams · / find · : line (or line:column) · esc back";

// ask is the request for one diff's rendered comparison: draw = the file's
// Mermaid / PlantUML blocks as diagrams (the reader said yes), recheck = look
// for the diagram tools again first (the reader installed one).
const ask = (path, diff, draw, recheck = false) =>
  postJSON("/api/mddiff", { kind: renderedKind(path), old: sideLines(diff.rows, "old"), new: sideLines(diff.rows, "new"), diagrams: !!draw, recheck: !!recheck });

// mdDiffRefusal is why src cannot be shown rendered ("" when it can): never a
// silently degraded render. src is {path, diff, why} — diff an /api/diff
// answer, null while it is still loading; why a reason the caller already has.
function mdDiffRefusal(src) {
  if (!src) return "rendered view: not available for this diff";
  if (!renderedKind(src.path)) return "rendered view: markdown, HTML and diagram files only";
  if (src.why) return src.why;
  const d = src.diff;
  if (!d) return "rendered view: the diff is still loading";
  if (d.binary || d.images) return "rendered view: not a text file";
  if (d.too_large || d.truncated) return "rendered view: the file is too large";
  if (!Array.isArray(d.rows)) return "rendered view: not available for this diff";
  return "";
}

// openMdDiff shows src rendered, or says why it cannot (the op line). still()
// is asked when the answer lands: false = the reader left that diff meanwhile
// (another file, esc), and the view must not open over what they see now.
async function openMdDiff(src, still = () => true, host = null) {
  // src.auto: the setting opens the view by itself ([ui] rendered_diff) — a
  // diff it cannot render, or whose rendered text did not change, quietly
  // stays the source diff (the view would show nothing of that change).
  const why = mdDiffRefusal(src);
  if (why) return src.auto ? undefined : opLine(why, true);
  const mine = ++gen;
  // a diagram file is drawn at once: opening it rendered asks for the drawing
  const dia = prefs().diagrams === "on" || isDiagramKind(renderedKind(src.path));
  let res;
  try {
    res = await ask(src.path, src.diff, dia);
  } catch (err) {
    if (mine !== gen || !still() || src.auto) return;
    return opLine(/too large/i.test(err.message) ? "rendered view: the file is too large" : "rendered view: " + err.message, true);
  }
  if (mine !== gen || !still()) return; // another open, or the reader moved on
  // a page built by its scripts, a file of comments: say so, never a blank view
  if (!((res && res.old) || []).length && !((res && res.new) || []).length) return src.auto ? undefined : opLine("rendered view: this file shows no text", true);
  if (src.auto && !(res.changes || []).length && !res.truncated) return opLine("no changes in the rendered text — this is the source diff (M shows it rendered)");
  view = { res, title: src.title || src.path, path: src.path, diff: src.diff, maps: lineMaps(src.diff.rows), host, open: new Set(), cur: -1, at: null, col: "new", noteId: "", gone: false, sig: "", loading: null, failed: null, dia, file: !!src.file, fhost: src.fhost || null, lines: src.lines || [], stale: false };
  view.step = src.step || null; // N / P: the opener's walk over its files (stepFile)
  $("mdd-box").classList.toggle("file", view.file);
  $("mdd-close").title = view.file ? "back to the file (esc)" : "back to the diff (esc)";
  search.clear();
  bar.reset();
  setTitle();
  // One file's view goes last in the body while it is open: the file viewer
  // shares its z-index and is mounted later, so M from the viewer would
  // otherwise open the view UNDER it. It goes back on close — a viewer
  // opened later over a diff's view must paint over it, as it takes the keys.
  if (view.file) document.body.append($("mdd"));
  pushLayer("mdd", $("mdd"), { onKey, onClose: () => { view = null; gen++; mddHome.after($("mdd")); } });
  $("mdd-box").classList.remove("sel-l", "sel-r");
  paint(true);
  edgeCursor(false);
  bodyEl().scrollTop = 0;
  bodyEl().focus({ preventScroll: true });
  if (view.file && src.line > 1) gotoLine(src.line);
  askDiagrams();
}

// openRenderedFile shows ONE text rendered: a file read outside a diff (the
// file viewer, the F preview, blame). src is {path, lines, title, line} —
// lines the file's source lines, line where the reader is. The same view as
// a diff's with both sides this text: one column, nothing changed.
//
// fhost is the view the file was read in, when it can be read again:
// {live(), boxHTML(n), del(n), ref(n)}. live() is what that view shows NOW —
// {lines, notes} (notes: the file's own boxes, {id, start, end, …}), or null
// when it shows another file. The host fires gg:filepaint after it paints,
// and the view then follows it (followFile): other lines are rendered again,
// the cursor kept on its line; the notes are drawn under their block.
// Without a host (blame) the view is a snapshot with no notes.
function openRenderedFile(src, still = () => true, fhost = null) {
  if (!src || !renderedKind(src.path)) return opLine("rendered view: markdown, HTML and diagram files only", true);
  if (!Array.isArray(src.lines) || !src.lines.length) return opLine(src.why || "rendered view: not a text file", true);
  return openMdDiff({ path: src.path, title: src.title, diff: fileDiff(src.lines), file: true, line: src.line, lines: src.lines, fhost, step: src.step }, still, null);
}

// fileDiff is one text as a diff with nothing changed: what the view renders.
const fileDiff = (lines) => ({ rows: lines.map((t, i) => ({ left: t, right: t, left_no: i + 1, right_no: i + 1, kind: "same" })) });

// lineOnScreen is where a reader of a list of line rows is: cur (1-based)
// while its row is on screen, else the first row on screen — the line the
// rendered view opens on. Rows are box's `sel` elements, data-i their 0-based
// line. Measured from the painted rows: they wrap, and are painted in chunks.
function lineOnScreen(box, sel, cur = 0) {
  if (!box) return cur || 1;
  const b = box.getBoundingClientRect();
  const on = (el) => {
    const r = el.getBoundingClientRect();
    return r.bottom > b.top + 1 && r.top < b.bottom - 1;
  };
  const mine = cur > 0 ? box.querySelector(`${sel}[data-i="${cur - 1}"]`) : null;
  if (mine && on(mine)) return cur;
  for (const el of box.querySelectorAll(sel)) if (on(el)) return Number(el.dataset.i) + 1;
  return cur || 1;
}

// --- the file under a one-file view ---------------------------------------------
// fileLive is what the host shows now (null: no host, or another file there).
const fileLive = () => (view && view.file && view.fhost ? view.fhost.live() : null);

// fileNotes are the host's notes while the view shows the host's text.
function fileNotes() {
  const l = fileLive();
  // not over a text being read again: the notes name the NEW text's lines
  return l && !view.stale && !view.loading && Array.isArray(l.notes) ? l.notes : [];
}

const sameText = (a, b) => a.length === b.length && a.every((t, i) => t === b[i]);

// followFile runs after the host repainted: its lines are rendered again when
// they are other lines; a host with no text now (the file deleted, being
// read) keeps the last text on screen, said in the title, without its notes.
function followFile() {
  if (!view || !view.file || !view.fhost) return;
  const l = view.fhost.live();
  const lines = l && Array.isArray(l.lines) ? l.lines : [];
  const stale = !lines.length;
  if (!stale && !sameText(lines, view.lines)) {
    view.lines = lines;
    view.stale = false;
    setTitle();
    return reload(fileDiff(lines));
  }
  if (stale !== view.stale || JSON.stringify(fileNotes()) !== view.sig) {
    view.stale = stale;
    setTitle();
    paint(false);
  }
}

function setTitle() {
  $("mdd-title").textContent = "rendered: " + view.title + (view.stale ? " — the file changed: this is the last text read" : "");
}

// onFilePaint is the host saying it repainted (gg:filepaint): the view
// follows on the next frame, once however many paints came.
let filePending = false;
function onFilePaint() {
  if (!view || !view.file || filePending) return;
  filePending = true;
  requestAnimationFrame(() => {
    filePending = false;
    followFile();
  });
}
document.addEventListener("gg:filepaint", onFilePaint);

// fileNoteAt is the note on the cursor's unit: the first whose lines the
// unit's lines hold (the viewer's rule: the note on the cursor's line).
function fileNoteAt() {
  const c = curUnit();
  const sp = c ? unitSpan(c.u, view.maps[c.side]) : null;
  const notes = fileNotes();
  const on = sp ? notes.find((n) => n.start <= sp.last && n.end >= sp.first) : null;
  if (on) return on;
  // a note on a line that renders nothing hangs under the unit before it:
  // in reach there, by the box drawn under the cursor's row
  const cur = bodyEl().querySelector(".mdd-cell.at");
  const box = cur ? cur.parentElement.nextElementSibling : null;
  const el = box && box.classList.contains("mdd-notes") ? box.querySelector(".vnote[data-note]") : null;
  return el ? notes.find((n) => n.id === el.dataset.note) || null : null;
}

// stepFileNote is } / { in a one-file view: the next / previous unit that
// carries a note. It stays in this file (the viewer's walk on to the next
// open file would swap the file under the view).
function stepFileNote(dir) {
  const els = Array.from(bodyEl().querySelectorAll(".mdd-notes"));
  if (!els.length) return flash("no notes in this file");
  const at = view.at ? view.at.row : -1;
  const rows = els.map((el) => Number(el.dataset.i));
  const next = dir > 0 ? rows.find((r) => r > at) : rows.filter((r) => r < at).pop();
  if (next === undefined) return flash("no more notes");
  landRow(next, "new");
  const el = els[rows.indexOf(next)];
  if (el) el.scrollIntoView({ block: "nearest" });
}

// onFileNote runs fn on the cursor's note; false when there is none (the key
// is not the view's then).
function onFileNote(fn) {
  const n = fileNoteAt();
  if (!n) return false;
  if (n.readonly) flash("review remarks are read-only", true);
  else fn(n);
  return true;
}

// fileKey is a key of the one-file view alone — one text has no columns or
// changes, and its notes take the viewer's keys; false: not the view's key
// (d / r with no note under the cursor).
function fileKey(key) {
  switch (key) {
    case "}": stepFileNote(1); return true;
    case "{": stepFileNote(-1); return true;
    case "d": return onFileNote((n) => view.fhost.del(n));
    case "r": return onFileNote((n) => view.fhost.ref(n));
  }
  return false;
}

// fileNoteClick is a click on a file note's own button (the viewer's box):
// the action runs through the viewer.
function fileNoteClick(act) {
  const n = fileNotes().find((x) => x.id === act.closest(".vnote").dataset.note);
  if (n && act.dataset.nact === "delete") view.fhost.del(n);
  else if (n) view.fhost.ref(n);
}

// --- diagrams ------------------------------------------------------------------
// The server draws a file's Mermaid / PlantUML blocks only when asked to, and
// the reader is asked first: once per open until they answer always / never
// (saved with the view's other choices). A drawn diagram is ONE unit, old and
// new compared whole. PlantUML is a separate program: when it is missing the
// bar under the header shows the command that installs it — the page never
// runs it — and "check again" draws once it is there.
const diaInfo = () => (view && view.res && view.res.diagrams) || null;

function askDiagrams() {
  const d = diaInfo();
  if (!d || !d.count || d.drawn || prefs().diagrams !== "" || isDiagramKind(renderedKind(view.path))) return;
  const asked = view; // a reload keeps the view object; another open makes a new one
  const prompt = d.count === 1 ? "This file has a diagram. Draw it?" : `This file has ${d.count} diagrams. Draw them?`;
  showLocalConfirm(prompt, ["Draw", "Always draw", "Never draw", "Not now"], (opt) => {
    if (opt === "Always draw") saveUI({ md_diagrams: "on" });
    if (opt === "Never draw") saveUI({ md_diagrams: "off" });
    if (!view || view !== asked) return; // the view closed, or shows another file now
    if (opt === "Draw" || opt === "Always draw") setDiagrams(true);
    else syncChrome();
  });
}

// setDiagrams draws (or stops drawing) the diagrams of the diff on screen.
function setDiagrams(on, recheck = false) {
  if (!view) return;
  view.dia = on;
  flash(on ? "drawing diagrams…" : "");
  reload(view.loading || view.diff, recheck); // a newer diff already being read stays the one read
}

// toggleDiagrams is g and the diagrams button: remembered.
function toggleDiagrams() {
  if (!view) return;
  if (!diaInfo()) return flash(renderedKind(view.path) === "html" ? "diagrams: markdown files only" : "this file has no diagrams");
  if (view.loading) return flash("still drawing — try in a moment");
  // a diagram file: the drawing ↔ its source for this view only — the saved
  // choice is about the diagrams INSIDE a markdown file
  if (!isDiagramKind(renderedKind(view.path))) saveUI({ md_diagrams: view.dia ? "off" : "on" });
  setDiagrams(!view.dia);
}

// syncDiagrams writes the diagrams button and the bar of reasons under the
// header.
function syncDiagrams() {
  const d = diaInfo();
  $("mdd-dia").classList.toggle("hidden", !d);
  $("mdd-dia").setAttribute("aria-pressed", String(!!(view && view.dia)));
  const notes = d && d.drawn && Array.isArray(d.notes) ? d.notes.map(String) : [];
  const missing = !!(d && d.drawn && d.missing);
  const cmd = missing && typeof d.install === "string" ? d.install : "";
  $("mdd-diabar").classList.toggle("hidden", !notes.length);
  let text = notes.length ? "not drawn: " + notes.join(" · ") : "";
  if (missing) text += cmd ? " — install it with" : " — install PlantUML (plantuml.com), then";
  $("mdd-dianote").textContent = text;
  $("mdd-diacmd").textContent = cmd;
  $("mdd-diacmd").classList.toggle("hidden", !cmd);
  $("mdd-diacopy").classList.toggle("hidden", !cmd);
  $("mdd-diacheck").classList.toggle("hidden", !missing);
}

function closeMdDiff() {
  closeLayer("mdd");
}

const cell = (u, side) => `<div class="mdd-cell ${side}">${u ? unitHTML(u, esc) : ""}</div>`;

// paint draws the plan for the current choices. Unless fresh, the reader's
// place is kept: the row that was at the top of the screen stays there.
function paint(fresh) {
  if (!view) return;
  const p = prefs();
  const box = $("mdd-box");
  box.classList.toggle("single", p.single);
  box.classList.toggle("marks", !view.file && (p.single || p.marks));
  const at = fresh ? null : topRow();
  const nc = notesNow();
  // a one-file view: the host's own notes, each under the unit holding its last line
  const fn = view.file ? fileNotes() : [];
  const place = nc ? placeNotes(view.res, view.maps, nc.notes.filter(view.host.shown)) : fn.length ? placeNotes(view.res, view.maps, fn.map((n) => ({ ...n, side: "new", line: n.end }))) : null;
  view.sig = view.file ? JSON.stringify(fn) : noteSig(nc);
  $("mdd-hint").textContent = !view.file ? DIFF_HINT : (view.step ? "N / P file · " : "") + (fn.length ? FILE_NOTE_HINT : FILE_HINT);
  const boxes = (list) => list.map((n) => (view.file ? view.fhost.boxHTML(n) : view.host.boxHTML(n, nc.ad, 0))).join("");
  const plan = planRows(view.res, { single: p.single, partial: p.partial, open: view.open, place });
  let html = "";
  for (const e of plan) {
    const c = e.change !== undefined ? ` data-c="${e.change}"` : "";
    if (e.kind === "fold") {
      const notes = e.notes ? ` · ◆ ${e.notes}` : ""; // threads wait under it
      html += `<div class="mdd-fold" data-from="${e.from}" data-i="${e.from}" title="show these rows">⋯ ${e.n} unchanged ${e.n === 1 ? "row" : "rows"}${notes}</div>`;
    } else if (e.kind === "notes") {
      if (e.file) html += `<div class="mdd-notes file" data-i="-1">${boxes(e.list)}</div>`;
      else if (e.list) html += `<div class="mdd-notes" data-i="${e.row}"><span class="mdd-sign"></span><div class="mdd-ncell ${e.side === "old" ? "l" : "r"}">${boxes(e.list)}</div></div>`;
      else html += `<div class="mdd-notes" data-i="${e.row}"><div class="mdd-ncell l">${boxes(e.l)}</div><div class="mdd-ncell r">${boxes(e.r)}</div></div>`;
    } else if (e.kind === "pair") {
      html += `<div class="mdd-row ${rowClass(e.rk)}" data-i="${e.row}"${c}>${cell(e.a, "l")}${cell(e.b, "r")}</div>`;
    } else {
      const sign = e.kind === "del" ? "−" : e.kind === "add" ? "+" : "";
      html += `<div class="mdd-row ${e.kind}" data-i="${e.row}"${c}><span class="mdd-sign">${sign}</span>${cell(e.u, e.kind === "del" ? "l" : "r")}</div>`;
    }
  }
  if (!plan.length) html = `<div class="mdd-empty">nothing to show: both versions render empty</div>`;
  bodyEl().innerHTML = html;
  const cur = view.cur >= 0 ? bodyEl().querySelector(`[data-c="${view.cur}"]`) : null;
  if (cur) markStretch(cur); // the change the reader is on stays marked
  showCursor(); // and the line cursor where it was
  if (at) restoreTop(at);
  doc.render(); // a kept query follows the repaint
  bar.paint();
  syncChrome();
}

const rowClass = (k) => (k === "change" || k === "del" || k === "add" ? k : "same");

// topRow is the first row on screen and how far its top is above the body's:
// what a repaint (another layout, a fold) puts back.
function topRow() {
  const box = bodyEl().getBoundingClientRect();
  for (const el of bodyEl().children) {
    const r = el.getBoundingClientRect();
    if (r.bottom > box.top + 1) return { i: Number(el.dataset.i), dy: r.top - box.top, del: el.classList.contains("del") };
  }
  return null;
}

function restoreTop(at) {
  let best = null;
  for (const el of bodyEl().children) {
    const i = Number(el.dataset.i);
    if (i > at.i) break;
    best = el; // the last element at or before the row: its fold, or the row itself
    if (i === at.i && (at.del || !el.classList.contains("del"))) break;
  }
  if (!best) return;
  bodyEl().scrollTop += best.getBoundingClientRect().top - bodyEl().getBoundingClientRect().top - at.dy;
}

function changeEls() {
  return Array.from(bodyEl().querySelectorAll("[data-c]"));
}

// syncChrome writes the header: change X/N, and what the three chips say.
function syncChrome() {
  if (!view) return;
  const p = prefs();
  const n = (view.res.changes || []).length;
  $("mdd-count").textContent = n ? `change ${view.cur >= 0 ? view.cur + 1 : "–"}/${n}` : "no changes";
  $("mdd-prev").disabled = $("mdd-next").disabled = n === 0;
  $("mdd-layout").textContent = p.single ? "one column" : "two columns";
  $("mdd-marks").setAttribute("aria-pressed", String(p.single || p.marks));
  $("mdd-marks").disabled = p.single; // one column always marks the changes
  $("mdd-fold").setAttribute("aria-pressed", String(p.partial));
  $("mdd-truncated").classList.toggle("hidden", !view.res.truncated);
  $("mdd-line").textContent = lineLabel();
  syncDiagrams();
}

// stepChange lands the next / previous change in the middle of the screen.
// From the change the reader is on while it is still on screen; else from
// what the screen shows (the reader scrolled away).
function stepChange(dir) {
  if (!view) return;
  const els = changeEls();
  if (!els.length) return;
  const box = bodyEl().getBoundingClientRect();
  const cur = els.find((el) => Number(el.dataset.c) === view.cur);
  const onScreen = (el) => {
    const r = el.getBoundingClientRect();
    return r.bottom > box.top && r.top < box.bottom;
  };
  let next;
  if (cur && onScreen(cur)) next = els[els.indexOf(cur) + dir];
  else if (dir > 0) next = els.find((el) => el.getBoundingClientRect().top >= box.top - 1);
  else next = els.filter((el) => el.getBoundingClientRect().top < box.top - 1).pop();
  if (!next) return flash(dir > 0 ? "last change" : "first change");
  landChange(next);
}

function landChange(el) {
  view.cur = Number(el.dataset.c);
  markStretch(el);
  const c = cellIn(el, view.col);
  if (c) setCursor(c, false); // the cursor goes where the step lands
  el.scrollIntoView({ block: "center" });
  syncChrome();
}

// markStretch puts the bar on a change's rows: every changed row from its first.
function markStretch(el) {
  for (const o of bodyEl().querySelectorAll(".mdd-row.chg")) o.classList.remove("chg");
  for (let r = el; r; r = r.nextElementSibling) {
    if (r.classList.contains("mdd-notes")) continue; // a thread's box sits inside the stretch
    if (!r.classList.contains("mdd-row") || r.classList.contains("same") || (r !== el && r.hasAttribute("data-c"))) break;
    r.classList.add("chg");
  }
}

// --- the line cursor ----------------------------------------------------------
// A cursor target is a painted cell that holds a unit; folds and note boxes
// are stepped over.
const cells = () => Array.from(bodyEl().querySelectorAll(".mdd-row > .mdd-cell")).filter((c) => c.firstElementChild);
const sideOf = (cell) => (cell.classList.contains("l") ? "old" : "new");
const rowOf = (cell) => Number(cell.parentElement.dataset.i);

// cellIn is row element el's cell on side, else its other one (a row with
// nothing on the cursor's side shows the cursor on the other).
function cellIn(el, side) {
  const own = Array.from(el.children).filter((c) => c.classList.contains("mdd-cell") && c.firstElementChild);
  return own.find((c) => sideOf(c) === side) || own[0] || null;
}

// cellAt is the painted cell of unit (row, side), or null (under a fold).
function cellAt(row, side) {
  let other = null;
  for (const el of bodyEl().querySelectorAll(`.mdd-row[data-i="${row}"]`)) {
    for (const c of el.children) {
      if (!c.classList.contains("mdd-cell") || !c.firstElementChild) continue;
      if (sideOf(c) === side) return c;
      other = other || c;
    }
  }
  return other;
}

function setCursor(cell, reveal = true) {
  if (!view || !cell) return;
  view.at = { row: rowOf(cell), side: sideOf(cell) };
  showCursor();
  if (reveal) cell.scrollIntoView({ block: "nearest" });
  $("mdd-line").textContent = lineLabel();
}

function showCursor() {
  for (const o of bodyEl().querySelectorAll(".mdd-cell.at")) o.classList.remove("at");
  const c = view && view.at ? cellAt(view.at.row, view.at.side) : null;
  if (c) {
    c.classList.add("at");
    view.at.side = sideOf(c); // the side it is DRAWN on is the side a note goes to
  }
  return c;
}

// curUnit is the unit under the cursor: {u, side, no (its number on its side)}.
function curUnit() {
  if (!view || !view.at) return null;
  const r = view.res.rows[view.at.row];
  if (!r) return null;
  const no = view.at.side === "old" ? r.a : r.b;
  const u = no > 0 ? view.res[view.at.side][no - 1] : null;
  return u ? { u, side: view.at.side, no } : null;
}

// lineLabel names the cursor's source lines: "line 12", "lines 12–14 (old)".
function lineLabel() {
  const c = curUnit();
  const sp = c ? unitSpan(c.u, view.maps[c.side]) : null;
  if (!sp) return "";
  // one long line (a minified page): the place inside it
  const col = sp.first === sp.last && unitCol(c.u) ? ":" + unitCol(c.u) : "";
  return (sp.first === sp.last ? "line " + sp.first + col : `lines ${sp.first}–${sp.last}`) + (c.side === "old" ? " (old)" : "");
}

function stepCursor(dir) {
  const all = cells();
  if (!all.length) return;
  const cur = bodyEl().querySelector(".mdd-cell.at");
  if (!cur) return setCursor(all[dir > 0 ? 0 : all.length - 1]);
  const rows = Array.from(bodyEl().querySelectorAll(".mdd-row"));
  for (let i = rows.indexOf(cur.parentElement) + dir; i >= 0 && i < rows.length; i += dir) {
    const c = cellIn(rows[i], view.col);
    if (c) return setCursor(c);
  }
}

// pageCursor scrolls a screen and puts the cursor on the first unit on it.
function pageCursor(dir) {
  const body = bodyEl();
  body.scrollTop += dir * (body.clientHeight - 40);
  const top = body.getBoundingClientRect().top;
  const rows = Array.from(body.querySelectorAll(".mdd-row"));
  const el = rows.find((r) => r.getBoundingClientRect().top >= top - 1) || rows[rows.length - 1];
  const c = el ? cellIn(el, view.col) : null;
  if (c) setCursor(c, false);
}

function edgeCursor(last) {
  const rows = Array.from(bodyEl().querySelectorAll(".mdd-row"));
  const el = rows[last ? rows.length - 1 : 0];
  const c = el ? cellIn(el, view.col) : null;
  if (!c) return;
  bodyEl().scrollTop = last ? bodyEl().scrollHeight : 0;
  setCursor(c, false);
}

// sideCursor is ← / →: the column the cursor is in (two columns only).
function sideCursor(side) {
  if (prefs().single) return;
  view.col = side;
  const cur = bodyEl().querySelector(".mdd-cell.at");
  const c = cur ? cellIn(cur.parentElement, side) : null;
  if (c && sideOf(c) !== side) return flash("nothing on the " + side + " side of this row");
  if (c) setCursor(c);
}

// landRow puts the cursor on unit (row, side), opening the folds if it is
// under one, in the middle of the screen.
function landRow(row, side) {
  if (!cellAt(row, side)) {
    view.open = true; // the remembered f choice stays as it is
    paint(false);
  }
  const c = cellAt(row, side);
  if (!c) return null;
  view.col = side;
  setCursor(c, false);
  c.scrollIntoView({ block: "center" });
  return c;
}

// gotoLine is : — a line of the new side, or of the old one when the file has
// no new side (the diff's rule). A line that renders nothing lands the next
// unit after it. col > 0 (line:column): the unit holding that byte of the
// line — the units of a minified page share one line.
function gotoLine(n, col = 0) {
  if (!view || !fresh()) return;
  const side = view.maps.new.length ? "new" : "old";
  const hit = rowForLine(view.res, view.maps, side, n, col, true);
  if (!hit) return flash("nothing is rendered on that side");
  landRow(hit.row, side);
  if (hit.past) flash(`line ${n} is past the end of ${view.path} (${hit.last} lines)`, true);
}

// --- the diff under the view ---------------------------------------------------
// fresh reports whether the view still shows what the pane under it holds;
// when it does not, it says so and (for a newer diff of the same file) reads
// it again. Asked before every write and before : .
function fresh() {
  const l = view && view.host ? view.host.live() : null;
  if (!l) return true; // opened without a host: a view of its own
  if (!l.diff || l.path !== view.path) {
    flash("the diff under this view is another file now — esc and open it again", true);
    return false;
  }
  if (view.loading) {
    flash("the file changed under the view: reading it again — try in a moment", true);
    return false;
  }
  if (!sameDiff(l.diff)) {
    if (l.diff !== view.failed) reload(l.diff);
    flash("the file changed under the view — " + (l.diff === view.failed ? "esc and open it again" : "reading it again, try in a moment"), true);
    return false;
  }
  return !view.gone;
}

// sameDiff: d is the diff that was rendered, or another object with the same
// lines (a stack re-reads a file quietly) — which the view then adopts.
function sameDiff(d) {
  if (d === view.diff) return true;
  const a = view.diff.rows;
  const b = d && d.rows;
  if (!Array.isArray(b) || a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i].left_no !== b[i].left_no || a[i].right_no !== b[i].right_no || a[i].left !== b[i].left || a[i].right !== b[i].right) return false;
  }
  view.diff = d;
  return true;
}

// notesNow is whose notes the view shows: the diff's, while it is still this
// file's and takes notes. null: none are shown and the note keys refuse.
function notesNow() {
  if (!view || !view.host || view.gone) return null;
  const l = view.host.live();
  if (!l.diff || l.path !== view.path || !l.ctx || l.ctx.path !== view.path || !view.host.armed(l.ctx)) return null;
  return l;
}

const noteSig = (nc) => (nc ? JSON.stringify([nc.notes, !!state.notesAgentOff, Array.from(state.noteCollapsed || []).sort()]) : "");

// follow runs after the pane under the view repainted (gg:diffpaint): another
// file there takes the notes away, a newer diff of this file is rendered
// again, changed notes are redrawn. Nothing changed: nothing is repainted (a
// repaint would drop a selection).
function follow() {
  if (!view || !view.host) return;
  const l = view.host.live();
  const same = !!l.diff && l.path === view.path;
  if (!same) {
    if (!view.gone) {
      view.gone = true;
      paint(false);
    }
    return;
  }
  if (l.diff === view.loading || l.diff === view.failed) return; // being read, or it could not be
  if (!sameDiff(l.diff)) return reload(l.diff);
  const was = view.gone;
  view.gone = false;
  if (was || noteSig(notesNow()) !== view.sig) paint(false);
}

let followPending = false;
document.addEventListener("gg:diffpaint", () => {
  if (!view || followPending) return;
  followPending = true;
  requestAnimationFrame(() => {
    followPending = false;
    follow();
  });
});
// A refused or failed note action reports on the page's op line, which the
// view covers: say it here too.
document.addEventListener("gg:operr", (e) => {
  if (view) flash(String(e.detail || ""), true);
});

// reload renders a newer diff of the same file; the cursor stays on its line.
async function reload(diff, recheck = false) {
  if (!view || !diff || !Array.isArray(diff.rows) || diff.binary || diff.too_large || diff.truncated) {
    if (view) {
      view.gone = true;
      paint(false);
    }
    return;
  }
  const mine = ++gen;
  const c = curUnit();
  const at = c ? unitPlace(c.u, view.maps[c.side]) : null;
  const keep = at ? { side: c.side, line: at.line, col: at.col } : null;
  // view.diff stays the diff that IS rendered until the answer lands: a write
  // meanwhile is refused (fresh), never anchored through the older lines.
  view.loading = diff;
  let res;
  try {
    res = await ask(view.path, diff, view.dia, recheck);
  } catch (err) {
    if (mine !== gen || !view) return;
    Object.assign(view, { loading: null, failed: diff, gone: true });
    if (view.file) {
      // the text on screen is not the host's: say so, draw no notes, and let
      // the host's next paint try again
      view.lines = [];
      view.stale = true;
      setTitle();
    }
    paint(false);
    return flash("rendered view: " + err.message, true);
  }
  if (mine !== gen || !view) return;
  Object.assign(view, { res, diff, maps: lineMaps(diff.rows), open: new Set(), cur: -1, at: null, gone: false, loading: null, failed: null });
  paint(false);
  const hit = keep && keep.line ? rowForLine(view.res, view.maps, keep.side, keep.line, keep.col) : null;
  const cell = hit ? cellAt(hit.row, keep.side) : null;
  if (cell) setCursor(cell, false);
  else edgeCursor(false);
}

// --- notes -----------------------------------------------------------------------
const noteEls = () => Array.from(bodyEl().querySelectorAll(".mdd-note[data-note]"));

// applyFolds puts each thread's fold on its box (state.noteCollapsed is the
// diff's own set: a thread folded here is folded there).
function applyFolds() {
  for (const el of noteEls()) el.classList.toggle("collapsed", state.noteCollapsed.has(el.dataset.note));
  if (view) view.sig = noteSig(notesNow());
}

function addNote() {
  if (!view || !fresh()) return;
  const nc = notesNow();
  if (!nc) return flash(view.host && view.host.live().ctx && view.host.live().ctx.review ? "a review's notes are read-only" : "this diff takes no notes", true);
  const c = curUnit();
  const no = c ? anchorLine(c.u, view.maps[c.side]) : 0;
  if (!no) return flash("no source line here to hang a note on", true);
  const why = view.host.addAt(nc.ad, { side: c.side, no });
  if (why) flash(why, true);
}

// noteHere is the thread E / R / z act on: the one } { last landed on while it
// hangs off the cursor's unit, else the first under that unit, else the last
// one above the cursor (the diff pane's rule).
function noteHere() {
  const nc = notesNow();
  if (!nc) return null;
  const cur = bodyEl().querySelector(".mdd-cell.at");
  const els = noteEls();
  if (!els.length) return null;
  let pick = null;
  if (cur) {
    const side = sideOf(cur) === "old" ? "l" : "r";
    const box = cur.parentElement.nextElementSibling;
    const own = box && box.classList.contains("mdd-notes") ? Array.from(box.querySelectorAll(".mdd-note[data-note]")).filter((el) => !el.closest(".mdd-ncell") || prefs().single || el.closest(".mdd-ncell").classList.contains(side)) : [];
    pick = own.find((el) => el.dataset.note === view.noteId) || own[0] || null;
    if (!pick) for (const el of els) if (cur.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_PRECEDING) pick = el; // the last thread ABOVE the cursor
  }
  return view.host.find((pick || els[0]).dataset.note);
}

function onNote(fn) {
  if (!view || !fresh()) return;
  if (!notesNow()) return flash("this diff takes no notes", true);
  const n = noteHere();
  if (!n) return flash("no note here", true);
  fn(n);
}

function foldNote(id) {
  if (!view || !notesNow()) return;
  view.host.fold(id);
  applyFolds();
}

// stepNote is } / { — the next / previous thread, top to bottom, wrapping;
// the cursor goes to the unit it hangs off.
function stepNote(dir) {
  const nc = notesNow();
  if (!view || !nc) return flash("this diff takes no notes", true);
  const place = placeNotes(view.res, view.maps, nc.notes.filter(view.host.shown));
  const order = [];
  for (const e of planRows(view.res, { single: prefs().single, place })) {
    if (e.kind !== "notes") continue;
    for (const n of e.list || []) order.push({ id: n.id, row: e.row, side: e.side || "new" });
    for (const n of e.l || []) order.push({ id: n.id, row: e.row, side: "old" });
    for (const n of e.r || []) order.push({ id: n.id, row: e.row, side: "new" });
  }
  if (!order.length) return flash("no notes in this file");
  const at = view.at ? view.at.row : -1;
  let i = order.findIndex((o) => o.id === view.noteId);
  if (i >= 0) i = (i + dir + order.length) % order.length;
  else if (dir > 0) i = Math.max(0, order.findIndex((o) => o.row >= at));
  else {
    i = order.length - 1;
    for (let k = 0; k < order.length; k++) if (order[k].row < at) i = k;
  }
  const o = order[i];
  if (o.row >= 0) landRow(o.row, o.side);
  view.noteId = o.id;
  const el = noteEls().find((x) => x.dataset.note === o.id);
  if (!el) return;
  el.scrollIntoView({ block: "center" });
  el.classList.add("flash");
  setTimeout(() => el.classList.remove("flash"), 900);
}

let flashTimer = 0;
function flash(text, isErr = false) {
  const el = $("mdd-flash");
  el.textContent = text;
  el.classList.toggle("err", isErr);
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => { el.textContent = ""; }, isErr ? 6000 : 1800);
}

function setPref(patch) {
  saveUI(patch);
  paint(false);
}

// stepFile is N / P: the next / previous file that can be rendered, of the
// list the view was opened from (the files beside a diff, a stack's, an
// overview split's stacked files), opened rendered — the opener's step(dir)
// does the walk and answers false at the end of its list. One press, no wrap.
// A file viewer, a preview and blame hold one file.
function stepFile(dir) {
  if (!view) return;
  if (!view.step) return flash("this is one file — no other to step to");
  if (!view.step(dir)) flash(dir > 0 ? "no next file to render" : "no previous file to render");
}

const toggleLayout = () => setPref({ md_single: !prefs().single });
const toggleMarks = () => {
  if (prefs().single) return flash("one column always highlights the changes");
  setPref({ md_plain: prefs().marks }); // stored inverted: the marks are on by default
};
function toggleFold() {
  if (view) view.open = new Set(); // flipping forgets the runs opened before
  setPref({ md_partial: !prefs().partial });
}

// --- search: / @ ] [ over the painted text (docsearch.js) --------------------
const search = new Search();
const doc = docSearchHost({ body: bodyEl, search, focus: () => bodyEl().focus({ preventScroll: true }) });
const bar = bindSearchBar("mdd-search", doc);

function searchKey(e) {
  if (e.key === "/" || e.key === "@") {
    e.preventDefault();
    bar.open(e.key === "@");
    return true;
  }
  if (e.key === "]" || e.key === "[") {
    if (!search.query) return false;
    e.preventDefault();
    bar.step(e.key === "]" ? 1 : -1);
    const hit = bodyEl().querySelector(".hit.cur");
    const c = hit ? hit.closest(".mdd-cell") : null;
    if (c) setCursor(c, false); // the cursor goes where the search lands
    return true;
  }
  if (e.key === "Escape" && search.active()) {
    e.preventDefault();
    bar.clear();
    return true;
  }
  return false;
}

// onKey: every key the view uses is taken here (and prevented, so the layer's
// default does not act on it a second time); esc is left to the stack, which
// closes the view.
function onKey(e) {
  if (e.target === $("mdd-search-input")) return true; // the query's own keys
  if (e.ctrlKey || e.metaKey || e.altKey) return false;
  if (searchKey(e)) return true;
  if (e.key === "Escape") return false;
  const take = (fn) => {
    e.preventDefault();
    fn();
    return true;
  };
  switch (e.key) {
    case "ArrowDown": case "j": return take(() => stepCursor(1));
    case "ArrowUp": case "k": return take(() => stepCursor(-1));
    case "PageDown": return take(() => pageCursor(1));
    case "PageUp": return take(() => pageCursor(-1));
    case "Home": return take(() => edgeCursor(false));
    case "End": return take(() => edgeCursor(true));
    case "ArrowLeft": return view && view.file ? false : take(() => sideCursor("old"));
    case "ArrowRight": return view && view.file ? false : take(() => sideCursor("new"));
    case ":": return take(() => openGotoLine(gotoLine, { cols: true }));
    case "g": return take(toggleDiagrams);
    case " ": return take(() => pageCursor(1));
    case "M": return take(closeMdDiff);
    case "N": return take(() => stepFile(1));
    case "P": return take(() => stepFile(-1));
  }
  if (view && view.file) return fileKey(e.key) ? take(() => {}) : false;
  switch (e.key) {
    case "c": return take(addNote);
    case "E": return take(() => onNote((n) => view.host.edit(n)));
    case "R": return take(() => onNote((n) => view.host.reply(n)));
    case "z": return take(() => onNote((n) => foldNote(n.id)));
    case "Z": return take(() => foldNote(null));
    case "a": return take(() => (notesNow() ? view.host.agents() : flash("this diff takes no notes", true)));
    case "}": return take(() => stepNote(1));
    case "{": return take(() => stepNote(-1));
    case "Tab": return e.shiftKey ? false : take(toggleLayout);
    case "h": return take(toggleMarks); // not m: M opens and leaves this view
    case "f": return take(toggleFold);
    case "n": case ".": return take(() => stepChange(1));
    case "p": case ",": return take(() => stepChange(-1));
  }
  return false;
}

$("mdd-prev").addEventListener("click", () => stepChange(-1));
$("mdd-next").addEventListener("click", () => stepChange(1));
$("mdd-layout").addEventListener("click", toggleLayout);
$("mdd-marks").addEventListener("click", toggleMarks);
$("mdd-fold").addEventListener("click", toggleFold);
$("mdd-dia").addEventListener("click", toggleDiagrams);
$("mdd-diacopy").addEventListener("click", () => copyText($("mdd-diacmd").textContent, "the install command"));
$("mdd-diacheck").addEventListener("click", () => {
  if (view && view.loading) return flash("still drawing — try in a moment");
  setDiagrams(true, true);
});
$("mdd-close").addEventListener("click", closeMdDiff);
$("mdd").addEventListener("mousedown", (e) => {
  if (e.target === $("mdd")) closeMdDiff(); // a click on the backdrop
});
bodyEl().addEventListener("click", (e) => {
  if (!view) return;
  const fold = e.target.closest(".mdd-fold");
  if (fold) {
    if (view.open !== true) view.open.add(Number(fold.dataset.from));
    return paint(false);
  }
  if (!getSelection().isCollapsed) return; // a drag selects, it does not click
  const act = view.file ? e.target.closest(".vnote [data-nact]") : null;
  if (act) return fileNoteClick(act);
  const box = e.target.closest(".mdd-note[data-note]");
  if (box) {
    // A thread's link opens what it points at; its title is its fold handle.
    const link = e.target.closest(".notelink[data-link]");
    if (link && view.host) {
      closeMdDiff();
      return view.host.openLink(link.dataset.link);
    }
    view.noteId = box.dataset.note;
    if (e.target.closest(".notetitle[data-collapse]")) foldNote(box.dataset.note);
    return;
  }
  const c = e.target.closest(".mdd-cell");
  if (c && c.firstElementChild) {
    view.col = sideOf(c);
    setCursor(c, false);
  }
});
// A thread's (or one reply's) own menu: the diff pane's.
bodyEl().addEventListener("contextmenu", (e) => {
  if (!view || !view.host || e.target.closest("a[href]")) return;
  const el = e.target.closest("[data-note]");
  if (!el || !el.closest(".mdd-note") || !notesNow()) return;
  const n = view.host.find(el.dataset.note);
  if (!n) return;
  e.preventDefault();
  view.noteId = el.closest(".mdd-note").dataset.note;
  view.host.menu(n, e.clientX, e.clientY);
});
// A selection stays in ONE column: dragging from a cell makes the other side
// unselectable, so a copy never interleaves the old text with the new.
bodyEl().addEventListener("mousedown", (e) => {
  const c = e.target.closest(".mdd-cell");
  const box = $("mdd-box");
  box.classList.toggle("sel-l", !!c && c.classList.contains("l"));
  box.classList.toggle("sel-r", !!c && c.classList.contains("r"));
});

registerHelp({
  key: "M · rendered view",
  html:
    "in the diff of a markdown file (<b>.md</b>, <b>.markdown</b>, <b>.mdown</b>) or an HTML file (<b>.html</b>, <b>.htm</b>, <b>.xhtml</b>; also the <b>rendered</b> button, in a stack the file being read): " +
    "the old and the new version <b>rendered</b> instead of their source, the changes marked — a change that only touches the formatting or the markup " +
    "(a re-wrapped paragraph, another bullet character, a renamed class) disappears. An HTML file is read as the text a browser would show: its headings, paragraphs, lists, tables and preformatted text — " +
    "no script runs, no stylesheet is applied, nothing is fetched; the head, scripts and hidden elements show nothing. <b>tab</b> two columns (old │ new) ↔ one column (a changed stretch shows " +
    "its old text, then its new); <b>h</b> two columns: the tint on changed rows and the marks on the words that differ, off and on again (on at first; one column always marks them); " +
    "<b>N</b> / <b>P</b> the next / previous file that can be rendered (markdown, HTML, a diagram file) — of the files beside the diff, of a stack, or of an overview split's stacked files — opened rendered, the files in between passed over; " +
    "<b>f</b> only the changed rows, three around each (click a ⋯ line to open it); <b>g</b> (the <b>diagrams</b> button) a markdown file's Mermaid / PlantUML blocks drawn as diagrams ↔ their source — " +
    "asked when the view opens until you answer always / never; a changed diagram shows whole, old and new; Mermaid is drawn as text, PlantUML as a picture by the separate PlantUML program, " +
    "run sandboxed (when it is missing the bar under the header shows the install command and <b>check again</b>); <b>n</b> / <b>p</b> or <b>.</b> / <b>,</b> next / previous change; " +
    "<b>/</b> <b>@</b> <b>]</b> <b>[</b> search the rendered text; a drag selects one column only; <b>esc</b> or <b>M</b> goes back to the diff where it was. " +
    "A <b>line cursor</b> (↑ ↓ j k, pgup / pgdn, home / end, a click; <b>←</b> / <b>→</b> the old / new column) sits on one paragraph, code line or table row, and the header names the source lines it was written on; " +
    "<b>:</b> goes to a line of the new version (a line that renders nothing — a blank, a fence — lands the next thing after it); <b>line:column</b> lands the block holding that byte of the line (the blocks of a minified page share one line). " +
    "The diff's <b>review notes</b> are drawn under the block that holds their line: <b>c</b> writes one on the cursor's block (a paragraph's last line, a code line's or table row's own), " +
    "<b>E</b> edits and <b>R</b> answers the thread under the cursor, <b>z</b> / <b>Z</b> fold it / all, <b>}</b> / <b>{</b> step between threads, <b>a</b> hides the agents' notes; right-click a thread for the rest (resolve, mark, links, remove). " +
    "The three choices are remembered — the TUI's M in a diff. " +
    "<b>M outside a diff</b> — in the file viewer, the focused F preview and blame — shows that one file rendered in the same view: one column, nothing marked, " +
    "with the cursor, <b>:</b>, the search and <b>g</b>. It opens where the reader was (the cursor's line, else the first line on screen) and follows the file: a change on disk is rendered again, the cursor kept on its line. " +
    "The file viewer's notes (an agent's, a review's remarks) are drawn under their block: <b>}</b> / <b>{</b> step between them, <b>d</b> deletes and <b>r</b> copies the reference of the note on the cursor's block. Blame's view is the text as it was, without notes — and so is <b>M</b> on an overview split's stacked files (S), which renders the file the cursor is in. " +
    "A <b>diagram file</b> (<b>.mmd</b>, <b>.mermaid</b>, <b>.puml</b>, <b>.plantuml</b>, <b>.pu</b>) opens the same way, in a diff and outside one: the whole file is one diagram, drawn at once without the question; " +
    "<b>g</b> shows its source for that view, and the saved choice is left alone. " +
    "Settings → <b>rendered diffs</b> ([ui] rendered_diff) opens a markdown or HTML file's diff rendered at once (M shows the source; a diagram file's diff stays source)",
});

export { closeMdDiff, lineOnScreen, mdDiffRefusal, openMdDiff, openRenderedFile };
