// gotoline.js — go to line (spec 2026-10-23-go-to-line): the one prompt every
// file surface opens on `:`, the number's parser, and the rule for when a
// diff's hidden line opens the file instead of unfolding in place.
import { openPrompt } from "./layers.js";

// --- gotoline model (pure; guarded against Go) ---
// parseLineNo is the typed text's line: digits only (spaces around them
// allowed), the first 7 of them — the TUI's prompt takes no more; 0 = not a
// line.
export function parseLineNo(text) {
  const t = String(text || "").trim();
  if (!/^[0-9]+$/.test(t)) return 0;
  return Number(t.slice(0, 7));
}

// gotoAnswer is what enter does with the typed text: {n} lands line n; n 0
// with no why is a quiet cancel (empty, or 0 — the TUI's rule); a why keeps
// the prompt open saying so.
export function gotoAnswer(text) {
  const n = parseLineNo(text);
  if (n || /^[0-9]*$/.test(String(text || "").trim())) return { n, why: "" };
  return { n: 0, why: "type a line number (1 or more)" };
}

// newerSrc is the version a diff's NEW side shows when the viewer can open
// it — the working tree or a commit — from the diff's context; null for
// anything else (the index, a stored copy), where a hidden line is unfolded
// in place instead. The TUI's newerSide in the same order: a compare's right
// side, then a working review's marker, then the note address.
export function newerSrc(ctx) {
  if (!ctx) return null;
  if (ctx.cmpSides) {
    const right = ctx.cmpSides.right || "";
    if (right === "worktree") return { src: "worktree" };
    return /^commit:[0-9a-f]+$/.test(right) ? { src: "commit", rev: right.slice(7) } : null;
  }
  if (ctx.newWorktree) return { src: "worktree" };
  if (ctx.state === "commit") return ctx.rev ? { src: "commit", rev: ctx.rev } : null;
  if (ctx.state === "unstaged" || ctx.state === "untracked") return { src: "worktree" };
  return null;
}
// parsePlace is the rendered view's "line" or "line:column" (the blocks of a
// minified page share a line): {n, col}, 7 digits each; n 0 = not a place.
export function parsePlace(text) {
  const m = /^([0-9]+)(?::([0-9]*))?$/.exec(String(text || "").trim());
  if (!m) return { n: 0, col: 0 };
  return { n: Number(m[1].slice(0, 7)), col: Number((m[2] || "").slice(0, 7)) };
}

// placeAnswer is gotoAnswer for a prompt that takes a column too.
export function placeAnswer(text) {
  const t = String(text || "").trim();
  const p = parsePlace(t);
  if (p.n || /^([0-9]+(:[0-9]*)?)?$/.test(t)) return { ...p, why: "" };
  return { n: 0, col: 0, why: "type a line number, or line:column" };
}
// --- end gotoline model ---

// openGotoLine asks for a line number and hands it to onLine. cols: the
// prompt takes line:column too, and onLine gets (line, column) — 0 when no
// column was typed.
export function openGotoLine(onLine, { cols = false } = {}) {
  const answer = cols ? placeAnswer : gotoAnswer;
  openPrompt({
    title: "Go to line",
    placeholder: cols ? "line number, or line:column" : "line number",
    allowEmpty: true, // enter on an empty field cancels, as on 0
    validate: (v) => answer(v).why,
    onSubmit: (v) => {
      const a = answer(v);
      if (a.n) onLine(a.n, a.col || 0);
    },
  });
}
