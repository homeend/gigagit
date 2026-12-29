// panefocus.js — the page's ONE keyboard focus: which control takes the keys.
// A control is the sidebar, the commit list, the file list or the diff; tab /
// shift+tab, ←/→ and a click move it, and the ring (.focused) shows it. The
// browser's own focus never decides: a page button cannot hold it, so enter on
// a list can never also press pull. keys.js routes every key by focusTarget().
import { $, state } from "./core.js";
import { focusSideSearch } from "./sidesearch.js";

const STOP_PANE = { side: "branches-pane", commits: "commits-pane", diff: "diff-pane", files: "files-pane" };

// --- pane focus (pure; guarded against Go) ---
// nextStop is the control tab / shift+tab reach from cur: wraps round; a cur
// that is off screen goes to the first control.
function nextStop(order, cur, dir) {
  if (!order.length) return cur;
  const i = order.indexOf(cur);
  if (i < 0) return order[0];
  return order[(i + dir + order.length) % order.length];
}

// edgeStop is the control ←/→ reach from cur: its neighbour, and no further.
function edgeStop(order, cur, dir) {
  const i = order.indexOf(cur);
  if (i < 0) return order.length ? order[0] : cur;
  return order[Math.max(0, Math.min(order.length - 1, i + dir))];
}

// sideTarget is where a sidebar key puts the row cursor at cur in n rows of
// which page show a screen; -1 for a key that does not move it.
function sideTarget(key, cur, n, page) {
  switch (key) {
    case "ArrowDown": case "j": return n ? Math.min(n - 1, cur + 1) : cur;
    case "ArrowUp": case "k": return Math.max(0, cur - 1);
    case "PageDown": return n ? Math.min(n - 1, cur + page) : cur;
    case "PageUp": return Math.max(0, cur - page);
    case "Home": return 0;
    case "End": return n ? n - 1 : cur;
  }
  return -1;
}

// sideFind is where the remembered row (its key, place and whether it was a
// session or task sub-row) is among the rows now on screen ([{key, sub}]):
// at its place, else by its key; one that is gone gives way to the row at its
// place — but a removed sub-row's cursor stays under its parent: on the next
// sub-row there, or for the last one the row above. -1: nothing remembered.
function sideFind(rows, was) {
  if (was.idx < 0 || !rows.length) return -1;
  if (rows[was.idx] && rows[was.idx].key === was.key) return was.idx;
  const same = rows.findIndex((r) => r.key === was.key);
  if (same >= 0) return same;
  if (was.sub && was.idx > 0 && !(rows[was.idx] && rows[was.idx].sub)) return Math.min(was.idx, rows.length) - 1;
  return Math.min(was.idx, rows.length - 1);
}
// --- end pane focus ---

const shown = (id) => $(id).getClientRects().length > 0;

// focusTarget names the control that takes the keys. A control that has left
// the screen (the sidebar behind a diff or t, a folded file list) gives way.
function focusTarget() {
  if (state.sideFocus && shown("branches-pane")) return "side";
  if (state.layout === "diff") return state.fileListFocus && !state.filesHidden && shown("files-pane") ? "files" : "diff";
  return state.pane === "commits" ? "commits" : "files";
}

// focusOrder lists the controls on screen, left to right.
function focusOrder() {
  const order = [];
  if (shown("branches-pane")) order.push("side");
  if (shown("commits-pane")) order.push("commits");
  if (shown("diff-pane")) order.push("diff");
  if (shown("files-pane") && !state.filesHidden) order.push("files");
  return order;
}

// branchesShow is alt+w's "you are here" (the TUI's worktreeShownInBranches): the
// Branches list has the keys and its cursor on the viewed worktree's row —
// its branch's ({branch}), or its own when it is on a detached HEAD ({wt}) —
// or on any row when it has none to land on (null). A hidden sidebar has
// nothing to show, so it never holds the walk back.
function branchesShow(at) {
  if (!shown("branches-pane")) return true;
  if (focusTarget() !== "side") return false;
  if (!at) return true;
  const row = sideRow();
  if (!row || !(row.classList.contains("head") || row.classList.contains("landed"))) return false;
  if (at.wt) return row.matches("#branches-list li[data-wt]") && row.dataset.wt === at.wt;
  return row.matches("#branches-list li[data-n]") && row.dataset.n === at.branch;
}

let epoch = 0; // counts the user's focus moves (a slow open must not undo one)
const focusEpoch = () => epoch;

// setFocus gives the keys to a control, taking them from any page field or
// button that holds the browser's focus (keepField: the click is ON a field).
function setFocus(target, keepField) {
  epoch++;
  state.sideFocus = target === "side";
  if (target === "commits") {
    state.pane = "commits";
    state.fileListFocus = false;
  } else if (target === "files") {
    state.pane = "files";
    state.fileListFocus = true;
  } else if (target === "diff") {
    state.pane = "files";
    state.fileListFocus = false;
  }
  const a = document.activeElement;
  if (!keepField && a && a !== document.body && a.closest("input,textarea,button")) a.blur();
  focusPane();
}

