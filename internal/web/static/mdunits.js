// mdunits.js — the pure half of the rendered markdown diff (mddiff.js): what
// the server's comparison (internal/mddiff) becomes on the page.
//
// The server flattens each version of the file into UNITS — a paragraph, a
// heading, one line of a fenced block, one table row, a rule — aligned in
// ROWS. A unit carries the containers it sat in (its lead: quote bars, list
// markers), so each is painted on its own here, beside the unit it is
// aligned with. planRows turns the rows into what one layout shows; unitHTML
// paints one unit. No DOM and no imports but the markdown painter, so node
// runs this file against the server's own output (mdunitsjs_test.go).
//
// Safety is markdown.js's: every string from the wire goes through the esc()
// handed in, and only the tags written below are ever written.
import { mdInlineHTML } from "./markdown.js";

const CONTEXT = 3; // unchanged rows kept around a change (the TUI's mdDiffContext)
const LANG = /^[A-Za-z0-9_+#.-]{1,32}$/;
const TOK = /^[a-z]{1,4}$/;
const POS = { only: 1, first: 1, mid: 1, last: 1 };
const ALIGN = { left: 1, center: 1, right: 1 };
const MARK = /^[0-9]{1,9}\.$|^[•☐☑]$/;

const str = (v) => (typeof v === "string" ? v : "");
const arr = (v) => (Array.isArray(v) ? v : []);
const unitAt = (units, no) => (Number.isInteger(no) && no >= 1 && no <= units.length ? units[no - 1] : null);

// planRows is what the view shows, top to bottom, for one layout. Each entry
// is {kind, …}:
//   pair   two columns: {row, a, b, rk}  (a / b a unit or null)
//   same   one column: {row, u}
//   del    one column: {row, u}          an old unit of a changed stretch
//   add    one column: {row, u}
//   fold   {from, n, notes}              n unchanged rows hidden (partial);
//                                        notes = the threads under them
//   notes  two columns: {row, l, r}      the threads under row's old / new unit
//          one column: {row, side, list} under the entry before it
//          {row: -1, file: true, list}   whole-file threads, first
// `change` on an entry is the 0-based number of the change that STARTS there.
// One column shows a changed stretch as its old units, then its new ones.
// open is the set of fold starts the reader opened, or true for all of them.
// place is placeNotes' answer (null: no notes are shown).
export function planRows(res, { single = false, partial = false, open = null, place = null } = {}) {
  const rows = arr(res && res.rows);
  const oldU = arr(res && res.old);
  const newU = arr(res && res.new);
  const changed = (r) => r && r.k !== "same";
  // keep[i]: row i is shown in partial mode — changed, or near a change.
  let keep = null;
  if (partial) {
    keep = new Array(rows.length).fill(false);
    rows.forEach((r, i) => {
      if (!changed(r)) return;
      for (let k = Math.max(0, i - CONTEXT); k <= Math.min(rows.length - 1, i + CONTEXT); k++) keep[k] = true;
    });
  }
  // runStart[i]: the first row of the hidden run that holds row i (one pass:
  // asking per row would walk a long opened run once for each of its rows).
  const runStart = keep ? new Array(rows.length) : null;
  if (keep) for (let i = 0; i < rows.length; i++) runStart[i] = !keep[i] && i > 0 && !keep[i - 1] ? runStart[i - 1] : i;
  const out = [];
  const under = (side, no) => (place && no > 0 && place[side].get(no)) || [];
  if (place && place.file.length) out.push({ kind: "notes", row: -1, file: true, list: place.file });
  let dels = [];
  let adds = [];
  let change = -1;
  let pending = false; // the next entry of a changed stretch starts change `change`
  const flush = () => {
    for (const e of dels.concat(adds)) {
      if (pending) {
        e.change = change;
        pending = false;
      }
      out.push(e);
    }
    dels = [];
    adds = [];
  };
  for (let i = 0; i < rows.length; i++) {
    const r = rows[i];
    if (!r || typeof r !== "object") continue;
    if (keep && !keep[i] && !(open === true || (open && open.has(runStart[i])))) {
      flush();
      let n = 1;
      while (i + n < rows.length && !keep[i + n]) n++;
      let notes = 0;
      for (let k = i; k < i + n; k++) if (rows[k] && typeof rows[k] === "object") notes += under("old", rows[k].a).length + under("new", rows[k].b).length;
      out.push({ kind: "fold", from: i, n, notes });
      i += n - 1;
      continue;
    }
    const a = unitAt(oldU, r.a);
    const b = unitAt(newU, r.b);
    const startsChange = changed(r) && (i === 0 || !changed(rows[i - 1]));
    if (startsChange) {
      change++;
      pending = true;
    }
    if (!single) {
      const e = { kind: "pair", row: i, a, b, rk: str(r.k) };
      if (pending) {
        e.change = change;
        pending = false;
      }
      out.push(e);
      const l = a ? under("old", r.a) : [];
      const rr = b ? under("new", r.b) : [];
      if (l.length || rr.length) out.push({ kind: "notes", row: i, l, r: rr });
    } else if (!changed(r)) {
      flush();
      out.push({ kind: "same", row: i, u: b || a, side: b ? "new" : "old" });
      // an old-side thread on an unchanged line sits under the unchanged row
      const list = (a ? under("old", r.a) : []).concat(b ? under("new", r.b) : []);
      if (list.length) out.push({ kind: "notes", row: i, side: b ? "new" : "old", list });
    } else {
      if (a) {
        dels.push({ kind: "del", row: i, u: a });
        if (under("old", r.a).length) dels.push({ kind: "notes", row: i, side: "old", list: under("old", r.a) });
      }
      if (b) {
        adds.push({ kind: "add", row: i, u: b });
        if (under("new", r.b).length) adds.push({ kind: "notes", row: i, side: "new", list: under("new", r.b) });
      }
    }
  }
  flush();
  return out;
}

// --- source lines ------------------------------------------------------------
// A unit's l / e number the lines of the text the server was SENT (sideLines),
// which a diff's own line numbers need not equal. lineMaps is each side's
// sent line → file line; everything below speaks FILE lines.
export function lineMaps(rows) {
  const maps = { old: [], new: [] };
  for (const r of arr(rows)) {
    if (!r || typeof r !== "object") continue;
    if (r.left_no > 0) maps.old.push(r.left_no);
    if (r.right_no > 0) maps.new.push(r.right_no);
  }
  return maps;
}

// unitSpan is the file lines a unit was written on, {first, last}; null when
// it has none (an empty list item).
export function unitSpan(u, map) {
  if (!u || typeof u !== "object" || !Number.isInteger(u.l) || u.l < 1) return null;
  const e = Number.isInteger(u.e) && u.e >= u.l ? u.e : u.l;
  const first = arr(map)[u.l - 1];
  const last = arr(map)[e - 1];
  return first > 0 && last >= first ? { first, last } : null;
}

// unitCol is the byte column a unit starts at on its line, when the line
// alone does not name its place (the server sets c only then); else 0.
export function unitCol(u) {
  return u && Number.isInteger(u.c) && u.c > 0 ? u.c : 0;
}

// unitPlace is where a unit STARTS — {line, col}: its first file line and its
// column there (0 when the line names it). The place the cursor is found
// again by after a re-read (rowForLine with a column compares starts: never
// hand it a unit's LAST line with this column). null: the unit has no line.
export function unitPlace(u, map) {
  const sp = unitSpan(u, map);
  return sp ? { line: sp.first, col: unitCol(u) } : null;
}

// anchorLine is the ONE line a note written on a unit hangs off: a code line's
// or a table row's own, else the last line of its block (a note shows under
// the block that holds its range's end). 0: the unit has no line.
export function anchorLine(u, map) {
  const sp = unitSpan(u, map);
  return sp ? sp.last : 0;
}

// placeNotes hangs each thread off a unit of its side: the LAST unit whose
// lines hold the thread's line; a line that renders nothing (a blank, a
// fence) uses the nearest unit before it, else the side's first; a whole-file
// thread, or one whose side renders nothing, leads the view. Every thread is
// placed exactly once. → {old: Map(unit no → [thread]), new: Map, file: []}
export function placeNotes(res, maps, notes) {
  const place = { old: new Map(), new: new Map(), file: [] };
  const spans = { old: arr(res && res.old).map((u) => unitSpan(u, maps && maps.old)), new: arr(res && res.new).map((u) => unitSpan(u, maps && maps.new)) };
  for (const n of arr(notes)) {
    if (!n || typeof n !== "object") continue;
    const side = n.side === "old" ? "old" : "new";
    let at = 0;
    if (n.file_level !== true && n.line > 0) {
      let before = 0;
      let first = 0;
      spans[side].forEach((sp, i) => {
        if (!sp) return;
        if (!first) first = i + 1;
        if (sp.first <= n.line && n.line <= sp.last) at = i + 1;
        else if (sp.last < n.line) before = i + 1;
      });
      at = at || before || first;
    }
    if (!at) place.file.push(n);
    else if (place[side].has(at)) place[side].get(at).push(n);
    else place[side].set(at, [n]);
  }
  return place;
}

// rowForLine is where `:` lands a file line of one side: the row of the unit
// that holds it, else of the next unit after it (the line renders nothing);
// past the last unit, the last one and past = true. null: the side renders
// nothing. last is the side's last file line.
// col > 0 names a place INSIDE the line (a unit's c: the units of a minified
// page share one line). A unit's place is where it STARTS — (first line, c);
// one that began on an earlier line starts before any column of this one.
// Then the unit is the first starting at or past (line, col) — a place kept
// across a re-read — or, with hold, the one that HOLDS that byte: the last
// starting at or before the column among those whose lines hold the line
// (what a typed line:column asks for).
export function rowForLine(res, maps, side, line, col = 0, hold = false) {
  const units = arr(res && res[side]);
  const map = arr(maps && maps[side]);
  let no = 0;
  let lastNo = 0;
  let held = 0;
  for (let i = 0; i < units.length; i++) {
    const sp = unitSpan(units[i], map);
    if (!sp) continue;
    lastNo = i + 1;
    const c = unitCol(units[i]);
    if (!no && (col > 0 ? sp.first > line || (sp.first === line && c >= col) : sp.last >= line)) no = i + 1;
    if (col > 0 && sp.first <= line && line <= sp.last && (!held || sp.first < line || c <= col)) held = i + 1;
  }
  if (hold && held) no = held;
  else if (hold && col > 0) return rowForLine(res, maps, side, line);
  const last = map.length ? map[map.length - 1] : 0;
  const past = line > last;
  if (past || !no) no = lastNo;
  if (!no) return null;
  const key = side === "old" ? "a" : "b";
  const row = arr(res && res.rows).findIndex((r) => r && r[key] === no);
  return row < 0 ? null : { row, no, past, last };
}

// unitHTML paints one unit, inside its containers.
export function unitHTML(u, esc) {
  if (!u || typeof u !== "object") return "";
  let html;
  switch (u.k) {
    case "h": {
      const level = Math.min(6, Math.max(1, Number.isInteger(u.level) ? u.level : 1));
      html = `<div class="md-h md-h${level}">${mdInlineHTML(u.in, esc)}</div>`;
      break;
    }
    case "code": html = codeHTML(u, esc); break;
    case "diagram": html = diagramHTML(u, esc); break;
    case "row": html = rowHTML(u, esc); break;
    case "hr": html = `<hr class="md-hr">`; break;
    default: html = `<p>${mdInlineHTML(u.in, esc)}</p>`;
  }
  const lead = arr(u.lead);
  for (let i = lead.length - 1; i >= 0; i--) {
    const l = lead[i];
    if (!l || typeof l !== "object") continue;
    if (l.k === "q") html = `<div class="mdd-q">${html}</div>`;
    else if (l.k === "li") {
      const m = MARK.test(str(l.m)) ? str(l.m) : "";
      html = `<div class="mdd-li"><span class="mdd-mk">${esc(m)}</span><div class="mdd-lib">${html}</div></div>`;
    }
  }
  return html;
}

const posClass = (u) => (POS[u.pos] === 1 ? ` mdd-${u.pos}` : " mdd-only");

// diagramHTML paints a drawn diagram (a Mermaid or PlantUML block the server
// drew): the tool's picture as an IMAGE — an image cannot run a script or
// fetch anything, and the SVG never enters this page's DOM — else its text
// drawing. Nothing of the unit is written as markup.
function diagramHTML(u, esc) {
  const lang = LANG.test(str(u.lang)) ? str(u.lang) : "diagram";
  if (typeof u.svg === "string" && u.svg) {
    return `<div class="mdd-dia" data-lang="${esc(lang)}"><img alt="${esc(lang)} diagram" src="data:image/svg+xml;charset=utf-8,${esc(encodeURIComponent(u.svg))}"></div>`;
  }
  const rows = arr(u.art).map((l) => esc(str(l))).join("\n");
  return `<pre class="md-code mdd-art" data-lang="${esc(lang)}"><code>${rows}</code></pre>`;
}

// One line of a fenced block: its token runs become .tk-* spans and its
// changed rune ranges <mark>s, walked together rune by rune. A malformed run
// or range is skipped — the text is painted either way.
function codeHTML(u, esc) {
  const line = u.line && typeof u.line === "object" ? u.line : {};
  const rs = Array.from(str(line.t));
  const cls = new Array(rs.length).fill("");
  const on = new Array(rs.length).fill(false);
  for (const t of arr(line.toks)) {
    if (!t || !Number.isInteger(t.s) || !Number.isInteger(t.e) || !TOK.test(str(t.c))) continue;
    for (let k = Math.max(0, t.s); k < t.e && k < rs.length; k++) cls[k] = t.c;
  }
  for (const m of arr(u.marks)) {
    if (!m || !Number.isInteger(m.s) || !Number.isInteger(m.e)) continue;
    for (let k = Math.max(0, m.s); k < m.e && k < rs.length; k++) on[k] = true;
  }
  let out = "";
  for (let i = 0; i < rs.length; ) {
    let j = i + 1;
    while (j < rs.length && cls[j] === cls[i] && on[j] === on[i]) j++;
    let piece = esc(rs.slice(i, j).join(""));
    if (cls[i]) piece = `<span class="tk-${cls[i]}">${piece}</span>`;
    if (on[i]) piece = `<mark class="md-mark">${piece}</mark>`;
    out += piece;
    i = j;
  }
  const lang = LANG.test(str(u.lang)) ? ` data-lang="${esc(str(u.lang))}"` : "";
  return `<pre class="md-code mdd-code${posClass(u)}"${lang}><code>${out}</code></pre>`;
}

// One table row, a table of its own: fixed layout and equal columns, so the
// rows of one table — and the old and the new side of it — line up.
function rowHTML(u, esc) {
  const align = arr(u.align);
  const tag = u.head === true ? "th" : "td";
  const cells = arr(u.cells)
    .map((c, i) => `<${tag}${ALIGN[align[i]] === 1 ? ` class="md-al-${align[i]}"` : ""}>${mdInlineHTML(c, esc)}</${tag}>`)
    .join("");
  return `<table class="md-table mdd-trow${posClass(u)}"><tr>${cells}</tr></table>`;
}

// isMarkdownPath: a markdown file, by its name.
export function isMarkdownPath(path) {
  return /\.(md|markdown|mdown)$/i.test(str(path));
}

// renderedKind: what the rendered view reads path as — "md", "html",
// "mermaid" / "plantuml" (a file that IS one diagram), or "" when the view
// is not offered for it. The server's rule (mddiff.KindOf), which a test
// holds this to.
export function renderedKind(path) {
  if (isMarkdownPath(path)) return "md";
  const p = str(path);
  if (/\.(html|htm|xhtml)$/i.test(p)) return "html";
  if (/\.(mmd|mermaid)$/i.test(p)) return "mermaid";
  return /\.(puml|plantuml|pu)$/i.test(p) ? "plantuml" : "";
}

// isDiagramKind: a kind whose whole file is one diagram (mddiff's
// Kind.Diagram).
export function isDiagramKind(kind) {
  return kind === "mermaid" || kind === "plantuml";
}

// sideLines is one side's lines of a file diff's rows, in order — what the
// server renders. rows are /api/diff's (left / right, left_no / right_no).
export function sideLines(rows, side) {
  const no = side === "old" ? "left_no" : "right_no";
  const text = side === "old" ? "left" : "right";
  const out = [];
  for (const r of arr(rows)) if (r && r[no] > 0) out.push(str(r[text]));
  return out;
}

// diffPathOf is the path of the file a diff answer is OF, read from the URL
// it was fetched from (getDiff stamps d.url) — never from a list beside it,
// which may already be on another file. "" when it names none.
export function diffPathOf(d) {
  const url = d && typeof d === "object" ? str(d.url) : "";
  const q = url.indexOf("?");
  if (q < 0) return "";
  try {
    return new URLSearchParams(url.slice(q + 1)).get("path") || "";
  } catch {
    return "";
  }
}
