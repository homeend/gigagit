// mddiff.js — the rendered view of a markdown file's diff: the TUI's M in a
// diff (internal/tui/md_diff.go), as an overlay over the diff pane.
//
// The page sends the server the lines of the diff it is ALREADY showing
// (POST /api/mddiff) and gets both versions back as rendered units, aligned
// and with the changed words marked (internal/mddiff). So the view is of
// exactly the bytes the diff shows, whatever diff that is — a commit, the
// working tree, a merge preview, a review, a stack's file.
//
// Two layouts, tab between them: two columns (old │ new, rows aligned) and
// one column (a changed stretch as its old units, then its new ones). m marks
// the changes in two columns (one column always marks them), f shows only the
// changed rows with three around each. The three choices are remembered
// (/api/uistate). The browser wraps the text, so what is compared is whole
// paragraphs, not the TUI's wrapped rows: "change X/N" counts the same
// changes, a "row" here is a paragraph.
//
// mdunits.js is the pure half (what a layout shows, how a unit is painted).
import { $, esc, postJSON, state } from "./core.js";
import { closeLayer, pushLayer, scrollLayerKey } from "./layers.js";
import { opLine } from "./ops.js";
import { registerHelp } from "./menus.js";
import { saveUI } from "./uistate.js";
import { Search } from "./inviewsearch.js";
import { bindSearchBar } from "./searchbar.js";
import { docSearchHost } from "./docsearch.js";
import { isMarkdownPath, planRows, sideLines, unitHTML } from "./mdunits.js";

// The view on screen: the comparison, the plan painted from it, the folds the
// reader opened and the change the reader is on (-1: none yet).
let view = null;
let gen = 0; // a newer open (or a close) makes an older answer stale

const bodyEl = () => $("mdd-body");
const prefs = () => {
  const ui = state.ui && state.ui.saved ? state.ui : {};
  return { single: !!ui.md_single, marks: !!ui.md_marks, partial: !!ui.md_partial };
};

// mdDiffRefusal is why src cannot be shown rendered ("" when it can): never a
// silently degraded render. src is {path, diff, why} — diff an /api/diff
// answer, null while it is still loading; why a reason the caller already has.
function mdDiffRefusal(src) {
  if (!src) return "rendered view: not available for this diff";
  if (!isMarkdownPath(src.path)) return "rendered view: markdown files only";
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
async function openMdDiff(src, still = () => true) {
  const why = mdDiffRefusal(src);
  if (why) return opLine(why, true);
  const mine = ++gen;
  let res;
  try {
    res = await postJSON("/api/mddiff", { old: sideLines(src.diff.rows, "old"), new: sideLines(src.diff.rows, "new") });
  } catch (err) {
    if (mine !== gen || !still()) return;
    return opLine(/too large/i.test(err.message) ? "rendered view: the file is too large" : "rendered view: " + err.message, true);
  }
  if (mine !== gen || !still()) return; // another open, or the reader moved on
  view = { res, title: src.title || src.path, open: new Set(), cur: -1 };
  search.clear();
  bar.reset();
  $("mdd-title").textContent = "rendered: " + view.title;
  pushLayer("mdd", $("mdd"), { onKey, onClose: () => { view = null; gen++; } });
  $("mdd-box").classList.remove("sel-l", "sel-r");
  paint(true);
  bodyEl().scrollTop = 0;
  bodyEl().focus({ preventScroll: true });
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
  box.classList.toggle("marks", p.single || p.marks);
  const at = fresh ? null : topRow();
  const plan = planRows(view.res, { single: p.single, partial: p.partial, open: view.open });
  let html = "";
  for (const e of plan) {
    const c = e.change !== undefined ? ` data-c="${e.change}"` : "";
    if (e.kind === "fold") {
      html += `<div class="mdd-fold" data-from="${e.from}" data-i="${e.from}" title="show these rows">⋯ ${e.n} unchanged ${e.n === 1 ? "row" : "rows"}</div>`;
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
  el.scrollIntoView({ block: "center" });
  syncChrome();
}

// markStretch puts the bar on a change's rows: every changed row from its first.
function markStretch(el) {
  for (const o of bodyEl().querySelectorAll(".mdd-row.cur")) o.classList.remove("cur");
  for (let r = el; r && r.classList.contains("mdd-row") && !r.classList.contains("same") && (r === el || !r.hasAttribute("data-c")); r = r.nextElementSibling) {
    r.classList.add("cur");
  }
}

let flashTimer = 0;
function flash(text) {
  const el = $("mdd-flash");
  el.textContent = text;
  clearTimeout(flashTimer);
  flashTimer = setTimeout(() => { el.textContent = ""; }, 1800);
}

function setPref(patch) {
  saveUI(patch);
  paint(false);
}

const toggleLayout = () => setPref({ md_single: !prefs().single });
const toggleMarks = () => {
  if (prefs().single) return flash("one column always marks the changes");
  setPref({ md_marks: !prefs().marks });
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
  if (scrollLayerKey(bodyEl(), e, true)) return true;
  const take = (fn) => {
    e.preventDefault();
    fn();
    return true;
  };
  switch (e.key) {
    case "Tab": return e.shiftKey ? false : take(toggleLayout);
    case "m": return take(toggleMarks);
    case "f": return take(toggleFold);
    case "n": case ".": return take(() => stepChange(1));
    case "p": case ",": return take(() => stepChange(-1));
    case " ": return take(() => { bodyEl().scrollTop += bodyEl().clientHeight - 40; });
    case "M": return take(closeMdDiff);
  }
  return false;
}

$("mdd-prev").addEventListener("click", () => stepChange(-1));
$("mdd-next").addEventListener("click", () => stepChange(1));
$("mdd-layout").addEventListener("click", toggleLayout);
$("mdd-marks").addEventListener("click", toggleMarks);
$("mdd-fold").addEventListener("click", toggleFold);
$("mdd-close").addEventListener("click", closeMdDiff);
$("mdd").addEventListener("mousedown", (e) => {
  if (e.target === $("mdd")) closeMdDiff(); // a click on the backdrop
});
bodyEl().addEventListener("click", (e) => {
  const fold = e.target.closest(".mdd-fold");
  if (!fold || !view) return;
  view.open.add(Number(fold.dataset.from));
  paint(false);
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
  key: "M · rendered markdown",
  html:
    "in the diff of a markdown file (<b>.md</b>, <b>.markdown</b>, <b>.mdown</b>; also the <b>rendered</b> button, in a stack the file being read): " +
    "the old and the new version <b>rendered</b> instead of their source, the changes marked — a change that only touches the formatting " +
    "(a re-wrapped paragraph, another bullet character) disappears. <b>tab</b> two columns (old │ new) ↔ one column (a changed stretch shows " +
    "its old text, then its new); <b>m</b> two columns: tint the changed rows and mark the words that differ (one column always does); " +
    "<b>f</b> only the changed rows, three around each (click a ⋯ line to open it); <b>n</b> / <b>p</b> or <b>.</b> / <b>,</b> next / previous change; " +
    "<b>/</b> <b>@</b> <b>]</b> <b>[</b> search the rendered text; a drag selects one column only; <b>esc</b> or <b>M</b> goes back to the diff where it was. " +
    "The three choices are remembered — the TUI's M in a diff",
});

export { closeMdDiff, mdDiffRefusal, openMdDiff };
