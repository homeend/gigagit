// files.js — part of gg's web client. Split from the original app.js;
// see app.js (the entry module) for the load order.
import { openNotesList } from "./notelist.js";
import { $, attnKey, charWidth, elideNoteSummary, elidePath, esc, getJSON, postJSON, rowsDigits, runOnce, runes, setNoDigits, state } from "./core.js";
import { closePrompt, copyText, openPrompt, showCtxMenu } from "./layers.js";
import { addFileEntry } from "./sidebar.js";
import { extraRows, registerHelp } from "./menus.js";
import { copyLink, linkDesc, linkFor } from "./links.js";
import { applyStatus, buildStatusEntries, fetchStatus } from "./status.js";
import { nextSortMode, setSortMode, sortChipHTML } from "./sortlist.js";
import { opLine, showLocalConfirm, startOp } from "./ops.js";
import { recallKey, recallOpen, recordSearch } from "./searchhist.js";
import { openFileBlame, openFileHistory } from "./filehist.js";
import { symPair } from "./stack.js";
import { gotoCommit, renderCommits, rewordPrompt } from "./commits.js";
import { gotoLink } from "./live.js";
import { filterFieldKey, focusPane, moveCursor, revealFileCursor, snapVisible, stepCommitCursor } from "./keys.js";
import { focusTarget } from "./panefocus.js";
import { saveUI } from "./uistate.js";
import { openSymRow, renderSymLists, symActive, symBarHTML, symEmpty, symLayoutChanged, symOffered, symReapply, symRows } from "./symcompare.js";
import { Search, foldRunes } from "./inviewsearch.js";
import { windowPainter } from "./paintwin.js";
import { bindSearchBar } from "./searchbar.js";
import { noteMark, noteTitleParts, seedCollapsed, setAllCollapsed, toggleCollapsed } from "./notebox.js";
import { featureDisabled } from "./preflight.js";
import { badgeRunCols, badgeRunHTML, fitNoteTitle, frameClass, metaDetailsHTML, metaLinesHTML, titleMetaHTML } from "./notemeta.js";
import { mdHTML, mdInlineHTML } from "./markdown.js";
import { closeMdDiff, mdDiffRefusal, openMdDiff } from "./mddiff.js";
import { diffPathOf, isDiagramKind, renderedKind } from "./mdunits.js";
import { openShelfNotes } from "./shelfnotes.js";
import { copyServerLink, currentWorkingReview, reviewActiveIn, workingReviewMarkHTML, workingReviewedPaths, workingReviewRowHTML, leaveRangeReview, leaveReview, notedRowMenu, openNotedPath, openRangeReview, openReview, openReviewOverview, refreshReviewMeta, renderReviewFiles, reviewActive, reviewBackFromCommit, reviewMenu, reviewRowsHTML, scopeRowMenu, setReviewHeader, showReviewSummary } from "./reviews.js";
import { closeGoneOverview, openPermanentOverview, openViewer } from "./viewer.js";
import { newerSrc, openGotoLine } from "./gotoline.js";
import { overviewIDsChanged, overviewMenu } from "./overviews.js";
import { loadPRCounts } from "./previews.js";
import { renderBranches } from "./sidebar.js";
import { diffEditRow } from "./editor.js";
import { hasImagePair, hasImages, imagePairHTML, nextLayout, stackImageHTML } from "./diffimages.js";
import { activeDiff, rangeDiff, readyStackSlot, sectionEl, repaintStackSlots, hunkSlotAt, hunkSlots, showSlotDiff, followInList, noteScope, openStack, reconcileStack, refindStack, STACK_ROW_SPAN, refreshStackNotes, rerenderStack, stackAllNotes, stackChangeStep, stackHitStep, stackNoteStep, stackOn, stackSearchHere, teardownStack, unsearchedSlots, landStackLine } from "./stackview.js";
import { paintRow } from "./docsearch.js";
import { finishPaint, isPainting, onPainted, paintTable, paintUntil } from "./diffpaint.js";
import { fetchToks, patchCells } from "./difftok.js";

// reconcileStatusView keeps an open status screen truthful after any
// status re-read (op done, r, tab focus): the tree may have gone clean or
// shrunk under it.
function reconcileStatusView() {
  if (state.filesMode !== "status") return;
  if (!state.wt) exitStatusToList();
  else {
    state.fileCursor = Math.min(state.fileCursor, Math.max(0, state.statusEntries.length - 1));
    renderFiles();
  }
  // a status re-read can invalidate an open hunk view (file fully staged or
  // gone): exit rather than offer stale positional picks
  // (in a stack each slot answers for itself: reconcileSlots drops its picks
  // and re-fetches, which re-arms them from the fresh tags)
  if (!state.stack && diffHunks && !state.statusEntries.some((f) => f.path === diffHunks.path && hunkEligible(f))) clearDiffHunks();
  if (conflictPick && !state.statusEntries.some((f) => f.path === conflictPick.path && f.section === "conflicts")) closeConflictPick();
  reconcileStack();
}


// drillOut steps ONE stage back — diff → file list → full-width commit
// list. The esc key, the ← back button, and the footer chip all share it.
function drillOut() {
  if (state.layout === "diff" && symActive()) {
    // The symmetric view has no files-only stage to step back to (it opens
    // straight onto a diff): esc leaves the comparison's screen.
    abortDiffTok();
    state.detailGen++;
    state.pane = "commits";
    setLayout("list");
    focusPane();
    return;
  }
  if (state.layout === "diff") {
    // A diff opened from a popup (View all notes) returns to that popup —
    // but only while it is still the diff the popup opened.
    const back = diffBack && state.diffCtx && noteCollapseKey(state.diffCtx) === diffBack.key ? diffBack.run : null;
    diffBack = null;
    enterFilesStage(); // also clears the diff a late fetch may repaint
    if (reviewActive()) setReviewHeader(); // the stage cleared the review's title and meta
    focusPane();
    if (back) back();
    return;
  }
  if (state.layout !== "files") return;
  // A review view goes back where it was opened from (its commit's list).
  if (reviewActive()) return leaveReview();
  // …and so does a range opened from a commit's Range review row.
  if (leaveRangeReview()) return;
  state.detailGen++; // invalidate any in-flight detail fetch
  state.pane = "commits";
  setLayout("list");
  focusPane();
}

// diffBack is the popup an open diff returns to on esc: {key, run}, key being
// the diff it was set for (noteCollapseKey), so opening another file drops it.
let diffBack = null;

function setDiffBack(run) {
  diffBack = state.diffCtx ? { key: noteCollapseKey(state.diffCtx), run } : null;
}

$("back-btn").addEventListener("click", drillOut);


// applyFilesHidden is the shared "put the file list in this state" step,
// used by the » control and by the layout restored from the server at boot.
// Minimized, the list folds to a strip holding only the restore control (the
// CSS `nofiles` variant) and the flexible pane takes the width — which
// changes the diff's side-by-side/unified verdict and the commit list's
// column, so whichever is on screen is redrawn for the new width.
function applyFilesHidden(hidden) {
  // The block the reader is on, measured before the pane changes width: the
  // rows re-wrap after, and the same scroll position shows another block.
  const seen = state.layout === "diff" && !state.stack && state.lastDiff ? visibleChangeBlock() : -1;
  const release = dropForLayout();
  state.filesHidden = hidden;
  $("panes").classList.toggle("nofiles", hidden);
  if (hidden && state.layout === "files" && state.pane === "files") state.pane = "commits"; // the keys leave a folded list
  focusPane();
  const b = $("files-min");
  b.textContent = hidden ? "«" : "»";
  b.title = hidden ? "show the file list" : "hide the file list — more room for the diff";
  b.setAttribute("aria-expanded", hidden ? "false" : "true");
  // A folded list cannot be one of two aligned lists: the symmetric view
  // steps aside (and comes back with the list), which no layout change says.
  if (symOffered()) {
    release();
    return symReapply();
  }
  if (state.layout === "diff") rerenderDiffKeepingPlace(false, seen);
  else renderCommits();
  release();
}

// dropForLayout empties the single diff's body before a layout change (the
// pane's width, the long-line mode) whose re-render repaints it anyway,
// holding its height so the scroll position stays: re-laying out a big
// diff's rows at the new geometry only to replace them cost the better part
// of a second. The returned release lets the height go once it is repainted.
function dropForLayout() {
  const host = diffBodyEl();
  if (state.layout !== "diff" || state.stack || !state.lastDiff || conflictPick) return () => {};
  host.style.minHeight = host.offsetHeight + "px";
  paintTable(host, { html: "" });
  return () => {
    host.style.minHeight = "";
  };
}


// unfoldFilesForOpen brings a folded file list back when a commit is opened:
// the fold exists to give a DIFF room, and a commit opens onto its file list
// — folded, the click would show nothing but the slim strip. The one opener
// that keeps the fold is the one going straight on to a file's diff
// (openCommitByHash's thenFile). Call it BEFORE the stage is entered.
function unfoldFilesForOpen() {
  if (!state.filesHidden) return;
  applyFilesHidden(false);
  saveUI({ files_hidden: false });
}


// toggleFilesHidden is the user-facing flip. The choice is a per-machine
// preference (/api/uistate — the random port makes localStorage useless).
function toggleFilesHidden() {
  if (state.layout === "list") return; // no file list on the commit-list screen to fold (the sidebar toggle's rule)
  applyFilesHidden(!state.filesHidden);
  saveUI({ files_hidden: state.filesHidden });
}


$("files-min").addEventListener("click", toggleFilesHidden);


registerHelp({
  key: "» · hide the file list",
  html:
    "fold the file list (the right column) to a slim strip so the diff — or the commit list — takes " +
    "its width; <b>«</b> on the strip brings it back. The <b>toggle file list</b> row in the ☰ menu's UI " +
    "group is the same switch, and the choice is remembered per machine. esc and the footer's " +
    "<b>back</b> chip still step out of the stage while the list is folded",
});


// --- files + diff panes ---

// Staged layout (the GitKraken flow): "list" = the commit list alone, full
// width; "files" = a commit is open — commits shrink left, the file list
// takes a fixed column on the right, NO diff yet; "diff" = a file is open —
// the diff replaces the commits area, file list stays right. esc steps one
// stage back (drillOut).
function setLayout(mode) {
  if (mode !== "diff") teardownStack(); // the stack lives in the diff stage only
  if (mode !== "diff") leaveSoloDiff(); // …and so does a standalone file diff
  const was = state.layout;
  state.layout = mode;
  if (mode === "diff" && was !== "diff") state.fileListFocus = false; // the diff takes the keys (a click on a file row takes them back)
  const p = $("panes");
  p.classList.toggle("solo", mode === "list");
  p.classList.toggle("files", mode === "files");
  p.classList.toggle("detail", mode === "diff");
  // The footer's / chip is the commit filter everywhere but in the diff
  // layout, where the commits pane is off-screen and / finds text instead.
  const fchip = document.querySelector('#foot button[data-act="filter"]');
  if (fchip) fchip.textContent = mode === "diff" ? "/ find" : "/ filter";
  footImageChip(); // w is the image layout only in the diff stage
  syncAllFilesChip();
  // The commits pane is display:none in the diff stage: that drops its
  // scroll position, and any render while hidden (a live refresh, r, a notes
  // count) sizes the virtual window for a zero-height pane — ten rows, which
  // is all the list showed after esc until the user scrolled. Coming back
  // into either stage that shows the pane re-renders and rescrolls it.
  if (mode === "list" || (mode === "files" && was === "diff")) stepCommitCursor(0);
  symLayoutChanged(); // the symmetric grid exists only in the diff stage
  focusPane(); // a control may have left the screen
  // The panes show something else now: an agent console lying over them
  // gives way when the user asked for it (console.js decides).
  document.dispatchEvent(new CustomEvent("gg:panes"));
}


// enterFilesStage swaps to the file-list stage: browse the changed files
// with the commit list still alongside, nothing auto-opened. The diff pane
// is cleared so a later stage-3 entry never flashes the previous drill's
// diff, and a window resize cannot resurrect it through state.lastDiff.
function enterFilesStage() {
  state.pane = "files";
  setLayout("files");
  setDiffTitle("");
  abortDiffTok();
  diffBodyEl().innerHTML = "";
  state.lastDiff = null;
  state.diffCtx = null;
  diffSearchBar.reset(); // the pane is empty now; nothing to unpaint
  setFilesMeta(""); // every stage starts without a date; only a commit open sets one
  setFilesDesc(""); // …and without a description
  setFilesCounts(""); // a review sets its counts
  // The kind badge is DERIVED, not cleared: esc from a diff re-enters this
  // stage inside the same comparison, whose badge must stay; every other
  // screen sets filesMode before coming here, so it reads as "no badge".
  const lc = state.filesMode === "compare" && state.compare && state.compare.links ? state.compare : null;
  setFilesKind(lc ? lc.kindLabel || "" : "", lc ? lc.kindTip || "" : "");
  // A pull request's freshness mark belongs to that PR's view only.
  if (!(state.previewOpen && state.previewOpen.pr)) $("pr-fresh").textContent = "";
  $("files-title").dataset.sha = ""; // …and without a commit id; see setCommitTitle
  $("files-title").dataset.subject = "";
  $("files-title").dataset.short = "";
}


// setFilesKind draws (or hides) the badge that says WHAT KIND of screen this
// file list is. A comparison's title is two descriptions and an arrow, which
// reads like any other header; the badge is what makes "this is a comparison
// of two previews" obvious at a glance. Hidden by ID (#files-kind.hidden).
function setFilesKind(text, tip) {
  const el = $("files-kind");
  el.textContent = text;
  el.title = tip || "";
  el.classList.toggle("hidden", !text);
}

// compareKindLabel names a link comparison from what its two sides ARE.
function compareKindLabel(body) {
  if (body.pair) return "commit pair";
  const l = body.left.kind, r = body.right.kind;
  if (l === "preview" && r === "preview") return "preview comparison";
  if (l === "pair" && r === "pair") return "commit-pair comparison";
  return "link comparison";
}


// setFilesMeta draws (or hides) the file-list header's second line: the
// commit's date and author, the web twin of the TUI files view's under-title
// line. Called with "" by enterFilesStage, so a stage that has no single commit
// behind it — a comparison, the working tree, a stash — never shows one by
// simply not setting it. The element carries its own #files-meta.hidden rule;
// a bare class="hidden" with no id rule would stay visible.
// --- the diff header's file path ---
//
// The header is the only place the open file's full path is written out, so
// it is also the natural place to copy it from. That makes the path a
// SEPARATE element rather than a slice of the header's text: three of the
// callers decorate it ("a ↔ b · path", "path — resolve"), and a copy that
// parsed the rendered text back would hand out those decorations too.
// setDiffTitle keeps the raw path on the element; nothing reads textContent.
function setDiffTitle(path, prefix, suffix) {
  const el = $("diff-title");
  if (!path) {
    el.textContent = "";
    return;
  }
  el.innerHTML =
    esc(prefix || "") +
    `<span id="diff-path" title="${esc(path)} — click to copy · right-click for more">${esc(path)}</span>` +
    esc(suffix || "");
  $("diff-path").dataset.path = path;
}


// --- path parts (pure; guarded against Go) ---
// pathParts splits what the copy menu offers: the file's own name and the
// directory holding it. git speaks "/" but a Windows path can arrive from a
// worktree address, so both separators count. dir is "" for a file at the
// repo root — there is no parent to name, and the menu drops that row rather
// than offering an empty copy. A trailing separator belongs to the name's
// side (nothing addresses a directory here), so it is left alone.
function pathParts(path) {
  const cut = Math.max(path.lastIndexOf("/"), path.lastIndexOf("\\"));
  return { name: path.slice(cut + 1), dir: cut > 0 ? path.slice(0, cut) : "" };
}


