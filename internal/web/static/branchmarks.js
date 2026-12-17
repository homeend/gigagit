// branchmarks.js — the rules of the sidebar's ◆ branch marks, the terminal's
// (internal/tui/branch_marks.go): an ordered list of branch names of the
// repository on screen, the first marked being the pair menu's source. Pure:
// no imports, no DOM; sidebar.js keeps the list (state.bmarks), paints it and
// owns the gestures.

// --- branch marks (pure; guarded against Go) ---
function toggleBMark(marks, name) {
  return marks.includes(name) ? marks.filter((n) => n !== name) : [...marks, name];
}

// pruneBMarks drops the marks of branches that are gone, so a later branch of
// the same name does not come back marked.
function pruneBMarks(marks, branches) {
  return marks.filter((n) => branches.some((b) => b.name === n));
}

// marksOnList is what is left of the marks when a fresh branch list lands: none
// when it is another repository's (or unknown), where a same-named branch is
// not the marked one.
function marksOnList(marks, wasOf, isOf, branches) {
  return isOf && wasOf === isOf ? pruneBMarks(marks, branches) : [];
}

// branchRun lists names from one branch to the other, both included, in the
// direction of the gesture; a start that is not on screen leaves to alone.
function branchRun(names, from, to) {
  const a = names.indexOf(from);
  const b = names.indexOf(to);
  if (a < 0 || b < 0) return [to];
  return a <= b ? names.slice(a, b + 1) : names.slice(b, a + 1).reverse();
}

function addBMarks(marks, names) {
  return [...marks, ...names.filter((n) => !marks.includes(n))];
}

// spaceBMark is space on a branch: it unmarks a marked one, marks a first,
// pairs a second and refuses a third.
function spaceBMark(marks, name) {
  if (!marks.includes(name) && marks.length >= 2) return { marks, pair: null, refused: true };
  const next = toggleBMark(marks, name);
  return { marks: next, pair: next.length === 2 && next.includes(name) ? next : null, refused: false };
}

function bmarkHint(marks) {
  if (!marks.length) return "";
  return marks.length === 1 ? "◆ marked: " + marks[0] : "◆ " + marks.length + " branches marked";
}

// markedMenu is the whole right-click menu while several branches are marked.
function markedMenu(marks) {
  if (marks.length < 2) return [];
  const rows = [{ id: "delete", label: "delete " + marks.length + " marked branches…", danger: true }];
  if (marks.length === 2) rows.push({ id: "pair", label: "merge, rebase, compare " + marks[0] + " and " + marks[1] + "…" });
  rows.push({ id: "unmark", label: "unmark all branches" });
  return rows;
}
// --- end branch marks ---

export { addBMarks, bmarkHint, branchRun, markedMenu, marksOnList, pruneBMarks, spaceBMark, toggleBMark };