const cycleFocus = (dir) => setFocus(nextStop(focusOrder(), focusTarget(), dir));
const stepFocus = (dir) => setFocus(edgeStop(focusOrder(), focusTarget(), dir));

// focusPane paints the focus: the ring on the control that has it, the row
// cursor when that is the sidebar.
function focusPane() {
  const on = state.consoleUp ? "" : STOP_PANE[focusTarget()];
  Object.values(STOP_PANE).forEach((id) => $(id).classList.toggle("focused", id === on));
  paintRing();
  paintSideCursor();
}

// paintRing lays the ring over the focused control. It is an element of its own
// because a pane's own outline paints under the pane's positioned content: a
// selected top row or a sticky header hid that edge.
function paintRing() {
  const ring = $("focus-ring");
  const el = document.querySelector("#panes .focused");
  const r = el ? el.getBoundingClientRect() : null;
  const on = !!r && r.width > 0 && r.height > 0;
  ring.classList.toggle("hidden", !on);
  if (!on) return;
  ring.style.left = r.left + "px";
  ring.style.top = r.top + "px";
  ring.style.width = r.width + "px";
  ring.style.height = r.height + "px";
}

// focusFromPointer: a press inside a control focuses it — a right-click and a
// press on its header or a button too, whatever else that press does.
function focusFromPointer(el) {
  if (!el.closest) return;
  const field = !!el.closest("input,textarea");
  if (el.closest("#branches-pane")) {
    pressedFrom = sideIdx >= 0 && sideSectionOf(sideRow()) === "branches" ? sideRow() : null;
    const row = el.closest("li, .side-header");
    if (row) {
      if (!row.classList.contains("landed")) dropLanding();
      setSideRow(row);
    }
    setFocus("side", field);
  } else if (el.closest("#commits-pane")) setFocus("commits", field);
  else if (el.closest("#files-pane")) {
    if (!state.filesHidden) setFocus("files", field); // the folded strip is no list
  }
  else if (el.closest("#diff-pane, #symleft-pane")) setFocus("diff", field);
}

// A page button never takes the browser's focus from a mouse press: it would
// keep it, and the next enter would press it again. The click still fires. A
// field the press leaves still loses it, as with any other press.
const PAGE_CHROME = "#top, #panes, #foot, #conflict-bar, #bigrepo-bar";

function keepButtonsUnfocused(e) {
  if (!e.target.closest || !e.target.closest("button") || !e.target.closest(PAGE_CHROME)) return;
  e.preventDefault();
  const a = document.activeElement;
  if (a && a.closest && a.closest("input,textarea")) a.blur();
}

// pageButtonKey: a page button that holds the browser's focus anyway gets no
// key — enter and space go to the focused control, never to the button.
function pageButtonKey(e) {
  if (e.key !== "Enter" && e.key !== " ") return;
  if (!e.target.closest || !e.target.closest("button") || !e.target.closest(PAGE_CHROME)) return;
  e.preventDefault();
  e.target.blur();
}

// --- the sidebar's row cursor ---
// The rows are what the sidebar shows, top to bottom: every section's header
// (enter folds it) and the rows of the open sections, as one list. A row is
// remembered by what it names, so a live refresh keeps the cursor on it.
let sideKeyOf = "";
let sideIdx = -1;
let sideSub = false; // it was a session or task row under a branch or worktree

function sideRows() {
  return [...$("branches-pane").querySelectorAll(".side-header, li")].filter((el) => el.getClientRects().length);
}

// The section is part of the key: a session has a row under its branch and one
// under its worktree. The passing marks (cursor, landing, attention) are not.
const rowKey = (el) =>
  el.id ||
  sideSectionOf(el) + JSON.stringify({ ...el.dataset }) + el.className.replace(/\b(kbcur|landed|attn)\b/g, "").replace(/\s+/g, " ").trim() + (Object.keys(el.dataset).length ? "" : el.textContent);
const isSubRow = (el) => el.classList.contains("wsess");

// sideRowBeforePress is the cursor's Branches row as the last press found it: the press
// itself moves the cursor, and a shift+click runs from where it was. null
// in another section, or before the sidebar was ever used.
let pressedFrom = null;
const sideRowBeforePress = () => pressedFrom;

// moveSideRow puts the cursor on row and shows it.
function moveSideRow(row) {
  if (row !== sideRow()) dropLanding();
  setSideRow(row);
  paintSideCursor();
  row.scrollIntoView({ block: "nearest" });
}

// The Branches section's own keys (sidebar.js): asked before every other
// sidebar key, true when taken.
let branchRowKey = () => false;
function onBranchRowKey(fn) {
  branchRowKey = fn;
}

function setSideRow(row) {
  sideKeyOf = rowKey(row);
  sideIdx = sideRows().indexOf(row);
  sideSub = isSubRow(row);
}