// absPath joins a repo-relative path onto the checkout root the server
// reported. git always speaks "/", so on a Windows root the separators are
// rewritten to "\" — the point of copying an absolute path is pasting it
// into something else on that machine, and a half-"/" path is no use there.
// The root is taken as given (never normalized): it is the checkout gg is
// actually serving. "" for either side means there is nothing to join, and
// the caller drops the row rather than copying a bare root.
function absPath(root, path) {
  if (!root || !path) return "";
  const win = root.includes("\\") && !root.includes("/");
  const sep = win ? "\\" : "/";
  const base = root.replace(/[/\\]+$/, "");
  const rel = win ? path.replace(/\//g, "\\") : path;
  return base + sep + rel;
}
// --- end path parts ---


// diffPathRows is the path menu, shared by the header (right-click) and
// anything else that wants to offer a path.
// The repo-relative rows come first (what git, a review note or a gg:// link
// speaks), then the machine-local absolute ones below a separator. At the
// repo root both "parent dir" rows drop: the parent IS the checkout, and the
// last row already offers it.
function diffPathRows(path) {
  const { name, dir } = pathParts(path);
  const root = (state.repo && state.repo.worktree) || "";
  const rows = [
    { label: "copy full path", act: () => copyText(path, "path") },
    { label: "copy file name", act: () => copyText(name, "file name") },
  ];
  if (dir) rows.push({ label: "copy parent dir", act: () => copyText(dir, "parent dir") });
  if (!root) return rows;
  rows.push({ sep: true });
  rows.push({ label: "copy absolute file path", act: () => copyText(absPath(root, path), "absolute path") });
  if (dir) {
    rows.push({ label: "copy absolute parent dir", act: () => copyText(absPath(root, dir), "absolute parent dir") });
  }
  rows.push({ label: "copy repo absolute path", act: () => copyText(root, "repo path") });
  return rows;
}


$("diff-header").addEventListener("click", (e) => {
  const p = e.target.closest("#diff-path");
  if (p) copyText(p.dataset.path, "path");
});


$("diff-header").addEventListener("contextmenu", (e) => {
  const p = e.target.closest("#diff-path");
  if (!p) return; // the rest of the toolbar keeps the browser's own menu
  e.preventDefault();
  showCtxMenu(diffPathRows(p.dataset.path), e.clientX, e.clientY);
});


function setFilesMeta(text, parts) {
  const el = $("files-meta");
  el.textContent = text || "";
  el.classList.toggle("hidden", !text);
  // The pieces ride along on the element so the header's menu can copy the
  // date and the author separately without re-parsing the rendered line.
  el.dataset.date = (parts && parts.date) || "";
  el.dataset.author = (parts && parts.author) || "";
}


// setFilesCounts draws (or hides) a review's note-meta counts line.
export function setFilesCounts(text) {
  const el = $("files-counts");
  if (!el) return;
  el.textContent = text || "";
  el.title = text || "";
  el.classList.toggle("hidden", !text);
}


// setFilesDesc draws (or hides) the header's third block: the first lines of
// the commit's description, under the date, clamped to three lines by CSS. The
// open commit's full message rides on the element so the button under it can
// show the whole thing — the TUI's commit-message popup — without a second
// round trip. Called with "" by enterFilesStage, so a stage with no commit (or
// a commit with no description) draws no block, and no button either.
function setFilesDesc(message) {
  const el = $("files-desc");
  const desc = commitBody(message);
  el.textContent = desc;
  el.dataset.message = desc ? message : "";
  el.classList.toggle("hidden", !desc);
  updateFilesDescMore();
}


// The "show full message…" button exists only while the clamp is actually
// hiding something: a three-line description is on screen in full, and a
// button that opens a window showing exactly what is already there is noise.
// Whether the clamp bites depends on the pane's width (a narrow files column
// wraps more), so the check re-runs whenever the block's size changes.
function updateFilesDescMore() {
  const el = $("files-desc");
  const clipped = !!el.dataset.message && el.scrollHeight > el.clientHeight + 1;
  $("files-desc-more").classList.toggle("hidden", !clipped);
}
new ResizeObserver(updateFilesDescMore).observe($("files-desc"));


// The full message opens in the reword prompt's window, read-only: the same
// box, the same wrapping, sized to the text — "same as edit, without the
// edit". Nothing to submit, so esc (or close) is the way out — or edit…,
// which swaps the viewer for the reword prompt over the same text, offered
// under the commit menu's own gate (one parent: the engine refuses to reword
// a merge, and the root is not on a rewritable range). A commit with no feed
// row (opened by hash) has no parent count to check, so no edit… either.
$("files-desc-more").addEventListener("click", () => {
  const message = $("files-desc").dataset.message;
  if (!message) return;
  const title = $("files-title");
  const hash = title.dataset.sha;
  const short = title.dataset.short || (hash || "").slice(0, 9);
  const row = (state.rows || []).find((r) => r.hash === hash);
  const extra = row && row.parents === 1
    ? { label: "edit…", run: () => { closePrompt(); rewordPrompt(hash, short, message); } }
    : undefined;
  openPrompt({ title: "Message of " + short + ":", value: message, multiline: true, readonly: true, extra });
});
// The button is one action, not a place: right-clicking it offers neither the
// header's copy menu (it sits inside the header) nor the browser's own.
$("files-desc-more").addEventListener("contextmenu", (e) => {
  e.preventDefault();
  e.stopPropagation();
});


registerHelp({
  key: "commit header",
  html:
    "an open commit's header shows its id and title (hover an elided title to read it whole), the " +
    "<b>date · author</b> line, and the first three lines of its description; <b>show full message…</b> " +
    "under them opens the whole message read-only (esc closes; <b>edit…</b> there swaps it for the reword " +
    "prompt). Right-click the header to copy the id, " +
    "title, date or author",
});


// A title the header had to elide is readable in full on hover — but only
// then: a tooltip that repeats a title already on screen in full is noise.
// Checked at hover time rather than at render time, because whether the title
// fits changes with every pane resize.
$("files-title").addEventListener("mouseenter", (e) => {
  const el = e.currentTarget;
  el.title = el.dataset.subject && el.scrollWidth > el.clientWidth ? el.dataset.subject : "";
});


// --- the file-list header's commit id ---
//
// The header of an open commit is the one place its id is on screen, so it is
// where the id gets copied from. The full sha lives on the element (the row
// only ever SHOWS the short form), and the short form gets its own span so
// the two can offer different menus: short + full over the sha, full over the
// subject. Stages with no single commit behind them (the working tree, a
// comparison, a preview) keep writing plain text through files-title and
// enterFilesStage clears the sha, so their header offers nothing.
// The title is one elided line (a pull request's is "PR #n · title (source →
// target)" — far wider than the files pane). Hovering a CUT title shows it
// whole; a title that fits gets no tooltip. Done on hover, for every mode's
// title at once, so no writer of #files-title has to remember it.
$("files-title").addEventListener("mouseenter", (e) => {
  const el = e.currentTarget;
  el.title = el.scrollWidth > el.clientWidth ? el.textContent : "";
});


function setCommitTitle(hash, short, subject) {
  const el = $("files-title");
  el.dataset.sha = hash || "";
  el.dataset.subject = subject || "";
  el.dataset.short = short || ""; // copy what is SHOWN, not a second abbreviation
  el.innerHTML =
    (short ? `<span class="csha" title="right-click the header to copy the commit id, title, date or author">${esc(short)}</span> ` : "") +
    // The TUI's "Files <sha> (all files) <subject>".
    (allFilesShown() ? `<span class="allfiles-mark" title="every file of the commit's tree (a: only the files it changed)">(all files)</span> ` : "") +
    esc(subject || "");
}


// allFilesShownIn: the TUI's full-tree mode is on screen — the flag AND a
// commit's own files view (a stash, a review on screen, a compare the flag
// outlived or the list a closed view left behind is not one). Pure over the
// state it is handed.
function allFilesShownIn(st) {
  return !!st.filesAll && st.layout !== "list" && st.filesMode === "commit" && !st.fileStash && !reviewActiveIn(st);
}

function allFilesShown() {
  return allFilesShownIn(state);
}


// syncAllFilesChip lights the foot's "a all files" while the mode is on
// screen — re-read on every file-list render and every layout change (esc to
// the list leaves the mode behind with the view).
function syncAllFilesChip() {
  const chip = document.querySelector('#foot button[data-act="allfiles"]');
  if (chip) chip.classList.toggle("on", allFilesShown());
}


// allFilesDiffCtx is a tree row's diff context: the commit against the
// working tree, addressed by both sides (a line link names the working file
// on the right, the commit's own text on the left; go to line opens the
// working file) and carrying no notes — the TUI's full-tree diff is a
// compare too.
function allFilesDiffCtx(f, sha) {
  return { path: f.path, rev: sha, state: "commit", notes: false, compare: true, cmpSides: { left: "commit:" + sha, right: "worktree" } };
}


// allFilesOK gates `a`: the TUI takes it in a commit's files view (either
// side of it), never on a stash, a compare or a review.
function allFilesOK() {
  return state.layout === "files" && state.filesMode === "commit" && !!state.fileSha && !state.fileStash && !reviewActive();
}


// The header's menu does not depend on WHICH part of it was clicked: an open
// commit offers everything the header knows, in one list. Aiming at the sha
// to get the sha and at the date to get the date is a rule you have to learn
// and can get wrong; a single list is read at a glance.
//
// A SELECTION overrides it. Once text is highlighted — a date-and-author
// drag, a span across the title and the sha — "copy" can only mean that text,
// and offering five other copies next to it would be noise.
$("files-header").addEventListener("contextmenu", (e) => {
  const title = $("files-title");
  const hash = title.dataset.sha;
  // The MODE decides, not just the stored sha: a stage that writes the title
  // through some other path would otherwise offer the previous commit's id.
  if (state.filesMode !== "commit" || !hash) return; // no commit here: the browser's own menu
  // Read now, into the closure: clicking a menu row moves focus and the
  // selection is gone by the time act() runs.
  const sel = window.getSelection();
  const text = sel && !sel.isCollapsed && $("files-header").contains(sel.anchorNode) ? sel.toString() : "";
  e.preventDefault();
  if (text) {
    showCtxMenu([{ label: "copy", act: () => copyText(text, "selection") }], e.clientX, e.clientY);
    return;
  }
  // The short form the row SHOWS (git's own abbreviation, handed over with
  // the feed row) — copying a different length than the one on screen reads
  // as a different commit. A commit opened by hash has no row, so fall back.
  const short = title.dataset.short || hash.slice(0, 9);
  const meta = $("files-meta");
  const rows = [
    { label: "copy short commit id", act: () => copyText(short, "commit id " + short) },
    { label: "copy commit id", act: () => copyText(hash, "commit id " + short) },
  ];
  // A commit opened by hash (a sidebar tag, a reflog entry) may have a title
  // that is not a subject, and a date the server could not resolve — each row
  // appears only when there is something behind it to copy.
  if (title.dataset.subject) {
    rows.push({ label: "copy commit title", act: () => copyText(title.dataset.subject, "commit title") });
  }
  if (meta.dataset.date) rows.push({ label: "copy date", act: () => copyText(meta.dataset.date, "date") });
  if (meta.dataset.author) rows.push({ label: "copy author", act: () => copyText(meta.dataset.author, "author") });
  showCtxMenu(rows, e.clientX, e.clientY);
});


// --- commit meta line (pure; guarded against Go) ---
// commitMetaLine formats /api/commit/{sha}'s date + author exactly as the TUI
// renders it — "2026-08-17 15:04 · gigagit", local time, the commit's AUTHOR
// date. "" when the server could not resolve one, and then no line is drawn
// rather than an "(unknown)" placeholder parked under the title. The claim
// "the browser and the terminal show the same stamp" is a claim about THIS
// function against the Go formatter; commitmetajs_test.go is what keeps it
// true, so keep the section pure (no DOM) and the markers in place.
function commitMetaLine(body) {
  const { date, author } = commitMetaParts(body);
  if (!date) return "";
  return author ? `${date} · ${author}` : date;
}


// commitMetaParts is the same stamp before it is joined: the header's
// right-click menu copies the date and the author on their own, and pulling
// them back out of the rendered line would mean parsing around a " · " that
// an author name may itself contain.
function commitMetaParts(body) {
  if (!body || !body.time) return { date: "", author: "" };
  const d = new Date(body.time * 1000);
  const p = (n) => String(n).padStart(2, "0");
  const date = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
  return { date, author: body.author || "" };
}


// commitBody is the commit's DESCRIPTION: the full message minus its subject,
// split by git's own rule — the subject runs to the first blank line, the
// description is everything after it. "" when there is none. Trailing blank
// lines go (git leaves one after the message); inner ones stay, they are the
// paragraph breaks. Pure, and pinned by commitbodyjs_test.go: a wrong split
// shows the subject twice or eats the first paragraph.
function commitBody(message) {
  const lines = String(message || "").replace(/\r\n?/g, "\n").split("\n");
  let i = lines.findIndex((l) => l.trim() === "");
  if (i < 0) return "";
  while (i < lines.length && lines[i].trim() === "") i++;
  let j = lines.length;
  while (j > i && lines[j - 1].trim() === "") j--;
  return lines.slice(i, j).join("\n");
}
// --- end commit meta line ---


// --- branch ↔ branch comparison ---
//
// Opens the same detail screen a commit uses, over the whole tip-to-tip
// changed-file list. Each file's per-side diff runs against the two TIP
// HASHES the server resolved (never the branch names — see compare.go), so
// the diff cache cannot serve a stale side after a commit.
//
// The rev form (opts.revs): a and b are hex commit ids sent with revs=1 —
// no server-side branch resolution — and opts.aLabel/bLabel supply the
// display names, since a bare hash is unreadable in the header and the
// origin-filter buttons. state.compare.a/b hold the LABELS (display-only
// after the fetch; every git-facing consumer reads aHash/bHash).
async function openCompare(a, b, opts) {
  const o = opts || {};
  const gen = ++state.detailGen;
  let body;
  try {
    body = await getJSON(
      "/api/compare?a=" + encodeURIComponent(a) + "&b=" + encodeURIComponent(b) + (o.revs ? "&revs=1" : "")
    );
  } catch (e) {
    opLine("compare failed: " + (e.message || e), true);
    return;
  }
  if (gen !== state.detailGen) return; // superseded by a newer open or esc
  state.compare = {
    a: o.aLabel || a,
    b: o.bLabel || b,
    aHash: body.a_hash,
    bHash: body.b_hash,
    all: body.files || [],
    filter: "all",
    originsError: body.origins_error || "",
  };
  state.filesMode = "compare";
  state.fileSha = null;
  enterFilesStage();
  $("files-title").textContent = state.compare.a + " ↔ " + state.compare.b;
  applyCompareFilter();
  focusPane();
}


// openEntryCompare shows a comparison one of whose sides is FROZEN — a
// shelf entry standing in for a commit that no longer exists (see
// /api/compare-entry). It is the same screen as a branch compare, with two
// differences it has to be honest about:
//
//   - the per-file diffs cannot go through /api/diff, because git cannot see
//     a tar in gg's state dir; they go through /api/entry-diff, addressed by
//     the two SPECS the server resolved rather than by hash;
//   - there is no merge base between a snapshot and a commit, so there are no
//     origin sets and the per-side filter is off.
//
// The fallback is named in the header. "compared against a shelved copy
// because the commit is gone" is a materially different statement from
// "compared against that commit", and the difference is invisible otherwise.
function openEntryCompare(body) {
  state.detailGen++;
  state.compare = {
    a: body.left.label,
    b: body.right.label,
    aHash: body.left.hash || "",
    bHash: body.right.hash || "",
    aSpec: body.left.spec,
    bSpec: body.right.spec,
    all: body.files || [],
    filter: "all",
    originsError: "",
    // A side git's rev lane cannot read — a frozen snapshot, or a live one
    // (the working tree, the index: body.specs) — addresses every file by
    // SPEC (/api/entry-diff) and has no merge base for origin sets.
    frozen: !!body.frozen || !!body.specs,
    note: body.frozen_note || "",
    // A shelf entry's own notes (a recycled worktree's deletions): rows above
    // the files and prose blocks atop the stack — never part of state.files.
    shelfNotes: body.shelf_notes || [],
    shelfEntry: body.shelf_entry || null,
    shelfLabel: body.shelf_label || "",
  };
  state.filesMode = "compare";
  state.fileSha = null;
  enterFilesStage();
  $("files-title").textContent =
    state.compare.a + " ↔ " + state.compare.b + (state.compare.note ? " — " + state.compare.note : "");
  applyCompareFilter();
  focusPane();
}


// openLinkCompare shows a LINK comparison (/api/compare-links): two gg:// link
// texts the server ran through domain.CompareLinks. It is the entry compare's
// screen and, like it, addressed by SPEC rather than by two hashes — but per
// ROW where a member's bytes live somewhere other than its side's own
// endpoint (a `-u` stash keeps its untracked files on a third parent). Two
// arbitrary links have no merge base to speak of, so there are no origin sets.
function openLinkCompare(body) {
  state.detailGen++;
  state.previewOpen = null; // never mistaken for an open merge preview
  // …and the previous screen's per-file totals must not paint on this one's
  // rows: only armPreview cleared them before a pair could read the same slot.
  state.previewCounts = null;
  state.previewGroups = null;
  state.previewReviews = [];
  state.previewOverviews = [];
  state.compare = {
    a: body.left.desc,
    b: body.right.desc,
    aHash: "",
    bHash: "",
    aSpec: body.left.spec,
    bSpec: body.right.spec,
    links: { left: body.left.text, right: body.right.text },
    // A PAIR LANDING names its two commits (the server says so; two typed
    // links never do): that is the note scope. It lives on the comparison and
    // dies with it — not in previewOpen, which means "tips that can move".
    pair: body.pair && body.pair.a && body.pair.b ? { a: body.pair.a, b: body.pair.b } : null,
    all: body.files || [],
    // Two BOUNDED sets also answer their aligned rows: the symmetric view
    // (symcompare.js). No `sym` → the view is not offered.
    kindLabel: compareKindLabel(body),
    kindTip: body.left.text + "\n↔\n" + body.right.text,
    sym: body.sym || null,
    symFilter: "diff",
    flipped: false,
    filter: "all",
    originsError: "",
  };
  state.filesMode = "compare";
  state.fileSha = null;
  enterFilesStage();
  $("files-title").textContent = (body.label ? body.label + " — " : "") + state.compare.a + " ↔ " + state.compare.b;
  $("files-title").title = state.compare.a + "  ↔  " + state.compare.b;
  applyCompareFilter();
  focusPane();
  if (state.compare.pair) loadPairCounts();
  // The symmetric view opens straight onto its first row's diff (or, with no
  // row to show, onto its own empty state).
  if (symActive()) symReapply();
}


// updateLinkCompareFiles swaps a LIVE link comparison's rows in place — what
// refreshLinkCompare calls when something under the comparison moved. Unlike
// openLinkCompare it tears nothing down: the filter, the stage and the cursor's
// FILE stay (the cursor follows its path, since rows shift), and an open diff
// closes only when its own row is gone.
function updateLinkCompareFiles(files, sym) {
  const c = state.compare;
  const cur = state.files[state.fileCursor];
  c.all = files || [];
  c.sym = sym || null;
  state.files = compareRows(c);
  if (!state.files.length) {
    applyCompareFilter(); // the one painter of the empty state
    return;
  }
  const i = cur ? state.files.findIndex((f) => f.path === cur.path) : -1;
  state.fileCursor = i >= 0 ? i : Math.min(state.fileCursor, state.files.length - 1);
  // A stack holds the OLD rows: rebuild it on the cursor's file. Deliberately
  // BEFORE the drillOut below: when the reader's file is gone, a stack
  // re-anchors on the clamped neighbour (the working-tree reconcile rule)
  // instead of leaving the screen, as the single-file view does.
  if (state.stack && state.layout === "diff") return openFile(state.fileCursor);
  renderFiles();
  updateDiffNav();
  if (i < 0 && state.layout === "diff") drillOut();
}


// pairCtx is the commit pair whose comparison is ON SCREEN — the predicate the
// pair's note lane gates on, beside openPreviewCtx. The layout check matters:
// drillOut (esc) returns to the commit list leaving filesMode and
// state.compare standing, and a closed screen must not keep fetching.
function pairCtx() {
  if (state.filesMode !== "compare" || state.layout === "list") return null;
  return (state.compare && state.compare.pair) || null;
}


// previewBack is where esc from a review opened in the preview's Reviews
// block returns: the merge preview (re-opened by its names, the record path
// when saved) or the pair (re-run as a..b). null for any other screen.
function previewBack(reviewId) {
  const po = openPreviewCtx();
  if (po && po.pr) return { kind: "pr", pr: po.pr, reviewId };
  if (po && !po.pr) return { kind: "preview", source: po.source, target: po.target, reviewId };
  const p = pairCtx();
  if (p && !p.scope) return { kind: "pair", a: p.a, b: p.b, reviewId };
  return null;
}


// pairNoteCtx is the `preview` slice a pair's diff context carries: no names
// (there are none), so every reader of source/target must ask .pair first.
function pairNoteCtx(p) {
  // scope: the ONE review this pair shows (a range opened from a commit's
  // Range review row) — its notes only; "" for a pair showing every note.
  return { pair: { a: p.a, b: p.b }, scope: p.scope || "", source: "", target: "", pr: 0, linkSource: "", linkTarget: "" };
}


// loadPairCounts fetches the pair's per-file note totals (no path), so the
// file list carries its ◆N badges from the first paint.
async function loadPairCounts() {
  const p = pairCtx();
  if (!p) return;
  const scope = p.scope || ""; // a read begun before the scope was set is stale
  let d;
  try {
    d = await getJSON("/api/pair/notes?" + new URLSearchParams({ a: p.a, b: p.b, ...(p.scope ? { scope: p.scope } : {}) }));
  } catch {
    return; // decoration: no badge beats a wrong badge
  }
  const now = pairCtx();
  if (!now || now.a !== p.a || now.b !== p.b || (now.scope || "") !== scope) return; // superseded
  state.previewCounts = d.counts || {};
  state.previewGroups = d.groups || {}; // a PR's per-file group slots (the badges' stripes)
  state.previewReviews = d.reviews || [];
  renderFiles();
}


// openEntryFileDiff opens ONE file between two arbitrary sides (a stored copy
// and the file here, typically). Both labels go in the title: a diff whose
// sides are not named is unreadable when neither of them is "the commit you
// are looking at".
// ctx, when given, is the diff context of a row whose NEW side is a real
// commit's content (a commit pair's row): it turns the note lane on. Every
// other caller leaves it out and the diff stays context-free.
async function openEntryFileDiff({ left, right, path, oldPath, leftLabel, rightLabel, status, ctx }) {
  leaveSoloDiff();
  const gen = ++state.detailGen;
  if (state.layout !== "diff") {
    state.pane = "files";
    setLayout("diff");
    focusPane();
  }
  clearDiffHunks();
  state.diffCtx = ctx || null; // history/blame need a rev; a stored copy has none
  // No note context, yet the lines may still have an address (links.js
  // cmpSides). Tied to THIS open's generation: every other open bumps
  // detailGen, so a stale one can never name a later diff's rows.
  state.diffLinkCtx = ctx ? null : { ...sidesLinkCtx(left, right, path, oldPath), gen };
  state.diffRow = state.diffRange = null; // …and the previous diff's marked row must not paint a row of this one
  state.notes = [];
  setDiffTitle(path, leftLabel + " ↔ " + rightLabel + " · ");
  abortDiffTok();
  diffBodyEl().innerHTML = `<div class="notice">loading…</div>`;
  updateDiffNav();
  const q = new URLSearchParams({ left, right, path });
  if (status) q.set("status", status);
  if (oldPath) q.set("old_path", oldPath); // a rename's left side lives at its old path
  try {
    // The notes ride ALONGSIDE the diff (openFile's rule): the ◆ rows have to
    // be in the first paint. Without a ctx fetchNotes has nothing to ask.
    const [d] = await Promise.all([getDiff("/api/entry-diff?" + q, { deferTok: true }), fetchNotes(false)]);
    if (gen !== state.detailGen) return; // superseded by a newer open or esc
    renderDiff(d);
    jumpToFirstChange();
    focusDiff();
  } catch (e) {
    if (gen !== state.detailGen) return;
    diffBodyEl().innerHTML = `<div class="notice">error: ${esc(e.message || e)}</div>`;
    updateDiffNav();
  }
}


// openFileChangeDiff shows ONE file's change at one commit on its own — the
// TUI's history → enter, a diff layer of its own: the page's diff keys (/,
// the change steppers, marks, notes, :), the title "path @ <short>
// <subject>", and no commit header or file list. The page's list
// (state.files, its cursor and mode) is left alone and the right column is
// hidden instead, so the caller's diffBack can put the page back as it was;
// file stepping is off while it shows (activeFileList). Returns once the
// diff is drawn; state.diffCtx is set synchronously, before the fetch, so a
// caller may set its diffBack at once.
async function openFileChangeDiff({ sha, short, subject, path, old, status }) {
  const gen = ++state.detailGen;
  teardownStack(); // a stack would own #diff-body: this is one file
  clearDiffHunks();
  state.soloDiff = true;
  $("panes").classList.add("solodiff");
  if (state.layout !== "diff") {
    state.pane = "files";
    setLayout("diff");
    focusPane();
  }
  // A commit file's own context (commitDiffCtx's shape): notes and links
  // address this file at this commit.
  state.diffCtx = { path, rev: sha, state: "commit", notes: true, status, old: old || "", compare: false, preview: null };
  state.diffLinkCtx = null;
  state.diffRow = state.diffRange = null;
  state.notes = [];
  setDiffTitle(path, "", "  @ " + short + " " + subject);
  abortDiffTok();
  diffBodyEl().innerHTML = `<div class="notice">loading…</div>`;
  updateDiffNav();
  const q = new URLSearchParams({ sha, path, status: status || "" });
  if (old) q.set("old", old);
  try {
    const [d] = await Promise.all([getDiff("/api/diff?" + q, { deferTok: true }), fetchNotes(false)]);
    if (gen !== state.detailGen) return;
    renderDiff(d);
    jumpToFirstChange();
    focusDiff();
  } catch (e) {
    if (gen !== state.detailGen) return;
    diffBodyEl().innerHTML = `<div class="notice">error: ${esc(e.message || e)}</div>`;
    updateDiffNav();
  }
}

// leaveSoloDiff ends a standalone file diff: the right column comes back.
function leaveSoloDiff() {
  if (!state.soloDiff) return;
  state.soloDiff = false;
  $("panes").classList.remove("solodiff");
}


// The origin filter (the TUI's f key): "all", or only the files one side
// touched since the two diverged. A file both sides touched stays in both
// filtered views — the TUI's filterCompareFiles rule.
// compareRows is the ONE place a comparison's rows become state.files: the
// aligned rows while the symmetric view is on, else the (origin-filtered)
// plain listing. Every writer goes through it, or a live refresh would hand
// the symmetric painter rows with no per-side state.
function compareRows(c) {
  if (symActive()) return symRows(c);
  return c.filter === "all" ? c.all : c.all.filter((f) => f.origin === c.filter || f.origin === "both");
}


function applyCompareFilter() {
  const c = state.compare;
  state.files = compareRows(c);
  state.fileCursor = 0;
  renderFiles();
  updateDiffNav();
  if (!state.files.length) {
    // The empty state must live in the FILE LIST: in the files stage the
    // diff pane is not on screen, and stepping back there from an open
    // diff must not strand a stale one.
    $("files-list").innerHTML = shelfNoteRowsHTML(c) + `<li class="sect">${
      c.all.length ? "no files match this filter" : c.frozen || c.links ? "nothing differs" : "the two branches are identical"
    }</li>`;
    // The symmetric view's esc LEAVES the comparison (it has no files-only
    // stage), so an empty filter must not route through drillOut there: a chip
    // would close the screen it sits on. The view says so in place instead.
    if (symActive()) { teardownStack(); return symEmpty(); } // an empty view has no files to stack
    if (state.layout === "diff") drillOut();
    return;
  }
  // Filtering under an open diff keeps a diff open (the pre-staged-layout
  // behavior); in the files stage nothing auto-opens.
  if (state.layout === "diff") openFile(0);
}


function renderCompareBar() {
  const bar = $("compare-bar");
  const c = state.filesMode === "compare" ? state.compare : null;
  if (!c) {
    bar.classList.add("hidden");
    bar.innerHTML = "";
    return;
  }
  bar.classList.remove("hidden");
  // A frozen side has no merge base to derive origin sets from — the filter
  // is not "unavailable this time", it has no meaning here — so the bar shows
  // the count alone rather than two buttons that can only disappoint. The
  // frozen note itself is in the header, where the two sides are named; a
  // second copy here would only repeat it.
  if (c.frozen || c.links) {
    bar.innerHTML =
      (symOffered() ? symBarHTML() : `<button class="on" disabled>all (${c.all.length})</button>`) +
      // A link comparison is two texts, so it can be kept (linkcompare.js owns
      // the click); a frozen entry compare is addressed by ids and cannot.
      (c.links ? `<button id="link-save-chip" title="keep this comparison in the Previews tab">save comparison…</button>` : "");
    return;
  }
  // A merge preview (and a pull request, which rides the same screen) is
  // merge-base → tip by construction: "only <side>" can never apply, and two
  // dead buttons with elided labels only read as something broken. The bar
  // says what is showing instead.
  if (c.previewBar) {
    bar.innerHTML =
      `<button class="on cmpall" disabled title="all ${c.all.length} changed files — a merge preview / pull request has no per-side filter">all (${c.all.length})</button>` +
      // A pull request also offers what its diff cannot hold (prdetails.js
      // owns the click). Ahead of the note: that text elides, the chip must not.
      (c.previewPR ? `<button id="pr-details-chip" title="description, conversation, outdated review threads">details</button>` : "") +
      `<span class="cmpnote" title="${esc(c.previewBar)}">${esc(c.previewBar)}</span>`;
    return;
  }
  // Without a merge base there are no origin sets, so only "all" is
  // meaningful — the comparison itself still stands (compare.go).
  const off = c.originsError
    ? ` disabled title="${esc(c.originsError)} — the per-side filter needs a merge base"`
    : "";
  const rows = [
    ["all", "all (" + c.all.length + ")", ""],
    ["a", "only " + c.a, off],
    ["b", "only " + c.b, off],
  ];
  bar.innerHTML = rows
    .map(
      ([key, label, attrs]) =>
        `<button data-f="${key}"${c.filter === key ? ' class="on"' : ""}${attrs}>${esc(label)}</button>`
    )
    .join("");
}


$("compare-bar").addEventListener("click", (e) => {
  const btn = e.target.closest("button[data-f]");
  if (!btn || !state.compare) return;
  state.compare.filter = btn.dataset.f;
  applyCompareFilter();
});


// openWorkingTree reports whether it opened the list: a clean checkout has no
// working-tree row, and a caller with no message of its own must say so.
async function openWorkingTree(i) {
  state.cursor = i;
  renderCommits();
  await fetchStatus(); // refresh on open — external changes since boot
  if (!state.wt) {
    renderCommits();
    return false;
  }
  state.filesMode = "status";
  state.fileCursor = 0;
  enterFilesStage();
  $("files-title").textContent = "Working tree";
  renderFiles();
  focusPane();
  return true;
}


const SECTION_LABELS = { staged: "Staged", changes: "Changes", untracked: "Untracked", conflicts: "Conflicts" };


// The sort chip belongs to the working-tree list alone: a commit's file list
// and a compare are both rendered from a server-ordered payload, and neither
// has a stored order to cycle.
function renderFilesSort() {
  const chip = $("files-sort");
  const on = state.filesMode === "status";
  chip.classList.toggle("hidden", !on);
  chip.innerHTML = on ? sortChipHTML("files") : "";
}


// cycleFilesSort re-orders the working-tree list under the next mode. The
// order lives in statusEntries (every index — cursor, marks, hit-testing —
// points into it), so the list is REBUILT rather than sorted at render time,
// and the cursor is carried across by path so it stays on the same file.
function cycleFilesSort() {
  setSortMode("files", nextSortMode("files"));
  const at = state.statusEntries[state.fileCursor];
  buildStatusEntries();
  if (at) {
    const i = state.statusEntries.findIndex((f) => f.path === at.path && f.section === at.section);
    if (i >= 0) state.fileCursor = i;
  }
  renderFiles();
}


$("files-sort").addEventListener("click", (e) => {
  if (!e.target.closest(".sortchip")) return;
  cycleFilesSort();
});


// The path budget is in COLUMNS of the list, so every width change — the
// rs-detail drag, the sidebar toggle, a window resize — has to re-render the
// rows or a widened pane keeps showing yesterday's elision. One observer on
// the list covers all three. rAF-coalesced: a drag fires this per pixel.
let filesPending = false;
new ResizeObserver(() => {
  if (filesPending) return;
  filesPending = true;
  requestAnimationFrame(() => {
    filesPending = false;
    // A hidden list (the commit-list layout, a pane collapsed to nothing)
    // reports 0 and has nothing to re-elide — and renderFiles is not a pure
    // read: it also decides whether the commit box and the staging buttons
    // are on screen. A resize to nothing must not put them back.
    if (!$("files-list").clientWidth) return;
    renderFiles();
  });
}).observe($("files-list"));


// --- file-row path elision ---
//
// A row used to be cut by CSS `text-overflow: ellipsis`, which drops the TAIL
// — exactly the half that says which file this is. The TUI cuts the same paths
// through elidePath (internal/tui/elide.go, ported to core.js and guarded by
// elide_jsport_test.go): whole segments go from the MIDDLE, so the file name
// and the head of the path both survive. The browser now does the same.
//
// The budget is measured, not guessed: the list's pixel width over one
// monospace column, less the row padding and whatever else sits on the row.
// The CSS ellipsis stays as a backstop for the cases this cannot predict (a
// proportional fallback font, a note badge wider than its estimate), so a
// column is left spare rather than filled to the edge.
const FILE_ROW_PAD = 16; // #files-list li padding: 2px 8px
const FILE_ST_COLS = 2; // .st — width: 1.5em, plus its gap
const FILE_BTN_COLS = 3; // the s/u button on a working-tree row
const NOTE_BADGE_COLS = 4; // "◆N" plus its margin, charged to every row in a list that has one

// fileCols is the path budget in columns, or 0 when the list has no usable
// width — renderFiles also runs while the detail pane is hidden (clientWidth
// 0) and while the browser has yet to lay it out, and elidePath(p, 0) is "".
// Callers treat 0 as "render the path whole".
function fileCols(extra) {
  const el = $("files-list");
  const px = el ? el.clientWidth : 0;
  if (px <= 0) return 0;
  const cols = Math.floor((px - FILE_ROW_PAD) / charWidth()) - FILE_ST_COLS - extra - 1;
  return cols >= 4 ? cols : 0; // below "…/x" there is nothing useful to show
}


// shelfNoteRowsHTML is a shelf entry's notes as rows above its files, the
// TUI's Notes block (files_view.go withShelfNoteLines): a heading, then
// "└ <date> <summary>" per note. Only the summary is cut — in its middle, the
// "(branch)" group whole — and the full text is the tooltip. The rows carry
// data-note, not data-i: the file cursor, staging and every index-keyed
// handler never see them.
const NOTE_LEAD = "└ ";
function shelfNoteRowsHTML(c) {
  const ns = (c && c.shelfNotes) || [];
  if (!ns.length) return "";
  const budget = fileCols(0) + FILE_ST_COLS;
  return (
    `<li class="sect shelfnotes-head">Notes</li>` +
    ns
      .map((n) => {
        const lead = NOTE_LEAD + (n.created ? noteStamp(n.created) + " " : "");
        const room = budget - runes(lead).length;
        const text = budget && room > 0 ? elideNoteSummary(n.summary, room) : n.summary;
        return (
          `<li class="shelfnote" data-note="${esc(n.id)}" title="${esc(n.summary)}">` +
          `<span class="shelfnote-lead">${esc(lead)}</span>${esc(text)}</li>`
        );
      })
      .join("")
  );
}

// noteStamp is the TUI's "2006-01-02 15:04" in local time.
function noteStamp(iso) {
  const d = new Date(iso);
  if (isNaN(d)) return "";
  const p = (x) => String(x).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}


// filePathHTML renders one row's path, middle-elided to the budget, carrying
// the full path as the row's tooltip so nothing is actually lost.
function filePathHTML(path, cols) {
  return `<span class="fpath" title="${esc(path)}">${esc(cols ? elidePath(path, cols) : path)}</span>`;
}


// rowNoteCount is the ◆ count a file row shows — the ONE rule, read by the
// badge and by the stack's } / { step, which must know whether a file it has
// not read yet carries notes (stack.js nextNoted): the two can never disagree.
// A review's files answer with the review's own counts; a working-tree row
// (it has a section) with the store's by-path count; a merge preview or pull
// request with the gathered set's; a comparison has none (its diff is not
// note-addressable, see openFile); a commit's row with "<sha>:<path>".
function rowNoteCount(f) {
  if (reviewActive()) return ((state.review.data || {}).counts || {})[f.path] || 0;
  if (f.section) return state.noteCounts.by_path[f.path] || 0;
  if ((openPreviewCtx() || pairCtx()) && state.previewCounts) return state.previewCounts[f.path] || 0;
  if (state.filesMode === "compare") return 0;
  return state.noteCounts.plain_by_commit_path[(f.sha || state.fileSha) + ":" + f.path] || 0;
}


// --- the file list's / filter (the TUI's / on a focused panel) ------------
// Client-side narrowing of the list on screen: a case-insensitive substring
// of the path. Rows keep their indices — the cursor, marks and hit-testing
// all index the whole list — so the renderers skip the hidden rows and the
// cursor walks only the shown ones (keys.js visibleStep). A filter belongs to
// the list it was typed over: another commit, comparison, review or the
// working tree drops it.
function fileListSource() {
  return [state.filesMode, state.fileSha, state.compare, state.review];
}

function fileFilterQuery() {
  const ff = state.flfilter;
  if (!ff) return "";
  if (fileListSource().some((v, i) => v !== ff.src[i])) {
    dropFileFilter();
    return "";
  }
  return ff.q;
}

function fileShown(f) {
  const q = fileFilterQuery();
  return !q || f.path.toLowerCase().includes(q);
}

// fileCursorHidden: the file cursor sits on a row the filter hides — only when
// nothing matches (the cursor snaps otherwise). Enter, s/u and m then act on
// nothing rather than on a file the reader cannot see.
function fileCursorHidden() {
  if (!state.flfilter || state.pane !== "files") return false;
  const f = (state.filesMode === "status" ? state.statusEntries : state.files)[state.fileCursor];
  return !!f && !fileShown(f);
}

// shownFileIdx lists the indices of list the filter shows, ascending.
function shownFileIdx(list) {
  const out = [];
  list.forEach((f, i) => {
    if (fileShown(f)) out.push(i);
  });
  return out;
}

function dropFileFilter() {
  state.flfilter = null;
  $("flfilter-input").value = "";
  $("flfilter-input").blur(); // a focused input would trap all global keys
  $("flfilter-count").textContent = "";
  $("flfilter").classList.add("hidden");
}

function openFileFilter() {
  if (state.filesMode !== "status" && symActive()) {
    opLine("the two-sided comparison has no file filter — open one side's files first", false);
    return;
  }
  $("flfilter").classList.remove("hidden");
  const input = $("flfilter-input");
  input.value = fileFilterQuery();
  recallOpen(input);
  applyFileFilter();
  input.focus();
}

// applyFileFilter narrows the list to the typed query; the cursor stays on
// its row when that still shows, else snaps to the nearest shown one at or
// after it (the TUI's rule); with no match at all it stays put and
// fileCursorHidden keeps enter, s/u and m off it.
function applyFileFilter() {
  const q = $("flfilter-input").value.trim().toLowerCase();
  const list = state.filesMode === "status" ? state.statusEntries : state.files;
  state.flfilter = q ? { q, src: fileListSource() } : null;
  const vis = shownFileIdx(list);
  $("flfilter-count").textContent = q ? vis.length + " / " + list.length : "";
  if (vis.length) state.fileCursor = snapVisible(vis, state.fileCursor);
  renderFiles();
  revealFileCursor();
}

// closeFileFilter drops the filter and closes its bar; false when there was
// none (esc then goes on to its next job).
function closeFileFilter() {
  if ($("flfilter").classList.contains("hidden") && !state.flfilter) return false;
  dropFileFilter();
  renderFiles();
  revealFileCursor();
  return true;
}

$("flfilter-input").addEventListener("input", applyFileFilter);

// esc and enter are handled HERE: the global router's form-field guard eats
// every key typed in an input. enter keeps the query and hands the keys back
// to the list; esc drops it.
$("flfilter-input").addEventListener("keydown", (e) => {
  const input = $("flfilter-input");
  // alt+↑ / alt+↓ recall an earlier filter (the TUI's panel ring).
  if (recallKey(e, input, "panel", (v) => { input.value = v; applyFileFilter(); })) return;
  if (filterFieldKey(e)) return;
  if (e.key === "Escape") {
    e.preventDefault();
    closeFileFilter();
  } else if (e.key === "Enter") {
    e.preventDefault();
    recordSearch("panel", input.value);
    if (!state.flfilter) dropFileFilter();
    else input.blur();
  }
});


function renderFiles() {
  // Driven off filesMode, not off state.compare, so the bar cannot linger
  // into the next commit's detail screen.
  renderCompareBar();
  syncAllFilesChip();
  renderFilesSort();
  // The count says the click took, and what to do next.
  $("files-marks").textContent = state.filesMode === "status" && state.marked.size ? state.marked.size + " marked · right-click" : "";
  if (state.filesMode !== "status") {
    $("files-actions").classList.add("hidden");
    $("commit-box").classList.add("hidden");
    $("conflict-note").classList.add("hidden");
    if (reviewActive()) return renderReviewFiles(); // ≡ Summary + the reviewed files (reviews.js)
    if (symActive()) return renderSymLists(); // two aligned lists (symcompare.js)
    // A commit file's notes are keyed "<sha>:<path>" — the sha this row's diff
    // would open — and count only the notes written outside any range: a range
    // review's notes are its own row's (reviews.js), shown when it is opened. A COMPARISON gets no badge at all: its diff is not
    // note-addressable (see openFile), so a ◆ would advertise notes that its
    // rows cannot show and its keys cannot add.
    const cmp = state.filesMode === "compare";
    // …except a MERGE PREVIEW, whose compare is note-addressable: its per-file
    // totals come from the gathered set (state.previewCounts), not from the
    // per-commit index, because a note on an older commit of the branch counts
    // for the file too.
    const prev = openPreviewCtx() || pairCtx();
    const badge = (f) =>
      prev && state.previewCounts
        ? noteBadgeHTML(rowNoteCount(f), (state.previewGroups || {})[f.path])
        : cmp
        ? ""
        : noteBadgeHTML(rowNoteCount(f));
    const anyBadge = state.files.some((f) => badge(f) !== "");
    const cols = fileCols(anyBadge ? NOTE_BADGE_COLS : 0);
    // A commit's AI reviews head its files (reviews.js); "" when it has none.
    // A shelf entry's own notes head a frozen compare's files.
    const revs = reviewRowsHTML();
    $("files-list").innerHTML = revs + (cmp ? shelfNoteRowsHTML(state.compare) : "") + state.files
      .map(
        (f, i) =>
          !fileShown(f)
            ? ""
            : `<li class="${i === state.fileCursor && !state.reviewSel ? "sel" : ""}" data-i="${i}">` +
              `<span class="st ${esc(f.status)}">${esc(f.status)}</span>` +
              filePathHTML(f.path, cols) +
              badge(f) +
              `</li>`
      )
      .join("") +
      // A capped whole tree says where it stops (commits.go allFilesCap).
      (allFilesShown() && state.filesTotal > state.files.length
        ? `<li class="notice">… the list stops at ${state.files.length} of ${state.filesTotal} files — the tree is too large to list here</li>`
        : "");
    return;
  }
  // While a sequencer op is paused, the commit box AND the mass staging
  // buttons step aside: finishing the op is the banner's Continue (git
  // supplies the merge message), "stage all" would mark every conflict
  // resolved with the markers still inside the files, and "unstage all"
  // would pull git's auto-merged results back out of the coming merge
  // commit. Per-file actions (mark resolved) stay available.
  if (state.conflict) {
    $("files-actions").classList.add("hidden");
    $("commit-box").classList.add("hidden");
    const note = $("conflict-note");
    note.classList.remove("hidden");
    note.textContent = state.conflict.conflicted
      ? "resolving " + state.conflict.op + " — pick through the conflicts below, then press Continue above"
      : "all conflicts resolved — press Continue above to finish the " + state.conflict.op;
  } else {
    $("files-actions").classList.remove("hidden");
    $("conflict-note").classList.add("hidden");
    $("commit-box").classList.remove("hidden");
    $("commit-btn").disabled = !(state.wt && state.wt.counts.staged > 0) || !!state.op;
    $("stash-btn").disabled = !state.wt || !!state.op;
  }
  let html = "";
  let lastSection = "";
  const anyBadge = state.statusEntries.some((f) => state.noteCounts.by_path[f.path] > 0);
  const cols = fileCols(FILE_BTN_COLS + (anyBadge ? NOTE_BADGE_COLS : 0));
  // The newest current review of these changes heads the list; ✎ marks each
  // unstaged file any current review still matches (reviews.js).
  const reviewed = workingReviewedPaths(state.noteCounts.working_reviews);
  html += workingReviewRowHTML(currentWorkingReview());
  state.statusEntries.forEach((f, i) => {
    if (!fileShown(f)) return; // a section with nothing shown loses its header too
    if (f.section !== lastSection) {
      html += `<li class="sect">${SECTION_LABELS[f.section]}</li>`;
      lastSection = f.section;
    }
    const badge = f.section === "staged" ? f.staged : f.unstaged;
    const btn =
      f.section === "conflicts"
        ? ""
        : f.section === "staged"
          ? `<button class="act" data-i="${i}" data-un="1">u</button>`
          : `<button class="act" data-i="${i}">s</button>`;
    html +=
      `<li class="${i === state.fileCursor ? "sel" : ""}${i === state.fileCursor && (state.markOff === i || (state.marked.size && !state.marked.has(f.path))) ? " curonly" : ""} ${f.section}${state.marked.has(f.path) ? " marked" : ""}" data-i="${i}">` +
      `<span class="st">${esc(badge)}</span>` +
      filePathHTML(f.path, cols) +
      workingReviewMarkHTML(f, reviewed) +
      noteBadgeHTML(rowNoteCount(f)) +
      `${btn}</li>`;
  });
  $("files-list").innerHTML = html;
}


// noteBadgeHTML is the ◆N marker the TUI draws on a row with review notes
// (threads, replies excluded). "" for none, so a repo without notes renders
// byte-identically to before.
// slots, when given, are the file's note groups (a PR's — spec §1.3): one
// colour stripe each, at most three, before the ◆.
function noteBadgeHTML(n, slots) {
  if (!(n > 0)) return "";
  const bars = (slots || []).slice(0, 3).map((g) => `<span class="gbar g${Number(g) || 0}"></span>`).join("");
  return `<span class="notebadge">${bars}◆${n}</span>`;
}


// openPreviewCtx is the open merge preview WHEN the compare on screen is still
// the one it opened — the single predicate the preview's note lane gates on.
// state.previewOpen alone is not enough: it is only cleared on the next
// refresh, so a branch↔branch compare opened in between would otherwise
// inherit the preview's tip and its badges (previews.js's previewShowing makes
// the same check for the same reason). It reads state only, so files.js does
// NOT import previews.js — previews.js imports THIS module.
function openPreviewCtx() {
  const po = state.previewOpen;
  if (state.filesMode !== "compare" || !po || !po.tip) return null;
  return state.compare && state.compare.bHash === po.tip ? po : null;
}


// getDiff fetches a diff and keeps the url it came from: an image pair's
// <img>s read their bytes from that same url + &img=old|new.
// getDiff reads one diff. deferTok asks for the rows first: a big side's
// colours are then left for a second request (d.tok_pending; difftok.js) —
// only a host that fetches them may ask. d.url stays the plain URL, the one
// the colours and an image pair's sides are read from.
async function getDiff(url, { deferTok = false } = {}) {
  const d = await getJSON(deferTok ? url + (url.includes("?") ? "&" : "?") + "defer_tok=1" : url);
  d.url = url;
  return d;
}


// fileDiffURL is the ONE place a listed file becomes the URL its diff is read
// from, in the screen's current mode — the single-file opens and the stacked
// view's loader (stackview.js) both fetch through it, so the two can never
// show different diffs for one row. null = there is nothing to diff (a
// conflict is resolved in the hunk picker).
function fileDiffURL(f) {
  if (state.filesMode === "status") {
    if (f.section === "conflicts") return null;
    const q = new URLSearchParams({ wt: f.section === "staged" ? "staged" : "unstaged", path: f.path });
    if (f.orig_path) q.set("old", f.orig_path);
    return "/api/diff?" + q;
  }
  const c = state.compare;
  // The symmetric view diffs a row in the ARROW's direction (symPair — the
  // pair openSymRow opens), which the plain link lane below does not know.
  if (state.filesMode === "compare" && c.links && symActive()) {
    const p = symPair(f, c);
    if (!p) return null; // neither set has content: the stack shows a notice instead
    return "/api/entry-diff?" + new URLSearchParams({ left: p.left, right: p.right, path: f.path, status: p.status });
  }
  // A link comparison (a row may name its own sides) and a frozen entry
  // compare address their sides by SPEC: one may be a snapshot git cannot read.
  if (state.filesMode === "compare" && (c.links || c.frozen)) {
    const q = new URLSearchParams({
      left: (c.links && f.left_spec) || c.aSpec,
      right: (c.links && f.right_spec) || c.bSpec,
      path: f.path,
    });
    if (f.status) q.set("status", f.status);
    if (f.old_path) q.set("old_path", f.old_path);
    return "/api/entry-diff?" + q;
  }
  // A working review compares HEAD with the working tree (/api/diff's head lane).
  if (state.filesMode === "compare" && c && c.worktree) {
    const wq = new URLSearchParams({ wt: "head", path: f.path });
    if (f.old_path) wq.set("old", f.old_path);
    return "/api/diff?" + wq;
  }
  // A full-tree row may be unchanged in the commit, so a parent diff would be
  // empty: the TUI diffs the commit's version against the working tree.
  if (allFilesShown()) {
    return "/api/entry-diff?" + new URLSearchParams({ left: "commit:" + state.fileSha, right: "worktree", path: f.path });
  }
  const q = new URLSearchParams({ path: f.path, status: f.status });
  if (state.filesMode === "compare") {
    q.set("left", c.aHash);
    q.set("right", c.bHash);
  } else {
    q.set("sha", f.sha || state.fileSha);
  }
  if (f.old_path) q.set("old", f.old_path);
  return "/api/diff?" + q;
}


// [ui] rendered_diff: a markdown or HTML file the reader OPENED (enter, a
// click — openFileByHand) shows its diff rendered once that diff is painted.
// A diff that only follows the list's cursor never does: the view is a layer
// and would take the keys the list is being walked with.
let byHand = false;
let autoRendered = null; // {i}: the row opened by hand
function openFileByHand(i) {
  byHand = true;
  return openFile(i);
}
document.addEventListener("gg:diffpaint", () => {
  if (!autoRendered) return;
  const want = autoRendered;
  // another file is on screen now (a conflict resolved, a hunk staged, a
  // step): the open by hand was not of this one
  if (want.i !== state.fileCursor || conflictPick) return void (autoRendered = null);
  const src = mdDiffSrc();
  if (src && !src.diff && !src.why) return; // still loading: its own paint follows
  autoRendered = null;
  if (!src || state.stack || !renderedKind(src.path) || isDiagramKind(renderedKind(src.path)) || mdDiffRefusal(src)) return; // stays the source diff (a diagram file too: the setting is about files that are text)
  openMdDiff({ ...src, auto: true, step: stepRendered }, () => {
    const now = mdDiffSrc();
    return !!now && now.diff === src.diff;
  }, mdNoteHost);
});

async function openFile(i) {
  autoRendered = byHand && !!(state.health && state.health.rendered_diff) ? { i } : null;
  byHand = false;
  leaveSoloDiff(); // a row of the list is on screen again, with its list
  clearDiffHunks();
  if (reviewActive()) state.review.onSummary = false; // a file, not the Summary, is on screen now
  state.reviewSel = "";
  // The layout switch sits in the SYNC prefix: an esc during a slow diff
  // load steps back to the files stage, and the fetch completing later
  // must not be able to undo that.
  if (state.layout !== "diff") {
    state.pane = "files";
    setLayout("diff");
    focusPane();
  }
  state.fileCursor = i;
  renderFiles();
  updateDiffNav();
  // The stacked view (S) shows every file in one scroll: this row is a
  // place in it, not a diff of its own (stackview.js).
  // …except a commit's whole tree, which is not a change set: its files
  // always open alone (the TUI's buildTreeStack leaves the full tree out).
  if (stackOn() && !allFilesShown()) return openStack(i);
  teardownStack(); // a single-file open replaces any stack on screen
  if (state.filesMode === "status") return openStatusDiff(i);
  const f = state.files[i];
  // A link comparison addresses its sides by spec too, and a ROW may name its
  // own: this arm must run before the hash lane below, which has no hashes to
  // read here.
  if (state.filesMode === "compare" && state.compare.links && symActive()) return openSymRow(f);
  if (state.filesMode === "compare" && state.compare.links) {
    // A pair's row is note-addressable when its new side IS the file at b. A
    // row that names its own right side is not (a `-u` stash keeps untracked
    // files on a third parent): it stays context-free.
    const pair = !f.right_spec ? pairCtx() : null;
    return openEntryFileDiff({
      ctx: pair
        ? { path: f.path, rev: pair.b, state: "commit", notes: true, compare: true, preview: pairNoteCtx(pair) }
        : null,
      left: f.left_spec || state.compare.aSpec,
      right: f.right_spec || state.compare.bSpec,
      path: f.path,
      oldPath: f.old_path || "",
      status: f.status,
      leftLabel: state.compare.a,
      rightLabel: state.compare.b,
    });
  }
  // A frozen entry compare addresses its sides by SPEC, not by two hashes:
  // one of them is a snapshot in gg's own store that git cannot read.
  if (state.filesMode === "compare" && state.compare.frozen) {
    return openEntryFileDiff({
      left: state.compare.aSpec,
      right: state.compare.bSpec,
      path: f.path,
      // a renamed file (a commit against the working tree) reads its old
      // path on the left
      oldPath: f.old_path,
      status: f.status,
      leftLabel: state.compare.a,
      rightLabel: state.compare.b,
    });
  }
  // A compare has two revisions and no single provenance. rev stays the
  // RIGHT-hand hash — the history/blame buttons read diffCtx.rev — but notes
  // are OFF here: this table's new side really is bHash, while its old side is
  // aHash, and a stored commit note resolves its old side against bHash^. A
  // note on a line the comparison removed would therefore be filed against a
  // base it was never taken on and swept away. The TUI refuses notes on a
  // compare view for exactly this reason.
  // A merge preview is the ONE compare whose new side is a real commit's
  // content (the source tip), so its rows ARE note-addressable — at the tip,
  // new side only. Every other compare stays notes:false.
  state.diffCtx = commitDiffCtx(f);
  state.diffRow = state.diffRange = null;
  state.notes = [];
  setDiffTitle(f.path, "", allFilesShown() ? "  " + String(state.fileSha).slice(0, 7) + " ↔ working tree" : "");
  abortDiffTok();
  diffBodyEl().innerHTML = `<div class="notice">loading…</div>`;
  updateDiffNav();
  try {
    // The notes ride ALONGSIDE the diff fetch, not after it: the ◆ rows have
    // to be in the first paint, and a second serial round-trip would show the
    // diff without them first.
    const gen = state.detailGen; // a newer open, esc or a stack (S) supersedes this one
    const [d] = await Promise.all([getDiff(fileDiffURL(f), { deferTok: true }), fetchNotes(false)]);
    if (gen !== state.detailGen) return;
    renderDiff(d);
    jumpToFirstChange();
    focusDiff();
  } catch (e) {
    if (state.stack) return; // superseded by a stack: its error is not this pane's
    diffBodyEl().innerHTML = `<div class="notice">error: ${esc(e.message || e)}</div>`;
    updateDiffNav();
  }
}


// reviewSendPR is the pull request a review view was opened from (its
// Reviews block; 0 = any other way in): the review's remarks are that PR's,
// so the note menu offers Send as GitHub comment there as in the PR's own
// diff (prsend.js reads it through prOfCtx).
function reviewSendPR() {
  const back = state.review && state.review.back;
  return back && back.kind === "pr" ? back.pr || 0 : 0;
}


// commitDiffCtx is the note context of ONE row of a commit / compare /
// preview file list — what state.diffCtx becomes when that row is opened
// alone. It is a function, not an inline literal, because a STACK builds the
// same context per file (stackview.js): the two must never drift, or a note
// written in a stack would be filed against a different address than the same
// note written one file at a time.
function commitDiffCtx(f) {
  // A review view's lane is the review's own notes, read-only: its diffs show
  // those and nothing else (the TUI's review mode).
  if (reviewActive()) {
    // newWorktree: a working review's new side is the working tree (its tip
    // is "") — where go to line opens a line the diff hides. Read off the
    // review itself: state.compare outlives the review that set it.
    return { path: f.path, rev: state.review.data.tip, state: "commit", notes: true, review: state.review.id, status: f.status, old: f.old_path || "", compare: false, sendPR: reviewSendPR(), newWorktree: !!state.review.data.working };
  }
  if (allFilesShown()) return allFilesDiffCtx(f, state.fileSha);
  const cmp = state.filesMode === "compare";
  const prev = openPreviewCtx();
  return {
    path: f.path,
    rev: prev ? prev.tip : cmp ? state.compare.bHash : f.sha || state.fileSha,
    state: "commit",
    notes: !cmp || !!prev,
    // The pair the gathered note set is read by: a preview note may have been
    // written against an OLDER commit on the branch, so the query is the pair,
    // never this one tip.
    // pr (a number) marks a pull request's diff: its source/target are display
    // names, so the note lane and the link builder must not read them as refs.
    preview: prev ? previewCtx(prev) : null,
    // links.js documents ctx.compare as THE refusal for a two-revision view;
    // carrying it here means the diff-LINE copy-link path uses that documented
    // guard too, instead of relying on notesArmed() to happen to be off.
    compare: cmp,
    // A plain compare of two commits has no notes, but its lines still have
    // an address: the pair (links.js linkFor). Two full shas or nothing, and
    // never a stored-entry compare (aSpec): its bytes need not be a commit's.
    cmpPair: cmp && !prev && !state.compare.aSpec && state.compare.aHash && state.compare.bHash ? { a: state.compare.aHash, b: state.compare.bHash } : null,
  };
}


// statusDiffCtx is commitDiffCtx's twin for a working-tree entry. A conflicted
// row has no diff at all (the picker opens instead), so it has no context.
function statusDiffCtx(f) {
  if (f.section === "conflicts") return null;
  return { path: f.path, rev: "", state: sectionNoteState(f.section) };
}


// sidesLinkCtx is the LINK-only context of a diff addressed by two side specs
// (the entry-diff lane): no notes, no rev — only what linkFor needs to name a
// line of it.
function sidesLinkCtx(left, right, path, oldPath) {
  return { path, oldPath: oldPath || "", compare: true, notes: false, cmpSides: { left, right } };
}


// rowLinkCtx is sidesLinkCtx for a file-list row whose diff has no note
// context: the sides fileDiffURL reads for that very row. null elsewhere.
function rowLinkCtx(f) {
  const c = state.compare;
  if (state.filesMode !== "compare" || !c || !(c.links || c.frozen)) return null;
  if (c.links && symActive()) {
    const p = symPair(f, c);
    return p ? sidesLinkCtx(p.left, p.right, f.path, "") : null;
  }
  return sidesLinkCtx((c.links && f.left_spec) || c.aSpec, (c.links && f.right_spec) || c.bSpec, f.path, f.old_path || "");
}


// rowRawText is the RAW text of a diff row's side, read from the diff's own
// rows (tr[data-i] indexes d.rows) — the DOM cell holds RENDERED text, and an
// uncommitted line's link fingerprints what the file really says. "" when the
// row cannot be found (the link is then the plain form).
function rowRawText(tr, side) {
  const sec = state.stack ? tr.closest(".stk-file") : null;
  const d = sec ? (state.stack.slots[Number(sec.dataset.k)] || {}).diff : state.lastDiff;
  const r = d && d.rows ? d.rows[Number(tr.dataset.i)] : null;
  return r ? (side === "old" ? r.left : r.right) || "" : "";
}


// extendRange is one shift+click on a line number: the lines from the mark to
// the hit, in either order — or the hit alone when there is no mark on that
// side to extend. Pure — TestRangeMarkDecisions runs it.
function extendRange(mark, hit) {
  if (!mark || mark.side !== hit.side || !mark.no) return { side: hit.side, first: hit.no, last: hit.no };
  return { side: hit.side, first: Math.min(mark.no, hit.no), last: Math.max(mark.no, hit.no) };
}


// rangeRows is what a marked range covers in a diff's FULL row set: idx, the
// rows from the first to the last one carrying a line of first..last on that
// side (contiguous — a row of the other side in between sits inside the
// band), and block, those lines' raw text in order. A block shorter than
// last-first+1 means the diff does not hold every line. Pure.
function rangeRows(rows, side, first, last) {
  const idx = [], block = [];
  let lo = -1, hi = -1;
  (rows || []).forEach((r, i) => {
    const no = side === "old" ? r.left_no : r.right_no;
    if (!no || no < first || no > last) return;
    if (lo < 0) lo = i;
    hi = i;
    block.push((side === "old" ? r.left : r.right) || "");
  });
  for (let i = lo; lo >= 0 && i <= hi; i++) idx.push(i);
  return { idx, block };
}


// firstHeldLine is the first line of first..last (on side) the diff's rows
// hold, 0 when none: where a range link lands when its own first line is not
// in the diff. Pure.
function firstHeldLine(rows, side, first, last) {
  for (const r of rows || []) {
    const no = side === "old" ? r.left_no : r.right_no;
    if (no >= first && no <= last) return no;
  }
  return 0;
}


// stepRange is one shift+↓ (dir 1) or shift+↑ (dir -1) over a diff's rows:
// the band grows or shrinks at its MOVING end — the end away from the mark,
// which stays put as it does for a shift+click — to the next line the side
// holds. No band yet: it starts at the mark. Returns {side, first, last, end}
// (first === last: back to the one marked line, no band) or null when there
// is no line further that way. Pure.
function stepRange(rows, mark, range, dir) {
  const side = range ? range.side : mark ? mark.side : "";
  if (!side) return null;
  const held = [];
  for (const r of rows || []) {
    const no = side === "old" ? r.left_no : r.right_no;
    if (no) held.push(no);
  }
  let anchor;
  let end;
  if (range) {
    anchor = mark && mark.side === side && mark.no === range.last ? range.last : range.first;
    end = anchor === range.first ? range.last : range.first;
  } else {
    anchor = end = mark.no;
  }
  const i = held.indexOf(end);
  if (i < 0 || i + dir < 0 || i + dir >= held.length) return null;
  const next = held[i + dir];
  return { side, first: Math.min(anchor, next), last: Math.max(anchor, next), end: next };
}


// bandCls is the band class of a rendered diff row whose data row is (or is
// not) in a band on side: a one-side row of the unified layout (only = the
// side it shows) wears it only when it shows the band's side — a deleted row
// inside a new-side range is not its line. "" = no band. Pure.
function bandCls(inBand, side, only) {
  return inBand && (!only || only === side) ? (side === "old" ? "rng-l" : "rng-r") : "";
}


// sightScroll is how far to scroll a pane so a row (top..bottom) shows in
// the part of it nothing covers (from..to: below the sticky headers, above
// the bottom bars): negative = up, 0 = it already shows. A row taller than
// the gap shows its top. Pure.
function sightScroll(top, bottom, from, to) {
  if (top < from) return top - from;
  if (bottom > to) return Math.min(bottom - to, top - from);
  return 0;
}


// noteBars is the lines that carry a note's bar, per side: every line of a
// note that covers MORE than one. Pure.
function noteBars(notes) {
  const out = { old: new Set(), new: new Set() };
  for (const n of notes || []) {
    const r = n.range;
    if (n.file_level || !r || !(r[1] > r[0]) || !out[n.side]) continue;
    for (let no = r[0]; no <= r[1]; no++) out[n.side].add(no);
  }
  return out;
}


// diffLinkCtx is the context "copy gg link to this line" builds from for a
// diff row: the row's own slot in a stack, else the single-file view's — its
// note context when it has one, the link-only one otherwise.
function diffLinkCtx(row) {
  if (state.stack) {
    const sec = row && row.closest(".stk-file");
    const s = sec ? state.stack.slots[Number(sec.dataset.k)] : null;
    return s ? s.ctx || rowLinkCtx(s.f) : null;
  }
  if (state.diffCtx) return state.diffCtx;
  const l = state.diffLinkCtx;
  return l && l.gen === state.detailGen ? l : null;
}


// rowNoteCtx is the note context of a file-list row in the CURRENT mode — the
// one door a stack's slot uses, mirroring openFile's own dispatch. null means
// "not note-addressable", which is exactly where the single-file view leaves
// notes inert too: a two-revision compare, a frozen entry compare, a link row
// that names its own right side, and every symmetric row.
function rowNoteCtx(f) {
  if (state.filesMode === "status") return statusDiffCtx(f);
  if (reviewActive()) return commitDiffCtx(f); // before the compare arms: a range review IS a compare
  if (state.filesMode === "compare" && state.compare && state.compare.links) {
    if (symActive()) return null;
    // A pair's row is note-addressable when its new side IS the file at b.
    const pair = !f.right_spec ? pairCtx() : null;
    return pair
      ? { path: f.path, rev: pair.b, state: "commit", notes: true, compare: true, preview: pairNoteCtx(pair) }
      : null;
  }
  if (state.filesMode === "compare" && state.compare && state.compare.frozen) return null;
  if (state.filesMode === "entry") return null;
  return commitDiffCtx(f);
}


async function openStatusDiff(i) {
  clearDiffHunks();
  const f = state.statusEntries[i];
  state.diffCtx = statusDiffCtx(f);
  state.diffRow = state.diffRange = null;
  state.notes = [];
  setDiffTitle(f.path);
  if (f.section === "conflicts") return openConflictPicker(f);
  abortDiffTok();
  diffBodyEl().innerHTML = `<div class="notice">loading…</div>`;
  updateDiffNav();
  try {
    const gen = state.detailGen; // a newer open, esc or a stack (S) supersedes this one
    const [d] = await Promise.all([getDiff(fileDiffURL(f), { deferTok: true }), fetchNotes(false)]);
    if (gen !== state.detailGen) return;
    // server tags eligible unstaged diffs with hunk ordinals — arm inline
    // staging BEFORE the render so the rows pick up their hk classes
    if (d.hunks && hunkEligible(f)) diffHunks = hunkState(f.path, d.hunks);
    renderDiff(d);
    jumpToFirstChange();
    focusDiff();
  } catch (e) {
    if (state.stack) return; // superseded by a stack: its error is not this pane's
    diffBodyEl().innerHTML = `<div class="notice">error: ${esc(e.message || e)}</div>`;
    updateDiffNav();
  }
}


// exitStatusToList tears the status screen down to the full-width list —
// used when the working tree goes clean (all staged changes committed, or
// the last change unstaged away).
// toggleMark flips a status file's batch mark. Conflict rows are never
// markable: the batch rows stage/discard, and both are wrong answers to a
// conflict (mark-resolved stays a deliberate per-file act).
function toggleMark(path) {
  const f = state.statusEntries.find((x) => x.path === path);
  if (!f || f.section === "conflicts") return;
  if (state.marked.has(path)) state.marked.delete(path);
  else state.marked.add(path);
  renderFiles();
}

// markClick is one left click on status row i, as any file list has it. Plain:
// that row alone. Ctrl: the row joins or leaves the selection; the cursor's row
// counts as selected until then. Shift: the run from the anchor to the row, in
// place of the selection (with ctrl: added to it), so a second shift+click can
// shrink it. Pure: s is { marked, cursor, anchor, off }.
function markClick(s, entries, i, mods, shown) {
  const f = entries[i];
  if (!mods.ctrl && !mods.shift) {
    s.marked.clear();
    s.cursor = i;
    s.anchor = s.off = null;
    return;
  }
  if (mods.shift) {
    let from = s.cursor;
    if (s.anchor && s.anchor.at === s.cursor) {
      const a = entries.findIndex((x) => x.path === s.anchor.path && x.section === s.anchor.section);
      if (a >= 0) from = a;
    }
    if (!entries[from] || !shown(entries[from])) from = i;
    if (!mods.ctrl) s.marked.clear();
    for (const p of statusRun(entries, from, i, shown)) s.marked.add(p);
    s.anchor = { path: entries[from].path, section: entries[from].section, at: i };
    s.cursor = i;
    s.off = null;
    return;
  }
  if (f.section === "conflicts") return; // never markable (toggleMark)
  const cur = entries[s.cursor];
  if (!s.marked.size && s.off !== s.cursor && cur && cur.section !== "conflicts" && shown(cur)) s.marked.add(cur.path);
  if (s.marked.has(f.path)) s.marked.delete(f.path);
  else s.marked.add(f.path);
  s.cursor = i;
  s.anchor = null;
  s.off = s.marked.size ? null : i;
}

// applyMarkClick runs markClick on the page's state.
function applyMarkClick(i, mods) {
  const s = { marked: state.marked, cursor: state.fileCursor, anchor: state.markAnchor, off: state.markOff };
  markClick(s, state.statusEntries, i, mods, fileShown);
  state.fileCursor = s.cursor;
  state.markAnchor = s.anchor;
  state.markOff = s.off;
}

// clearFileMarks drops the selection (esc, a click on no file, the TUI's esc);
// false when there was none.
function clearFileMarks() {
  if (state.filesMode !== "status" || !state.marked.size) return false;
  state.marked.clear();
  state.markAnchor = null;
  renderFiles();
  return true;
}

// statusRun is the paths a shift+click marks: the rows between a and b, either
// direction and across sections, without what shown hides or a conflict row
// (toggleMark's rule).
function statusRun(entries, a, b, shown) {
  const lo = Math.max(0, Math.min(a, b));
  const hi = Math.min(entries.length - 1, Math.max(a, b));
  const out = [];
  for (let k = lo; k <= hi; k++) {
    if (entries[k].section !== "conflicts" && shown(entries[k])) out.push(entries[k].path);
  }
  return out;
}

function exitStatusToList() {
  state.marked.clear();
  state.filesMode = "commit";
  state.pane = "commits";
  state.cursor = 0;
  $("files-list").innerHTML = "";
  $("files-actions").classList.add("hidden");
  $("commit-box").classList.add("hidden");
  $("conflict-note").classList.add("hidden");
  $("files-title").textContent = "";
  $("files-marks").textContent = "";
  setDiffTitle("");
  abortDiffTok();
  diffBodyEl().innerHTML = "";
  state.lastDiff = null; // a resize must not resurrect the cleared diff
  state.diffCtx = null;
  setLayout("list");
  focusPane();
}


async function stage(body) {
  try {
    applyStatus(await postJSON("/api/stage", body));
  } catch (e) {
    $("files-title").textContent = "error: " + (e.message || e);
    return;
  }
  if (!state.wt) {
    exitStatusToList();
    return;
  }
  state.fileCursor = Math.min(state.fileCursor, state.statusEntries.length - 1);
  renderFiles();
  renderCommits(); // badge counts changed
}


// renderCell escapes one cell's text and wraps (a) word-diff spans in
// <mark class="l|r"> and (b) syntax runs in <span class="tk-…">. Both are
// rune ranges over the raw line; a mark wins over a syntax class inside it so
// the emphasis stays legible, matching the TUI.
// renderCell paints one line: intraline change spans (mark), syntax token
// runs (tk-* spans) and in-view search hits — three masks over the line's
// RUNES (every offset the server or the search engine hands over is a rune
// offset), merged into the fewest elements. A search hit rides as a class on
// whatever element the segment already gets (a mark, a token span, else a
// bare span) plus its hit index, so the current one can be found and moved
// without a re-render; hits are painted HERE, from the host's search state,
// never added to the DOM afterwards — every re-render (a resize, the f
// toggle, a notes refresh) would drop a post-hoc class.
function renderCell(text, spans, toks, side, hits) {
  if ((!spans || !spans.length) && (!toks || !toks.length) && (!hits || !hits.length)) return esc(text);
  const rs = runes(text);
  const emph = new Array(rs.length).fill(false);
  for (const [a, b] of spans || []) for (let i = a; i < b && i < rs.length; i++) emph[i] = true;
  const cls = new Array(rs.length).fill("");
  // The class suffix goes straight into a class attribute, so only the shape
  // syntax.Class.String() produces is accepted; anything else stays plain.
  // Filtering here (not at emit time) lets a rejected run merge with the
  // neighbouring plain text instead of splitting it.
  for (const [a, b, c] of toks || []) {
    if (!/^[a-z]{2,3}$/.test(c)) continue;
    for (let i = a; i < b && i < rs.length; i++) cls[i] = c;
  }
  // hit[i] = 1 + the hit's index (0 = no hit), cur[i] whether it is the
  // current one; hits never overlap (the engine advances past each match).
  const hit = new Array(rs.length).fill(0);
  const cur = new Array(rs.length).fill(false);
  for (const h of hits || []) {
    for (let i = h.start; i < h.end && i < rs.length; i++) {
      hit[i] = h.idx + 1;
      cur[i] = !!h.cur;
    }
  }
  let out = "";
  for (let i = 0; i < rs.length; ) {
    let j = i + 1;
    while (j < rs.length && emph[j] === emph[i] && cls[j] === cls[i] && hit[j] === hit[i]) j++;
    const seg = esc(rs.slice(i, j).join(""));
    const hc = hit[i] ? (cur[i] ? "hit cur" : "hit") : "";
    const hd = hit[i] ? ` data-h="${hit[i] - 1}"` : "";
    if (emph[i]) out += `<mark class="${side}${hc ? " " + hc : ""}"${hd}>${seg}</mark>`;
    else if (cls[i]) out += `<span class="tk-${cls[i]}${hc ? " " + hc : ""}"${hd}>${seg}</span>`;
    else if (hc) out += `<span class="${hc}"${hd}>${seg}</span>`;
    else out += seg;
    i = j;
  }
  return out;
}


// hunkCls/hunkAttr decorate a diff row that belongs to a stageable hunk:
// the data-hunk tag drives click-to-select, the classes the highlight (a
// resize re-render keeps the current picks).
function hunkCls(r, kctx) {
  if (r.hunk == null || r.hr == null || !kctx) return "";
  // hk-top / hk-bot mark the first and last row of one hunk's run: the frame a
  // "Stage hunk" acts on. hk-sel is the reader's selection, and it is the
  // whole row — a modified row is one change, whichever cell was clicked.
  let cls = " hk";
  if (kctx.sel && kctx.sel.has(r.hunk + ":" + r.hr)) cls += " hk-sel";
  if (kctx.first === r.hunk) cls += " hk-top";
  if (kctx.last === r.hunk) cls += " hk-bot";
  return cls;
}


// hunkRunEdges finds, for the rows ACTUALLY PAINTED, which one opens and which
// one closes each hunk's run. A hunk's rows are contiguous, so that is one
// pass; it runs over the painted list (not the raw diff) because the
// changes-only fold can hide a hunk's real first row, and the border has to
// sit where the block is SEEN to begin. Pure — the guard imports it.
function hunkRunEdges(items) {
  const first = new Map();
  const last = new Map();
  let run = null; // the hunk ordinal of the run being walked
  let opener = null;
  let closer = null;
  for (const r of items) {
    const h = r && r.hunk != null ? r.hunk : null;
    if (h !== run) {
      if (closer && run !== null) last.set(closer, run);
      if (h !== null) first.set(r, h);
      opener = h !== null ? r : null;
      run = h;
    }
    closer = h !== null ? r : null;
    void opener;
  }
  if (closer && run !== null) last.set(closer, run);
  return { first, last };
}


function hunkAttr(r, kctx) {
  if (r.hunk == null || r.hr == null || !kctx) return "";
  // The row names its hunk and its ordinal inside it: exactly what a
  // selection sends to /api/stage-hunks.
  return ` data-hunk="${r.hunk}" data-hr="${r.hr}"`;
}


// --- side copy (pure; guarded against Go) ---
// sideCopyText is what a drag over a diff copies: the lines of ONE version,
// the side the drag started on ("l" old, "r" new) — the web twin of the TUI's
// side-locked selection. `cells` are the selected td.side cells in document
// order, { side: "l"|"r"|"", kind: the row class, text: clipped to the
// selection }. A cell of the other side drops out, and so does the empty
// half of a row with no line on this side; a cell with no side (a unified
// context row) belongs to both versions.
function sideCopyText(cells, side) {
  const out = [];
  for (const c of cells) {
    if (c.side && c.side !== side) continue;
    if (side === "l" && c.kind === "add") continue;
    if (side === "r" && c.kind === "del") continue;
    out.push(c.text);
  }
  return out.join("\n");
}


// --- diff collapse (pure; guarded against Go) ---
// The "changed lines only" view — the TUI's f toggle. DIFF_CONTEXT is the
// TUI's diffContext: the equal rows kept on each side of a change.
const DIFF_CONTEXT = 3;

// collapseDiffRows folds an aligned row list the way textdiff.Collapse does:
// every non-"same" row plus DIFF_CONTEXT equal rows on each side is kept, and
// each remaining run of equal rows becomes ONE item {fold: n, start: i} — n
// rows hidden, i the index of the first. A fold whose start is in `open` is
// emitted expanded (its rows kept), so a reader can unfold one run without
// leaving the mode. keep(row, i) forces a row visible regardless — a row that
// carries a review note or an attention band must never vanish under a fold.
// No change rows at all → null (the caller shows a notice: a mode-only or
// whitespace-only change has nothing to fold around).
function collapseDiffRows(rows, open, keep) {
  const n = rows.length;
  const mark = new Array(n).fill(false);
  let any = false;
  for (let i = 0; i < n; i++) {
    if (rows[i].kind === "same") continue;
    any = true;
    const hi = Math.min(n - 1, i + DIFF_CONTEXT);
    for (let j = Math.max(0, i - DIFF_CONTEXT); j <= hi; j++) mark[j] = true;
  }
  if (!any) return null;
  const shown = (i) => mark[i] || (keep ? keep(rows[i], i) : false);
  const out = [];
  for (let i = 0; i < n; ) {
    if (shown(i)) {
      out.push(rows[i]);
      i++;
      continue;
    }
    const start = i;
    while (i < n && !shown(i)) i++;
    if (open && open.has(start)) for (let j = start; j < i; j++) out.push(rows[j]);
    else out.push({ fold: i - start, start });
  }
  return out;
}
// --- end diff collapse ---


// foldRowHTML is the separator standing in for a folded run: a full-width
// row (cols = the layout's column count) that reads "N unchanged lines" and
// unfolds on click (data-fold = the run's start index, the key `open` uses).
// It carries the `same` class so diffChangeBlocks never counts it as a change
// start, and no data-no / data-hunk, so the note and hunk click paths ignore
// it.
function foldRowHTML(it, cols) {
  return (
    `<tr class="same fold" data-fold="${it.start}" data-fold-n="${it.fold}" title="click to show these lines">` +
    `<td colspan="${cols}">⋯ ${it.fold} unchanged line${it.fold === 1 ? "" : "s"}</td></tr>`
  );
}


// diffHTML builds the diff table for a /api/diff response — shared by the
// main diff pane and the history overlay. paneWidth picks side-by-side vs
// unified exactly as before. Hunk classes no-op when diffHunks is null, so
// non-staging consumers get a plain read-only table.
//
// notesOn arms the review-note decoration: the per-row data-side/data-no
// anchor, the clicked row's `cur` class, and the ◆ rows themselves. It is OFF
// by default so the file-history overlay — a different file at a different
// revision — stays a plain table rather than borrowing the open diff's notes.
// nctx is WHOSE notes these rows carry: {ctx, notes, row}. It is passed
// explicitly, never read from a module-level "current slot", because a stack
// paints one slot while another slot's notes are still in flight — a shared
// variable would race. Omitted, it is the single-file view's own globals.
// hctx is WHOSE search these rows carry, and it is what makes a STACK one
// document: {search, base, lines}. `base` offsets this slot's row indexes into
// the stack-wide key space (every file has a row 12), `lines` is a sink the
// render hands its searchable lines to — the very rows it just painted, fold
// set and all — and the presence of hctx says "do NOT re-find here": the stack
// re-finds ONCE over every slot, and a per-slot re-find would leave the hit
// list holding only the last slot's hits. Omitted, the single-file view keeps
// its own rule: the render is what re-finds.
function diffTable(d, paneWidth, notesOn = false, open = state.diffFolds, nctx = null, hctx = null, kctx = null) {
  // kctx is WHOSE hunk picks this table paints: {picks} for the file it
  // belongs to, null where staging does not apply. Explicit like nctx/hctx —
  // a stack paints one file's table while another file's picks are live.
  const hkAttr = (r) => hunkAttr(r, kctx);
  const nc = nctx || globalNoteCtx();
  const hbase = hctx ? hctx.base : 0;
  const hlines = (ls) => { if (hctx && hctx.lines) hctx.lines(ls); };
  // An image pair: the single-file diff (the one renderDiff owns — w, tab
  // and the chips act on it) in the chosen layout; anywhere else (a stack
  // section, the history overlay) small and side by side, no controls.
  // Without its url it stays a notice.
  if (d.binary && hasImages(d) && d.url)
    return (hlines([]), { html: hctx || d !== state.lastDiff ? stackImageHTML(d) : imagePairHTML(d, state.diffImgLayout, state.diffImgOld) });
  if (d.binary) return (hlines([]), { html: `<div class="notice">binary file</div>` });
  if (d.too_large) return (hlines([]), { html: `<div class="notice">diff too large</div>` });
  const rows = d.rows || [];
  // anchor/cur/after are no-ops when notesOn is false, so the two layouts
  // below read the same either way.
  const anchor = (side, no) => (notesOn && no ? ` data-side="${side}" data-no="${no}"` : "");
  // The narrow layout's context row anchors on its new side, so its OLD line
  // rides beside it (data-ono) for a link to the old side to find. Not
  // data-lno: that attribute is what says "split layout" to the click code.
  const oldNo = (r) => (notesOn && r.left_no ? ` data-ono="${r.left_no}"` : "");
  const curCls = (side, no) =>
    notesOn && no && nc.row && nc.row.side === side && nc.row.no === no ? " cur" : "";
  // A split row is "cur" when the mark sits on EITHER of its sides.
  const curClsBoth = (r) => curCls("new", r.right_no) || curCls("old", r.left_no);
  // attnCls: the row class a `gg session highlight` paints. A CLASS on the tr,
  // not an inline background: tr.add/tr.del paint their own cells, so the CSS
  // paints the band as a per-cell `background` rule of HIGHER specificity
  // (`table.diff tr.attn-<tone> td.side`) that replaces the add/del tint on
  // marked rows. It is derived HERE, inside diffHTML, never toggled after the
  // render: renderDiff re-runs from state.lastDiff on a window resize and on
  // every notes refresh, so a class added post-hoc the way markDiffRow adds
  // `cur` would silently vanish.
  // The lookup is done ONCE, not per row: the key is fixed for the whole
  // table. Like curCls it is gated on notesOn, so the file-history overlay —
  // a different file at a different revision, rendered through this same
  // function — never borrows the open diff's bands.
  const attnMarks = (notesOn && state.attention.size && nc.ctx && state.attention.get(attnKey(nc.ctx))) || null;
  const attnCls = (side, no) => {
    if (!no || !attnMarks) return "";
    for (const m of attnMarks) {
      if (m.side === side && no >= m.start && no <= m.end) return " attn-" + m.tone;
    }
    return "";
  };
  const attnClsBoth = (r) => attnCls("new", r.right_no) || attnCls("old", r.left_no);
  // The marked range (a band on its side) and the bar beside the lines of a
  // note that covers several. In the render for the reason above: the table
  // is rebuilt on every notes refresh. `only` names the one side a unified
  // layout's del/add row shows.
  const rng = notesOn ? nc.range || null : null;
  const rngRows = rng ? new Set(rangeRows(rows, rng.side, rng.first, rng.last).idx.map((i) => rows[i])) : null;
  const bars = notesOn && notesArmed(nc.ctx) ? noteBars(nc.notes.filter(noteShown)) : null;
  const markCls = (r, only) => {
    const b = rng ? bandCls(rngRows.has(r), rng.side, only) : "";
    let c = b ? " " + b : "";
    if (bars && only !== "new" && r.left_no && bars.old.has(r.left_no)) c += " nbar-l";
    if (bars && only !== "old" && r.right_no && bars.new.has(r.right_no)) c += " nbar-r";
    return c;
  };
  const after = (cols, ...pairs) => {
    if (!notesOn) return "";
    let out = "";
    for (const [side, no] of pairs) out += noteRowsHTML(side, no, cols, nc);
    return out;
  };
  // An all-new or all-deleted file renders single-column: a side-by-side
  // with one permanently empty side wastes half the pane and forces harsh
  // wrapping on the populated half.
  const pureAdd = rows.length > 0 && rows.every((r) => !r.left_no);
  const pureDel = rows.length > 0 && rows.every((r) => !r.right_no);
  // "Changed lines only" (the TUI's f): fold the equal runs, keeping every
  // row a note or an attention band sits on — folded away, a ◆ row would
  // vanish and }/{ could not reach it. Layout is decided on the FULL rows
  // above (a fold row has no line numbers to vote with).
  let items = rows;
  if (state.diffPartial) {
    const noted = (side, no) => !!no && nc.notes.some((n) => n.side === side && n.line === no);
    // …nor the marked row: L and shift+↓/↑ read it.
    const marked = (r) => !!nc.row && (nc.row.side === "old" ? r.left_no : r.right_no) === nc.row.no;
    const pinned = (r) => noted("new", r.right_no) || noted("old", r.left_no) || !!attnClsBoth(r) || !!(rngRows && rngRows.has(r)) || marked(r);
    items = collapseDiffRows(rows, open, notesOn ? pinned : null);
    if (items === null) {
      const lead = notesOn ? fileNoteRowsHTML(1, nc) : "";
      hlines([]);
      return {
        html:
          (lead ? `<table class="diff">${lead}</table>` : "") +
          `<div class="notice">no changed lines — a mode or whitespace-only change; ` +
          `<b>f</b> shows the full file</div>`,
      };
    }
  }
  // The table is `table-layout: fixed`, which sizes its columns from the
  // FIRST row's cells — and in the changes-only view that row is often a
  // colspan fold, which would hand every column an equal share and balloon
  // the line-number gutter to a quarter of the pane. A colgroup fixes the
  // gutter widths up front, whatever row comes first.
  // Every rendered row carries its index into d.rows (data-i): the in-view
  // search addresses hits by that index, and a ]/[ step finds the row by it.
  const rowIndex = new Map(rows.map((r, i) => [r, i]));
  const ri = (r) => rowIndex.get(r);
  // The in-view search runs over the VISIBLE rows (folded runs are not
  // searched — it is an in-view search, as in the TUI), so it is re-found
  // here, where the fold set is known, on every render. Gated on notesOn
  // like curCls: the file-history overlay renders through this same function
  // and must never paint the diff pane's hits.
  // Stacked (hctx), the rows are handed to the stack instead and the hits are
  // painted from the search it has already run over every slot; the notesOn
  // gate does not apply there, since a stack searches files whose notes are
  // not addressable too.
  const hs = hctx ? (hctx.search.query ? hctx.search : null) : notesOn && diffSearch.query ? diffSearch : null;
  const slines = diffSearchLines(items, ri);
  if (!hctx && notesOn) diffLinesNow = slines; // the pane's own diff: what a typed key re-finds over
  if (hctx) hlines(slines);
  else if (hs) hs.refind(slines);
  // Which row opens and which closes each hunk's run, over the rows actually
  // painted: the block's border goes there (hunkCls).
  const hkAt = kctx ? hunkRunEdges(items) : null;
  const hkCls = (r) =>
    hunkCls(r, kctx && { sel: kctx.sel, first: hkAt.first.get(r), last: hkAt.last.get(r) });
  const hitsL = (r) => (hs ? hs.hitsOn(hbase + ri(r), r.kind === "same" ? 1 : 0) : null);
  const hitsR = (r) => (hs ? hs.hitsOn(hbase + ri(r), 1) : null);
  const cols = pureAdd || pureDel ? 2 : paneWidth < 950 ? 3 : 4;
  const colgroup =
    cols === 2 ? `<col class="no"><col>` : cols === 3 ? `<col class="no"><col class="no"><col>` : `<col class="no"><col><col class="no"><col>`;
  // data-cols / data-band tell paintBandInPlace how this table was drawn: the
  // layout (3 = unified) and whether it wears a band at all (notesOn).
  let head = `<table class="diff" data-cols="${cols}"${notesOn ? " data-band" : ""}><colgroup>${colgroup}</colgroup>`;
  const tableOpen = head; // a chunk table's own opening: the same columns, no file-level notes
  if (notesOn) head += fileNoteRowsHTML(cols, nc);
  // one(r) is one painted item's HTML (its note rows included): the chunked
  // painter asks for them a range at a time, so nothing is built before it
  // is painted. cell(i, side) re-renders d.rows[i]'s text on one side ("l" /
  // "r", the td's class; a unified context row is "r") — colours arriving
  // late patch the painted cells with it.
  let one;
  if (pureAdd || pureDel) {
    const side = pureAdd ? "r" : "l";
    const nside = pureAdd ? "new" : "old";
    one = (r) => {
      if (r.fold) return foldRowHTML(r, 2);
      const no = pureAdd ? r.right_no : r.left_no;
      const text = pureAdd ? r.right : r.left;
      const spans = pureAdd ? r.right_spans : r.left_spans;
      const toks = pureAdd ? r.right_tok : r.left_tok;
      const hits = pureAdd ? hitsR(r) : hitsL(r);
      return (
        `<tr class="${r.kind}${hkCls(r)}${curCls(nside, no)}${attnCls(nside, no)}${markCls(r)}"${hkAttr(r)}${anchor(nside, no)} data-i="${ri(r)}">` +
        `<td class="no ${side}">${no || ""}</td>` +
        `<td class="side ${side}"><span class="pan">${renderCell(text, spans, toks, side, hits)}</span></td></tr>` +
        after(2, [nside, no])
      );
    };
  } else if (paneWidth < 950) {
    // Unified: below ~950px each side-by-side half is too narrow to read
    // (heavy wrapping, context text duplicated on both sides). One
    // full-width column; a changed pair becomes a del row then an add row,
    // keeping the intraline marks of each side.
    one = (r) => {
      if (r.fold) return foldRowHTML(r, 3);
      if (r.kind === "same")
        return (
          `<tr class="same${curClsBoth(r)}${attnClsBoth(r)}${markCls(r)}"${anchor("new", r.right_no)}${oldNo(r)} data-i="${ri(r)}">` +
          `<td class="no l">${r.left_no || ""}</td>` +
          `<td class="no r">${r.right_no || ""}</td>` +
          `<td class="side"><span class="pan">${renderCell(r.right, null, r.right_tok, "r", hitsR(r))}</span></td></tr>` +
          after(3, ["new", r.right_no], ["old", r.left_no])
        );
      let s = "";
      if (r.kind !== "add")
        s +=
          `<tr class="del${hkCls(r)}${curCls("old", r.left_no)}${attnCls("old", r.left_no)}${markCls(r, "old")}"${hkAttr(r)}${anchor("old", r.left_no)} data-i="${ri(r)}">` +
          `<td class="no l">${r.left_no || ""}</td><td class="no r"></td>` +
          `<td class="side l"><span class="pan">${renderCell(r.left, r.left_spans, r.left_tok, "l", hitsL(r))}</span></td></tr>` +
          after(3, ["old", r.left_no]);
      if (r.kind !== "del")
        s +=
          `<tr class="add${hkCls(r)}${curCls("new", r.right_no)}${attnCls("new", r.right_no)}${markCls(r, "new")}"${hkAttr(r)}${anchor("new", r.right_no)} data-i="${ri(r)}">` +
          `<td class="no l"></td><td class="no r">${r.right_no || ""}</td>` +
          `<td class="side r"><span class="pan">${renderCell(r.right, r.right_spans, r.right_tok, "r", hitsR(r))}</span></td></tr>` +
          after(3, ["new", r.right_no]);
      return s;
    };
  } else {
    one = (r) => {
      if (r.fold) return foldRowHTML(r, 4);
      // A side-by-side row anchors on its NEW side when it has one, else on
      // the old side: every row must carry a usable (side, line) pair, or a
      // pure-deletion row would answer `c` with line 0.
      const aside = r.right_no ? "new" : "old";
      const ano = r.right_no || r.left_no;
      // Both sides' numbers ride on the row (data-lno / data-rno) so a click
      // in the LEFT pane can anchor a note on the old side of a row whose
      // default anchor is the new side.
      const both = notesOn ? ` data-lno="${r.left_no || 0}" data-rno="${r.right_no || 0}"` : "";
      return (
        `<tr class="${r.kind}${hkCls(r)}${curClsBoth(r)}${attnClsBoth(r)}${markCls(r)}"${hkAttr(r)}${anchor(aside, ano)}${both} data-i="${ri(r)}">` +
        `<td class="no l">${r.left_no || ""}</td>` +
        `<td class="side l"><span class="pan">${renderCell(r.left, r.left_spans, r.left_tok, "l", hitsL(r))}</span></td>` +
        `<td class="no r">${r.right_no || ""}</td>` +
        `<td class="side r"><span class="pan">${renderCell(r.right, r.right_spans, r.right_tok, "r", hitsR(r))}</span></td></tr>` +
        after(4, ["new", r.right_no], ["old", r.left_no])
      );
    };
  }
  const cell = (i, side) => {
    const r = rows[i];
    if (!r) return null;
    return side === "l" ? renderCell(r.left, r.left_spans, r.left_tok, "l", hitsL(r)) : renderCell(r.right, r.right_spans, r.right_tok, "r", hitsR(r));
  };
  let tail = "</table>";
  if (d.truncated) tail += `<div class="notice">alignment truncated (size guard)</div>`;
  return { head, open: tableOpen, n: items.length, row: (k) => one(items[k]), cell, tail };
}

// diffHTML is the whole table as one string (the stack's sections, and any
// host that is not painted in chunks).
function diffHTML(d, paneWidth, notesOn = false, open = state.diffFolds, nctx = null, hctx = null, kctx = null) {
  const t = diffTable(d, paneWidth, notesOn, open, nctx, hctx, kctx);
  if (t.html !== undefined) return t.html;
  let html = t.head;
  for (let k = 0; k < t.n; k++) html += t.row(k);
  return html + t.tail;
}

// diffBodyEl is the diff pane's body as an ELEMENT — for writing it, sizing
// it, listening on it — never for reading its rows: a big diff paints in
// chunks (diffpaint.js), so its rows may not all be there yet.
function diffBodyEl() {
  return $("diff-body"); // the accessor
}

// diffBody is the body for READING ITS ROWS: it finishes a chunked paint
// first, so a search, a change step or a landing sees every row.
function diffBody() {
  const el = diffBodyEl();
  finishPaint(el);
  // a stack paints each file's body on its own: a reader of the pane reads them all
  if (state.stack) for (const b of el.querySelectorAll(".stk-body")) finishPaint(b);
  return el;
}

// shownTable is the diffTable on #diff-body (late colours patch its cells);
// tokAbort cancels the colour fetch of a diff that is no longer shown.
let shownTable = null;
let tokAbort = null;

// abortDiffTok cancels the colour fetch of the diff on screen: whatever
// replaces that diff calls it, or the server lexes a big file for nobody.
function abortDiffTok() {
  if (tokAbort) tokAbort.abort();
  tokAbort = null;
  tokFor = null;
}

// tokFor is the diff whose colours were asked for: a refresh of the same
// file (a new answer, set as lastDiff before it renders) still asks for its own.
let tokFor = null;

function renderDiff(d) {
  // Once this paint is done, say so: a view above the pane that shows the
  // same file — the rendered markdown view (mddiff.js) — follows it.
  queueMicrotask(() => document.dispatchEvent(new Event("gg:diffpaint")));
  // A single diff never paints over a stack: the stack owns #diff-body.
  if (state.stack) return;
  // A NEW diff starts with every run folded; a re-render of the same one (a
  // resize, a notes refresh, the f toggle) keeps the folds the reader opened.
  // A new diff is also a new search: the query does not follow a file step.
  if (d !== state.lastDiff) {
    state.diffRange = null; // the marked range was of the previous diff's lines
    state.diffFolds = new Set();
    state.diffImgOld = false; // a new image pair opens on its new side
    diffSearchBar.reset(); // no re-render: this render is the new file's
  }
  const same = d === state.lastDiff;
  state.lastDiff = d; // re-rendered on window resize (layout is width-dependent)
  state.diffBlockIdx = -1;
  diffLinesNow = []; // a binary / too-large diff searches nothing (diffTable returns before its lines)
  // Painted in chunks: the screen's rows now (or, re-rendering the same
  // diff, down to where the reader is scrolled), the rest while idle.
  // The pane's gutters fit this diff's widest line number — its bars' too.
  setNoDigits($("diff-pane"), rowsDigits(d.rows, "left_no", "right_no"));
  const t = diffTable(d, $("diff-pane").clientWidth, true, state.diffFolds, null, null, diffHunks ? { sel: diffHunks.sel } : null);
  shownTable = t;
  paintTable(diffBodyEl(), t, { scroller: $("diff-pane"), keep: same });
  mountPanBars(diffBodyEl(), $("diff-hbars"));
  diffSearchBar.paint(); // the render re-found: the count must follow
  updateDiffNav();
  footImageChip();
  // the pan bars measure the widest painted line: measure again when all are
  onPainted(diffBodyEl(), () => {
    if (state.lastDiff === d && !state.stack) mountPanBars(diffBodyEl(), $("diff-hbars"));
  });
  // A big file came plain: its colours follow (fetched once per diff; a
  // re-render of the same diff keeps the fetch in flight).
  if (tokFor !== d) {
    abortDiffTok();
    tokFor = d;
    if (d.tok_pending && d.url) {
      const ac = (tokAbort = new AbortController());
      fetchToks(d, ac.signal)
        .then((idx) => {
          // patch the table shown NOW; a later re-render paints coloured rows itself
          const tbl = shownTable;
          const live = () => state.lastDiff === d && !state.stack && shownTable === tbl;
          if (idx && idx.length && live()) patchCells(diffBodyEl(), $("diff-pane"), tbl, idx, live);
        })
        .catch(() => {}); // aborted, or the colours failed: the diff stays plain
    }
  }
}


// footImageChip: while an image pair is up, the footer's w chip names what
// w does there (the layout); otherwise it names the long-line mode again.
// Called wherever that can change: a diff paint, a layout change, a stack.
function footImageChip() {
  const chip = document.querySelector('#foot button[data-act="textmode"]');
  if (!chip) return;
  if (imagePairUp()) chip.textContent = "w layout";
  else applyTextMode(state.textMode);
}


// imagePairUp: the single-file diff on screen is a two-sided image pair —
// only then do w (layout) and tab / a click (flip) mean anything.
function imagePairUp() {
  return !state.stack && state.layout === "diff" && !conflictPick && hasImagePair(state.lastDiff);
}

// cycleImageLayout is w on an image pair: side by side → stacked → one at a
// time. false when no pair is up (w then keeps its long-line cycle).
function cycleImageLayout() {
  if (!imagePairUp()) return false;
  setImageLayout(nextLayout(state.diffImgLayout));
  return true;
}

function setImageLayout(l) {
  state.diffImgLayout = l;
  renderDiff(state.lastDiff);
}

// flipImage is tab / a click in one at a time: old ↔ new. false elsewhere,
// so tab stays the browser's.
function flipImage() {
  if (!imagePairUp() || state.diffImgLayout !== "single") return false;
  state.diffImgOld = !state.diffImgOld;
  renderDiff(state.lastDiff);
  return true;
}

diffBodyEl().addEventListener("click", (e) => {
  const chip = e.target.closest(".dimg-chips button[data-layout]");
  if (chip && imagePairUp()) return setImageLayout(chip.dataset.layout);
  if (e.target.closest(".dimg-flip .dimg")) flipImage();
});

// An <img> that cannot load (the working copy stopped being an image since
// the diff was read) falls back to the notice the diff had before images.
// error does not bubble: listen in the capture phase, page-wide (the
// history overlay paints pairs too).
document.addEventListener(
  "error",
  (e) => {
    const img = e.target;
    if (!(img instanceof HTMLImageElement) || !img.classList.contains("dimg")) return;
    const side = img.closest(".dimg-side");
    if (side) side.innerHTML = `<div class="notice">binary file</div>`;
  },
  true,
);


registerHelp({
  key: "w · image layout",
  html:
    "on an image pair the diff shows the images: <b>w</b> (or the chips above them) cycles " +
    "<b>side by side</b> → <b>stacked</b> → <b>one at a time</b> — the TUI's ctrl+w; in one at a time " +
    "<b>tab</b> or a click on the image flips old ↔ new. An added or deleted image shows alone, " +
    "unmarked. The stacked view (S) shows each pair small, side by side",
});


// visibleChangeBlock is the ordinal of the change block the reader is looking
// at: the first one inside the pane's viewport, else the nearest one above it
// (the reader scrolled past it and is reading its trailing context), else -1
// (nothing on screen yet, or no change above the fold).
function visibleChangeBlock() {
  const pane = $("diff-pane").getBoundingClientRect();
  // the rows painted so far: a reader can never be scrolled past them
  const blocks = diffChangeBlocks(diffBodyEl());
  let above = -1;
  for (let i = 0; i < blocks.length; i++) {
    const r = blocks[i].getBoundingClientRect();
    if (r.bottom >= pane.top && r.top <= pane.bottom) return i;
    if (r.bottom < pane.top) above = i;
  }
  return above;
}


// rerenderDiffKeepingPlace re-runs renderDiff for the SAME diff and puts the
// reader back where they were. The TUI re-anchors on the change block under
// its cursor; the web has no cursor, so the viewport stands in: the block on
// screen (else the last one above it, else the one the ‹/› stepper named)
// is scrolled back to the same place. The count is the same in both view
// modes — folds only ever replace equal rows — so the ordinal carries across.
// keepScroll: restore the pane's scrollTop instead (an unfold inserts rows at
// the fold's own position, so everything above it stays put — the reader
// must not be thrown to the block they last stepped to).
// A conflict picker owns #diff-body while open: never draw the diff over it.
function rerenderDiffKeepingPlace(keepScroll = false, before = null) {
  if (state.stack) return rerenderStack();
  if (!state.lastDiff || conflictPick) return;
  const pane = $("diff-pane");
  const top = pane.scrollTop;
  const stepped = state.diffBlockIdx;
  // before: the block on screen measured before a layout change (the caller
  // changed the pane's width or the long-line mode since)
  const seen = before !== null ? before : visibleChangeBlock();
  const at = seen >= 0 ? seen : stepped;
  renderDiff(state.lastDiff);
  state.diffBlockIdx = at;
  if (keepScroll) {
    pane.scrollTop = top;
    return;
  }
  const row = at >= 0 ? paintToBlock(at) : null;
  if (row) row.scrollIntoView({ block: "center" });
}

// paintToBlock paints #diff-body only down to change block `at` (diffChangeBlocks'
// ordinal) plus half a screen below it, so scrollIntoView can centre it, and
// returns its first row, or null when the diff has fewer. Each chunk table
// is scanned once, as it lands.
function paintToBlock(at) {
  const host = diffBodyEl();
  const half = $("diff-pane").clientHeight / 2;
  let n = -1;
  let inBlock = false;
  let scanned = 0;
  let hit = null;
  const scan = () => {
    const tables = host.querySelectorAll("table.diff");
    for (; scanned < tables.length && !hit; scanned++) {
      for (const tr of tables[scanned].querySelectorAll("tr:not(.note)")) {
        const change = !tr.classList.contains("same");
        if (change && !inBlock && ++n === at) {
          hit = tr;
          break;
        }
        inBlock = change;
      }
    }
    return !!hit && host.getBoundingClientRect().bottom - hit.getBoundingClientRect().bottom >= half;
  };
  paintUntil(host, scan);
  scan(); // the chunk painted after the last check
  return hit;
}


// diffRowAt is the rendered row of (side, line) under root: the row anchored
// there; for the old side also a split row carrying that left number
// (data-lno — a changed pair anchors on its new side) or a narrow-layout
// context row carrying it (data-ono — it anchors on its new side too).
function diffRowAt(root, side, line) {
  return (
    root.querySelector(`tr[data-side="${side}"][data-no="${line}"]`) ||
    (side === "old" ? root.querySelector(`tr[data-lno="${line}"], tr[data-ono="${line}"]`) : null)
  );
}


// revealDiffRow returns the rendered row for (side, line), unfolding the run
// that hides it first when the changes-only view folded it away — an agent
// steering the page to a line (gg session navigate) must land on it, never
// on a silent miss. null when the diff has no such line at all.
function revealDiffRow(side, line) {
  const find = () => diffRowAt(diffBody(), side, line);
  let tr = find();
  if (tr || !state.diffPartial || !state.lastDiff) return tr;
  const rows = state.lastDiff.rows || [];
  const i = rows.findIndex((r) => (side === "new" ? r.right_no : r.left_no) === line);
  if (i < 0) return null;
  for (const f of diffBody().querySelectorAll("tr.fold[data-fold]")) {
    const start = Number(f.dataset.fold);
    if (i >= start && i < start + Number(f.dataset.foldN)) {
      state.diffFolds.add(start);
      rerenderDiffKeepingPlace(true);
      tr = find();
      break;
    }
  }
  return tr;
}


// applyDiffView sets the diff view mode from a stored preference ("changed"
// = changed lines only, anything else = full file) and paints the toolbar
// button's pressed state. Boot calls it before any diff is open, so nothing
// re-renders here; toggleDiffView is the user-facing flip.
function applyDiffView(mode) {
  state.diffPartial = mode === "changed";
  const btn = $("diff-view");
  btn.classList.toggle("on", state.diffPartial);
  btn.setAttribute("aria-pressed", state.diffPartial ? "true" : "false");
}


// toggleDiffView is the TUI's f: changed lines only ↔ the full file. The
// choice is a per-machine preference (/api/uistate — the random port makes
// localStorage useless), and applies to every diff opened from now on, the
// file-history overlay included.
// keepScroll: an unfold-all flip (the last fold row clicked) redraws the same
// rows and must not throw the reader to the nearest change block.
//
// Flipping ON starts from every run folded, whatever the reader had opened
// before flipping off: the folds are the changes-only VIEW's state, and
// off→on is a fresh entry into it, not a resume.
function toggleDiffView(keepScroll = false) {
  const on = !state.diffPartial;
  applyDiffView(on ? "changed" : "full");
  if (on) state.diffFolds = new Set();
  saveUI({ diff_view: on ? "changed" : "full" });
  if (state.stack) rerenderStack(on); // flipping ON starts every file folded
  else rerenderDiffKeepingPlace(keepScroll);
}


$("diff-view").addEventListener("click", toggleDiffView);


// Long-line display mode — the TUI's ctrl+w (scroll → wrap → cutoff, in that
// order). ONE mode for the diff pane, the history overlay and blame, kept as
// a class on <body> so the three viewers' CSS follows it without a re-render;
// the diff pane alone re-anchors on the change block in view, since a wrap
// ↔ scroll flip changes every row's height. Wrap is the default: the web
// always wrapped, so a stored layout without the field keeps its look.
const TEXT_MODES = ["scroll", "wrap", "cutoff"];

function applyTextMode(mode) {
  if (!TEXT_MODES.includes(mode)) mode = "wrap";
  state.textMode = mode;
  document.body.classList.toggle("lm-scroll", mode === "scroll");
  document.body.classList.toggle("lm-cut", mode === "cutoff");
  const b = $("diff-mode");
  b.textContent = mode;
  b.title = `long lines: ${mode} — w cycles scroll → wrap → cutoff; ← → pan in scroll`;
  const chip = document.querySelector('#foot button[data-act="textmode"]');
  if (chip) chip.textContent = "w " + mode;
}


// cycleTextMode is the user-facing step (key w, the toolbar chip, the footer
// chip). The choice is a per-machine preference (/api/uistate).
function cycleTextMode() {
  // measured before the mode re-wraps the rows (applyFilesHidden's rule)
  const seen = state.layout === "diff" && !state.stack && state.lastDiff ? visibleChangeBlock() : -1;
  const release = dropForLayout();
  applyTextMode(TEXT_MODES[(TEXT_MODES.indexOf(state.textMode) + 1) % TEXT_MODES.length]);
  saveUI({ text_mode: state.textMode });
  if (state.layout === "diff") rerenderDiffKeepingPlace(false, seen);
  else mountPanBars(diffBodyEl(), $("diff-hbars"));
  release();
}


// --- scroll mode: one horizontal scrollbar PER SIDE ---
// The table keeps the pane's width in every mode; in scroll mode each side
// cell hides its overflow and its content (the .pan span) is shifted by the
// host's pan — host._pan.l for the old side, .r for the new — written as an
// inline transform on the cells of the chunks near the screen only
// (syncPanNear); a chunk scrolled in later catches up then (panOnScroll).
// A bar per side, pinned to the pane's bottom edge, drives its side: the
// two halves scroll independently, so a long line on the right never drags
// the left half off screen (one table-wide scroll did exactly that). A
// single-column layout (unified, pure add/delete) shows one bar driving
// both sides. shift+wheel over a side pans that side's bar.
//
// host: the element holding the table (and the variables); bars: the .hbars
// element — a static sibling for the diff pane, appended per render for the
// history overlay. host._pan remembers the offsets across a re-render (a
// notes refresh, a resize) so the reader's place survives.
function mountPanBars(host, bars) {
  const table = host.querySelector("table.diff");
  if (state.textMode !== "scroll" || !table) {
    bars.classList.add("hidden");
    return;
  }
  panHosts.add(host);
  // Every table on the host counts, not the first: a stacked diff mixes
  // two-column tables with one-column ones (a pure add or delete). Any
  // two-column table → a bar per side; a one-column cell then pans with the
  // side it shows (.l = the old side, else the new).
  const twoCol = !!host.querySelector("table.diff colgroup col:nth-child(4)");
  // overflow: how far the widest line a bar drives runs past ITS OWN cell —
  // cells differ in width (a one-column cell is the whole pane, a side is
  // half), so the widest line alone says nothing. 12 = the cell padding.
  const overflow = (sel) => {
    let o = 0;
    for (const p of host.querySelectorAll(sel)) o = Math.max(o, p.offsetWidth - (p.parentElement.clientWidth - 12));
    return o;
  };
  const pan = host._pan || (host._pan = { l: 0, r: 0 });
  bars.classList.remove("hidden");
  bars.dataset.cols = twoCol ? "4" : table.dataset.cols || ""; // the bars span what the table spans (file_width)
  // Each bar is a native scroller (wheel, touch, scrollLeft — what search
  // and restore drive) with its own scrollbar hidden, under a thumb gg paints
  // itself: Firefox (and macOS) draw OVERLAY scrollbars that only show while
  // hovered or scrolling, so a native 14px bar read as "no scrollbar at all".
  const barHTML = (side) => `<div class="hbar-wrap"><div class="hbar" data-side="${side}"><div></div></div><div class="hthumb"></div></div>`;
  bars.innerHTML = twoCol ? barHTML("l") + barHTML("r") : barHTML("lr");
  for (const bar of bars.querySelectorAll(".hbar")) {
    const side = bar.dataset.side;
    const o = side === "l" ? overflow("td.side.l > .pan") : side === "r" ? overflow("td.side:not(.l) > .pan") : overflow("td.side > .pan");
    bar.firstElementChild.style.width = Math.max(o, 0) + bar.clientWidth + "px";
    const paintThumb = mountThumb(bar);
    const apply = () => {
      const x = bar.scrollLeft;
      if (side !== "r") pan.l = x;
      if (side !== "l") pan.r = x;
      schedulePan(host);
      paintThumb(x);
    };
    bar.addEventListener("scroll", apply);
    bar.scrollLeft = side === "r" ? pan.r : pan.l;
    apply();
  }
  if (!host._panWheel) {
    host._panWheel = true;
    host.addEventListener("wheel", (e) => {
      if (state.textMode !== "scroll") return;
      const dx = e.shiftKey && !e.deltaX ? e.deltaY : e.deltaX;
      if (!dx) return;
      const td = e.target.closest && e.target.closest("td.side");
      if (!td) return;
      const want = td.classList.contains("l") ? "l" : "r";
      const bar = bars.querySelector(`.hbar[data-side="${want}"]`) || bars.querySelector(".hbar");
      if (!bar) return;
      bar.scrollLeft += dx;
      e.preventDefault();
    }, { passive: false });
  }
}


// panBarsKey is the TUI's left/right in a diff: in scroll mode ← and → pan
// the side bars under scope a step. The pan lives in the .hbar scrollers
// (the cells hide their overflow), which the browser's own arrow scroll
// never reaches. Each bar stops at its own ends, so ← always gets back to
// the first column. In a stack only the files on screen pan: every pan
// restyles its file's whole table, and panning a whole stack per key press
// made holding ← / → crawl (each file keeps its own offset anyway).
function panBarsKey(scope, e) {
  if (state.textMode !== "scroll" || !scope || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return false;
  if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return false;
  const view = $("diff-pane").getBoundingClientRect();
  const bars = [...scope.querySelectorAll(".hbars:not(.hidden) .hbar")].filter((bar) => {
    const sec = bar.closest(".stk-file");
    if (!sec) return true;
    const r = sec.getBoundingClientRect();
    return r.bottom > view.top && r.top < view.bottom;
  });
  if (!bars.length) return false;
  e.preventDefault();
  for (const bar of bars) bar.scrollLeft += e.key === "ArrowLeft" ? -SCROLL_STEP : SCROLL_STEP;
  return true;
}


// --- the pan written near the screen ---
// A pan step writes an inline transform on the .pan cells of the chunks
// near the screen (a chunk: the first table, or a later chunk's
// .dchunk wrapper), never on the whole diff: styling every cell of a long
// file — an inherited variable restyled every token span, a stylesheet rule
// walked the whole document — cost hundreds of ms per step on a full-file
// stack. Each chunk remembers the pan it was given (_pan); a chunk that
// scrolls near the screen with an older one catches up (panOnScroll). One
// write per host per frame, however many bars scrolled.
const panHosts = new Set();
const panDue = new Set();
let panFrame = 0;

function schedulePan(host) {
  panDue.add(host);
  if (!panFrame) panFrame = requestAnimationFrame(flushPan);
}

function flushPan() {
  panFrame = 0;
  for (const host of panDue) syncPanNear(host);
  panDue.clear();
}

// syncPanNear writes host's pan into its chunks within a screen of the
// viewport whose pan is older: every rect is read first, then the cells
// written, so the reads cost one layout at most.
function syncPanNear(host) {
  const pan = host._pan;
  if (!pan || !host.isConnected) return void panHosts.delete(host);
  const key = pan.l + ":" + pan.r;
  const h = window.innerHeight;
  const due = [];
  for (const c of host.children) {
    // a chunk never written holds no transform: it is at 0:0
    if ((c._pan || "0:0") === key || !(c.matches("table.diff") || c.classList.contains("dchunk"))) continue;
    const r = c.getBoundingClientRect();
    if (r.height && r.bottom > -h && r.top < 2 * h) due.push(c);
  }
  for (const c of due) {
    for (const cell of c.querySelectorAll("td.side > .pan")) {
      const x = cell.parentElement.classList.contains("l") ? pan.l : pan.r;
      cell.style.transform = x ? `translateX(${-x}px)` : "";
    }
    c._pan = key;
  }
}

// panOnScroll: any scroll (the pane, the history overlay, a bar) brings the
// chunks it moved near the screen up to their host's pan, once a frame.
function panOnScroll() {
  if (state.textMode !== "scroll") return;
  for (const host of panHosts) schedulePan(host);
}
document.addEventListener("scroll", panOnScroll, { capture: true, passive: true });
// --- end the pan written near the screen ---


// mountThumb wires the painted thumb beside a bar's native scroller and
// returns its painter: the thumb's size and place mirror the scroller's
// (hidden when nothing overflows); dragging it pans, a click on the track
// pages toward the click.
function mountThumb(bar) {
  const thumb = bar.nextElementSibling;
  const track = bar.parentElement;
  const geom = () => {
    const cw = bar.clientWidth;
    const range = bar.scrollWidth - cw;
    const w = range > 0 ? Math.max(24, (cw * cw) / bar.scrollWidth) : 0;
    return { cw, range, w };
  };
  // The geometry is the bar's, fixed until the bars are mounted again (a
  // re-render, a resize): measured once. Measured per scroll it forced a
  // layout of the whole diff right after each pan step had restyled it —
  // most of what made holding ← / → on a long file stutter.
  let g = null;
  const paint = (x = bar.scrollLeft) => {
    if (!g || !g.cw) g = geom(); // not cached while the bar has no width yet (hidden)
    const { cw, range, w } = g;
    thumb.classList.toggle("none", range <= 1);
    if (range <= 1) return;
    thumb.style.width = w + "px";
    thumb.style.left = (x / range) * (cw - w) + "px";
  };
  thumb.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    e.stopPropagation();
    const { cw, range, w } = geom();
    const x0 = e.clientX;
    const s0 = bar.scrollLeft;
    const k = cw > w ? range / (cw - w) : 0;
    thumb.setPointerCapture(e.pointerId);
    thumb.classList.add("drag");
    const move = (ev) => { bar.scrollLeft = s0 + (ev.clientX - x0) * k; };
    const up = () => {
      thumb.classList.remove("drag");
      thumb.removeEventListener("pointermove", move);
      thumb.removeEventListener("pointerup", up);
      thumb.removeEventListener("pointercancel", up);
    };
    thumb.addEventListener("pointermove", move);
    thumb.addEventListener("pointerup", up);
    thumb.addEventListener("pointercancel", up);
  });
  track.addEventListener("pointerdown", (e) => {
    if (e.target === thumb) return;
    e.preventDefault();
    const left = thumb.getBoundingClientRect().left;
    bar.scrollLeft += (e.clientX < left ? -0.9 : 0.9) * bar.clientWidth;
  });
  return paint;
}


$("diff-mode").addEventListener("click", cycleTextMode);


registerHelp({
  key: "w · long lines",
  html:
    "cycle how lines wider than the pane are shown — <b>scroll</b> (each side gets its own " +
    "scrollbar at the pane's bottom edge and pans on its own; shift+wheel over a side pans it, <b>← →</b> pan both), <b>wrap</b> (the default) or <b>cutoff</b> (one line per row, " +
    "a trailing …) — the TUI's ctrl+w. The toolbar chip beside <b>changes only</b> names the current " +
    "mode and is the same switch; it applies to the diff, the file-history overlay and blame alike, " +
    "and is remembered per machine. It acts where a diff (or the overlay, or blame) shows: with the commit " +
    "or file list focused it only says so — those lists have no long-line mode",
});


// A click on a fold row unfolds that run (and only that run) until the next
// diff opens. The stepper's place survives: an unfold adds equal rows only.
diffBodyEl().addEventListener("click", (e) => {
  const tr = e.target.closest("tr.fold[data-fold]");
  if (!tr || !state.lastDiff) return;
  state.diffFolds.add(Number(tr.dataset.fold));
  rerenderDiffKeepingPlace(true);
  // The last run opened: what is on screen IS the full file, so the chip
  // says so — and the preference follows, exactly as a click on it would.
  if (!diffBody().querySelector("tr.fold")) toggleDiffView(true);
});