// sideRow finds the cursor's row, re-finding it after a repaint; a sidebar
// entered for the first time starts on the checked-out branch.
function sideRow() {
  const rows = sideRows();
  if (!rows.length) return null;
  if (sideIdx >= 0 && rows[sideIdx] && rowKey(rows[sideIdx]) === sideKeyOf) return rows[sideIdx]; // unmoved: no other row's key is built
  const at = sideFind(rows.map((r) => ({ key: rowKey(r), sub: isSubRow(r) })), { key: sideKeyOf, idx: sideIdx, sub: sideSub });
  if (at >= 0) return rows[at];
  return rows.find((r) => r.matches("#branches-list li.head")) || rows[0];
}

// cursorSideRow is the row the keys act on: null while they are elsewhere.
const cursorSideRow = () => (focusTarget() === "side" ? sideRow() : null);

// dropLanding: the walk's landing mark (sidebar.js land) is the sidebar's one
// cursor while it stands; a move to another row ends it.
function dropLanding() {
  if (!state.landing) return;
  state.landing = null;
  $("branches-pane").querySelectorAll(".landed").forEach((el) => el.classList.remove("landed"));
}

function paintSideCursor() {
  $("branches-pane").querySelectorAll(".kbcur").forEach((el) => el.classList.remove("kbcur"));
  if (state.consoleUp || focusTarget() !== "side") return;
  const landed = $("branches-pane").querySelector("li.landed");
  if (landed) setSideRow(landed);
  const row = sideRow();
  if (!row) return;
  row.classList.add("kbcur");
  setSideRow(row);
  // A kept key, the pull-requests A: "that section has focus".
  state.prFocus = !!row.closest("#prs-header, #pr-search-box, #prs-list");
}

// The bare keys of the OTHER controls: on the sidebar they do nothing, rather
// than reach a list that is not focused.
const SIDE_DEAD = new Set(["s", "u", "m", "o", "I", "a", "c", "E", "z", "Z", "}", "{", "-", "_", ",", "@", "/", ":", "[", "]", "ArrowLeft", " "]);

// sideSectionOf names the section a sidebar row (or header) belongs to.
function sideSectionOf(row) {
  if (!row) return "";
  const id = row.classList.contains("side-header") ? row.id : (row.closest("ul") || {}).id || "";
  return id.replace(/-(header|list)$/, "");
}

// sideKey is a key on the focused sidebar; true when it took it.
function sideKey(e) {
  if (e.ctrlKey || e.metaKey || e.altKey) return false;
  const row = sideRow();
  if (sideSectionOf(row) === "branches" && branchRowKey(e, row)) {
    e.preventDefault();
    return true;
  }
  if (e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
    e.preventDefault();
    return true;
  }
  const rows = sideRows();
  // The TUI's / on a focused list: the caret goes to the row's section's
  // search box (sidesearch.js); a section without one keeps / dead.
  if (e.key === "/" && focusSideSearch(sideSectionOf(row))) {
    e.preventDefault();
    return true;
  }
  const cur = row ? rows.indexOf(row) : 0;
  const page = Math.max(1, Math.floor(rows.length && row ? $("branches-pane").clientHeight / (row.offsetHeight || 20) / 4 : 5));
  const to = sideTarget(e.key, cur, rows.length, page);
  if (to >= 0) {
    e.preventDefault();
    if (rows[to]) moveSideRow(rows[to]);
    return true;
  }
  if (e.key === "Enter") {
    e.preventDefault();
    if (row) row.click();
    return true;
  }
  if (e.key === ".") {
    e.preventDefault();
    if (row) {
      const r = row.getBoundingClientRect();
      row.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: r.left + 24, clientY: r.bottom }));
    }
    return true;
  }
  if (e.key === "ArrowRight" || e.key === "Escape") {
    e.preventDefault();
    setFocus(state.pane === "files" && shown("files-pane") ? "files" : "commits");
    return true;
  }
  if (SIDE_DEAD.has(e.key)) {
    e.preventDefault();
    return true;
  }
  return false;
}

document.addEventListener("gg:layers", focusPane);

// The ring follows its control when the window, a bar or a drag resizes it.
const ringWatch = new ResizeObserver(paintRing);
[$("panes"), ...Object.values(STOP_PANE).map($)].forEach((el) => ringWatch.observe(el));

// A live refresh rebuilds the rows: the cursor's class goes with them.
new MutationObserver(() => {
  if (state.sideFocus) paintSideCursor();
}).observe($("branches-pane"), { childList: true, subtree: true });

export { branchesShow, cursorSideRow, cycleFocus, focusEpoch, focusFromPointer, focusOrder, focusPane, focusTarget, keepButtonsUnfocused, moveSideRow, nextStop, onBranchRowKey, pageButtonKey, setFocus, sideKey, sideRowBeforePress, stepFocus };