registerHelp({
  key: "f · changes only",
  html:
    "toggle the diff between the <b>full file</b> and <b>changed lines only</b> — each change with three " +
    "lines of context, every other run folded to a <i>⋯ N unchanged lines</i> row (click it to unfold " +
    "that run). The <b>changes only</b> button in the diff toolbar is the same switch; the choice is " +
    "remembered per machine and the file-history overlay follows it. Unfolding the last run flips the " +
    "switch off (the whole file is on screen); flipping it on again starts with every run folded. Rows " +
    "carrying a review note or an attention band never fold away",
});


registerHelp({
  key: "z / Z · fold notes",
  html:
    "every review-note box folds to its title line: <b>click the title</b>, or <b>z</b> for the note you " +
    "are on and <b>Z</b> for every thread of the file (again to unfold). The ◆ menu has the same row. A " +
    "pull request's <b>resolved</b> review threads start folded. Review threads from the forge are " +
    "<b>read-only</b> (teal boxes titled <i>review · author · age</i>): they can be folded and their " +
    "place copied as a gg link, never edited, answered or removed — <b>c</b> still adds a note of your " +
    "own beside them, and the agent-notes switch (<b>a</b>) never hides them",
});


// jumpToFirstChange parks a freshly OPENED diff on its first changed line
// rather than at the top of the file — the context above the first hunk can
// run for screens, and scrolling past it was the first thing anyone did.
// state.diffBlockIdx moves with it, so `change ›` continues from there
// instead of walking back over what is already on screen.
//
// Called by the three open paths only, never from renderDiff: that also runs
// on a window resize and on every notes refresh, and jumping there would pull
// the view out from under a reader mid-file. A diff with no changes at all
// (an open with only context, a mode-only change) leaves the view alone.
function jumpToFirstChange() {
  // Rows paint in order, so the first change painted IS the first change:
  // paint only as far as it, not the whole file.
  const body = diffBodyEl();
  // …plus half a screen below it, so scrollIntoView can centre it.
  const half = $("diff-pane").clientHeight / 2;
  paintUntil(body, () => {
    const tr = body.querySelector("table.diff tr:not(.note):not(.same)"); // diffChangeBlocks' test
    return !!tr && body.getBoundingClientRect().bottom - tr.getBoundingClientRect().bottom >= half; // half a screen below it
  });
  const blocks = diffChangeBlocks(body);
  if (!blocks.length) return;
  state.diffBlockIdx = 0;
  blocks[0].scrollIntoView({ block: "center" });
}


// --- review notes -----------------------------------------------------------
// Notes hang off (address, side, line). The browser never names a checkout —
// the server stamps Address.Worktree — so the wire carries only path, rev and
// the state allowlist. There is no line CURSOR here as there is in the TUI: a
// clicked diff row is marked `tr.cur` and `c` anchors on it.

// notesArmed reports whether the open diff is NOTE-ADDRESSABLE: a stored
// address must name the same two texts the table shows. A comparison is not
// (its old side is the compared revision, not bHash^), nor is an entry diff
// against a frozen copy git cannot read; both leave `notes: false` (or no
// diffCtx at all). Rows, keys and ◆ badges all gate on this one predicate.
function notesArmed(ctx = state.diffCtx) {
  return !!ctx && ctx.notes !== false;
}

// noteQuery builds the /api/notes query for the open diff. Working-tree diffs
// carry their section as `state`; a commit diff carries rev + state=commit.
function noteQuery(ctx = state.diffCtx) {
  if (!notesArmed(ctx)) return null;
  const q = new URLSearchParams({ path: ctx.path });
  if (ctx.review) {
    // A review's notes are built from its document against the diff on
    // screen: the server re-makes that diff, so it needs the row's status and
    // old path — never a rev (the review names its own).
    q.set("id", ctx.review);
    if (ctx.status) q.set("status", ctx.status);
    if (ctx.old) q.set("old", ctx.old);
    return q;
  }
  if (ctx.preview && ctx.preview.pr) {
    // A pull request is named by its NUMBER, never by its sides: those are
    // display text (the head may live in a fork). rev and state ride along for
    // the WRITE, exactly as below — `c` on a PR diff adds a LOCAL note on the
    // fetched head.
    q.set("n", String(ctx.preview.pr));
    q.set("rev", ctx.rev);
    q.set("state", "commit");
    return q;
  }
  if (ctx.preview && ctx.preview.pair) {
    // A commit pair has no names: it is read by its two ids. rev and state
    // ride along for the WRITE — a pair note is an ordinary note on b.
    q.set("a", ctx.preview.pair.a);
    q.set("b", ctx.preview.pair.b);
    if (ctx.preview.scope) q.set("scope", ctx.preview.scope);
    q.set("rev", ctx.rev);
    q.set("state", "commit");
    return q;
  }
  if (ctx.preview) {
    // The preview gathers ITS notes along the branch, so the READ is keyed on the
    // PAIR: a note written against an older commit still belongs here. rev and
    // state ride along unchanged because they are what the WRITE needs — a
    // preview note is an ordinary commit note on the source tip, and
    // addNotePrompt builds its post out of this same query.
    q.set("source", ctx.preview.source);
    q.set("target", ctx.preview.target);
    q.set("rev", ctx.rev);
    q.set("state", "commit");
    return q;
  }
  if (ctx.state === "commit") {
    if (!ctx.rev) return null;
    q.set("rev", ctx.rev);
    q.set("state", "commit");
  } else {
    q.set("state", ctx.state || "unstaged");
  }
  return q;
}


// sectionNoteState maps a working-tree section to the stored State — the old-side
// base the note re-anchors against. Getting this wrong points the resolver at
// the wrong blob (an untracked file has no index entry at all).
function sectionNoteState(section) {
  if (section === "staged") return "staged";
  if (section === "untracked") return "untracked";
  return "unstaged";
}


// notesFor READS one context's notes and writes nothing. It is the door a
// stack's slot uses (stackview.js), so a file's notes are fetched the same way
// whether it is read alone or inside a stack. null = this context has none to
// read (not note-addressable).
async function notesFor(ctx) {
  const q = noteQuery(ctx);
  if (!q) return null;
  // A pull request reads its own twin of the preview endpoint: the pair
  // endpoint resolves branch NAMES, and a PR's are display text (a fork's
  // branch, or worse a same-named local one).
  const pv = ctx.preview;
  if (ctx.review) return await getJSON("/api/review/notes?" + q);
  const url = !pv ? "/api/notes?" : pv.pr ? "/api/pr/notes?" : pv.pair ? "/api/pair/notes?" : "/api/preview/notes?";
  // A commit's own diff leaves a range review's notes to the review; a diff
  // opened from View all notes (showRangeNotes) shows them where they are stored.
  if (rangeNotesArmed) {
    // Armed for the NEXT diff (armRangeNotes): its very first read is the
    // scoped one, so no plain answer can land after it and wipe the note.
    rangeNotesArmed = false;
    ctx.scoped = true;
  }
  if (!pv && ctx.scoped) q.set("scoped", "1");
  return await getJSON(url + q);
}


// View all notes lands on a note where it is stored, so the diff it opens
// draws the notes written in a range review too. armRangeNotes says so BEFORE
// that diff opens; showRangeNotes covers a diff already open. Either way the
// flag lives on the diff's context: the next file opened is a plain commit
// diff again.
let rangeNotesArmed = false;

function armRangeNotes(on = true) {
  rangeNotesArmed = on;
}

async function showRangeNotes() {
  rangeNotesArmed = false; // unclaimed: the open never reached a notes read
  if (!state.diffCtx || state.diffCtx.scoped) return;
  state.diffCtx.scoped = true;
  await fetchNotes();
}


// noteCollapseKey identifies ONE open diff for the collapse set: a new file
// (or revision) starts with the forge's resolved threads folded, a re-read of
// the same one keeps what the reader folded by hand.
function noteCollapseKey(ctx) {
  return ctx.path + "\0" + (ctx.rev || ctx.state || "");
}


async function fetchNotes(rerender = true) {
  // A stack has one address per FILE, so there is no single read to redo: each
  // loaded slot re-reads its own (the TUI fans out the same way).
  if (state.stack) return refreshStackNotes();
  if (!noteQuery()) {
    state.notes = [];
    return;
  }
  const prev = !!state.diffCtx.preview;
  try {
    const d = await notesFor(state.diffCtx);
    if (!d) {
      state.notes = [];
      return;
    }
    state.notes = d.notes || [];
    // The collapse set is per OPEN DIFF: a new file (or revision) starts with
    // the forge's resolved threads folded, while a re-read of the same diff —
    // a write, a comment re-poll — keeps what the reader folded by hand.
    const key = noteCollapseKey(state.diffCtx);
    if (state.noteCollapsedFor !== key) {
      state.noteCollapsedFor = key;
      state.noteCollapsed = seedCollapsed(state.notes);
    }
    if (prev) {
      // The preview's read hands back every file's total in the same call, so
      // the file list's ◆N badges follow a write without a second round-trip.
      state.previewCounts = d.counts || {};
      state.previewGroups = d.groups || {}; // a PR's per-file group slots (the badges' stripes)
      renderFiles();
    }
  } catch {
    // Notes are best-effort — never break the diff — but a transient failure
    // must not make every visible ◆ row VANISH until the next notes event
    // either: keep what we already have and re-render nothing new.
    return;
  }
  if (rerender && state.lastDiff) {
    // A notes event is not a new diff: renderDiff resets the ‹/› change
    // stepper, so carry diffBlockIdx across. (The marked row is a class on a
    // <tr>, re-derived from state.diffRow by curCls, so it survives already.)
    const at = state.diffBlockIdx;
    renderDiff(state.lastDiff);
    state.diffBlockIdx = at;
  }
}


async function refreshNoteCounts() {
  try {
    const c = await getJSON("/api/notes/counts");
    const idsBefore = state.noteCounts && state.noteCounts.overview_ids;
    state.noteCounts = {
      by_path: c.by_path || {},
      by_commit: c.by_commit || {},
      by_commit_path: c.by_commit_path || {},
      plain_by_commit_path: c.plain_by_commit_path || {}, // a commit's file badges: no range review's notes
      scopes_by_commit: c.scopes_by_commit || {}, // a commit's Range review rows
      reviews: c.reviews || [], // the Branches' review sub-rows
      working_reviews: c.working_reviews || [], // the working list's Review row and ✎
      pr_reviewed: c.pr_reviewed || [], // pull requests holding a local review: their row's ✎
      overviews: c.overviews || [], // permanent overviews: the commit rows' ≡, menu rows, branch sub-rows
      overview_ids: c.overview_ids || [], // every overview (a PR's too): an open one no longer here closes
    };
    // Only on a successful read: the failure fallback's [] would close them all.
    closeGoneOverview(state.noteCounts.overview_ids);
    // An open PR view's Overviews block is its own read (/api/pr/notes): one
    // saved or deleted behind the page re-reads it now, not on the next open.
    const po = state.previewOpen;
    if (po && po.pr && overviewIDsChanged(idsBefore, state.noteCounts.overview_ids)) loadPRCounts(po.pr);
    // The open commit's Reviews rows follow the same list, so a review saved
    // or deleted anywhere (the TUI, another tab) shows up without a reopen.
    const cr = state.commitReviews;
    if (cr && cr.sha && cr.sha.length >= 7) cr.list = state.noteCounts.reviews.filter((r) => (r.commit || "").startsWith(cr.sha));
  } catch {
    // Counts are decoration, but a STALE badge is worse than none: a failed
    // fetch means we no longer know, so draw no ◆ at all until the next one
    // succeeds.
    state.noteCounts = { by_path: {}, by_commit: {}, by_commit_path: {}, plain_by_commit_path: {}, scopes_by_commit: {}, reviews: [], working_reviews: [], pr_reviewed: [], overviews: [], overview_ids: [] };
  }
  // The Pull requests list (prs.js) repaints its ✎ marks; an event, since
  // prs.js already imports this module.
  document.dispatchEvent(new CustomEvent("gg:notecounts"));
  renderFiles();
  renderBranches(); // a review deleted anywhere leaves its branch sub-row
  renderCommits(); // the ✎ on reviewed commits
  // A preview's totals ride fetchPreviews; a pair has no such ride, so a note
  // written elsewhere reaches its badges from here.
  loadPairCounts();
}


// noteRowsHTML renders the <tr class="note"> rows anchored on (side, no).
// Agent notes are skipped while the agent layer is off; user notes always
// show — including a user reply under a hidden agent root (the TUI's rule:
// the filter is per ROW, by that row's own source).
function noteRowsHTML(side, no, cols, nctx = null) {
  const nc = nctx || globalNoteCtx();
  if (!no || !notesArmed(nc.ctx) || !nc.notes.length) return "";
  let html = "";
  for (const n of nc.notes) {
    if (n.side !== side || n.line !== no) continue;
    html += noteBoxHTML(n, cols, nc);
  }
  return html;
}


// noteSlotCtx is the note context of the slot a NOTE belongs to: a ◆ menu's
// "copy gg link to this note" must name that note's own file.
function noteSlotCtx(n) {
  if (!state.stack || !n) return null;
  const s = state.stack.slots.find((x) => (x.notes || []).some((m) => m.id === n.id));
  return s ? s.ctx || null : null;
}


// rowSlotCtx is the note context of the stack slot a DOM row sits in, or null
// when there is no stack (or the row is outside one).
function rowSlotCtx(el) {
  if (!el || !state.stack) return null;
  const sec = el.closest(".stk-file");
  if (!sec) return null;
  const s = state.stack.slots[Number(sec.dataset.k)];
  return s ? s.ctx || null : null;
}


// globalNoteCtx is the single-file view's note context: today's globals, in
// the shape a stack's slot carries. activeDiff() (stackview.js) returns this
// or the cursor slot's own.
function globalNoteCtx() {
  return { ctx: state.diffCtx, notes: state.notes || [], row: state.diffRow, range: state.diffRange };
}


// noteBoxHTML is one thread as a hunk-style box: the title in the top border
// ("agent note · author · path R204"), the summary in bold, the rationale,
// then each reply as its own block. In the split layout (4 columns) the box
// sits in the pane of the note's side and the other pane stays blank, so the
// note visibly hangs off one version; the single-column layouts span the row.
// With the agent layer off, agent-written parts drop out row by row; a thread
// with nothing left renders nothing.
// noteShown: the thread draws a box (noteBoxHTML's own rule — with the agent
// layer off a thread of agent parts only renders nothing). A note with no box
// has no bar either.
function noteShown(n) {
  const hidden = (x) => state.notesAgentOff && x.source === "agent" && !x.read_only;
  return !hidden(n) || (n.replies || []).some((r) => !hidden(r));
}


// noteTitleRoom is a box title's budget in columns: the diff body's width
// (half of it for a box in one pane of the split layout), less the box's
// border inset and the title's own padding, at the title's .92em. 0 = not
// laid out yet: the title renders whole and the CSS ellipsis is the backstop.
function noteTitleRoom(cols, n) {
  const body = diffBodyEl(); // its width only: never finish a paint for that
  const px = body ? body.clientWidth : 0;
  if (px <= 0) return 0;
  const boxPx = (cols === 4 && !n.file_level ? px / 2 : px) - 64;
  return Math.max(0, Math.floor(boxPx / (charWidth() * 0.92)) - 2);
}


// The note titles are fitted to #diff-body's width (noteTitleRoom), so a
// width change the window's resize does not report — the rs-detail drag, the
// sidebar toggle — refits them. Only a diff with a note box re-renders, only
// on a real width change, rAF-coalesced (a drag fires per pixel).
let diffBodyW = 0;
let diffRefitPending = false;
new ResizeObserver(() => {
  const w = diffBodyEl().clientWidth;
  if (!w || w === diffBodyW) return;
  const was = diffBodyW;
  diffBodyW = w;
  if (!was || diffRefitPending || !diffBodyEl().querySelector(".notetitle")) return; // rows painted later fit the new width as they are built
  diffRefitPending = true;
  requestAnimationFrame(() => {
    diffRefitPending = false;
    rerenderDiffKeepingPlace(true);
  });
}).observe(diffBodyEl());


function noteBoxHTML(n, cols, nctx = null) {
  const p = noteBoxParts(n, nctx, () => noteTitleRoom(cols, n));
  if (!p) return "";
  const cell = (span) => `<td class="note" colspan="${span}">${p.box}</td>`;
  const gap = `<td class="note-gap" colspan="2"></td>`;
  // A whole-file thread belongs to neither pane: it spans the row.
  const cells = cols === 4 && !n.file_level ? (n.side === "old" ? cell(2) + gap : gap + cell(2)) : cell(cols);
  return `<tr class="note${p.rowCls}" data-note="${esc(n.id)}">${cells}</tr>`;
}

// noteThreadHTML is the same box for a host that is not a diff table (the
// rendered markdown view): a block of its own. room is the title's budget in
// columns (0: unfitted).
function noteThreadHTML(n, nctx, room) {
  const p = noteBoxParts(n, nctx, () => room);
  return p ? `<div class="mdd-note${p.rowCls}" data-note="${esc(n.id)}">${p.box}</div>` : "";
}

// noteBoxParts is one thread's box and the classes its host element wears;
// null when the agent layer hides all of it. room() is the title's budget.
function noteBoxParts(n, nctx, room) {
  const nc = nctx || globalNoteCtx();
  const off = state.notesAgentOff;
  // A forge review thread is never the agent layer's to hide, whatever its
  // author is called.
  const hidden = (x) => off && x.source === "agent" && !x.read_only;
  const rootOn = !hidden(n);
  const reps = (n.replies || []).filter((r) => !hidden(r));
  if (!rootOn && !reps.length) return null;
  // A preview names it "outdated": there, a note whose lines a later commit
  // changed is the expected case, not an edge one — so the server sends that
  // word and the row wears a class of its own.
  const stale = n.status === "stale" || n.status === "outdated";
  const prev = !!(nc.ctx && nc.ctx.preview);
  const cls = prev ? "outdated" : "stale";
  // A PR's own diff (its notes come from /api/pr/notes): a sync mark on every
  // box and the group's colour as the left border (spec §1.3); elsewhere only
  // the sending / failed marks.
  const inPR = !!(nc.ctx && nc.ctx.preview && nc.ctx.preview.pr);
  const mark = noteMark(n, inPR);
  const slot = inPR && n.group_slot ? " g" + n.group_slot : "";
  const agent = n.source === "agent";
  const kind = n.read_only ? "forge" : agent ? "agent" : "user";
  const folded = state.noteCollapsed.has(n.id);
  // The title leads with the note's meta chips (spec 2026-10-12-note-meta
  // §7), then today's words and place, fitted the TUI's way: the path
  // elided first, then the words, chips never (the CSS ellipsis backstops).
  const parts = noteTitleParts(n, nc.ctx ? nc.ctx.path : "", prev, Date.now());
  const meta = rootOn ? n.display : null; // a hidden root's chips go with it
  const frame = meta ? frameClass(n.display) : "";
  const path = nc.ctx ? nc.ctx.path : "";
  const cols = rootOn ? room() : 0;
  const fit = fitNoteTitle(meta ? badgeRunCols(n.display) : 0, parts.words, path,
    parts.at.slice(path.length) + parts.tail, cols > 0 && mark ? Math.max(1, cols - 3) : cols, elidePath); // a sync mark takes 3 columns
  // A FORGE note is markdown, and the server sends it parsed (summary_md, md):
  // those trees are painted. A note written here is shown exactly as typed —
  // it carries no tree, so it falls to the escaped text.
  const part = (r, head) =>
    `<div class="notesum">${esc(head)}${r.summary_md && r.summary_md.length ? mdInlineHTML(r.summary_md, esc) : esc(r.summary)}</div>`;
  const text = (r) =>
    r.md ? `<div class="notetext md">${mdHTML(r.md, esc, { skipFirstCaption: r.summary === "suggestion" })}</div>` : r.rationale ? `<div class="notetext">${esc(r.rationale)}</div>` : "";
  // The title is the collapse handle (click, or z): the box keeps its title
  // line and drops its body. The fold is a CLASS on the row, toggled in place
  // — never a re-render, which would reset the ‹/› stepper and jolt the scroll.
  let box =
    `<div class="notebox ${kind}${stale ? " " + cls : ""}${slot}${frame ? " " + frame : ""}">` +
    `<div class="notetitle" data-collapse="${esc(n.id)}" title="${esc(parts.words + parts.at + parts.tail)} — click (or z) to collapse / expand">` +
    `<span class="notefold"></span>` +
    (mark ? `<span class="notemark ${mark.cls}" title="${esc(mark.tip)}">${mark.glyph}</span> ` : "") +
    (meta ? titleMetaHTML(n.display, esc) : "") +
    `${esc(fit.words + fit.at)}</div>`;
  // A note's link (a reply's fix) is its own line; a click opens it.
  const linkLine = (r) => (r.link ? `<div class="notelink" data-link="${esc(r.link)}" title="open">→ ${esc(r.link)}</div>` : "");
  // Line rows under the title, the details after the body (spec §6.1/§7).
  if (rootOn) box += metaLinesHTML(n.display, esc) + part(n, "") + text(n) + linkLine(n) + metaDetailsHTML(n.display, esc);
  // A failed send keeps the note local; its error is said inside the box.
  if (rootOn && n.sync === "failed" && n.send_error) box += `<div class="notesenderr">${esc(n.send_error)}</div>`;
  // Each reply shows its own chips, line and details rows, through its
  // root's declaration (the server resolves it so).
  for (const r of reps) {
    const run = badgeRunHTML(r.display, esc);
    box +=
      `<div class="notereply" data-note="${esc(r.id)}">` +
      (run ? `<div class="mrun">${badgeRunHTML(r.display, esc)}</div>` : "") +
      metaLinesHTML(r.display, esc) +
      part(r, "↳ " + (r.author ? r.author + ": " : "")) + text(r) + linkLine(r) +
      metaDetailsHTML(r.display, esc) +
      `</div>`;
  }
  box += `</div>`;
  const rowCls = (stale ? " " + cls : "") + (agent ? " agent" : "") + (n.read_only ? " forge" : "") +
    (n.file_level ? " filenote" : "") + (folded ? " collapsed" : "");
  return { box, rowCls };
}


// fileNoteRowsHTML is the whole-file threads (a forge comment on the file,
// not on a line): they have no row to hang off, so they lead the table.
function fileNoteRowsHTML(cols, nctx = null) {
  const nc = nctx || globalNoteCtx();
  if (!notesArmed(nc.ctx)) return "";
  return nc.notes.filter((n) => n.file_level).map((n) => noteBoxHTML(n, cols, nc)).join("");
}


// previewCtx is the slice of state.previewOpen a diff context carries: the
// display pair, the PR number, and — for a PR — the pair its gg:// link names.
// noteScopeSpec names the scope a note is written in, the way the CLI's
// --preview spells it: a merge preview "<target>...<source>", a commit pair
// "<a>..<b>". A pull request's names are display names, never refs: none —
// the request carries its number (`pr`) and the server names the scope.
// The server resolves it and stamps the note only when its tip matches.
function noteScopeSpec(pv) {
  if (!pv || pv.pr) return "";
  if (pv.pair && pv.scope) return pv.scope; // a note written in an opened review joins it
  if (pv.pair) return `${pv.pair.a}..${pv.pair.b}`;
  return pv.source && pv.target ? `${pv.target}...${pv.source}` : "";
}

function previewCtx(po) {
  return { source: po.source, target: po.target, pr: po.pr || 0, linkSource: po.linkSource || "", linkTarget: po.linkTarget || "" };
}


// setNoteCollapsed folds/unfolds in place: the class on the row, the id in
// the set. id == null is the `Z` form — every thread of this diff, collapsing
// unless they all already are.
function toggleNoteCollapsed(id) {
  if (id == null) {
    const all = stackAllNotes();
    const on = !all.every((n) => state.noteCollapsed.has(n.id));
    setAllCollapsed(state.noteCollapsed, all, on);
    for (const tr of noteRowEls()) tr.classList.toggle("collapsed", on);
    return;
  }
  const root = stackAllNotes().find((n) => n.id === id || (n.replies || []).some((r) => r.id === id));
  if (!root) return;
  const on = toggleCollapsed(state.noteCollapsed, root.id);
  const tr = noteRowEls().find((el) => el.dataset.note === root.id);
  if (tr) tr.classList.toggle("collapsed", on);
  queueMicrotask(() => document.dispatchEvent(new Event("gg:diffpaint"))); // a view above shows the same fold
}


// collapseNearestNote is the `z` key: the note E/R would act on.
function collapseNearestNote() {
  const n = nearestNote();
  if (n) toggleNoteCollapsed(n.id);
}


// markDiffRow makes tr the anchor `c` writes against. It toggles ONE class
// rather than re-rendering: a full renderDiff would reset diffBlockIdx (the
// ‹/› change stepper) and jolt the scroll position.
function markDiffRow(tr, side, no, keepRange = false) {
  side = side || tr.dataset.side;
  no = no || Number(tr.dataset.no);
  if (!no) return;
  const prev = diffBody().querySelector("tr.cur");
  if (prev) prev.classList.remove("cur");
  tr.classList.add("cur");
  const row = { side, no };
  state.diffRow = row;
  // In a stack the marked row also says WHICH FILE the reader is in: the note
  // keys act on that slot's address, so the row is recorded on it and the slot
  // becomes the active one.
  const sec = tr.closest(".stk-file");
  if (state.stack && sec) {
    const k = Number(sec.dataset.k);
    const s = state.stack.slots[k];
    if (s) {
      for (const o of state.stack.slots) if (o !== s) o.row = null;
      s.row = row;
      state.stack.anchor = k;
      followInList();
    }
  }
  // Marking a row is an explicit "I am looking HERE", so it outranks a
  // previous }/{ landing for nearestNote. stepNote re-claims the id right
  // after its own call.
  noteStepId = null;
  // A plain mark is a new "here": the marked range goes.
  if (!keepRange) clearDiffRange();
}


// rowDiff is the diff (full rows) of the file a rendered row belongs to.
function rowDiff(tr) {
  const sec = state.stack ? tr.closest(".stk-file") : null;
  return sec ? (state.stack.slots[Number(sec.dataset.k)] || {}).diff : state.lastDiff;
}


// rowRange is the marked range of the file a rendered row belongs to, or null.
function rowRange(tr) {
  if (!state.stack) return state.diffRange;
  const sec = tr && tr.closest(".stk-file");
  const s = sec ? state.stack.slots[Number(sec.dataset.k)] : null;
  return (s && s.range) || null;
}


// setDiffRange marks lines first..last on one side of the file tr is in (one
// range at a time, stack-wide). The band moves IN PLACE when every row it
// covers is rendered (paintBandInPlace); a band reaching into a fold repaints
// the file, and the repaint REPLACES the rows, so a caller that still needs
// one finds it again. later: a keyboard step — that repaint waits for the
// next frame, once for however many steps a held key made meanwhile. A
// one-line range is no range. Returns how many of the range's lines the diff
// holds (a landing says so when that is fewer than asked).
function setDiffRange(tr, range, later = false) {
  const r = range && range.last > range.first ? range : null;
  const held = r ? rangeRows((rowDiff(tr) || {}).rows, r.side, r.first, r.last).block.length : 0;
  if (state.stack) {
    const sec = tr.closest(".stk-file");
    const own = sec ? state.stack.slots[Number(sec.dataset.k)] : null;
    // Only the files whose band changes are touched: the one that had it
    // and the one that gets it — not every loaded file of the stack.
    const touched = state.stack.slots.filter((o) => o.range || o === own);
    const prev = new Map(touched.map((o) => [o, o.range]));
    for (const o of state.stack.slots) o.range = o === own ? r : null;
    const at = (o) => diffBodyEl().querySelector(`.stk-file[data-k="${state.stack.slots.indexOf(o)}"]`);
    // While a repaint is pending the rows are behind the state: no in-place.
    const pend = bandPendingHere();
    const stale = pend ? touched : touched.filter((o) => !paintBandInPlace(at(o), (o.diff || {}).rows, prev.get(o), o.range));
    if (!stale.length) return held;
    if (later) repaintBandLater(stale);
    else {
      // A repaint now draws all a pending one would: that one is dropped.
      repaintStackSlots(pend ? [...new Set([...stale, ...pend.slots])] : stale);
      bandPending = null;
    }
    return held;
  }
  const prev = state.diffRange;
  state.diffRange = r;
  if (bandPendingHere() || !paintBandInPlace(diffBody(), (state.lastDiff || {}).rows, prev, r)) {
    if (later) repaintBandLater(null);
    else {
      rerenderDiffKeepingPlace(true);
      bandPending = null;
    }
  }
  return held;
}


// paintBandInPlace moves the band from prev to next (either may be null) on
// the rows already rendered under root, giving them the classes markCls would:
// a repaint of a large file costs a second, a keyboard step must not. False
// (nothing touched) when the table was drawn without bands (data-band: notes
// off), from other rows (a stack slot's new diff lands before its repaint),
// or a line of next is not rendered — folded away, which only a repaint
// opens.
function paintBandInPlace(root, rows, prev, next) {
  const table = root && root.querySelector("table.diff[data-band]");
  if (!table) return false;
  const want = next ? rangeRows(rows, next.side, next.first, next.last).idx : [];
  const now = want.length ? renderedRows(root, want[0], want[want.length - 1]) : new Map();
  if (want.some((i) => !now.has(i))) return false;
  const had = prev ? rangeRows(rows, prev.side, prev.first, prev.last).idx : [];
  const was = had.length ? renderedRows(root, had[0], had[had.length - 1]) : new Map();
  for (const [got, idx] of [[now, want], [was, had]]) {
    for (const i of [idx[0], idx[idx.length - 1]]) {
      if (got.has(i) && !got.get(i).every((t) => rowShows(t, rows[i]))) return false;
    }
  }
  const unified = table.dataset.cols === "3";
  for (const [i, trs] of [...was, ...now]) {
    for (const t of trs) {
      const kind = t.classList.contains("same") ? "same" : t.classList.contains("del") ? "del" : "add";
      const c = next && now.has(i) ? bandCls(true, next.side, bandOnly(unified, kind)) : "";
      const has = t.classList.contains("rng-l") ? "rng-l" : t.classList.contains("rng-r") ? "rng-r" : "";
      if (has === c) continue; // only the rows entering or leaving: a band can be thousands
      if (has) t.classList.remove(has);
      if (c) t.classList.add(c);
    }
  }
  return true;
}


// bandOnly is the one side a rendered row shows, for bandCls: in the unified
// layout (3 columns) a changed row is two — del (old side) then add (new); a
// context row, and every row of the other layouts, shows both. Pure.
function bandOnly(unified, kind) {
  return unified && kind !== "same" ? (kind === "del" ? "old" : "new") : "";
}


// rowShows reports whether a rendered row carries the line numbers of the
// data row r (a blank number cell says nothing): the table was drawn from
// these rows.
function rowShows(t, r) {
  const l = t.querySelector("td.no.l"), n = t.querySelector("td.no.r");
  return !!r && (!l || !l.textContent || l.textContent === String(r.left_no)) && (!n || !n.textContent || n.textContent === String(r.right_no));
}


// renderedRows is the rendered rows of data rows lo..hi in the diff under
// root, by row index (the unified layout renders a changed row as two). It
// walks from lo's row instead of scanning the table: a large file has tens
// of thousands — and, painted in chunks, several tables (nextRow crosses
// them). A folded index is simply absent.
function renderedRows(root, lo, hi) {
  const out = new Map();
  for (let t = root.querySelector(`table.diff tr[data-i="${lo}"]`); t; t = nextRow(t)) {
    if (t.dataset.i === undefined) continue; // a note's row, a fold
    const i = Number(t.dataset.i);
    if (i > hi) break;
    if (!out.has(i)) out.set(i, []);
    out.get(i).push(t);
  }
  return out;
}


// --- next row (pure; guarded against Go) ---
// nextRow is the row after tr in a diff. A big diff is painted as a run of
// chunk tables (diffpaint.js), so past a table's last row the walk goes on
// in the next table; anything else after the table (the history overlay's
// bars, a notice, a stack's next file) ends it.
function nextRow(tr) {
  if (tr.nextElementSibling) return tr.nextElementSibling;
  const tb = tr.closest("table.diff");
  // a later chunk's table sits in a <div class="dchunk"> wrapper
  const box = tb && tb.parentElement && tb.parentElement.matches(".dchunk") ? tb.parentElement : tb;
  let nt = box && box.nextElementSibling;
  if (nt && nt.matches(".dchunk")) nt = nt.querySelector("table.diff");
  return nt && nt.matches("table.diff") ? nt.querySelector("tr") : null;
}
// --- end next row ---


// bandPending is a band repaint left for later (repaintBandLater): which
// files, of which diff, and the moving end to show after it. bandPaint is
// what the last one cost and when it ended.
let bandPending = null;
const bandPaint = { cost: 0, end: 0 };

// bandPendingHere is the pending band repaint when it was made for the diff
// on screen. One made for another (the reader switched files, or opened or
// closed the stack) is dropped: its rows are gone, its end is not here.
function bandPendingHere() {
  const p = bandPending;
  if (p && (state.stack ? p.stack === state.stack : !p.stack && p.diff === state.lastDiff)) return p;
  bandPending = null;
  return null;
}

// repaintBandLater repaints the band's files soon, not now: a held key steps
// faster than a large file repaints, so the steps made meanwhile share one
// repaint. A repaint waits half as long as the last one took: the keys keep
// a third of the time (each one is cheap), and the band trails the last key
// by at most one and a half repaints. slots: the stack's files; null = the
// single diff.
function repaintBandLater(slots) {
  if (!bandPendingHere()) {
    const p = { single: false, slots: new Set(), diff: state.lastDiff, stack: state.stack, end: null };
    bandPending = p;
    const wait = Math.max(0, bandPaint.end + bandPaint.cost / 2 - performance.now());
    setTimeout(() => requestAnimationFrame(() => flushBandRepaint(p)), wait);
  }
  if (slots) for (const s of slots) bandPending.slots.add(s);
  else bandPending.single = true;
}

// flushBandRepaint runs pending repaint p — unless a repaint since drew it
// (bandPending is no longer p) or the reader left its diff.
function flushBandRepaint(p) {
  if (bandPending !== p) return;
  bandPending = null;
  const t0 = performance.now();
  const single = p.single && !state.stack && !p.stack && state.lastDiff === p.diff;
  const stack = p.slots.size > 0 && !!state.stack && state.stack === p.stack;
  if (single) rerenderDiffKeepingPlace(true);
  if (stack) repaintStackSlots([...p.slots]);
  if (p.end && (single || stack)) showBandEnd(p.end);
  bandPaint.end = performance.now();
  bandPaint.cost = bandPaint.end - t0;
}


// showBandEnd keeps the band's moving end in sight: {k (a stack's file, or
// undefined), side, no}.
function showBandEnd(end) {
  const root = end.k === undefined ? diffBody() : diffBodyEl().querySelector(`.stk-file[data-k="${end.k}"]`);
  const tr = root && diffRowAt(root, end.side, end.no);
  if (tr) keepRowInSight(tr);
}


// keepRowInSight scrolls the diff pane just enough that tr shows: not under
// the sticky #diff-top nor its stack file's own header, not under the bottom
// scroll bars. (scrollIntoView knows nothing of sticky headers: it parks a
// row it scrolled up to right under them.) Heights, not the headers' boxes:
// a file's header is not stuck yet before the scroll.
function keepRowInSight(tr) {
  const pane = $("diff-pane");
  const top = pane.getBoundingClientRect().top + pane.clientTop;
  const sec = tr.closest(".stk-file");
  const head = sec && sec.querySelector(".stk-head");
  const bars = (sec && sec.querySelector(".stk-hbars:not(.hidden)")) || $("diff-hbars");
  const from = top + $("diff-top").offsetHeight + (head ? head.offsetHeight : 0);
  const to = top + pane.clientHeight - (bars ? bars.offsetHeight : 0);
  const r = tr.getBoundingClientRect();
  pane.scrollTop += sightScroll(r.top, r.bottom, from, to);
}


// clearDiffRange drops the marked range; false when no band was on screen
// (esc then falls through to what it did before). The classes are taken off
// IN PLACE — no repaint: markDiffRow's callers hold the row they marked (a
// staging click, a landing's scroll, a note step's flash), and a repaint
// would hand them a detached one. Lines the band had unfolded stay unfolded.
function clearDiffRange() {
  const rows = diffBody().querySelectorAll("tr.rng-l, tr.rng-r");
  for (const t of diffBody().querySelectorAll("tr.rng-l, tr.rng-r")) t.classList.remove("rng-l", "rng-r");
  // A keyboard step whose repaint is still pending had a band the rows do
  // not show yet: esc takes that band (and nothing else), and the repaint
  // is dropped.
  const pending = !!bandPendingHere() && !!(state.diffRange || (state.stack && state.stack.slots.some((o) => o.range)));
  bandPending = null;
  state.diffRange = null;
  if (state.stack) for (const o of state.stack.slots) o.range = null;
  return rows.length > 0 || pending;
}


// firstChangedRow is where `c` lands when nothing has been clicked: the first
// changed row of the diff, which is what a reviewer means by "here".
function firstChangedRow(root = null) {
  for (const tr of diffChangeBlocks(root)) {
    const no = Number(tr.dataset.no);
    if (no) return { side: tr.dataset.side, no };
  }
  const any = (root || diffBody()).querySelector("tr[data-no]");
  return any ? { side: any.dataset.side, no: Number(any.dataset.no) } : null;
}


// firstNewSideRow is firstChangedRow restricted to rows a PREVIEW can anchor:
// its old side is the merge base, so only a new-side row is addressable.
//
// It WALKS EACH BLOCK, it does not just test the head. diffChangeBlocks
// returns the first row of each contiguous change run, and in the unified
// layout a modified line renders as a del row then an add row — so every
// modification block's head is `del`/old-side. Testing heads alone found
// nothing on such a file and fell through to tier two, which landed on the
// first new-side row of the WHOLE table: a context line ("Add note on new
// line 1") instead of the modified line the reviewer is looking at. So each
// head walks forward over its own run (note rows ride inside a block and are
// skipped; a `same` row ends it) and the first new-side row of the first
// block that has one wins.
//
// Tier two — any new-side row of the file — remains for a file whose every
// change is a pure deletion; anchoring on a context line still beats refusing
// `c` outright. A file with no new-side row at all returns null, and the
// caller keeps the old-side refusal.
function firstNewSideRow(root = null) {
  for (const head of diffChangeBlocks(root)) {
    for (let tr = head; tr; tr = nextRow(tr)) {
      if (tr.classList.contains("note")) continue; // a ◆ box, not a diff row
      if (tr.classList.contains("same")) break; // the run ended
      const no = Number(tr.dataset.no);
      if (tr.dataset.side === "new" && no) return { side: "new", no };
    }
  }
  const any = (root || diffBody()).querySelector(`tr[data-no][data-side="new"]`);
  return any ? { side: "new", no: Number(any.dataset.no) } : null;
}


function noteRowEls() {
  return [...diffBody().querySelectorAll("tr.note[data-note]")];
}


// findNote resolves an id to its wire record, replies included.
function findNote(id) {
  for (const n of stackAllNotes()) {
    if (n.id === id) return n;
    for (const r of n.replies || []) if (r.id === id) return r;
  }
  return null;
}


// nearestNote is the note `E`/`R` act on: the last one at or above the marked
// row (the web has no line cursor, so "the one you are looking at" is the one
// the marked row has just scrolled past).
function nearestNote() {
  const els = noteRowEls();
  if (!els.length) return null;
  // }/{ move the marked row to the one the stepped-to note hangs off, and a
  // note sits one row BELOW its anchor — so after a step the "last note at or
  // above the marked row" rule can pick the note before it. While the stepped
  // note is still on screen it IS the one the user is looking at.
  const stepped = els.find((el) => el.dataset.note === noteStepId);
  if (stepped) return findNote(stepped.dataset.note);
  const all = [...diffBody().querySelectorAll("table.diff tr")];
  const cur = diffBody().querySelector("tr.cur");
  if (!cur) return findNote(els[0].dataset.note);
  const at = all.indexOf(cur);
  let best = null;
  for (const el of els) if (all.indexOf(el) <= at + 1) best = el;
  return findNote((best || els[0]).dataset.note);
}


// noteStepId is the note }/{ last landed on. Stepping is relative to IT, not
// to the marked row: a note hangs one row BELOW its anchor, so a "next note
// after the cursor" rule would keep re-finding the note the cursor is already
// on and }/{ would never move. Held by id, so it survives a re-render and
// simply stops matching once a different file is open.
let noteStepId = null;

// stepNote scrolls to the next/previous ◆ row and re-anchors on the diff row
// it hangs off, so `E`/`R` follow the jump. Both directions wrap.
// A stack reads its files lazily, so the notes of a file not read yet are not
// in the document: stackNoteStep (stackview.js) walks the files that carry
// notes instead, opening them on the way — the terminal's } / { in a stack.
function stepNote(dir) {
  if (state.stack) return stackNoteStep(dir, noteStepId, landNoteRow);
  const els = noteRowEls();
  if (!els.length) return;
  const all = [...diffBody().querySelectorAll("table.diff tr")];
  let target;
  const at = els.findIndex((el) => el.dataset.note === noteStepId);
  if (at >= 0) {
    target = els[(at + dir + els.length) % els.length];
  } else {
    // First step of this session: enter the list from the marked row.
    const cur = diffBody().querySelector("tr.cur");
    const row = cur ? all.indexOf(cur) : -1;
    if (dir > 0) {
      target = els.find((el) => all.indexOf(el) > row) || els[0];
    } else {
      const before = els.filter((el) => all.indexOf(el) < row);
      target = before.length ? before[before.length - 1] : els[els.length - 1];
    }
  }
  landNoteRow(target);
}


// landNoteRow scrolls to one ◆ row, flashes it and re-anchors on the diff row
// it hangs off, so `E`/`R` and the next }/{ start from it.
function landNoteRow(target) {
  target.scrollIntoView({ block: "center" });
  target.classList.add("flash");
  setTimeout(() => target.classList.remove("flash"), 600);
  let p = target.previousElementSibling;
  while (p && !p.dataset.no) p = p.previousElementSibling;
  if (p) markDiffRow(p); // clears noteStepId…
  noteStepId = target.dataset.note; // …which the step then claims for itself
}


// landNote lands the open diff on thread id once its notes have painted
// (they arrive after the diff, and a stack loads its files lazily): it polls
// for the row for a few seconds and reports whether it got there.
async function landNote(id) {
  for (let i = 0; i < 40; i++) {
    const el = noteRowEls().find((r) => r.dataset.note === id);
    if (el) {
      landNoteRow(el);
      return true;
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  return false;
}


// noteWrite runs one mutation through the single-flight gate and reloads both
// the open diff's notes and the badge counts.
function noteWrite(label, path, body, saved = null) {
  const run = runOnce("note-write", async () => {
    await postJSON(path, body);
    if (saved) saved(); // only a write that landed: a failed one changes nothing on screen
    await Promise.all([fetchNotes(), refreshNoteCounts()]);
  });
  if (!run) {
    opLine(label + ": a note write is already running", true);
    return;
  }
  run.catch((e) => opLine(label + ": " + (e.message || e), true));
}


// rangeAnchor is where a note over a marked range goes: the range's side, its
// lines first..no, the note under the last one. null = no range (one line is
// not a range). Pure.
function rangeAnchor(range) {
  if (!range || !(range.last > range.first)) return null;
  return { side: range.side, first: range.first, no: range.last };
}


// noteAnchorLabel names an anchor in the add prompt's title. Pure.
function noteAnchorLabel(at) {
  return at.first && at.first < at.no ? `${at.side} lines ${at.first}-${at.no}` : `${at.side} line ${at.no}`;
}


// noteAddRefusal is why no note can be written on `at` in ctx ("" when one
// can): the one rule the diff pane and the rendered view share. A preview's
// old side is the MERGE BASE, which no stored address names
// (domain.ErrPreviewOldSide) — refused here, so the prompt never opens on a
// line the write would reject afterwards.
function noteAddRefusal(ctx, at) {
  if (ctx && ctx.review) return "a review's notes are read-only";
  if (!ctx || !notesArmed(ctx) || !noteQuery(ctx)) return "this diff takes no notes";
  if (ctx.preview && at && at.side === "old")
    return ctx.preview.pair ? "notes in a compare anchor on the new side" : "notes in a preview anchor on the new side"; // a commit pair is a compare on screen
  return "";
}

// addNoteAt asks for a note on ONE line of ad's file (ad: activeDiff's
// shape; at: {side, no}); refused → the reason, "" when the prompt opened.
function addNoteAt(ad, at) {
  const why = noteAddRefusal(ad && ad.ctx, at);
  if (why) return why;
  promptAddNote(ad.ctx, at, false, "", null, ad.slot ? ad.slot.diff : state.lastDiff);
  return "";
}

// noteLinesStill reports whether the lines a note is about to be written on
// still read as the diff on screen shows them. A working-tree diff is read
// once and not again when the file is edited on disk, so its line numbers can
// be those of an older text: a note would land on another line. Asked for
// the working tree only (a commit's lines never move); a failed read lets
// the write go on — the server has the last word.
async function noteLinesStill(ctx, diff, at) {
  if (!ctx || ctx.state === "commit" || !diff || !diff.url || !Array.isArray(diff.rows)) return true;
  let now;
  try {
    now = await getJSON(diff.url);
  } catch {
    return true;
  }
  // Every line down to the note's: a line inserted above moves the noted one
  // even when a line of the same text (a blank, a brace) takes its number.
  const was = rangeRows(diff.rows, at.side, 1, at.no).block;
  const is = rangeRows(now && now.rows, at.side, 1, at.no).block;
  return was.length === is.length && was.every((t, i) => t === is[i]);
}

function promptAddNote(ctx, at, ranged, where, saved, diff = null, typed = null) {
  const q = noteQuery(ctx);
  openPrompt({
    title: `Add note on ${noteAnchorLabel(at)}${where}`,
    placeholder: "summary",
    value: typed ? typed.summary : "",
    body: { label: "rationale (optional)", value: typed ? typed.rationale : "" },
    onSubmit: async (summary, rationale) => {
      if (!(await noteLinesStill(ctx, diff, at))) {
        // The prompt comes back holding what was typed (to copy out): the
        // note itself has to be written on the file as it is now.
        promptAddNote(ctx, at, ranged, where, saved, diff, { summary, rationale });
        opLine("note: the file changed since this diff was read — esc, open the file again, then write the note", true);
        return;
      }
      noteWrite(
        "note",
        "/api/notes/add",
        {
          path: q.get("path"),
          rev: q.get("rev") || "",
          state: q.get("state"),
          side: at.side,
          line: at.no,
          first: ranged ? at.first : 0,
          summary,
          rationale,
          preview: noteScopeSpec(ctx.preview),
          pr: (ctx.preview && ctx.preview.pr) || 0,
        },
        saved,
      );
    },
  });
}

// addNotePrompt asks for a summary + optional rationale (the prompt's two-field
// shape) and anchors the note on the marked range (one note over its lines,
// in the file that holds the band), else the clicked row, else the first
// changed row.
function addNotePrompt() {
  const rd = rangeDiff();
  const ranged = rangeAnchor(rd && rd.range);
  const ad = ranged ? rd : activeDiff();
  if (ad.ctx && ad.ctx.review) {
    opLine("a review's notes are read-only", true);
    return;
  }
  const q = noteQuery(ad.ctx);
  if (!q) return;
  const scope = noteScope();
  // A stack's band may sit in another file than the one under the cursor: the
  // title then says whose lines these are.
  const where = ranged && rd.slot && rd.slot !== activeDiff().slot ? ` of ${q.get("path")}` : "";
  let at = ranged || ad.row || firstChangedRow(scope);
  if (!at) return;
  // A preview's old side is the MERGE BASE, which no stored address names, so
  // there is nothing there to anchor to (domain.ErrPreviewOldSide). The refusal
  // is here rather than at the server so the prompt never opens on a line the
  // write would reject afterwards.
  if (ad.ctx.preview && at.side === "old") {
    // Nothing was CLICKED: the old side is just where firstChangedRow landed
    // (a file whose first change is a pure deletion), not a line the user
    // named. Fall forward to the file's first new-side row instead of
    // refusing a file that has a perfectly addressable side. An explicit
    // old-side click still gets the refusal — there the user meant that line.
    // The same goes for a marked range: its lines were named, so it is refused
    // too and its band stays.
    const fwd = !ranged && !ad.row && firstNewSideRow(scope);
    if (fwd) at = fwd;
    if (at.side === "old") {
      opLine(noteAddRefusal(ad.ctx, at), true);
      return;
    }
  }
  // A range the diff holds only in part (a range link landed on a diff that
  // lacks some of its lines): the band shows fewer lines than the note would
  // cover, so it is refused — as the range's link is.
  if (ranged) {
    const rows = ((rd.slot ? rd.slot.diff : state.lastDiff) || {}).rows;
    if (rangeRows(rows, at.side, at.first, at.no).block.length < at.no - at.first + 1) {
      opLine(`lines ${at.first}-${at.no} are not all in this diff`, true);
      return;
    }
  }
  // The note now says what the band said: the saved note's bar takes over.
  // Only THIS band — one marked while the write ran is not this note's.
  promptAddNote(ad.ctx, at, !!ranged, where, ranged ? () => (rd.slot ? rd.slot.range : state.diffRange) === rd.range && clearDiffRange() : null, ad.slot ? ad.slot.diff : state.lastDiff);
}


// editNotePrompt/replyNotePrompt default to nearestNote() (the E/R keys) but
// take an explicit note when the ◆ row's own menu names one.
// readOnlyNote refuses a write on a forge review comment: gg shows those and
// never edits, answers or removes them.
function readOnlyNote(n) {
  if (!n.read_only) return false;
  opLine(String(n.id).startsWith("review:") ? "a review's notes are read-only" : "forge review comments are read-only", true);
  return true;
}


function editNotePrompt(note) {
  const n = note || nearestNote();
  if (!n || readOnlyNote(n)) return;
  openPrompt({
    title: "Edit note",
    value: n.summary,
    body: { label: "rationale (optional)", value: n.rationale || "" },
    onSubmit: (summary, rationale) =>
      noteWrite("edit note", "/api/notes/edit", { id: n.id, summary, rationale }),
  });
}


// replyNotePrompt answers a thread; withLink asks first for a commit or
// gg:// link the reply points at (the prompt has two fields, not three).
function replyNotePrompt(note, withLink = false) {
  const n = note || nearestNote();
  if (!n || (!n.replyable && readOnlyNote(n))) return;
  const reply = (link) =>
    openPrompt({
      title: "Reply to “" + n.summary + "”" + (link ? " → " + link : ""),
      placeholder: "summary",
      body: { label: "rationale (optional)" },
      onSubmit: (summary, rationale) =>
        noteWrite("reply", "/api/notes/reply", { id: n.id, summary, rationale, link }),
    });
  if (!withLink) return reply("");
  openPrompt({
    title: "Link the reply points at",
    placeholder: "a commit (sha, branch) or a gg:// link",
    onSubmit: (link) => setTimeout(() => reply(link.trim()), 0),
  });
}

// resolveNote resolves a thread (or reopens it): stored, so every viewer
// and agent sees it. Resolved folds the thread here (root: the menu's thread
// root, the fold key), reopened unfolds it.
function resolveNote(n, resolved, root) {
  noteWrite(resolved ? "resolve" : "reopen", "/api/notes/resolve", { id: n.id, resolved }, () => {
    if (resolved) state.noteCollapsed.add(root);
    else state.noteCollapsed.delete(root);
  });
}

// markNote is Mark (spec 2026-10-12-note-meta §5.4, R12): the reader's
// status tag on the note, "" clears it. A tag only — it resolves, sends,
// folds and filters nothing; the note lanes reload, and a review view
// re-reads its counts.
function markNote(n, status) {
  noteWrite("mark", "/api/notes/mark", { id: n.id, status }, () => refreshReviewMeta());
}

// noteLinks are the distinct links a thread carries (its root, its replies).
function noteLinks(n) {
  const out = [];
  for (const x of [n, ...(n.replies || [])]) if (x.link && !out.includes(x.link)) out.push(x.link);
  return out;
}

// gotoNoteLink opens a note's link the way # does: a gg:// link lands, a
// commit opens.
function gotoNoteLink(l) {
  return l.startsWith("gg://") ? gotoLink(l) : gotoCommit(l);
}


function removeNote(id) {
  noteWrite("remove note", "/api/notes/remove", { id });
}


registerHelp({
  key: "a range of lines",
  html:
    "<b>shift+click a line number</b> (in a diff, a stacked diff or the file viewer) marks the lines from the " +
    "marked line to it, on that number's side; <b>shift+↓ / shift+↑</b> grow or shrink the band a line at a time " +
    "(from the clicked line, else the first change); <b>L</b> copies the link of the band or of the marked line, as " +
    "right-click inside the band does (<b>copy gg link to lines a-b</b>). " +
    "A range link that opens marks the same lines again. In a diff or a stacked diff <b>c</b> with a band up writes ONE note over those lines " +
    "(on the band's side, shown under the last line; the band goes once the note is saved). <b>esc</b> or a plain " +
    "click drops the band. A note that covers several lines shows a bar beside their line numbers",
});
registerHelp({
  key: "review notes",
  html:
    "in an open diff: click a line to anchor, then <b>c</b> to write a note on it (summary + optional rationale). " +
    "<b>E</b> edits and <b>R</b> replies to the nearest ◆ above the anchored line, <b>}</b>/<b>{</b> step between " +
    "notes, and <b>a</b> folds agent-written notes away. Right-click a ◆ row for the same actions plus " +
    "<b>remove</b> and <b>Copy note link</b> (a gg link that opens the thread; a review remark has <b>copy remark link</b> " +
    "instead). A file with notes carries a ◆N badge in the file list; notes are machine-local and never " +
    "committed",
});


// toggleNotesAgent is the TUI's `a`: fold the agent layer away and back.
function toggleNotesAgent() {
  state.notesAgentOff = !state.notesAgentOff;
  if (state.stack) rerenderDiffKeepingPlace(true); // every loaded file of the stack
  else if (state.lastDiff) renderDiff(state.lastDiff);
}


// rowSideAndLine reads which (side, line) a diff row's data attributes (and
// the specific <td> under the pointer, for a side-by-side row) address. The
// pane you're in is the side the place goes on: the left half reads the old
// side when the row has one, the right half the new side; a row with no
// data-lno/data-rno (the narrow unified layout) has only one address and
// keeps the row's own data-side/data-no. Shared by the note-anchor click
// handler and the diff-line copy-link menu — both read the exact same
// row/pointer geometry.
function rowSideAndLine(tr, td) {
  let side = tr.dataset.side, no = Number(tr.dataset.no);
  if (td && tr.dataset.lno !== undefined) {
    const wantOld = td.classList.contains("l");
    const ln = Number(tr.dataset.lno), rn = Number(tr.dataset.rno);
    if (wantOld && ln) { side = "old"; no = ln; } else if (!wantOld && rn) { side = "new"; no = rn; }
  }
  return { side, no };
}


// diffRowLink is the gg:// link a diff row offers (the right-click menu's
// row, and L): the line under the pointer's cell (td), or the marked range's
// lines when the row is inside the band. {link, label, path}, or null when
// the row's file has no address.
function diffRowLink(row, td) {
  // In a stack the link must name the ROW's own file, not whichever slot was
  // active: a right-click is itself a "this line" gesture.
  const rowCtx = diffLinkCtx(row);
  // Not gated on notesArmed: a plain compare has no notes, yet its lines are
  // addressable. linkFor refuses what has no address.
  if (!rowCtx) return null;
  let { side, no } = rowSideAndLine(row, td);
  // A preview has no old side. A context row's LEFT cell still names a
  // line that exists on the new side (data-rno), so that number travels;
  // a deletion row has none, and linkFor degrades the link to the file
  // form (the user's ruling, 2026-09-16 — the TUI's cursor on a deletion
  // row copies the same file link).
  if (side === "old" && rowCtx.preview && !rowCtx.preview.pair) {
    const rn = Number(row.dataset.rno || 0);
    if (rn) { side = "new"; no = rn; }
  }
  let link = linkFor(state.repo, state.worktree, rowCtx, side, no, rowRawText(row, side));
  let label = "copy gg link to this line";
  // Inside the marked range the row offers the RANGE's link — when the
  // diff holds every one of its lines (the block is what an uncommitted
  // range is fingerprinted over).
  // (In a one-text-column layout a context row answers "new" for either
  // side's band: the band's own side decides. A merge preview's old side
  // names nothing, so it has no range link either.)
  const rg = rowRange(row);
  const rrow = rg ? ((rowDiff(row) || {}).rows || [])[Number(row.dataset.i)] : null;
  const rno = rrow ? (rg.side === "old" ? rrow.left_no : rrow.right_no) : 0;
  const baseOnly = !!rg && rg.side === "old" && !!rowCtx.preview && !rowCtx.preview.pair;
  if (rg && !baseOnly && rno >= rg.first && rno <= rg.last && (rg.side === side || row.dataset.lno === undefined)) {
    side = rg.side;
    const blk = rangeRows((rowDiff(row) || {}).rows, side, rg.first, rg.last).block;
    const rlink = blk.length === rg.last - rg.first + 1 ? linkFor(state.repo, state.worktree, rowCtx, side, rg.first, blk[0], rg.last, blk) : "";
    if (rlink) [link, label] = [rlink, `copy gg link to lines ${rg.first}-${rg.last}`];
  }
  return link ? { link, label, path: rowCtx.path || "" } : null;
}


// markHere is the file the keyboard marks in and where its mark stands: the
// band's file, else the file under the cursor (a stack's active slot) with
// its own marked row — `c`'s rule, so the keys start where c would land.
// {root, rows, mark, range}; null when no text diff is up.
function markHere() {
  const st = state.stack;
  if (!st) {
    if (!state.lastDiff || !(state.lastDiff.rows || []).length) return null;
    return { root: diffBody(), rows: state.lastDiff.rows, mark: state.diffRow, range: state.diffRange };
  }
  const s = st.slots.find((o) => o.range) || st.slots[st.anchor];
  const k = st.slots.indexOf(s);
  const root = k >= 0 ? diffBodyEl().querySelector(`.stk-file[data-k="${k}"]`) : null;
  if (!s || !s.diff || !(s.diff.rows || []).length || s.collapsed || !root) return null;
  return { root, rows: s.diff.rows, mark: s.row, range: s.range, k };
}


// stepDiffRange is shift+↓ / shift+↑ in the diff: the band grows or shrinks
// one line at its moving end (stepRange), as a shift+click on that line's
// number would. With nothing marked it starts at the first changed row —
// where c lands. The band stays in its file: the stack's next file is never
// reached this way.
function stepDiffRange(dir) {
  const h = markHere();
  if (!h) return;
  let mark = h.mark;
  if (!mark && !h.range) {
    mark = firstChangedRow(h.root);
    let tr = mark ? diffRowAt(h.root, mark.side, mark.no) : null;
    const ctx = tr && diffLinkCtx(tr);
    if (!ctx) return;
    // A preview's old side is the merge base, which no link or note names:
    // start on the new side instead (addNotePrompt's fall-forward).
    if (mark.side === "old" && ctx.preview && !ctx.preview.pair) {
      mark = firstNewSideRow(h.root);
      tr = mark ? diffRowAt(h.root, mark.side, mark.no) : null;
      if (!tr) return;
    }
    markDiffRow(tr, mark.side, mark.no);
  }
  const next = stepRange(h.rows, mark, h.range, dir);
  const any = h.root.querySelector("tr[data-i]");
  if (!next || !any || !diffLinkCtx(any)) return;
  setDiffRange(any, { side: next.side, first: next.first, last: next.last }, true);
  // Keep the moving end in sight — after the repaint when one is a frame away.
  const end = { k: h.k, side: next.side, no: next.end };
  if (bandPending) bandPending.end = end;
  else showBandEnd(end);
}


// copyMarkLink is L in the diff (the TUI's L): the link of the marked range,
// else of the marked line — what the right-click menu offers on that row.
function copyMarkLink() {
  const h = markHere();
  const want = h && (h.range || h.mark);
  if (!want) {
    opLine("L copies the link of the marked line: click a line (shift+click or shift+↓ marks several)", false);
    return;
  }
  const side = h.range ? h.range.side : h.mark.side;
  if (h.range && rangeRows(h.rows, side, h.range.first, h.range.last).block.length < h.range.last - h.range.first + 1) {
    opLine(`lines ${h.range.first}-${h.range.last} are not all in this diff: no link names them`, true);
    return;
  }
  const no = h.range ? h.range.first : h.mark.no;
  const row = diffRowAt(h.root, side, no);
  const got = row ? diffRowLink(row, row.querySelector(side === "old" ? "td.no.l" : "td.no.r")) : null;
  if (!got) {
    opLine("this line has no gg:// link", true);
    return;
  }
  copyLink(got.link, linkDesc("file", got.path, ""));
}


// rangeKey takes the keyboard's range keys in the diff: shift+↓ / shift+↑
// mark, L copies the link. True when it acted.
function rangeKey(e) {
  if (state.layout !== "diff" || conflictPick || e.ctrlKey || e.metaKey || e.altKey) return false;
  if (!markHere()) return false; // an image, binary or empty diff: the keys keep their old meaning
  if (e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
    e.preventDefault(); // no page scroll, no text selection growing
    stepDiffRange(e.key === "ArrowDown" ? 1 : -1);
    return true;
  }
  if (e.key === "L") {
    e.preventDefault();
    copyMarkLink();
    return true;
  }
  return false;
}


// Shift+click on a LINE NUMBER extends the mark to a range of lines on that
// number's side — the browser's twin of the TUI's space / move / space. Only
// the number cell: shift+click on a changed row's code stays the staging
// selection, and the staging handlers skip this gesture (rangeGesture), so
// the two never fire together.
// (Matched by the table, not by #diff-body: the gesture's own repaint detaches
// the clicked row, and the handlers that run after it must still see it.)
function rangeGesture(e) {
  return e.shiftKey && !e.ctrlKey && !e.metaKey && !!e.target.closest && !!e.target.closest("table.diff td.no");
}
diffBodyEl().addEventListener("mousedown", (e) => {
  if (rangeGesture(e)) e.preventDefault(); // no text selection from the old caret
});
diffBodyEl().addEventListener("click", (e) => {
  if (!rangeGesture(e)) return;
  const td = e.target.closest("td.no");
  const tr = td.closest("tr[data-i]");
  const d = tr && rowDiff(tr);
  const r = d && d.rows ? d.rows[Number(tr.dataset.i)] : null;
  if (!r || !diffLinkCtx(tr)) return;
  const sec = state.stack ? tr.closest(".stk-file") : null;
  const mark = sec ? (state.stack.slots[Number(sec.dataset.k)] || {}).row : state.diffRow;
  // The side is the clicked number's — except where that says nothing: in the
  // one-text-column layouts a context row shows BOTH numbers for one line (a
  // plain click there marks the new side), and a changed row has an empty
  // cell for the side it lacks. There the range stays on the mark's side when
  // the row has a line on it, else on the row's own.
  const unified = tr.dataset.lno === undefined;
  const numOn = (sd) => (sd === "old" ? r.left_no : r.right_no);
  let side = td.classList.contains("l") ? "old" : "new";
  if (unified && mark && mark.side !== side && numOn(mark.side) && (tr.classList.contains("same") || !numOn(side))) side = mark.side;
  if (!numOn(side)) side = side === "old" ? "new" : "old";
  const no = numOn(side);
  if (!no) return;
  getSelection().removeAllRanges();
  const range = extendRange(mark, { side, no });
  // Nothing to extend: the clicked line becomes the mark (and no range).
  if (range.first === range.last && tr.dataset.no) return markDiffRow(tr, side, no);
  setDiffRange(tr, range);
});


// A click on a diff row marks it as the note anchor; a right-click on a ◆ row
// opens that note's own menu. The anchor is a NOTE affordance, so it follows
// notesArmed: on a comparison a marked row would promise a `c` that is inert.
// (The ◆ menu needs no guard — a comparison renders no ◆ rows to right-click.)
diffBodyEl().addEventListener("click", (e) => {
  // The gate is the clicked ROW's own file in a stack (each carries its own
  // address), and the single-file view's context otherwise — reading the
  // global one here would leave every row unmarkable inside a stack.
  if (rangeGesture(e)) return;
  const handle = e.target.closest(".notetitle[data-collapse]");
  // A note's link line opens what it points at (a reply's fix).
  const nl = e.target.closest(".notelink[data-link]");
  if (nl && getSelection().isCollapsed) {
    gotoNoteLink(nl.dataset.link);
    return;
  }
  if (!notesArmed(rowSlotCtx(handle || e.target.closest("tr")) || state.diffCtx)) return;
  // A note's title line is its fold handle.
  if (handle && getSelection().isCollapsed) {
    toggleNoteCollapsed(handle.dataset.collapse);
    return;
  }
  const tr = e.target.closest("tr[data-no]");
  if (!tr || !getSelection().isCollapsed) return; // don't re-anchor mid-selection
  const td = e.target.closest("td");
  const { side, no } = rowSideAndLine(tr, td);
  markDiffRow(tr, side, no);
});


diffBodyEl().addEventListener("contextmenu", (e) => {
  // A link inside a forge note keeps the BROWSER's menu (copy link address…).
  if (e.target.closest("a[href]")) return;
  // A reply block carries its own id inside the thread's row, so the menu
  // targets the exact note under the pointer (root or reply).
  const tr = e.target.closest("[data-note]");
  if (!tr || !tr.closest("tr.note")) {
    // Not a ◆ row. Two things can be offered here, independently: the text
    // the pointer sits in (when something is selected) and the line's gg://
    // link (only under notesArmed() — outside it the rows carry no data-side
    // / data-no at all, and a compare has no addressable target).
    const rows = [];
    // The selection is read NOW, into the closure: clicking the menu row
    // moves focus, and by the time act() runs getSelection() may be empty.
    // The line-number gutter is `user-select: none` (style.css td.no), so
    // what comes back is the code, not code interleaved with line numbers.
    const sel = window.getSelection();
    // One version's lines (diffSelectionText); a selection that touches no
    // line cell (a header's text) copies what the browser selected.
    const text = sel && !sel.isCollapsed && diffBodyEl().contains(sel.anchorNode) ? diffSelectionText() || sel.toString() : "";
    if (text) {
      rows.push({ label: "copy", act: () => copyText(text, "selection") });
    } else {
      // Nothing selected: offer the line the pointer is on. The cell under
      // the pointer, not the whole <tr> — a side-by-side row holds BOTH
      // versions of the line, and copying the pair glued together is never
      // what was meant. Its `td.no` sibling is not read, so no line number
      // rides along.
      const cell = e.target.closest("td.side");
      const line = cell ? cell.textContent : "";
      if (line) rows.push({ label: "copy line", act: () => copyText(line, "line") });
    }
    const row = e.target.closest("tr[data-no]");
    const got = row ? diffRowLink(row, e.target.closest("td")) : null;
    // Recorded like every other copy (Task 9): copyLink, never copyText.
    // The Desc names the FILE — a line link's row in `gg links` has to be
    // recognisable, and the line number is already in the link text.
    if (got)
      rows.push({
        label: got.label,
        act: () => copyLink(got.link, linkDesc("file", got.path, "")),
      });
    // Staging, on a selectable row: act on the selection, or on the hunk under
    // the pointer (GitKraken's two rows). They lead the menu — they are what a
    // right-click in a working-tree diff is for.
    const hkRow = e.target.closest("tr[data-hunk][data-hr]");
    if (hkRow) rows.unshift(...hunkMenuRows(hkRow));
    // The TUI's . menu row: offered wherever the pointer is, while the open
    // diff (or a loaded file of a stack) carries a thread.
    if (stackAllNotes().length) rows.push({ label: "List notes…", act: () => openNotesList() });
    // The TUI's . → Open in editor at line N: the right-clicked row's line.
    const edit = diffEditRow(row);
    if (edit) rows.push(edit);
    if (!rows.length) return; // nothing of our own to say: keep the browser's menu
    e.preventDefault();
    showCtxMenu(rows, e.clientX, e.clientY);
    return;
  }
  const n = findNote(tr.dataset.note);
  if (!n) return;
  e.preventDefault();
  showNoteMenu(n, e.clientX, e.clientY);
});

// showNoteMenu is a thread's (or one reply's) own menu, at x / y.
function showNoteMenu(n, x, y) {
  // A note has no address of its OWN: `gg://` names places, and a note id is
  // machine-local (internal/notes is a per-machine store), so it would mean
  // nothing on the machine the link is pasted into. What travels is the note's
  // ANCHOR — the line it hangs off — so "copy gg link to this note" yields the
  // same string the line under it would. It is built from state.diffCtx, never
  // from n.rev/n.path: inside a merge preview a note's rev is an older source
  // commit while the PLACE on screen is the pair, and the two menus must not
  // disagree about the same row. A reply carries its root's inherited
  // side/line on the wire (domain.ToWireNote), so it needs no special case.
  // The stacked view keeps no state.notes: a reply then falls back to its
  // parent id (threads are one level deep).
  const rootId = n.parent_id ? (state.notes.find((x) => (x.replies || []).some((r) => r.id === n.id)) || {}).id || n.parent_id : n.id;
  const foldRow = {
    label: (state.noteCollapsed.has(rootId) ? "Expand" : "Collapse") + " thread",
    hint: "z",
    act: () => toggleNoteCollapsed(rootId),
  };
  // A review's remark is read-only yet takes replies (n.replyable); a forge
  // thread takes neither, and GitHub owns its resolved state.
  const noteRows = [];
  if (!n.read_only) noteRows.push({ label: "Edit note", act: () => editNotePrompt(n) });
  if (!n.read_only || n.replyable) {
    noteRows.push({ label: "Reply…", act: () => replyNotePrompt(n) });
    noteRows.push({ label: "Reply with a link…", act: () => replyNotePrompt(n, true) });
  }
  if (n.source !== "forge" && !String(n.id).startsWith("forge:"))
    noteRows.push({ label: n.resolved ? "Reopen thread" : "Resolve thread", act: () => resolveNote(n, !n.resolved, rootId) });
  // Mark ▸ the part right-clicked (a root or a reply: each has its own
  // chips). Never a GitHub thread; not while a newer gg owns the notes file.
  if (!String(rootId).startsWith("forge:") && n.source !== "forge" && !featureDisabled("note-edits")) {
    noteRows.push({ sep: true }, { header: "Mark" });
    for (const s of ["agreed", "disagreed", "deferred"]) noteRows.push({ label: s, act: () => markNote(n, s) });
    noteRows.push({ label: "clear", act: () => markNote(n, "") }, { sep: true });
  }
  for (const l of noteLinks(n)) noteRows.push({ label: "Open link: " + l, act: () => gotoNoteLink(l) });
  // A review REMARK (its thread root is review:<id>:<n>) copies its review
  // link and its id — the link a plain line would give names the wrong
  // change for a range or working review.
  const remark = /^review:(.+):(\d+)$/.exec(String(rootId));
  if (remark) {
    noteRows.push(
      { label: "copy remark link", act: () => copyServerLink("/api/review/" + encodeURIComponent(remark[1]) + "/link?n=" + remark[2], "remark " + remark[2]) },
      // The id is checked like the link: a review deleted meanwhile has no
      // remark to answer, and the server says so.
      {
        label: "copy remark id",
        act: () =>
          getJSON("/api/review/" + encodeURIComponent(remark[1]) + "/remark-id?n=" + remark[2])
            .then((d) => copyText(d.id, "remark id " + d.id))
            .catch((e) => opLine("copy remark id: " + (e.message || e), true)),
      }
    );
  }
  // Copy note link (R13): a thread's own link, ?note=<id>, from the
  // domain's builder — a hand-written thread or a draft reply; a remark
  // keeps its remark link, a GitHub comment has none.
  if (!remark && n.source !== "forge" && !String(n.id).startsWith("forge:"))
    noteRows.push({ label: "Copy note link", act: () => copyServerLink("/api/notes/link?id=" + encodeURIComponent(n.id), "note " + n.id) });
  const nlink = remark ? "" : linkFor(state.repo, state.worktree, noteSlotCtx(n) || state.diffCtx, n.side, n.line);
  if (nlink)
    noteRows.push({
      label: "copy gg link to this note",
      act: () => copyLink(nlink, linkDesc("file", ((noteSlotCtx(n) || state.diffCtx) || {}).path || "", "")),
    });
  // Features add their own rows (prsend.js: sending to GitHub in a PR's diff).
  noteRows.push(...extraRows("note", { n, rootId, ctx: noteSlotCtx(n) || state.diffCtx }));
  noteRows.push(foldRow);
  noteRows.push({ label: "List notes…", act: () => openNotesList() });
  // A forge review comment is read-only: copy its place, fold it, nothing else.
  if (!n.read_only)
    noteRows.push(
      { sep: true },
      {
        label: n.parent_id ? "Remove reply" : "Remove note (and its replies)",
        danger: true,
        act: () => removeNote(n.id),
      }
    );
  showCtxMenu(noteRows, x, y);
}


// --- diff-pane navigation (the diff-header toolbar) ---

function activeFileList() {
  if (state.soloDiff) return []; // a standalone file diff has no list to step (the TUI's diff layer)
  return state.filesMode === "status" ? state.statusEntries : state.files;
}


// changeNavRows: what the ‹/› change buttons step over — conflict regions
// while the picker is open, else the rendered diff's change runs.
function changeNavRows() {
  if (conflictPick) return [...document.querySelectorAll("#cf-doc .cf-region")];
  return diffChangeBlocks();
}


// ---- content focus + keyboard scrolling ----------------------------------
// Opening a diff puts DOM focus on the pane (tabindex=-1 in index.html), so
// the wheel, space and the page keys scroll the diff — not the file row, the
// blame button or whatever the mouse left the focus on. The key handler
// below does not depend on that focus, though: in the diff layout the arrows
// and page keys always scroll the diff, wherever the focus sits.
function focusDiff() {
  if (focusTarget() !== "diff") return; // a diff arriving behind a focused list or its filter field
  const pane = $("diff-pane");
  if (document.activeElement !== pane) pane.focus({ preventScroll: true });
}

// scrollKey scrolls `el` for a navigation key (↑/↓ a step, PgUp/PgDn a page
// less one step so context carries over, Home/End the ends) and reports
// whether the key was one. The step is a few text rows — the TUI scrolls a
// line per arrow; a browser's own arrow scroll is about the same.
const SCROLL_STEP = 40;
function scrollKey(el, e) {
  let dy = null;
  switch (e.key) {
    case "ArrowDown": dy = SCROLL_STEP; break;
    case "ArrowUp": dy = -SCROLL_STEP; break;
    case "PageDown": dy = el.clientHeight - SCROLL_STEP; break;
    case "PageUp": dy = -(el.clientHeight - SCROLL_STEP); break;
    case "Home": el.scrollTop = 0; e.preventDefault(); return true;
    case "End": el.scrollTop = el.scrollHeight; e.preventDefault(); return true;
    default: return false;
  }
  el.scrollTop += dy;
  e.preventDefault();
  return true;
}

// --- diff edge step (pure; guarded against Go) ---
// edgeStep is home/end in a one-file diff (the TUI's file arm): away from the
// edge the key scrolls there; at it the first press arms a step to the
// previous / next file (a cue says so) and the next press takes it; with no
// file that way it says so. arm: 0 none, 1 next, -1 previous.
function edgeStep(key, atEdge, armed, hasFile) {
  const dir = key === "End" ? 1 : -1;
  if (!atEdge) return { scroll: true, arm: 0 };
  if (!hasFile) return { arm: 0, notice: dir > 0 ? "no next file" : "no previous file" };
  if (armed === dir) return { step: dir, arm: 0 };
  return { arm: dir, notice: dir > 0 ? "end again → next file" : "home again → previous file" };
}
// --- end diff edge step ---

// fileArm is the armed home/end file step; any other key drops it (keys.js).
let fileArm = 0;

function disarmFileStep() {
  fileArm = 0;
}

// diffEdgeKey is home/end in a one-file diff: edgeStep over the pane. A stack
// holds every file already (its home/end are the whole stack's ends), and a
// conflict picker has no file to step to.
function diffEdgeKey(e) {
  if (state.stack || conflictPick || (e.key !== "Home" && e.key !== "End")) return false;
  const el = $("diff-pane");
  if (e.key === "End") finishPaint(diffBodyEl()); // the file's end, not the painted part's
  const atEdge = e.key === "End" ? el.scrollTop + el.clientHeight >= el.scrollHeight - 2 : el.scrollTop <= 0;
  const list = activeFileList();
  const to = state.fileCursor + (e.key === "End" ? 1 : -1);
  const hasFile = to >= 0 && to < list.length;
  const a = edgeStep(e.key, atEdge, fileArm, hasFile);
  e.preventDefault();
  fileArm = a.arm;
  if (a.scroll) scrollKey(el, e);
  if (a.notice) opLine(a.notice, false);
  if (a.step) {
    stepFile(a.step);
    opLine("now: " + list[to].path, false);
  }
  return true;
}

// lineCursorKey is the TUI's j/k in a diff: the LINE CURSOR — the marked row
// c, E/R and L act on — moves one line on its side. With nothing marked it
// starts at the first changed row (where c lands). Lines a changes-only fold
// hides are stepped over. A diff whose rows carry no address (a comparison)
// has no cursor to move. True when it took the key.
function lineCursorKey(e) {
  if (state.layout !== "diff" || conflictPick || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return false;
  if (e.key !== "j" && e.key !== "k") return false;
  e.preventDefault();
  const h = markHere();
  if (!h) return true; // an image, binary or empty diff: no lines to walk
  if (!h.mark) {
    let mark = firstChangedRow(h.root);
    let tr = mark ? diffRowAt(h.root, mark.side, mark.no) : null;
    const ctx = tr && diffLinkCtx(tr);
    // A preview's old side is the merge base, which nothing can anchor on.
    if (ctx && mark.side === "old" && ctx.preview && !ctx.preview.pair) {
      mark = firstNewSideRow(h.root);
      tr = mark ? diffRowAt(h.root, mark.side, mark.no) : null;
    }
    if (!tr) return opLine("this diff's lines carry no address: there is no line cursor to move", false), true;
    markDiffRow(tr, mark.side, mark.no);
    keepRowInSight(tr);
    return true;
  }
  let at = h.mark;
  for (;;) {
    const next = stepRange(h.rows, at, null, e.key === "j" ? 1 : -1);
    if (!next) return true; // the file's first / last line
    const tr = diffRowAt(h.root, next.side, next.end);
    if (tr) {
      markDiffRow(tr, next.side, next.end);
      keepRowInSight(tr);
      return true;
    }
    at = { side: next.side, no: next.end };
  }
}

// diffScrollKey is the diff layout's arrow / page / home / end handling:
// scroll the diff (the TUI's ↑↓ scroll a line there); home/end at the
// file's edge step files (diffEdgeKey). j/k move the line cursor
// (lineCursorKey). A conflict picker in the pane scrolls the same way: it
// has no cursor of its own, and the keys must never fall through to the
// file list.
function diffScrollKey(e) {
  if (state.layout !== "diff") return false;
  if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return false;
  if (diffEdgeKey(e)) return true;
  // ←/→ pan the long lines in scroll mode (a stack: every file's bars)
  if (panBarsKey(state.stack ? $("diff-pane") : $("diff-hbars"), e)) return true;
  if (e.key === "End") finishPaint(diffBodyEl()); // the file's end, not the painted part's (a no-op under a picker)
  // a picker with its output pane scrolls #cf-doc, the pane itself is fixed
  return scrollKey(conflictPick && $("cf-out") ? $("cf-doc") : $("diff-pane"), e);
}


// ---- in-view search (the TUI's / @ ] [ in its diff view) -----------------
// The engine (inviewsearch.js) and the bar (searchbar.js) are shared with
// blame; this block is what the DIFF host owns: which lines are searched,
// how a hit is found in the rendered table, and where the reader "is".
const diffSearch = new Search();

// diffSearchLines lists the searchable text of the rendered items (folds
// skipped) in document order, keyed by the row's index into d.rows. A row
// whose two sides carry the same text (same) is searched on the RIGHT only —
// searching both would make ] stop twice on one piece of text — and painted
// in both columns; every other row is searched on each side it has a line on.
function diffSearchLines(items, ri) {
  const out = [];
  for (const r of items) {
    if (r.fold) continue;
    const i = ri(r);
    if (r.kind === "same") {
      out.push({ row: i, side: 1, text: r.right || "", fold: foldOf(r, 1) });
      continue;
    }
    if (r.left_no) out.push({ row: i, side: 0, text: r.left || "", fold: foldOf(r, 0) });
    if (r.right_no) out.push({ row: i, side: 1, text: r.right || "", fold: foldOf(r, 1) });
  }
  return out;
}

// foldOf is a row side's case fold, made once per row: a typed key re-finds
// over every line, and folding 13 000 lines again on each one was half of it.
const rowFolds = new WeakMap();
function foldOf(r, side) {
  let f = rowFolds.get(r);
  if (!f) rowFolds.set(r, (f = [null, null]));
  return f[side] || (f[side] = foldRunes((side ? r.right : r.left) || ""));
}

// ---- the hits' paint, near the screen (blame's windowPainter) --------------
// A typed key re-finds over every searched line — the count is the whole
// diff's (the whole stack's) — but redraws only the cells of rows within a
// screenful of the pane; the rest are redrawn when they scroll near. A full
// render (a new file, f, a resize, a notes refresh) still paints every hit
// itself; the painter then takes the rows as they stand.
let diffLinesNow = []; // the single diff's searched lines, from its last render
let diffRowEls = null; // the rendered tr[data-i] in #diff-body, in order
let diffRowKeys = []; // each one's search row (a stack keys its files apart)
let diffKeyIdx = new Map(); // search row → its tr indices (unified draws a pair as two)
let diffRowsDirty = true;

// A structural change to #diff-body (anything but a cell's own repaint) makes
// the painter take the rows again.
const ownPaint = (m) => m.target.nodeType === 1 && !!m.target.closest(".pan");
const diffBodyWatch = new MutationObserver((ms) => {
  if (ms.some((m) => !ownPaint(m))) diffRowsDirty = true;
});
diffBodyWatch.observe(diffBodyEl(), { childList: true, subtree: true });

function diffPaintRows() {
  // The observer reports late: a repaint right after a render must see it.
  if (diffBodyWatch.takeRecords().some((m) => !ownPaint(m))) diffRowsDirty = true;
  if (!diffRowsDirty) return diffRowEls;
  diffRowsDirty = false;
  const els = Array.from(diffBodyEl().querySelectorAll("table.diff tr[data-i]"));
  diffRowEls = els;
  diffRowKeys = els.map((tr) => {
    const sec = state.stack ? tr.closest(".stk-file") : null;
    return (sec ? Number(sec.dataset.k) * STACK_ROW_SPAN : 0) + Number(tr.dataset.i);
  });
  diffKeyIdx = new Map();
  diffRowKeys.forEach((k, i) => {
    const l = diffKeyIdx.get(k);
    if (l) l.push(i);
    else diffKeyIdx.set(k, [i]);
  });
  diffPaint.reset(els.length);
  // The render drew every hit of its time: those rows are painted already.
  const at = new Map(els.map((tr, i) => [tr, i]));
  for (const h of diffBodyEl().querySelectorAll("table.diff .hit")) {
    const i = at.get(h.closest("tr[data-i]"));
    if (i !== undefined) diffPaint.markPainted(i);
  }
  return diffRowEls;
}

// diffRowOf is the diff row a rendered tr draws.
function diffRowOf(i) {
  const tr = diffRowEls[i], n = Number(tr.dataset.i);
  if (!state.stack) return state.lastDiff && state.lastDiff.rows ? state.lastDiff.rows[n] : null;
  // The rows the section was DRAWN from: a kept slot re-fetching after a
  // refresh holds its new diff before its section is redrawn.
  const s = state.stack.slots[Number(tr.closest(".stk-file")?.dataset.k)];
  return s && s.drawnRows ? s.drawnRows[n] : null;
}

// paintDiffRow redraws tr i's text cells with the current hits — the cell
// renderCell drew in diffHTML, side for side (a same row's left cell shows
// the hits its right side was searched on).
function paintDiffRow(i) {
  const r = diffRowOf(i), key = diffRowKeys[i];
  if (!r) return 0;
  const on = !!diffSearch.query;
  let n = 0;
  for (const td of diffRowEls[i].querySelectorAll("td.side")) {
    const pan = td.querySelector(".pan");
    if (!pan) continue;
    const left = td.classList.contains("l");
    const hits = on ? diffSearch.hitsOn(key, left && r.kind !== "same" ? 0 : 1) : [];
    n += hits.length;
    if (left) pan.innerHTML = renderCell(r.left, r.left_spans, r.left_tok, "l", hits);
    else if (td.classList.contains("r")) pan.innerHTML = renderCell(r.right, r.right_spans, r.right_tok, "r", hits);
    else pan.innerHTML = renderCell(r.right, null, r.right_tok, "r", hits); // unified: a same row's one cell
  }
  return n;
}

const diffPaint = windowPainter({
  body: () => $("diff-pane"),
  rows: diffPaintRows,
  shown: () => !conflictPick,
  paint: paintDiffRow,
  hasHits: (i) => {
    const k = diffRowKeys[i];
    return diffSearch.byLine.has(k + ":0") || diffSearch.byLine.has(k + ":1");
  },
});
$("diff-pane").addEventListener("scroll", () => diffPaint.queue(), { passive: true });
window.addEventListener("resize", () => diffPaint.queue());

// repaintDiffHits repaints the hits near the screen after a re-find.
function repaintDiffHits() {
  diffPaintRows(); // take new rows first: the pass below then paints them all
  diffPaint.repaint();
}

// refindDiffHits is the single diff's search render: re-find over the lines
// the last render searched, repaint near the screen.
function refindDiffHits() {
  // No diff rows on screen (a notice, the review summary, a loading line in
  // #diff-body): nothing to find, whatever the last diff searched.
  const rows = diffPaintRows();
  diffSearch.refind(diffSearch.query && rows && rows.length ? diffLinesNow : []);
  repaintDiffHits();
}

// paintHitRows redraws the rows hit i lies on (a step may land far from the
// window, on rows painted for an older query or not at all).
function paintHitRows(i) {
  for (const j of hitRowIdx(i)) diffPaint.paintRow(j);
}

// hitRowIdx is the painted rows hit i lies on. A big single diff paints in
// chunks (diffpaint.js): a hit in a chunk not painted yet has its rows
// painted first, so a step can land anywhere.
function hitRowIdx(i) {
  if (i < 0 || i >= diffSearch.hits.length || !diffPaintRows()) return [];
  const key = diffSearch.hits[i].row;
  if (!diffKeyIdx.has(key) && !state.stack && isPainting(diffBodyEl())) {
    finishPaint(diffBodyEl());
    diffPaintRows();
  }
  return diffKeyIdx.get(key) || [];
}

// curHitEl is the current hit's (first) element on its own rows, or null.
function curHitEl() {
  return diffHitEls(diffSearch.cur)[0] || null;
}

// diffSearchHere is where the reader is when no hit is current: the first
// rendered row inside the pane's viewport (col -1 = before its text), so a
// typed query lands on the nearest hit from the screen, not from the top.
function diffSearchHere() {
  const pane = $("diff-pane").getBoundingClientRect();
  // The painted rows suffice (chunks paint from the top): finishing the
  // whole table here cost the first key a second on a large file.
  for (const tr of diffBodyEl().querySelectorAll("table.diff tr[data-i]")) {
    if (tr.getBoundingClientRect().bottom >= pane.top) return { row: Number(tr.dataset.i), side: 0, col: -1 };
  }
  return { row: 0, side: 0, col: -1 };
}

// diffHitEls are the elements one hit was rendered into (a hit split across
// syntax runs is several) — looked up on the hit's OWN rows: a row away from
// the screen may still carry an older query's paint, with the same data-h.
function diffHitEls(i) {
  const out = [];
  for (const j of hitRowIdx(i)) out.push(...diffRowEls[j].querySelectorAll(`.hit[data-h="${i}"]`));
  return out;
}

// goToDiffHit makes hit i current — moving the class, not re-rendering — and
// scrolls it into view; in scroll mode the side's pan bar is dragged so the
// hit's columns are on screen too (the TUI's panFor).
function goToDiffHit(i) {
  if (i < 0 || i >= diffSearch.hits.length) return;
  const was = diffSearch.cur;
  diffSearch.cur = i;
  paintHitRows(was); // the old current hit loses its outline…
  paintHitRows(i); // …and the new one is drawn, wherever it is
  const els = diffHitEls(i);
  if (!els.length) return;
  const el = els[0];
  el.scrollIntoView({ block: "center", inline: "nearest" });
  if (state.textMode !== "scroll") return;
  const td = el.closest("td.side");
  const pan = el.closest(".pan");
  if (!td || !pan) return;
  const side = td.classList.contains("l") ? "l" : "r";
  // In a stack each FILE pans on its own, so the bar is the section's own —
  // the pane-wide pair is hidden there and panning it would move nothing.
  const sec = el.closest(".stk-file");
  const bars = (sec && sec.querySelector(".stk-hbars")) || $("diff-hbars");
  const bar = bars.querySelector(`.hbar[data-side="${side}"]`) || bars.querySelector(".hbar");
  if (!bar) return;
  // The hit's x within the (translated) line, against the cell's width.
  const x = el.getBoundingClientRect().left - pan.getBoundingClientRect().left;
  const w = el.getBoundingClientRect().width;
  const cellW = td.clientWidth - 12;
  const cur = bar.scrollLeft;
  if (x < cur || x + w > cur + cellW) bar.scrollLeft = Math.max(0, x - Math.floor(cellW / 3));
}

// The bar: typing re-renders the diff — the render is what re-finds, over
// the rows it actually paints — keeping the scroll position, then lands on
// the current hit; esc restores the pane's scroll and pan.
// The conflict picker's rows (the TUI's / @ ] [ in its hunk picker): its
// text blocks and side lines (the text, not the [ ] tick), searched and
// painted in place over whatever they hold now (a tick repaint only touches
// the tick).
function cfSearchRows() {
  return Array.from(document.querySelectorAll("#cf-doc pre.cf-text, #cf-doc .cf-ln .cf-lt"));
}

function cfSearchRender() {
  const rows = cfSearchRows();
  for (const el of rows) {
    for (const h of el.querySelectorAll(".hit")) h.replaceWith(document.createTextNode(h.textContent));
    el.normalize();
  }
  diffSearch.refind(rows.map((el, i) => ({ row: i, side: 0, text: el.textContent })));
  if (!diffSearch.query) return;
  rows.forEach((el, i) => {
    const spans = diffSearch.hitsOn(i, 0);
    if (spans.length) paintRow(el, spans);
  });
}

function cfSearchHere() {
  const top = $("diff-pane").getBoundingClientRect().top;
  const rows = cfSearchRows();
  for (let i = 0; i < rows.length; i++) if (rows[i].getBoundingClientRect().bottom >= top) return { row: i, side: 0, col: -1 };
  return { row: 0, side: 0, col: -1 };
}

function cfSearchGoTo(i) {
  if (i < 0 || i >= diffSearch.hits.length) return;
  for (const el of document.querySelectorAll("#cf-doc .hit.cur")) el.classList.remove("cur");
  diffSearch.cur = i;
  const els = document.querySelectorAll(`#cf-doc .hit[data-h="${i}"]`);
  for (const el of els) el.classList.add("cur");
  if (els[0]) els[0].scrollIntoView({ block: "center", inline: "nearest" });
}

const diffSearchBar = bindSearchBar("diff-search", {
  search: diffSearch,
  here: () => (conflictPick ? cfSearchHere() : state.stack ? stackSearchHere() : diffSearchHere()),
  // Stacked, the count is over the WHOLE stack and a trailing + says files
  // are still unsearched — ] steps into them (design D1).
  count: () => {
    const c = diffSearch.count();
    if (!c || !state.stack) return c;
    return unsearchedSlots() > 0 ? c + "+" : c;
  },
  // Stacked, a step may have to unfold and fetch a file to reach a hit, which
  // the bar's own synchronous stepHit cannot do.
  step: (delta) => {
    if (!state.stack || conflictPick) return false;
    stackHitStep(delta);
    return true;
  },
  origin: () => {
    const bars = $("diff-hbars");
    const pan = {};
    for (const b of bars.querySelectorAll(".hbar")) pan[b.dataset.side] = b.scrollLeft;
    return { top: $("diff-pane").scrollTop, pan };
  },
  restore: (o) => {
    $("diff-pane").scrollTop = o.top;
    for (const b of $("diff-hbars").querySelectorAll(".hbar")) if (o.pan[b.dataset.side] != null) b.scrollLeft = o.pan[b.dataset.side];
  },
  render: () => (conflictPick ? cfSearchRender() : state.stack ? refindStack(false) : refindDiffHits()),
  goTo: (i) => (conflictPick ? cfSearchGoTo(i) : goToDiffHit(i)),
  focus: focusDiff, // enter hands the keys back to the CONTENT, not the body
});

// diffSearchKey is the diff layout's first refusal on a bare key: / and @
// open a search, ] and [ step a kept one, esc clears a kept one (and
// reports it, so the caller's esc does not ALSO leave the diff). Anything
// else — and everything while neither a diff nor the conflict picker is
// open — is not the search's.
function diffSearchKey(e) {
  // state.lastDiff is null while a STACK is up — the stack is the open diff
  // there, and it searches every file of itself (design §11 item 2); the
  // conflict picker is searched over its own rows (cfSearchRender).
  if (state.layout !== "diff" || (!state.lastDiff && !state.stack && !conflictPick)) return false;
  if (e.ctrlKey || e.metaKey || e.altKey) return false;
  if (e.key === "/" || e.key === "@") {
    e.preventDefault(); // the browser's quick-find, and the key must not land in the input
    diffSearchBar.open(e.key === "@");
    return true;
  }
  if (e.key === "]" || e.key === "[") {
    if (!diffSearch.query) return false;
    e.preventDefault();
    diffSearchBar.step(e.key === "]" ? 1 : -1);
    return true;
  }
  if (e.key === "Escape" && diffSearch.active()) {
    diffSearchBar.clear();
    return true;
  }
  return false;
}


// ---- go to line (spec 2026-10-23-go-to-line) --------------------------------
// gotoDiffKey is : in the diff layout (one file or a stack).
function gotoDiffKey(e) {
  if (e.key !== ":" || e.ctrlKey || e.metaKey || e.altKey) return false;
  if (state.layout !== "diff" || (!state.lastDiff && !state.stack) || conflictPick) return false;
  // A diff still loading, failed, binary or an image pair has no numbered
  // rows yet — and state.lastDiff may still be the previous file's.
  if (!state.stack && !diffBody().querySelector("tr[data-no]")) return false;
  e.preventDefault(); // the key must not land in the prompt it opens
  openGotoLine(gotoDiffLine);
  return true;
}

// gotoDiffLine lands line n of the diff's file (stacked: the file the cursor
// is in) — the new side's numbers, the old side's for a deleted file. A line
// the diff shows is marked in place; one it hides opens the newer version in
// the viewer when newerSrc names it (the working tree or a commit), else the
// fold hiding it opens. Past the end lands on the last line and says so.
async function gotoDiffLine(n) {
  const st = state.stack;
  const slot = st ? st.slots[st.anchor] : null;
  if (st && !slot) return;
  // A folded or unread file has no rows yet: its sides, its length and its
  // note context all come with them. k is the file asked in: the anchor
  // follows the reader's scroll while it loads.
  const k = st ? st.slots.indexOf(slot) : -1;
  if (st && (slot.collapsed || slot.load !== "ok") && !(await readyStackSlot(st, k))) {
    if (state.stack === st) opLine("line " + n + " is not in " + slot.path + "'s diff", false);
    return;
  }
  const ctx = st ? slot.ctx || rowLinkCtx(slot.f) : diffLinkCtx(null);
  const path = st ? slot.path : (ctx && ctx.path) || "";
  const rows = (st ? (slot.diff || {}).rows : (state.lastDiff || {}).rows) || [];
  const side = rows.length && !rows.some((r) => r.right_no) ? "old" : "new";
  const land = (tr, no) => {
    markDiffRow(tr, side, no);
    tr.scrollIntoView({ block: "center" });
  };
  const root = st ? sectionEl(k) : diffBody();
  const tr = root && diffRowAt(root, side, n);
  if (tr) return land(tr, n);
  const src = side === "new" ? newerSrc(ctx) : null;
  if (src) return openViewer({ ...src, path, line: n });
  const last = rows.reduce((m, r) => Math.max(m, (side === "new" ? r.right_no : r.left_no) || 0), 0);
  if (last && n > last) {
    opLine("line " + n + " is past the end of " + path + " (" + last + " lines)", false);
    n = last;
  }
  if (st) {
    if (!(await landStackLine(path, side, n))) opLine("line " + n + " is not in " + path + "'s diff", false);
    return;
  }
  const shown = revealDiffRow(side, n);
  if (shown) return land(shown, n);
  opLine("line " + n + " is not in " + path + "'s diff", false);
}

registerHelp({
  key: ": · go to line",
  html:
    "in a diff: type a line number and <b>enter</b> — a line the diff shows is marked and centred; one the " +
    "<b>changes only</b> view hides opens the file at that line in the viewer when the diff's newer side is " +
    "the working tree or a commit (<b>esc</b> comes back), otherwise the hidden run unfolds; stacked, the line " +
    "is the cursor file's; past the end lands on the last line. Also in the file viewer, blame and file history",
});


function updateDiffNav() {
  const list = activeFileList();
  $("prev-file").disabled = list.length === 0 || state.fileCursor <= 0;
  $("next-file").disabled = list.length === 0 || state.fileCursor >= list.length - 1;
  // In a stack a change may sit in a file not read yet: the step opens it.
  // While a big diff is still painting, its data says whether it has
  // changes — asking the rows would finish the paint on every open.
  // A stack's slots paint in chunks too: its loaded diffs' data answers.
  const painting = !state.stack && !conflictPick && isPainting(diffBodyEl()) && state.lastDiff;
  const changed = (d) => (d.rows || []).some((r) => r.kind !== "same");
  const any = painting
    ? changed(state.lastDiff)
    : state.stack && !conflictPick
      ? state.stack.slots.some((s) => s.diff && changed(s.diff)) || unsearchedSlots() > 0
      : changeNavRows().length > 0;
  $("prev-change").disabled = !any;
  $("next-change").disabled = !any;
  $("hist-btn").disabled = $("blame-btn").disabled = !state.diffCtx;
  // rendered: offered for a markdown or HTML file only (in a stack: the file being read)
  const md = mdDiffSrc();
  $("md-btn").classList.toggle("hidden", !md || !renderedKind(md.path));
}

// mdDiffSrc is the diff being read and its path, for the rendered view (M):
// the open diff, or in a stack the file the reader is in. The path is the
// DIFF's own (the URL it was read from), never a list's cursor: a step to
// another file leaves the last diff in state.lastDiff until the new one
// lands. diff is null while it loads; why is a refusal already known. null
// when no file's diff is on screen.
function mdDiffSrc() {
  const na = "rendered view: not available for this diff";
  if (conflictPick || state.layout !== "diff") return null;
  if (state.stack) {
    const st = state.stack;
    const s = st.slots[st.anchor];
    if (!s || !s.path) return null; // a review's Summary is being read, not a file
    if (s.load === "error") return { path: s.path, diff: null, why: na };
    return { path: s.path, diff: s.diff || null };
  }
  // What the pane shows decides: a notice in place of the table means the
  // last diff is not (yet) the one on screen.
  const note = diffBodyEl().querySelector(":scope > .notice");
  const shown = note ? note.textContent : "";
  const ctxPath = (state.diffCtx && state.diffCtx.path) || "";
  if (shown.startsWith("loading")) return ctxPath ? { path: ctxPath, diff: null } : null;
  const d = state.lastDiff;
  if (!d || shown.startsWith("error:")) return ctxPath ? { path: ctxPath, diff: null, why: na } : null;
  const path = diffPathOf(d);
  return path ? { path, diff: d } : null;
}

// mdNoteHost is what the rendered view reads and does through the diff under
// it: it stores no notes and writes none itself. live() is the file being
// read NOW — the view checks it against the one it was opened on before every
// write, so a note never lands on another file or on lines of an older text.
const mdNoteHost = {
  live() {
    const src = mdDiffSrc();
    const ad = activeDiff();
    return { path: src ? src.path : "", diff: src ? src.diff : null, ctx: ad.ctx || null, notes: ad.notes || [], ad };
  },
  armed: (ctx) => notesArmed(ctx) && !!noteQuery(ctx),
  boxHTML: noteThreadHTML,
  shown: noteShown,
  addAt: addNoteAt,
  edit: (n) => editNotePrompt(n),
  reply: (n) => replyNotePrompt(n),
  fold: (id) => toggleNoteCollapsed(id),
  agents: () => toggleNotesAgent(),
  menu: showNoteMenu,
  openLink: gotoNoteLink,
  find: findNote,
};

// openRenderedDiff is M and the rendered button: the markdown file being read,
// rendered (mddiff.js) — or the reason it cannot be.
function openRenderedDiff() {
  const src = mdDiffSrc();
  if (!src) return opLine(mdDiffRefusal(null), true);
  return openMdDiff({ ...src, step: stepRendered }, () => {
    const now = mdDiffSrc();
    return !!now && now.diff === src.diff;
  }, mdNoteHost);
}

// stepRendered is N / P in the rendered view over this pane (the TUI's): the
// next / previous row of the file list that can be rendered opens, and its
// diff is shown rendered once it is on screen — at once in a stack that has
// read it, else when its paint lands (landStepRendered). false: no such row.
// The view closes first: its notes and cursor are the file's it was opened on.
//
// Between the close and the next view no layer holds the keys, and the page's
// own P is push: renderedStepPending() tells the key router (keys.js) to drop
// N / P meanwhile. A step that never lands (esc on the loading diff) is
// forgotten after stepWait, so a later open of that row is not rendered unasked.
let stepWant = null; // {i, path, was, at}: the row stepped to, the diff shown before, when
let stepOpening = false; // the stepped file's rendered text is being fetched
const stepWait = 8000;
const stepLive = () => !!stepWant && Date.now() - stepWant.at < stepWait;
const renderedStepPending = () => stepOpening || stepLive();
function stepRendered(dir) {
  const list = activeFileList();
  // a conflicted row opens the resolver, not a diff: passed over, like the TUI's list
  const ok = (f) => renderedKind(f.path || "") && f.section !== "conflicts";
  let i = state.fileCursor + dir;
  while (i >= 0 && i < list.length && !ok(list[i])) i += dir;
  if (i < 0 || i >= list.length) return false;
  const was = (mdDiffSrc() || {}).diff || null;
  closeMdDiff();
  stepWant = { i, path: list[i].path, was, at: Date.now() };
  Promise.resolve(openFile(i)).then(landStepRendered, () => (stepWant = null));
  return true;
}
function landStepRendered() {
  const w = stepWant;
  if (!w) return;
  // the reader went elsewhere meanwhile, or the open never landed: the step is theirs no more
  if (!stepLive() || w.i !== state.fileCursor || conflictPick || state.layout !== "diff") return void (stepWant = null);
  const src = mdDiffSrc();
  if (!src || src.path !== w.path || (src.diff && src.diff === w.was) || (!src.diff && !src.why)) return; // not on screen yet
  stepWant = null;
  stepOpening = true;
  // a diff that cannot be rendered stays the source diff, with the reason
  Promise.resolve(openRenderedDiff()).finally(() => (stepOpening = false));
}
document.addEventListener("gg:diffpaint", landStepRendered);


function stepFile(delta) {
  const list = activeFileList();
  const i = state.fileCursor + delta;
  if (i < 0 || i >= list.length) return;
  openFile(i);
}


// diffChangeBlocks returns the first row of each contiguous non-"same" run
// in the rendered diff table (add/del/change rows; a unified changed pair
// renders del+add adjacent — still one run). Derived from the live DOM so
// it survives any render mode (side-by-side, unified, single-column).
// root is the element the walk happens in: the whole diff pane, or ONE file's
// section inside a stack (noteScope) when the gesture belongs to a file.
function diffChangeBlocks(root = null) {
  // Note rows are not diff rows: they carry neither "same" nor a change kind,
  // so without this filter every ◆ row would read as the start of a change
  // block and the ‹/› stepper would walk the notes instead of the changes.
  const rows = (root || diffBody()).querySelectorAll("table.diff tr:not(.note)");
  const blocks = [];
  let inBlock = false;
  rows.forEach((tr) => {
    const change = !tr.classList.contains("same");
    if (change && !inBlock) blocks.push(tr);
    inBlock = change;
  });
  return blocks;
}


// changeStepTarget is the change a ‹/› step lands on — the TUI's
// reseatFromViewport. tops are the changes' first-row tops, [top, bottom) the
// pane. With the change last stepped to (cur) on screen it is the plain ±1;
// once a free scroll left it off screen (or nothing was stepped yet), › takes
// the first change at or below the pane's top and ‹ the last one above it, so
// the step never jumps back to where the reader was. No wrap: past the ends
// it stays on the last / first change. -1 = no changes.
function changeStepTarget(tops, cur, top, bottom, delta) {
  const n = tops.length;
  if (!n) return -1;
  if (cur >= 0 && cur < n && tops[cur] >= top && tops[cur] < bottom) {
    return Math.max(0, Math.min(n - 1, cur + delta));
  }
  let seat = tops.findIndex((t) => t >= top);
  if (seat < 0) seat = n;
  if (delta > 0) return seat < n ? seat : n - 1;
  return seat > 0 ? seat - 1 : 0;
}


// stackHuntSlots lists, in stepping order, the stack files a change step must
// open before it may land on target file `to` (null: no change is left that
// way in the rendered rows): those strictly between `from` and `to` whose
// rows are not in the document — hole[k] is true for a folded or never-read
// file that can hold changes. withFrom counts `from` itself: a step down from
// the viewport whose top sits on an unread file must read that file first.
function stackHuntSlots(hole, from, to, delta, withFrom) {
  const step = delta > 0 ? 1 : -1;
  const out = [];
  for (let k = withFrom ? from : from + step; k >= 0 && k < hole.length; k += step) {
    if (to !== null && (step > 0 ? k >= to : k <= to)) break;
    if (hole[k]) out.push(k);
  }
  return out;
}


// landChange puts a change row in the middle of the pane and flashes it.
function landChange(tr) {
  tr.scrollIntoView({ block: "center" });
  tr.classList.add("flash");
  setTimeout(() => tr.classList.remove("flash"), 600);
}


function stepChange(delta) {
  // A stack reads its files lazily: stackChangeStep opens the folded or unread
  // files on the way (stackview.js).
  if (state.stack && !conflictPick) return stackChangeStep(delta);
  const blocks = changeNavRows();
  if (!blocks.length) return;
  // The conflict picker steps its regions from its own index: its output
  // pane scrolls apart from them, so the viewport names no single place.
  let i;
  if (conflictPick) {
    i = Math.max(0, Math.min(blocks.length - 1, state.diffBlockIdx + delta));
  } else {
    const pane = $("diff-pane").getBoundingClientRect();
    const tops = blocks.map((tr) => tr.getBoundingClientRect().top);
    i = changeStepTarget(tops, state.diffBlockIdx, pane.top, pane.bottom, delta);
  }
  state.diffBlockIdx = i;
  const tr = blocks[i];
  landChange(tr);
  if (conflictPick && tr.dataset.b != null) {
    // The output pane follows: scroll the region's contribution (its own
    // scroll container, so the pick area is unaffected) and flash it too.
    const seg = document.querySelector(`#cf-out-body .cf-out-region[data-b="${tr.dataset.b}"]`);
    if (seg) {
      seg.scrollIntoView({ block: "center" });
      seg.classList.add("flash");
      setTimeout(() => seg.classList.remove("flash"), 600);
    }
  }
}


$("prev-file").addEventListener("click", () => stepFile(-1));

$("next-file").addEventListener("click", () => stepFile(1));

$("prev-change").addEventListener("click", () => stepChange(-1));

$("next-change").addEventListener("click", () => stepChange(1));


// ---- line staging, GitKraken's model ---------------------------------------
// In a working-tree diff the reader SELECTS rows and then acts on them, and
// every action is immediate — there is no pick-then-apply step:
//
//   click            select this row (and only it)
//   ctrl/cmd-click   add or remove this row
//   shift-click      select from the last clicked row to this one
//   right-click      Stage selected lines / Stage hunk (the unstaged diff),
//                    Unstage selected lines / Unstage hunk (the staged diff)
//
// The unit is the ROW, because that is what a side-by-side diff shows: a
// modified row is ONE change (its old line replaced by its new one) whichever
// cell is clicked, a removed-only row is its old line, an added-only row its
// new line. Staging half of a modified row would put both lines, or neither,
// into the index — so it is not offered.
//
// The server tags every eligible row with its hunk ("hunk") and its ordinal
// inside it ("hr"), in BOTH lanes (d.hunks.lane): the unstaged diff stages,
// the staged diff (HEAD → index) unstages. Selections are positional against
// the bytes the server hashed, so after every action the diff is re-read.

let diffHunks = null; // {path, hash, lane, count, sel: Set<"hunk:row">} while an eligible diff is open


// hunkEligible: a tracked file with an unstaged change (stage its rows) or a
// staged one (unstage them). Untracked, conflicted and newly added files are
// whole-file only; the server refuses to tag them anyway.
function hunkEligible(f) {
  return !!f && f.kind === "tracked" && (f.section === "changes" || f.section === "staged");
}


function clearDiffHunks() {
  diffHunks = null;
  conflictPick = null;
  renderResolveBar();
}


// hunkState builds the per-file state from a diff's tags.
function hunkState(path, h) {
  return { path, hash: h.hash, lane: h.lane || "unstaged", count: h.count, sel: new Set() };
}


const rowKey = (hunk, row) => hunk + ":" + row;


// taggedRows is every selectable row of one file's table, in document order —
// what a shift-click range walks.
function taggedRows(scope) {
  return [...(scope && scope.el ? scope.el : diffBody()).querySelectorAll("tr[data-hunk][data-hr]")];
}


// fileOf resolves a clicked row to its file's staging state: the row's own
// slot in a stack, the single open diff otherwise.
function fileOf(tr) {
  const slot = hunkSlotAt(tr);
  if (slot) return slot;
  return diffHunks ? { hunks: diffHunks, el: diffBody() } : null;
}


// paintHunkSel marks the selected rows of one file (every row, both cells —
// the row is the unit).
function paintHunkSel(scope) {
  const v = scope ? scope.hunks : diffHunks;
  taggedRows(scope).forEach((tr) => {
    tr.classList.toggle("hk-sel", !!v && v.sel.has(rowKey(tr.dataset.hunk, tr.dataset.hr)));
  });
}


// ONE selection spans everything on screen — every file of a stack, which
// reads as one document (user ruling 2026-09-24). Each file still keeps its
// own share (scope.hunks.sel, positional against ITS bytes); the pieces below
// treat the shares as one. A row's id is "<file>\u0001<hunk>:<row>".
const ROW_SEP = "\u0001";
let rowAnchor = null; // the row id a shift-click ranges from
let preClickSel = null; // the selection as it stood before a click sequence's first click


// scopeId names a file of the selection: its stack slot, or the single diff
// by lane + path (a stale anchor from another file must not match here).
function scopeId(scope) {
  return scope.slot ? scope.slot.key : scope.hunks.lane + "\u0000" + scope.hunks.path;
}


// rowScopes is every file with selectable rows, in the order shown.
function rowScopes() {
  if (state.stack) return hunkSlots();
  return diffHunks ? [{ hunks: diffHunks, el: diffBody() }] : [];
}


// selectionOrder is every selectable row on screen, in document order.
function selectionOrder() {
  const out = [];
  for (const sc of rowScopes()) {
    if (!sc.el) continue;
    const id = scopeId(sc);
    for (const tr of taggedRows(sc)) out.push({ id: id + ROW_SEP + rowKey(tr.dataset.hunk, tr.dataset.hr), lane: sc.hunks.lane, tr });
  }
  return out;
}


function currentSelection() {
  const sel = new Set();
  for (const sc of rowScopes()) for (const key of sc.hunks.sel) sel.add(scopeId(sc) + ROW_SEP + key);
  return { sel, anchor: rowAnchor };
}


// applySelection hands each file its share of a selection and repaints.
function applySelection(s) {
  for (const sc of rowScopes()) {
    const pre = scopeId(sc) + ROW_SEP;
    sc.hunks.sel = new Set([...s.sel].filter((id) => id.startsWith(pre)).map((id) => id.slice(pre.length)));
    paintHunkSel(sc);
  }
  rowAnchor = s.anchor;
}


function selectionSize() {
  return rowScopes().reduce((n, sc) => n + sc.hunks.sel.size, 0);
}


// clearRowSelection empties the selection; false when there was none (so Esc
// falls through to what it does otherwise).
function clearRowSelection() {
  rowAnchor = null;
  if (!selectionSize()) return false;
  applySelection({ sel: new Set(), anchor: null });
  return true;
}


// selectStep applies one click to the selection. order is every selectable
// row in document order ({id, lane}), at the clicked one. Plain click: that
// row alone; ctrl/cmd: toggle it; shift: the range from the anchor, across
// files (ctrl+shift adds the range). A selection holds ONE lane: stage and
// unstage never mix. Pure — the guard imports it.
function selectStep(order, cur, at, mods) {
  const hit = order[at];
  const laneOf = new Map(order.map((r) => [r.id, r.lane]));
  let sel = new Set([...cur.sel].filter((id) => laneOf.get(id) === hit.lane));
  const a = cur.anchor == null ? -1 : order.findIndex((r) => r.id === cur.anchor);
  if (mods.shift && a >= 0 && order[a].lane === hit.lane) {
    if (!mods.ctrl) sel = new Set();
    for (let i = Math.min(a, at); i <= Math.max(a, at); i++) if (order[i].lane === hit.lane) sel.add(order[i].id);
    return { sel, anchor: cur.anchor };
  }
  if (mods.ctrl) {
    if (sel.has(hit.id)) sel.delete(hit.id);
    else sel.add(hit.id);
  } else {
    sel = new Set([hit.id]);
  }
  return { sel, anchor: hit.id };
}


// clickRow applies a click on a selectable row.
function clickRow(tr, mods) {
  const order = selectionOrder();
  const at = order.findIndex((r) => r.tr === tr);
  if (at < 0) return;
  applySelection(selectStep(order, currentSelection(), at, mods));
}


// A drag over the diff copies ONE version: the side it started on (plan 4d).
// The side is stamped on #diff-body at mousedown, before the browser starts
// its selection, so style.css can make the other side, the file headers and
// the fold / note rows unselectable — the highlight then shows exactly what
// a copy will hold. A unified context cell has no side and counts as new.
diffBodyEl().addEventListener("mousedown", (e) => {
  if (e.button !== 0 || e.shiftKey || e.ctrlKey || e.metaKey) return;
  const td = e.target.closest("td.side");
  if (td) diffBodyEl().dataset.selside = td.classList.contains("l") ? "l" : "r";
  else delete diffBodyEl().dataset.selside;
});


// diffSelectionText is the copy payload of the page's text selection over
// #diff-body: every line cell the selection touches, clipped to it, handed to
// sideCopyText. ALL ranges are read — a browser may split a selection
// around unselectable content. A cell only reached by a range's edge with nothing
// selected in it (a drag that ends at column 0 of the next line) is not a
// line of the copy.
function diffSelectionText() {
  const sel = getSelection();
  if (!sel || sel.isCollapsed) return "";
  const ranges = [];
  for (let i = 0; i < sel.rangeCount; i++) ranges.push(sel.getRangeAt(i));
  const cells = [];
  for (const td of diffBody().querySelectorAll("tr[data-i]:not(.fold) td.side")) {
    let text = "";
    let hit = false;
    for (const r of ranges) {
      if (!r.intersectsNode(td)) continue;
      const c = document.createRange();
      c.selectNodeContents(td);
      const edge = td.contains(r.startContainer) || td.contains(r.endContainer);
      if (td.contains(r.startContainer)) c.setStart(r.startContainer, r.startOffset);
      if (td.contains(r.endContainer)) c.setEnd(r.endContainer, r.endOffset);
      const part = c.toString();
      if (!part && edge) continue;
      text += part;
      hit = true;
    }
    if (!hit) continue;
    const tr = td.parentElement;
    const side = td.classList.contains("l") ? "l" : td.classList.contains("r") ? "r" : "";
    const kind = ["add", "del", "change"].find((k) => tr.classList.contains(k)) || "same";
    cells.push({ side, kind, text });
  }
  return sideCopyText(cells, diffBodyEl().dataset.selside || "r");
}


// ctrl+c (and the browser's own Copy) over the diff copies one version too.
document.addEventListener("copy", (e) => {
  const sel = getSelection();
  if (!sel || sel.isCollapsed || !diffBodyEl().contains(sel.anchorNode)) return;
  const text = diffSelectionText();
  if (!text) return; // no line cell touched: the browser's own copy
  e.clipboardData.setData("text/plain", text);
  e.preventDefault();
});


// A shift / ctrl click selects ROWS, not text: the browser would otherwise
// extend its own text selection from the previous click, and the plain-click
// guard below would read that as a drag.
diffBodyEl().addEventListener("mousedown", (e) => {
  if (!(e.shiftKey || e.ctrlKey || e.metaKey)) return;
  if (e.target.closest("tr[data-hunk][data-hr]")) e.preventDefault();
});


diffBodyEl().addEventListener("click", (e) => {
  if (rangeGesture(e)) return; // a line-number shift+click marks a range, never a staging row
  const tr = e.target.closest("tr[data-hunk][data-hr]");
  if (!tr) return;
  // a double-click's first click reselects; the double-click acts on what
  // was selected BEFORE it
  if (e.detail <= 1) preClickSel = currentSelection().sel;
  const modified = e.shiftKey || e.ctrlKey || e.metaKey;
  // a plain click that ends a text drag is a copy gesture, not a selection
  if (!modified && !getSelection().isCollapsed) return;
  if (modified) getSelection().removeAllRanges();
  clickRow(tr, { shift: e.shiftKey, ctrl: e.ctrlKey || e.metaKey });
});


// A click anywhere that is not a selectable row clears the selection — the
// context lines, the header, the file list, any other pane. The menu's own
// rows are exempt (a staging row clears it itself, "copy line" must not).
// CAPTURE phase: the menu empties itself in its own click handler, and a
// detached button no longer finds #ctx-menu above it.
document.addEventListener(
  "click",
  (e) => {
    if (e.button !== 0) return;
    // A text drag ends in a click wherever the pointer was released: that is
    // a copy gesture, not a click outside (plan 4d, D4). A double-click's
    // second click (detail 2) has selected a word and still clears.
    if (e.detail <= 1 && !getSelection().isCollapsed && diffBodyEl().contains(e.target)) return;
    if (rangeGesture(e)) return; // marking a range of lines leaves the staging selection alone
    if (e.target.closest && e.target.closest("tr[data-hunk][data-hr], #ctx-menu")) return;
    clearRowSelection();
  },
  true
);


// optimisticRows is what a working-tree diff WILL look like once the rows in
// `keys` ("hunk:row") are staged (lane "unstaged") or unstaged (lane
// "staged") — the prediction the UI shows before the server answers, so the
// action feels instant. Staging moves the working-tree line into the index:
// a modified or added row becomes context, a removed row disappears.
// Unstaging moves HEAD's line back into the index: a modified or removed row
// becomes context, an added row disappears. Only the INDEX side's line
// numbers move (left when staging, right when unstaging). Every row loses its
// hunk tags: they name the bytes the server hashed BEFORE the action, and the
// re-read that follows re-tags the file. Pure — the guard imports it.
function optimisticRows(rows, lane, keys) {
  const stage = lane !== "staged";
  const out = [];
  for (const r of rows) {
    const { hunk, hr, hl, hw, ...base } = r;
    const hit = hunk != null && hr != null && keys.has(hunk + ":" + hr);
    if (!hit) {
      out.push(base);
      continue;
    }
    if (stage) {
      if (r.kind === "del") continue; // the index drops the line
      out.push({ ...base, kind: "same", left: r.right, left_tok: r.right_tok, left_spans: null, right_spans: null });
    } else {
      if (r.kind === "add") continue; // the index drops the line
      out.push({ ...base, kind: "same", right: r.left, right_tok: r.left_tok, left_spans: null, right_spans: null });
    }
  }
  // Renumber the index side from where the file's numbering starts.
  const side = stage ? "left_no" : "right_no";
  const first = rows.find((r) => r[side]);
  let n = first ? first[side] - 1 : 0;
  for (const r of out) {
    const present = stage ? r.kind !== "add" : r.kind !== "del";
    r[side] = present ? ++n : 0;
  }
  return out;
}


// selectionWire turns a selection into the /api/stage-hunks blocks: per hunk,
// the rows picked.
function selectionWire(v) {
  const by = new Map();
  for (const key of v.sel) {
    const [h, r] = key.split(":").map(Number);
    if (!by.has(h)) by.set(h, []);
    by.get(h).push(r);
  }
  return [...by].sort((a, b) => a[0] - b[0]).map(([block, rows]) => ({ block, rows: rows.sort((x, y) => x - y) }));
}


// stageJobs stages (or, in the staged diff, unstages) rows of one or more
// files — one job per file ({scope, blocks, keys}: keys are the rows acted on,
// "hunk:row", blocks the wire) — and the SCREEN moves first: every file's
// predicted diff (optimisticRows) is painted at once, then ONE request stages
// them all (every git call is slow on a /mnt drive: the server stages the
// batch in one index write), and
//   - on an error every file comes back exactly as it was, selection too;
//   - on success each file lands the fresh diff the answer carries — no
//     second round trip, no "loading…", the reader's scroll and folds kept —
//     and then the sidebar takes a fresh status, read in the background.
// A file that left its section (fully staged / unstaged) takes the structural
// path once that status is in.
async function stageJobs(jobs) {
  const live = [];
  for (const j of jobs) {
    const v = j.scope.hunks;
    if (!v || !j.blocks.length) continue;
    const before = j.scope.slot ? j.scope.slot.diff : state.lastDiff;
    if (!before) continue;
    const predicted = { ...before, rows: optimisticRows(before.rows || [], v.lane, j.keys) };
    delete predicted.hunks;
    showFileDiff(j.scope, predicted, null); // non-interactive until the answer: its tags are gone
    live.push({ ...j, v, before });
  }
  if (!live.length) return;
  let resp;
  try {
    resp = await postJSON("/api/stage-hunks", {
      files: live.map(({ v, blocks }) => ({ path: v.path, lane: v.lane, blocks, hash: v.hash })),
    });
  } catch (e) {
    opLine("error: " + (e.message || e), true);
    // 409: a file moved under the action (nothing was staged) — the truth
    // is a fresh read.
    if (/file changed/.test(e.message || "")) {
      for (const j of live) await quietRefreshFile(j.scope, j.v.path, j.v.lane);
      return;
    }
    for (const { scope, v, keys, before } of live) {
      v.sel = new Set(keys); // put back what the reader had chosen
      showFileDiff(scope, before, v);
    }
    return;
  }
  // The answer carries each file's fresh diff: land them now — the rows are
  // live again — and read the status (the sidebar; a file that left its
  // section) in the background, where git status's cost does not block.
  const key = (v) => v.lane + "\u0000" + v.path;
  const fresh = new Map((resp.diffs || []).map((x) => [x.lane + "\u0000" + x.path, x.diff]));
  for (const { scope, v } of live) {
    const d = fresh.get(key(v));
    if (d) showFileDiff(scope, d, d.hunks ? hunkState(v.path, d.hunks) : null);
  }
  try {
    await fetchStatus();
  } catch (e) {
    opLine("error: " + (e.message || e), true);
    return;
  }
  renderFiles();
  // One structural pass covers every file of a stack when any file left it.
  if (state.stack && live.some(({ v }) => !inLaneSection(v.path, v.lane))) {
    reconcileStack();
    return;
  }
  for (const { scope, v } of live) {
    if (!fresh.has(key(v)) || !inLaneSection(v.path, v.lane)) {
      await quietRefreshFile(scope, v.path, v.lane);
      continue;
    }
    // the slot's status entry moved on (M → MM): keep it the fresh one
    const section = v.lane === "staged" ? "staged" : "changes";
    const f = state.statusEntries.find((x) => x.path === v.path && x.section === section);
    if (scope.slot && f) scope.slot.f = f;
  }
}


// stageSelection acts on the whole selection, every file of it.
function stageSelection() {
  const jobs = rowScopes()
    .filter((sc) => sc.hunks.sel.size)
    .map((sc) => {
      const keys = new Set(sc.hunks.sel);
      return { scope: sc, keys, blocks: selectionWire({ sel: keys }) };
    });
  clearRowSelection();
  void stageJobs(jobs);
}


function inLaneSection(path, lane) {
  const section = lane === "staged" ? "staged" : "changes";
  return state.statusEntries.some((x) => x.path === path && x.section === section);
}


// showFileDiff paints one file's diff in place: a stack repaints that slot
// alone (the reader's header stays pinned), the single view re-renders
// without resetting its folds, its search or its scroll.
function showFileDiff(scope, d, hunks) {
  if (scope.slot) {
    showSlotDiff(scope.slot, d, hunks);
    return;
  }
  diffHunks = hunks;
  const pane = $("diff-pane");
  const top = pane.scrollTop;
  state.lastDiff = d; // the SAME file: renderDiff must not treat it as new
  renderDiff(d);
  pane.scrollTop = top;
}


// quietRefreshFile re-reads the file the action touched and repaints only
// it. When the file has left the section the action was taken in, the view
// takes the structural path instead (the single view re-opens what the
// cursor lands on, the stack reconciles its file list).
async function quietRefreshFile(scope, path, lane) {
  const section = lane === "staged" ? "staged" : "changes";
  const f = state.statusEntries.find((x) => x.path === path && x.section === section);
  if (!f) {
    if (state.stack) reconcileStack();
    else reopenAfterHunkStage(path, lane);
    return;
  }
  let d;
  try {
    d = await getDiff(fileDiffURL(f), { deferTok: true }); // a slot or the single view colours it later
  } catch (e) {
    opLine("error: " + (e.message || e), true);
    return;
  }
  const hunks = d.hunks && hunkEligible(f) ? hunkState(f.path, d.hunks) : null;
  if (scope.slot) {
    scope.slot.f = f;
    showSlotDiff(scope.slot, d, hunks);
  } else {
    showFileDiff(scope, d, hunks);
  }
}


// actOnRow is the double-click. On a row that WAS selected it stages the
// whole selection (as it stood before the double-click's own clicks
// reselected); on any other row it drops the selection and stages that row.
function actOnRow(tr) {
  const scope = fileOf(tr);
  if (!scope) return;
  const id = scopeId(scope) + ROW_SEP + rowKey(tr.dataset.hunk, tr.dataset.hr);
  const pre = preClickSel || new Set();
  preClickSel = null;
  if (pre.has(id)) applySelection({ sel: pre, anchor: rowAnchor });
  else applySelection({ sel: new Set([id]), anchor: id });
  stageSelection();
}


diffBodyEl().addEventListener("dblclick", (e) => {
  if (rangeGesture(e)) return;
  const tr = e.target.closest("tr[data-hunk][data-hr]");
  if (!tr) return;
  getSelection().removeAllRanges(); // a double-click also selects a word: not wanted here
  actOnRow(tr);
});


// reopenAfterHunkStage re-opens path in the lane the action was taken in —
// what is left of its unstaged (or staged) change — and falls back to what the
// cursor lands on when the file has left that section.
function reopenAfterHunkStage(path, lane = "unstaged") {
  const section = lane === "staged" ? "staged" : "changes";
  const i = state.statusEntries.findIndex((f) => f.path === path && f.section === section);
  if (i >= 0) {
    state.fileCursor = i;
    renderFiles();
    openStatusDiff(i);
    return;
  }
  clearDiffHunks();
  const f = state.statusEntries[state.fileCursor];
  if (state.filesMode === "status" && f) {
    openStatusDiff(state.fileCursor);
  } else {
    setDiffTitle("");
    abortDiffTok();
    diffBodyEl().innerHTML = "";
    updateDiffNav();
  }
}


// hunkMenuRows are the right-click rows for a selectable row: act on the
// selection, or on the hunk under the pointer. A right-click on a row that is
// not selected selects it alone first — the selection must be what the menu
// names, as in GitKraken.
function hunkMenuRows(tr) {
  const scope = fileOf(tr);
  if (!scope) return [];
  const v = scope.hunks;
  const key = rowKey(tr.dataset.hunk, tr.dataset.hr);
  if (!v.sel.has(key)) {
    clickRow(tr, { shift: false, ctrl: false });
  }
  const verb = v.lane === "staged" ? "Unstage" : "Stage";
  const n = selectionSize();
  const block = Number(tr.dataset.hunk);
  // "Stage hunk" predicts every row of the hunk: the ones this file shows.
  const hunkKeys = new Set(
    taggedRows(scope)
      .filter((x) => Number(x.dataset.hunk) === block)
      .map((x) => rowKey(x.dataset.hunk, x.dataset.hr))
  );
  return [
    {
      label: `${verb} selected line${n === 1 ? "" : "s"}${n > 1 ? ` (${n})` : ""}`,
      act: () => stageSelection(),
    },
    {
      label: `${verb} hunk`,
      act: () => {
        clearRowSelection();
        void stageJobs([{ scope, blocks: [{ block, whole: true }], keys: hunkKeys }]);
      },
    },
  ];
}


// ---- conflict block picker (conflict surface) -----------------------------
// A conflicted row opens the file's marker regions as pickable ours/theirs
// blocks (GET /api/conflict-hunks). Picks are per-LINE and ordered (the TUI
// line-pick rule): resolving POSTs a positional pick per block — a whole-side
// fast path ({mode:"ours"|"theirs"}) when the picks are exactly that side in
// order, else the ordered line list ({mode:"lines", lines:[{side,line},…]}).
// The server writes + stages via engine.ResolveConflictHunks. A 409 means the
// file moved: reload the picker (the stage-hunks rule).

// choices[i] = {picks: Array<{side:"ours"|"theirs", line:number}>, touched:boolean}
// - order of `picks` = order in the assembled result (the TUI rule)
// - touched && picks.length === 0  → decided-empty ("drop both sides")
// - !touched                       → undecided (gates resolve)
let conflictPick = null; // {path, hash, count, items, blocks, choices} — set only while the picker is open


function regionDecided(ch) { return ch.touched; }


function sideState(ch, it, side) {
  // → "all" | "some" | "none" for the tri-state tag
  const total = (side === "ours" ? it.ours : it.theirs)?.length || 0;
  if (!total) return "none";
  const n = ch.picks.filter((p) => p.side === side).length;
  return n === total ? "all" : n ? "some" : "none";
}


function toggleLine(ch, side, line) {
  ch.touched = true;
  const at = ch.picks.findIndex((p) => p.side === side && p.line === line);
  if (at >= 0) ch.picks.splice(at, 1);
  else ch.picks.push({ side, line });
}


function toggleSide(ch, it, side) {
  // TUI ToggleSide: zero-line side is a no-op; fully-on clears that side's
  // picks (others keep order); else append the side's unpicked lines in order.
  const lines = side === "ours" ? it.ours : it.theirs;
  if (!lines || !lines.length) return;
  ch.touched = true;
  if (sideState(ch, it, side) === "all") {
    ch.picks = ch.picks.filter((p) => p.side !== side);
  } else {
    for (let i = 0; i < lines.length; i++)
      if (!ch.picks.some((p) => p.side === side && p.line === i)) ch.picks.push({ side, line: i });
  }
}


function wirePick(ch, it) {
  // Collapse to the fast path when the picks are exactly one full side in order.
  const full = (side) => {
    const lines = side === "ours" ? it.ours : it.theirs;
    return (lines?.length || 0) > 0 && ch.picks.length === lines.length &&
      ch.picks.every((p, i) => p.side === side && p.line === i);
  };
  if (full("ours")) return { mode: "ours" };
  if (full("theirs")) return { mode: "theirs" };
  return { mode: "lines", lines: ch.picks.map((p) => ({ side: p.side, line: p.line })) };
}


// regionSuffix is the dim state note next to a region's header: nothing
// while undecided, "empty" when decided-empty (both sides dropped), else —
// only once BOTH sides are fully picked (matching the TUI's stateSuffix,
// which gates on both sides' all-state) — the side of the first pick. The
// ticks already convey partial/single-side state; this suffix exists solely
// to surface interleave order once everything from both sides is merged. A
// region with a zero-line side can never reach "all" on that side, so it
// never shows this suffix either — same as the TUI.
function regionSuffix(ch, it) {
  if (!ch.touched) return "";
  if (!ch.picks.length) return "empty";
  if (sideState(ch, it, "ours") !== "all" || sideState(ch, it, "theirs") !== "all") return "";
  return (ch.picks[0].side === "ours" ? "ours" : "theirs") + " first";
}


// assembleOutput is the live preview: the resolved file as it would be
// written, undecided regions rendered as a placeholder so the pane always
// reflects the CURRENT (possibly incomplete) pick state.
function assembleOutput(v) {
  // HTML with each region's contribution wrapped in a .cf-out-region span so
  // the ‹/› change nav can scroll the pane to it. The TEXT stays byte-equal
  // to the join of all contributed lines (empty parts are dropped whole, so
  // no stray newlines appear around a decided-empty region).
  const parts = [];
  for (const it of v.items) {
    if (it.kind === "text") {
      if ((it.lines || []).length) parts.push(esc(it.lines.join("\n")));
      continue;
    }
    const ch = v.choices[it.index];
    const lines = !ch.touched
      ? [`‹region ${it.index + 1} undecided›`]
      : ch.picks.map((p) => (p.side === "ours" ? it.ours : it.theirs)[p.line]);
    if (lines.length) parts.push(`<span class="cf-out-region" data-b="${it.index}">${esc(lines.join("\n"))}</span>`);
  }
  return parts.join("\n");
}


// closeConflictPick drops an open hunk picker's state (a stack is taking
// the pane) and hides its bar.
function closeConflictPick() {
  conflictPick = null;
  diffSearchBar.reset(); // a query typed in the picker leaves with it
  renderResolveBar();
}


async function openConflictPicker(f) {
  diffSearchBar.reset(); // a query belongs to the view it was typed in
  clearDiffHunks(); // also nulls conflictPick — order matters, set it after
  setDiffTitle(f.path, "", " — resolve");
  abortDiffTok();
  diffBodyEl().innerHTML = `<div class="notice">loading…</div>`;
  updateDiffNav();
  let d;
  try {
    d = await getJSON("/api/conflict-hunks?" + new URLSearchParams({ path: f.path }));
  } catch (e) {
    // Typed 422 refusal (binary / markers gone): show the reason and the way
    // out. Block-picking is what is impossible here, not resolving — the
    // whole-file answers in the file's own menu work on a binary conflict
    // precisely because they never look inside it.
    diffBodyEl().innerHTML =
      `<div class="notice">${esc(e.message || e)}</div>` +
      `<div class="notice">right-click the file for the whole-file answers (keep current / keep incoming), ` +
      `or mark resolved when you have fixed it yourself</div>`;
    return;
  }
  const blocks = []; // index → block item, built once for wirePick/toggle/paint lookups
  for (const it of d.items) if (it.kind === "block") blocks[it.index] = it;
  conflictPick = {
    path: f.path,
    hash: d.hash,
    count: d.count,
    items: d.items,
    blocks,
    choices: Array.from({ length: d.count }, () => ({ picks: [], touched: false })),
  };
  let html = '<div id="cf-doc">';
  for (const it of d.items) {
    if (it.kind === "text") {
      html += `<pre class="cf-text">${esc((it.lines || []).join("\n"))}</pre>`;
    } else {
      html += `<div class="cf-region" data-b="${it.index}">` +
        `<div class="cf-region-head">region ${it.index + 1}<span class="cf-region-state"></span></div>` +
        `<div class="cf-block">${cfSideDiv(it, "ours")}${cfSideDiv(it, "theirs")}</div>` +
        `</div>`;
    }
  }
  html += "</div>" +
    `<div id="cf-out">` +
    `<div id="cf-out-head" data-act="collapse">output — live preview</div>` +
    `<pre id="cf-out-body"></pre>` +
    `</div>`;
  diffBodyEl().innerHTML = html;
  state.diffBlockIdx = -1; // ‹/› change steps regions from the top
  paintConflictPicks();
  updateDiffNav(); // the early call saw no regions; enable ‹/› change now
}


// cfSideCount renders the tag's " · N lines" suffix — the disambiguator when
// both sides are visually blank (a conflict between runs of empty lines
// otherwise reads as nothing vs nothing).
function cfSideCount(lines) {
  const n = (lines || []).length;
  return n === 0 ? " · empty" : n === 1 ? " · 1 line" : ` · ${n} lines`;
}


// cfLineHTML renders ONE line's inner HTML with emptiness made visible: an
// empty line shows a dim ¶, and a whitespace-only line shows its spaces/tabs
// as ·/→ so "3 spaces" and "empty" stop looking identical. A trailing \r
// (CRLF file — ParseConflict keeps it) is ignored for the blank test so a
// "\r" line reads as empty rather than invisible.
function cfLineHTML(ln) {
  const bare = ln.replace(/\r$/, "");
  if (!/^\s*$/.test(bare)) return esc(ln);
  const glyphs = bare.length ? bare.replace(/\t/g, "→").replace(/ /g, "·") : "¶";
  return `<span class="cf-ws">${esc(glyphs)}</span>`;
}


// cfSideDiv renders one side of a block: a zero-line side gets the existing
// "(empty — this side has no lines)" body and NO actionable tick (nothing to
// toggle); a non-empty side gets a clickable tri-state tag plus one row per
// line, each with its own checkbox tick.
function cfSideDiv(it, side) {
  const lines = side === "ours" ? it.ours : it.theirs;
  const n = (lines || []).length;
  const tag = n
    ? `<div class="cf-tag" data-act="side"><span class="cf-tick">[ ]</span> ${side}${cfSideCount(lines)}</div>`
    : `<div class="cf-tag">${side}${cfSideCount(lines)}</div>`;
  const body = n
    ? lines.map((ln, i) =>
      `<div class="cf-ln" data-side="${side}" data-line="${i}"><span class="cf-tick">[ ]</span><span class="cf-lt">${cfLineHTML(ln)}</span></div>`).join("")
    : '<span class="cf-empty">(empty — this side has no lines)</span>';
  return `<div class="cf-side cf-${side}" data-side="${side}">${tag}${body}</div>`;
}


// paintConflictPicks repaints tick glyphs, .picked line classes, the tri-state
// tag emphasis, the region suffix, the output pane body, and the resolve
// bar. The one repaint function — called after every toggle.
function paintConflictPicks() {
  const v = conflictPick;
  document.querySelectorAll("#cf-doc .cf-region").forEach((regionEl) => {
    const i = Number(regionEl.dataset.b);
    const ch = v && v.choices[i];
    const it = v && v.blocks[i];
    if (!ch || !it) return;
    regionEl.classList.toggle("decided", regionDecided(ch));
    const stateEl = regionEl.querySelector(".cf-region-state");
    if (stateEl) {
      const suffix = regionSuffix(ch, it);
      stateEl.textContent = suffix ? " · " + suffix : "";
    }
    regionEl.querySelectorAll(".cf-side").forEach((sideEl) => {
      const side = sideEl.dataset.side;
      const tag = sideEl.querySelector(".cf-tag");
      const tick = tag && tag.querySelector(".cf-tick");
      if (tick) {
        const st = sideState(ch, it, side);
        tick.textContent = st === "all" ? "[x]" : st === "some" ? "[~]" : "[ ]";
        tag.classList.toggle("some", st === "some");
        tag.classList.toggle("all", st === "all");
      }
      sideEl.querySelectorAll(".cf-ln").forEach((lnEl) => {
        const line = Number(lnEl.dataset.line);
        const picked = ch.picks.some((p) => p.side === side && p.line === line);
        lnEl.classList.toggle("picked", picked);
        const lt = lnEl.querySelector(".cf-tick");
        if (lt) lt.textContent = picked ? "[x]" : "[ ]";
      });
    });
  });
  const outBody = $("cf-out-body");
  if (outBody) outBody.innerHTML = v ? assembleOutput(v) : "";
  renderResolveBar();
}


function renderResolveBar() {
  const bar = $("resolve-bar");
  if (!conflictPick) { bar.classList.add("hidden"); return; }
  bar.classList.remove("hidden");
  const v = conflictPick;
  const n = v.choices.filter(regionDecided).length;
  $("resolve-count").textContent = n + "/" + v.count + " decided";
  $("resolve-go").disabled = !v.choices.every(regionDecided);
}


// setAllConflictPicks is the resolve bar's "all ours"/"all theirs": a
// document-wide TRI-STATE toggle (the TUI C/I rule) — if every region with a
// non-empty that-side is already fully-on for that side, clear that side
// everywhere (still touched, may become decided-empty); else complete it
// everywhere (append that side's missing lines in order). Zero-line sides
// are skipped entirely, both for the "already all-on" check and the apply.
function setAllConflictPicks(side) {
  const v = conflictPick;
  if (!v) return;
  const eligible = v.blocks.filter((it) => ((side === "ours" ? it.ours : it.theirs) || []).length);
  if (!eligible.length) return;
  const allOn = eligible.every((it) => sideState(v.choices[it.index], it, side) === "all");
  for (const it of eligible) {
    const ch = v.choices[it.index];
    ch.touched = true;
    if (allOn) {
      ch.picks = ch.picks.filter((p) => p.side !== side);
    } else {
      const lines = side === "ours" ? it.ours : it.theirs;
      for (let i = 0; i < lines.length; i++)
        if (!ch.picks.some((p) => p.side === side && p.line === i)) ch.picks.push({ side, line: i });
    }
  }
  paintConflictPicks();
}


async function resolveConflictPicked() {
  const v = conflictPick;
  if (!v || !v.choices.every(regionDecided)) return;
  let resp;
  try {
    resp = await postJSON("/api/resolve-hunks", {
      path: v.path,
      picks: v.choices.map((ch, i) => wirePick(ch, v.blocks[i])),
      hash: v.hash,
    });
  } catch (e) {
    opLine("error: " + (e.message || e), true);
    // 409 = the file moved under the picker: reload it for fresh blocks
    if (/file changed/.test(e.message || "")) {
      const i = state.statusEntries.findIndex((f) => f.path === v.path && f.section === "conflicts");
      if (i >= 0) { state.fileCursor = i; openStatusDiff(i); }
    }
    return;
  }
  const path = v.path;
  conflictPick = null;
  applyStatus(resp); // the 200 body IS a fresh /api/status payload
  reconcileStatusView();
  renderFiles();
  stepToNextConflict(path);
}


// After a resolve: the same path if somehow still conflicted, else the next
// conflicted file, else whatever the cursor lands on (the resolved file
// moved to Staged).
function stepToNextConflict(path) {
  let i = state.statusEntries.findIndex((f) => f.path === path && f.section === "conflicts");
  if (i < 0) i = state.statusEntries.findIndex((f) => f.section === "conflicts");
  if (i >= 0) { state.fileCursor = i; renderFiles(); openStatusDiff(i); return; }
  const f = state.statusEntries[state.fileCursor];
  if (state.filesMode === "status" && f) openStatusDiff(state.fileCursor);
  else { diffSearchBar.reset(); setDiffTitle(""); diffBodyEl().innerHTML = ""; abortDiffTok(); updateDiffNav(); }
}


$("resolve-ours").addEventListener("click", () => setAllConflictPicks("ours"));

$("resolve-theirs").addEventListener("click", () => setAllConflictPicks("theirs"));

$("resolve-go").addEventListener("click", resolveConflictPicked);

diffBodyEl().addEventListener("click", (e) => {
  if (!conflictPick) return;
  const collapse = e.target.closest("#cf-out-head");
  if (collapse) {
    $("cf-out-body").classList.toggle("hidden");
    return;
  }
  if (!getSelection().isCollapsed) return; // selecting text is not a pick
  const v = conflictPick;
  const lnEl = e.target.closest(".cf-ln");
  if (lnEl) {
    const region = lnEl.closest(".cf-region");
    const ch = v.choices[Number(region.dataset.b)];
    toggleLine(ch, lnEl.dataset.side, Number(lnEl.dataset.line));
    paintConflictPicks();
    return;
  }
  const tag = e.target.closest('[data-act="side"]');
  if (tag) {
    const region = tag.closest(".cf-region");
    const side = tag.closest(".cf-side").dataset.side;
    const i = Number(region.dataset.b);
    toggleSide(v.choices[i], v.blocks[i], side);
    paintConflictPicks();
  }
});


// A shift / ctrl click on a status file marks rows, not text: the browser would
// otherwise extend its own selection from the previous click.
$("files-list").addEventListener("mousedown", (e) => {
  if (state.filesMode === "status" && (e.shiftKey || e.ctrlKey || e.metaKey) && e.target.closest("li[data-i]")) e.preventDefault();
});

// focusClickedRow: the file list keeps the focus of the click on its row, the
// diff now beside it does not take it — except a conflict's picker, which is a
// place to work in (the arrows beside it would discard its picks).
function focusClickedRow(f) {
  state.fileListFocus = !(f && f.section === "conflicts");
  focusPane();
}

$("files-list").addEventListener("click", (e) => {
  const btn = e.target.closest("button.act");
  if (btn && state.filesMode === "status") {
    const f = state.statusEntries[Number(btn.dataset.i)];
    stage(btn.dataset.un ? { paths: [f.path], unstage: true } : { paths: [f.path] });
    return;
  }
  const li = e.target.closest("li");
  if (li && li.dataset.note && state.filesMode === "compare" && state.compare && state.compare.shelfEntry) {
    const c = state.compare;
    openShelfNotes(c.shelfEntry, c.shelfLabel, li.dataset.note);
    return;
  }
  // A commit's review row opens the review; the review view's Summary row
  // shows the Summary. Neither is a file (no data-i).
  if (li && li.dataset.overview) return openPermanentOverview(li.dataset.overview); // an Overviews row (a commit's or a PR view's)
  if (li && li.dataset.review) {
    // The working list's Review row returns to the list; a commit's to it.
    // …and a preview's Reviews row returns to the preview.
    openReview(li.dataset.review, state.filesMode === "status" ? { kind: "list" } : previewBack(li.dataset.review) || reviewBackFromCommit(li.dataset.review));
    return;
  }
  // A commit's Range review row opens the range its notes were written in.
  if (li && li.dataset.scope) {
    openRangeReview(li.dataset.scope);
    return;
  }
  // …and a Notes row reads its notes (a file the commit does not change).
  if (li && li.dataset.noted) {
    openNotedPath(li.dataset.noted);
    return;
  }
  if (li && li.dataset.ovdoc && reviewActive()) {
    openReviewOverview(); // the stored overview, in the viewer
    return;
  }
  if (li && li.dataset.ov && reviewActive()) {
    state.pane = "files";
    showReviewSummary();
    return;
  }
  if (li && li.dataset.i !== undefined && state.filesMode === "status") {
    const i = Number(li.dataset.i);
    if (!state.statusEntries[i]) return;
    const mods = { ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey };
    applyMarkClick(i, mods);
    state.pane = "files";
    focusPane();
    if (mods.ctrl || mods.shift) renderFiles(); // the diff on screen stays
    else {
      openFileByHand(i);
      focusClickedRow(state.statusEntries[i]);
    }
    return;
  }
  if (li && li.dataset.i !== undefined) {
    state.pane = "files";
    focusPane();
    openFileByHand(Number(li.dataset.i));
    focusClickedRow(null);
    return;
  }
  clearFileMarks(); // a click on no file
});

// A click on the blank pane below the list is a click on no file too.
$("files-pane").addEventListener("click", (e) => {
  if (e.target.id === "files-pane") clearFileMarks();
});

// copyPathRows: the three copy actions every file menu offers — the
// repo-relative path, the absolute path anchored on the served worktree
// (the TUI's fileCopyPathName anchor), and the basename.
function copyPathRows(path) {
  const abs = (state.worktree || "").replace(/\/+$/, "") + "/" + path;
  return [
    { label: "copy path", act: () => copyText(path) },
    { label: "copy absolute path", act: () => copyText(abs, "absolute path") },
    { label: "copy file name", act: () => copyText(path.split("/").pop(), "file name") },
  ];
}

// fileExt: the basename's extension including the dot ("" when none) —
// mirrors Go's path.Ext, which the engine uses to build the *<ext> pattern.
function fileExt(path) {
  const base = path.split("/").pop();
  const di = base.lastIndexOf(".");
  return di >= 0 ? base.slice(di) : "";
}

// markedRows are the menu rows for the selected set (ctrl+click / shift+click /
// m): recomputed per section every open, so marks surviving a stage flip from
// "stage N" to "unstage N" naturally. Marks never include conflict rows
// (toggleMark). The discard is danger, all-or-nothing server-side (any stale
// mark refuses the whole batch rather than half-discarding).
function markedRows() {
  const safe = [];
  const danger = [];
  if (!state.marked.size) return { safe, danger };
  const mk = state.statusEntries.filter((x) => state.marked.has(x.path));
  const stageable = mk.filter((x) => x.section === "changes" || x.section === "untracked").map((x) => x.path);
  const unstageable = mk.filter((x) => x.section === "staged").map((x) => x.path);
  if (stageable.length)
    safe.push({ label: "stage " + stageable.length + " marked", act: () => stage({ paths: stageable }) });
  if (unstageable.length)
    safe.push({ label: "unstage " + unstageable.length + " marked", act: () => stage({ paths: unstageable, unstage: true }) });
  safe.push({ label: "clear marks (" + state.marked.size + ")", act: () => { state.marked.clear(); renderFiles(); } });
  if (stageable.length) {
    const n = stageable.length;
    danger.push({
      label: "discard " + n + " marked", danger: true,
      act: () => showLocalConfirm(
        "Discard the " + n + " marked file" + (n > 1 ? "s" : "") + "? Tracked edits are reverted, untracked files are deleted. This cannot be undone.",
        ["discard", "abort"],
        (o) => { if (o === "discard") startOp({ op: "discard", paths: stageable }, "discard " + n + " marked"); }
      ),
    });
  }
  return { safe, danger };
}

// Right-click on a working-tree status file: stage/unstage it (per its
// section), bulk actions, copy path. Selects the row for feedback without
// opening its diff.
$("files-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  // A commit's note rows are not files: Open + Delete only (the TUI's
  // noteRowMenu). The review view's Summary row: Delete review.
  if (li && li.dataset.overview) {
    e.preventDefault();
    return overviewMenu(li.dataset.overview, e.clientX, e.clientY);
  }
  if (li && li.dataset.review) {
    e.preventDefault();
    const rid = li.dataset.review;
    reviewMenu(rid, e.clientX, e.clientY, () => openReview(rid, previewBack(rid) || reviewBackFromCommit(rid)));
    return;
  }
  if (li && li.dataset.scope) {
    e.preventDefault();
    scopeRowMenu(li.dataset.scope, e.clientX, e.clientY);
    return;
  }
  if (li && li.dataset.noted) {
    e.preventDefault();
    notedRowMenu(li.dataset.noted, e.clientX, e.clientY);
    return;
  }
  if (li && li.dataset.ovdoc && reviewActive()) {
    e.preventDefault();
    reviewMenu(state.review.id, e.clientX, e.clientY, null, { overview: true });
    return;
  }
  if (li && li.dataset.ov && reviewActive()) {
    e.preventDefault();
    reviewMenu(state.review.id, e.clientX, e.clientY);
    return;
  }
  if (!li || li.dataset.i === undefined) return;
  if (state.filesMode !== "status") {
    // commit / compare rows: read-only file actions. rev picks what "here"
    // means — the commit being viewed, or the compare's right tip.
    const f = state.files[Number(li.dataset.i)];
    if (!f) return;
    e.preventDefault();
    state.fileCursor = Number(li.dataset.i);
    renderFiles();
    const rev = state.filesMode === "compare" ? state.compare.bHash : f.sha || state.fileSha;
    const po = openPreviewCtx();
    // A link comparison has no single revision to be "here": its right side
    // may be the working tree, a stash's third parent, a shelf entry. The rows
    // that need one are left out rather than sent an empty rev.
    //
    // A PAIR landing is the exception: its right side IS one commit, b — the
    // server named it (pairCtx). Only for a row whose bytes live on that side's
    // own endpoint, though: a `-u` stash keeps its untracked files on a third
    // parent (right_spec), and "history at b" would be history of a file b
    // never held. hereRev is for these rows ONLY — the link contributor below
    // still gets the comparison's own (empty) rev and the pair as its address.
    const pc = pairCtx();
    const hereRev = rev || (pc && !f.right_spec ? pc.b : "");
    const revRows = hereRev
      ? [
          // The viewer's row (viewer.js); deleted: the version here has no bytes.
          ...extraRows("fileview", { path: f.path, sha: hereRev, section: "commit", deleted: f.status === "D" }),
          { label: "file history", act: () => openFileHistory(f.path, hereRev) },
          { label: "blame at this commit", act: () => openFileBlame(f.path, hereRev) },
          // gg's own stores, addressed at the commit being viewed: a bookmark
          // points AT this version, a shelf entry freezes its bytes.
          { label: "bookmark this file", act: () => addFileEntry("bookmarks", f.path, "committed", hereRev) },
          { label: "add to shelf", act: () => addFileEntry("shelf", f.path, "committed", hereRev) },
        ]
      : [];
    // A reviewed file copies the link that reopens the REVIEW on it.
    const reviewRows = reviewActive()
      ? [{ label: "copy review link to this file", act: () => copyServerLink("/api/review/" + encodeURIComponent(state.review.id) + "/link?path=" + encodeURIComponent(f.path), "review file: " + f.path) }]
      : [];
    showCtxMenu(
      [
        ...revRows,
        ...reviewRows,
        ...copyPathRows(f.path),
        // A compare row's rev is bHash, but the diff on screen is aHash →
        // bHash, not bHash^ → bHash — a commit-state link would misdescribe
        // the place, so the file contributor refuses unless it is handed the
        // pair (cmpPair, two commits) or an open merge preview: its rows are files IN THE
        // PREVIEW, and the pair (source, target) is their address — the same
        // file form the TUI's preview file tree copies.
        ...extraRows("file", {
          path: f.path,
          sha: rev,
          section: "commit",
          status: f.status,
          compare: state.filesMode === "compare",
          preview: po ? previewCtx(po) : pairCtx() ? pairNoteCtx(pairCtx()) : null,
          // A plain two-commit compare: the row is a file in the pair.
          cmpPair: commitDiffCtx(f).cmpPair || null,
        }),
      ],
      e.clientX,
      e.clientY
    );
    return;
  }
  e.preventDefault();
  const i = Number(li.dataset.i);
  const f = state.statusEntries[i];
  if (!f) return;
  // A row outside the selection is what the click is about: it replaces it.
  if (!state.marked.has(f.path)) state.marked.clear();
  state.fileCursor = i;
  state.markAnchor = state.markOff = null;
  renderFiles();
  const batch = markedRows();
  // Right-clicked inside the marked set: the set is what the click is about,
  // so its rows come first and the first row is never one file of it.
  const onSet = state.marked.has(f.path) && state.marked.size > 1;
  const items = onSet ? [...batch.safe, { sep: true }, ...batch.danger, { sep: true }] : [];
  if (f.section === "staged") items.push({ label: "unstage " + f.path, act: () => stage({ paths: [f.path], unstage: true }) });
  else if (f.section === "conflicts") items.push({ label: "mark resolved (stage as-is)", act: () => stage({ paths: [f.path] }) });
  else items.push({ label: "stage " + f.path, act: () => stage({ paths: [f.path] }) });
  items.push(...copyPathRows(f.path));
  // The address depends on WHICH list the row is in — a staged file and its
  // working-tree twin are different addresses, not one file in two moods.
  const fstate = f.section === "staged" ? "staged" : f.section === "untracked" ? "untracked" : "unstaged";
  items.push({ label: "bookmark this file", act: () => addFileEntry("bookmarks", f.path, fstate, "") });
  items.push({ label: "add to shelf", act: () => addFileEntry("shelf", f.path, fstate, "") });
  // history/blame only where git has something to say: an untracked file
  // was never committed (empty history, blame errors), and a staged NEW
  // file ("A") is the same file one step later. A conflicted file keeps
  // both — blame works on unmerged paths (markers blame as uncommitted).
  // A staged rename's history lives under the OLD name (--follow can only
  // follow from a committed path), so the row queries orig_path.
  // The viewer's row (viewer.js) sits with the other read-only views.
  items.push(...extraRows("fileview", { path: f.path, sha: "", section: f.section, deleted: f.unstaged === "D" || (f.section === "staged" && f.staged === "D") }));
  if (f.section !== "untracked" && !(f.section === "staged" && f.staged === "A")) {
    items.push({ label: "file history", act: () => openFileHistory(f.orig_path || f.path, "") });
    items.push({ label: "blame (working tree)", act: () => openFileBlame(f.path, "") });
  }
  if (f.section === "untracked") {
    // git ignores only untracked paths — the server 422s anything else
    items.push({ label: "add to .gitignore", act: () => startOp({ op: "ignore", path: f.path }, "ignore " + f.path) });
    const ext = fileExt(f.path);
    if (ext) items.push({ label: "add *" + ext + " to .gitignore", act: () => startOp({ op: "ignore", path: f.path, ext: true }, "ignore *" + ext) });
  }
  if (!onSet) items.push(...batch.safe);
  // the mass rows vanish while an op is paused — same footguns as the
  // hidden #files-actions buttons (stage all = markers staged as resolved,
  // unstage all = auto-merged results pulled out of the merge commit)
  if (!state.conflict) {
    items.push({ label: "stage all", act: () => stage({ all: true }) });
    if (state.statusEntries.some((x) => x.section === "staged")) {
      items.push({
        label: "unstage all",
        act: () => {
          const paths = state.statusEntries.filter((x) => x.section === "staged").map((x) => x.path);
          if (paths.length) stage({ paths, unstage: true }); // engine.Stage{All} can't unstage
        },
      });
    }
  }
  // One separator for the whole discard block below: whichever of the three
  // conditional red rows materializes, it is fenced off from the safe rows
  // above — and if none does, showCtxMenu trims the stranded line.
  items.push({ sep: true });
  if (f.section === "changes") {
    items.push({
      label: "discard changes", danger: true,
      act: () => showLocalConfirm(
        "Discard changes to " + f.path + "? This cannot be undone.",
        ["discard", "abort"],
        (o) => { if (o === "discard") startOp({ op: "discard", path: f.path }, "discard " + f.path); }
      ),
    });
  } else if (f.section === "untracked") {
    items.push({
      label: "delete untracked file", danger: true,
      act: () => showLocalConfirm(
        "Delete untracked " + f.path + "? This cannot be undone.",
        ["discard", "abort"],
        (o) => { if (o === "discard") startOp({ op: "discard", path: f.path }, "discard " + f.path); }
      ),
    });
  }
  if (!onSet) items.push(...batch.danger);
  // discard-all shares the paused-op gate with the other mass rows, and the
  // confirm names BOTH halves — tracked edits reverted AND untracked files
  // deleted — because "all" spans two different kinds of loss.
  if (!state.conflict && state.statusEntries.some((x) => x.section === "changes" || x.section === "untracked")) {
    items.push({
      label: "discard all changes", danger: true,
      act: () => showLocalConfirm(
        "Discard ALL unstaged changes? Tracked edits are reverted AND untracked files are deleted. Staged changes are kept. This cannot be undone.",
        ["discard", "abort"],
        (o) => { if (o === "discard") startOp({ op: "discard", all: true }, "discard all"); }
      ),
    });
  }
  items.push(...extraRows("file", { path: f.path, sha: "", section: f.section, status: f.status }));
  showCtxMenu(items, e.clientX, e.clientY);
});


$("stage-all").addEventListener("click", () => stage({ all: true }));

$("unstage-all").addEventListener("click", () => {
  const paths = state.statusEntries.filter((f) => f.section === "staged").map((f) => f.path);
  if (paths.length) stage({ paths, unstage: true }); // engine.Stage{All} can't unstage
});

$("md-btn").addEventListener("click", openRenderedDiff);

$("hist-btn").addEventListener("click", () => {
  if (state.diffCtx) openFileHistory(state.diffCtx.path, state.diffCtx.rev);
});

$("blame-btn").addEventListener("click", () => {
  if (state.diffCtx) openFileBlame(state.diffCtx.path, state.diffCtx.rev);
});
export { openFileByHand, openRenderedDiff, renderedStepPending, mdDiffSrc, clearFileMarks, abortDiffTok, panBarsKey, disarmFileStep, lineCursorKey, closeFileFilter, fileCursorHidden, fileShown, openFileFilter, shownFileIdx, curHitEl, repaintDiffHits, diffBody, diffBodyEl, diffTable, openFileChangeDiff, allFilesOK, allFilesShown, previewBack, gotoDiffKey, diffRowAt, rangeKey, armRangeNotes, showRangeNotes, loadPairCounts, getDiff, cycleImageLayout, flipImage, footImageChip, landNote, rowNoteCount, setDiffBack, NOTE_BADGE_COLS, fileCols, filePathHTML, setFilesKind, SECTION_LABELS, changeStepTarget, landChange, stackHuntSlots, diffSearch, goToDiffHit, rowNoteCtx, rowLinkCtx, notesFor, globalNoteCtx, noteCollapseKey, closeConflictPick, fileDiffURL, setDiffTitle, updateLinkCompareFiles, activeFileList, diffScrollKey, diffSearchKey, diffSearchBar, scrollKey, applyFilesHidden, unfoldFilesForOpen, applyTextMode, cycleTextMode, mountPanBars, toggleFilesHidden, setCommitTitle, setFilesDesc, commitBody, commitMetaParts, addNotePrompt, noteBadgeHTML, applyCompareFilter, cfSideCount, clearDiffHunks, commitMetaLine, copyPathRows, conflictPick, cycleFilesSort, diffChangeBlocks, toggleMark, diffHTML, diffHunks, drillOut, editNotePrompt, enterFilesStage, fetchNotes, exitStatusToList, hunkAttr, hunkCls, hunkEligible, markDiffRow, setDiffRange, clearDiffRange, firstHeldLine, renderCell, openCompare, openConflictPicker, openEntryCompare, openLinkCompare, openEntryFileDiff, notesArmed, openFile, openStatusDiff, openWorkingTree, paintConflictPicks, reconcileStatusView, renderCompareBar, renderDiff, renderFiles, refreshNoteCounts, renderResolveBar, reopenAfterHunkStage, replyNotePrompt, resolveConflictPicked, setAllConflictPicks, setFilesMeta, setLayout, stage, stepChange, stepFile, stepNote, stepToNextConflict, toggleDiffView, toggleNoteCollapsed, collapseNearestNote, applyDiffView, revealDiffRow, toggleNotesAgent, updateDiffNav, paintHunkSel, hunkState, collapseDiffRows, clearRowSelection };
