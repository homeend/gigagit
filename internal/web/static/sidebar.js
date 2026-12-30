// sidebar.js — part of gg's web client. Split from the original app.js;
// see app.js (the entry module) for the load order.
import { branchLinkRows } from "./links.js";
import { $, SECTIONS, activityAttn, activityLabel, charWidth, elideNameMiddle, elidePath, esc, getJSON, lsGet, lsSet, postJSON, runes, state } from "./core.js";
import { saveUI } from "./uistate.js";
import { closePrompt, copyText, openPrompt, showCtxMenu } from "./layers.js";
import { doForcePush, doPull, doPullBranch, doPush, doPushBranch, doReroot, opBusy, opLine, openCreateBranchPrompt, switchLanded, showLocalConfirm, startOp, startSwitch, switchingWorktree, showRepoConfirm } from "./ops.js";
import { openVersions } from "./versions.js";
import { featureDisabled } from "./preflight.js";
import { openRebaseEditor } from "./rebase.js";
import { startReview } from "./review.js";
import { gotoBranchTip, inScope, openCommitByHash, openStashDetail, scopeOp, setSolo } from "./commits.js";
import { openCompare, openEntryCompare, openEntryFileDiff } from "./files.js";
import { copyEntryPrompt } from "./patch.js";
import { wtCount } from "./status.js";
import { openFileHistory } from "./filehist.js";
import { extraRows, registerHelp } from "./menus.js";
import { openConsole } from "./console.js";
import { cancelTask } from "./tasks.js";
import { openShelfNotes } from "./shelfnotes.js";
import { branchReviewText, branchReviews, openReview, reviewMenu } from "./reviews.js";
import { branchOverviews, overviewMenu, overviewRowText } from "./overviews.js";
import { openPermanentOverview } from "./viewer.js";
import { entryGone, toast } from "./toast.js";
import { nextSortMode, setSortMode, sortChipHTML, sortMode, sortedBy } from "./sortlist.js";
import { applyFilterHeader, filterChipHTML, memberChipHTML, openFilterMenu } from "./branchfilter.js";
import { claimHint, markPrefix, pausedMark } from "./wtmarks.js";
import { focusSideSearch, noMatchRow, onSideSearch, sideMatch, sideQuery } from "./sidesearch.js";
import { addBMarks, bmarkHint, branchRun, markedMenu, marksOnList, spaceBMark, toggleBMark } from "./branchmarks.js";
import { cursorSideRow, moveSideRow, onBranchRowKey, sideRowBeforePress } from "./panefocus.js";
import { openRemoteHeads } from "./remoteheads.js";
import { openWorktreeDialog } from "./wtnew.js";
import { detachedLabel, detachedWorktrees, heldBranch, pathKey, worktreeLabel } from "./walk.js";
import { compareAllowed, cursorRowTarget, defaultWorktreeOf, groupedRows, headMark, branchClickPlan, liveMemberPath, loadMember, memberOfPath, memberRows, rememberLive, rowActionPlan, runRowPlan, workspaceOpen, wsMembers } from "./workspace.js";

// The remotes and tags payloads are CAPPED at 100 rows server-side, so their
// order has to be decided there — sorting the truncated window would show the
// arbitrary first hundred, sorted, rather than the hundred you asked for.
function sortParam(list) {
  return "sort=" + encodeURIComponent(sortMode(list));
}

// The remotes section opens on one page and grows by another each time its
// "… show more" row is clicked (the reflog pager). remotesWindow — not a fixed
// 100 — is what every later fetch asks for (boot, live refresh, a new sort or
// filter), so a refresh cannot fold an expanded section back to one page.
const REMOTES_PAGE = 100;
let remotesWindow = REMOTES_PAGE;
let remotesLoading = false;

// searchParam is a server-searched list's ?q= part ("" when nothing is
// typed): remotes, tags and the reflog are capped or paged, so their search
// box asks the server rather than filtering the rows in hand (sidesearch.js).
function searchParam(name) {
  const q = sideQuery(name);
  return q ? "&q=" + encodeURIComponent(q) : "";
}

function remotesQuery(limit = remotesWindow) {
  return sortParam("remotes") + "&limit=" + limit + searchParam("remotes");
}

// The tags section pages the same way (it read "… more (capped at 100)" and
// did nothing when clicked).
const TAGS_PAGE = 100;
let tagsWindow = TAGS_PAGE;
let tagsLoading = false;

function tagsQuery(limit = tagsWindow) {
  return sortParam("tags") + "&limit=" + limit + searchParam("tags");
}

function reflogQuery(limit) {
  return "limit=" + limit + searchParam("reflog");
}

// --- sidebar model (pure; guarded against Go) ---
function sessAge(iso, now) {
  const s = Math.max(0, Math.floor((now - Date.parse(iso)) / 1000));
  return s < 60 ? s + "s" : s < 3600 ? Math.floor(s / 60) + "m" : Math.floor(s / 3600) + "h";
}

// worktreeSessionRows: the sessions running in one worktree, in start order —
// the TUI's Worktrees sub-rows (└ ● claude  running 12m). A classified
// session's activity ("idle 3m", "needs input") replaces the running age:
// the row is narrow; attn asks for the attention colour.
function worktreeSessionRows(sessions, path, now) {
  return sessions
    .filter((s) => s.worktree === path)
    .map((s) => ({
      id: s.id,
      glyph: s.state === "exited" ? "○" : "●",
      label: s.label,
      name: s.name || "",
      topic: s.topic || "",
      meta: s.state === "exited" ? "exited (" + s.exit_code + ")" : activityLabel(s, now) || "running " + sessAge(s.started, now),
      task: !!s.task,
      attn: activityAttn(s),
    }));
}
// worktreeTaskRows: a worktree's live HEADLESS AI tasks — the TUI's ◆
// sub-rows ("└ ◆ review a1b2c3d..9f8e7d6  running 1m05s"): the kind, then
// the key's target; the state and, once started, the elapsed time. An
// interactive task shows as its session row; an ended one leaves.
const TASK_KINDS = { commit_message: "commit message", review: "review", conflict: "resolve conflict", conflict_complete: "resolve & complete" };
function worktreeTaskRows(tasks, path, now) {
  const two = (n) => String(n).padStart(2, "0");
  const elapsed = (ms) => {
    const s = Math.max(0, Math.round(ms / 1000));
    if (s >= 3600) return Math.floor(s / 3600) + "h" + two(Math.floor(s / 60) % 60) + "m";
    if (s >= 60) return Math.floor(s / 60) + "m" + two(s % 60) + "s";
    return s + "s";
  };
  return (tasks || [])
    .filter((t) => t.live && t.mode === "headless" && t.worktree === path)
    .map((t) => {
      const cut = t.key.indexOf(" — ");
      const target = cut >= 0 ? t.key.slice(cut + 3) : t.key;
      const started = t.started && !t.started.startsWith("0001") ? Date.parse(t.started) : 0;
      return {
        id: t.id,
        kind: TASK_KINDS[t.kind] || t.kind,
        target,
        text: "◆ " + (TASK_KINDS[t.kind] || t.kind) + " " + target,
        meta: (t.state === "result-ready" ? "result ready" : t.state) + (t.state !== "queued" && started ? " " + elapsed(now - started) : ""),
      };
    });
}
// recycleCandidates: the worktrees the recycle row can pick — every
// one but the worktree the page is on and bare ones (the TUI's
// recycleCandidates). branch reads "detached" for a detached HEAD; live
// marks a RUNNING agent session there (an exited one is history).
function recycleCandidates(worktrees, current, sessions) {
  return (worktrees || [])
    .filter((w) => w.path && !w.bare && w.path !== current)
    .map((w) => ({
      path: w.path,
      branch: w.branch || "detached",
      live: (sessions || []).some((s) => s.worktree === w.path && s.state !== "exited"),
    }));
}
// sessionTitleFit: a session sub-row's title in room columns. The title
// ends in " [name]" when the session is named; a narrow row cuts the label
// first so the name — the reason to name a session — stays readable, then
// cuts the name itself. elide is core.js's elideNameMiddle (injected: the
// model stays pure).
function sessionTitleFit(title, name, room, elide) {
  const len = (s) => Array.from(s).length;
  if (len(title) <= room || !name) return elide(title, room);
  const tag = "[" + name + "]";
  const labelRoom = room - len(tag) - 1;
  if (labelRoom < 3) return elide(tag, room);
  return elide(title.slice(0, title.length - tag.length - 1), labelRoom) + " " + tag;
}
// topicFit: what a session is about, in the columns its label and state leave;
// it is cut at its end, and left out when only a few letters would show.
function topicFit(topic, room) {
  const r = Array.from(topic);
  if (r.length <= room) return topic;
  return room < 4 ? "" : r.slice(0, room - 1).join("") + "…";
}
// --- end sidebar model ---

// sessionSubRows: the sub-rows of the sessions in one worktree — under its
// Worktrees row and under the branch checked out there (the TUI lists them
// on both tabs). No data-n / data-p: the parent's menu and the drop targets
// skip them; data-sid opens the console and carries the session menu.
// inBranches: the Branches list's copy, the one the landing mark paints.
function sessionSubRows(path, cols, inBranches = false) {
  return worktreeSessionRows(state.sessions || [], path, Date.now())
    .map((r) => {
      const room = cols - 6 - Array.from(r.meta).length;
      const label = room > 4 ? sessionTitleFit(r.label, r.name, room, elideNameMiddle) : r.label;
      const topic = topicFit(r.topic, room - Array.from(label).length - 1);
      return (
        `<li class="wsess${r.task ? " task" : ""}${r.attn ? " attn" : ""}${inBranches ? landedClass(state.landing, "sid", r.id) : ""}" data-sid="${esc(r.id)}" title="${esc(r.label + " — " + r.meta + (r.topic ? " — " + r.topic : ""))}">` +
        `└ <span class="glyph ${r.glyph === "●" ? "run" : "ex"}">${r.glyph}</span> ${esc(label)}` +
        `<span class="wpath">${esc(r.meta)}</span>${topic ? `<span class="wtopic">${esc(topic)}</span>` : ""}</li>`
      );
    })
    .join("");
}

// taskSubRows: a worktree's ◆ rows (its live headless AI tasks) — Worktrees
// only, as in the TUI. data-tid opens the AI tasks tab on the task.
function taskSubRows(path, cols) {
  return worktreeTaskRows(state.tasks || [], path, Date.now())
    .map((r) => {
      // The kind stays whole (it says what the task is); the target gives way.
      const room = cols - 6 - Array.from(r.meta).length;
      const head = "◆ " + r.kind;
      const rest = room - Array.from(head).length - 1;
      const hl = Array.from(head);
      const text = rest >= 4 ? head + " " + elideNameMiddle(r.target, rest) : hl.length <= room || room < 4 ? head : hl.slice(0, room - 1).join("") + "…";
      return (
        `<li class="wsess wtask" data-tid="${esc(r.id)}" title="${esc(r.text + " — " + r.meta)}">` +
        `└ ${esc(text)}<span class="wpath">${esc(r.meta)}</span></li>`
      );
    })
    .join("");
}

// tickTasks re-renders the ◆ rows each second while one runs, so its elapsed
// time ticks as in the TUI (a headless task signals only on start and end).
function tickTasks() {
  if ((state.tasks || []).some((t) => t.live && t.mode === "headless")) renderWorktrees();
}
setInterval(tickTasks, 1000);

// takeTasks: the AI-task rows (boot and every "tasks" live event) — the
// Worktrees ◆ rows repaint from them.
function takeTasks(list) {
  state.tasks = list || [];
  renderWorktrees();
}

// sessionRowMenu: the right-click menu of a session sub-row (sessions.js
// adds Kill / Remove through the "session" menu key). false = not a sub-row.
function sessionRowMenu(li, e) {
  if (!li || !li.classList.contains("wsess")) return false;
  if (li.dataset.tid) {
    // A ◆ row: the TUI's . menu on it — Cancel task, Show result.
    e.preventDefault();
    const t = (state.tasks || []).find((x) => x.id === li.dataset.tid);
    if (t) {
      showCtxMenu(
        [
          { label: "Cancel task", danger: true, act: () => cancelTask(t) },
          { label: "Show result", act: () => document.dispatchEvent(new CustomEvent("gg:task", { detail: t.id })) },
        ],
        e.clientX,
        e.clientY
      );
    }
    return true;
  }
  const s = (state.sessions || []).find((x) => x.id === li.dataset.sid);
  if (s) {
    e.preventDefault();
    const fromBranches = !!li.closest("#branches-list"); // now: a repaint under the open menu detaches li
    showCtxMenu([{ label: "Open session", act: () => openConsole(s.id, { fromBranches }) }, ...extraRows("session", s)], e.clientX, e.clientY);
  }
  return true;
}

// takeSessions: the agent-session list (boot and every "sessions" live
// event) — the sub-rows under the worktrees repaint from it.
function takeSessions(list) {
  state.sessions = list || [];
  renderWorktrees();
  renderBranches(); // a branch checked out in a worktree lists its sessions too
}

// takeBranches installs a branch list read together with its worktrees, whose
// first is the repository's main checkout.
function takeBranches(b, w) {
  const of = ((w.worktrees || [])[0] || {}).path || "";
  state.branches = b.branches || [];
  state.bmarks = marksOnList(state.bmarks, state.branchesOf, of, state.branches);
  state.branchesOf = of;
}

async function fetchBranches() {
  // What the server-searched lists were asked with: an answer to a search
  // that has since been retyped is dropped (its own fetch is on the way).
  const asked = { tags: sideQuery("tags"), reflog: sideQuery("reflog"), remotes: sideQuery("remotes") };
  const [b, w, tg, st, rl, rm, bm, sh, ag, tk] = await Promise.all([
    getJSON("/api/branches"),
    getJSON("/api/worktrees").catch(() => ({ worktrees: [] })),
    getJSON("/api/tags?" + tagsQuery()).catch(() => ({ tags: [], truncated: false })),
    getJSON("/api/stashes").catch(() => ({ stashes: [] })),
    getJSON("/api/reflog?" + reflogQuery(reflogWindow)).catch(() => ({ entries: [], truncated: false })),
    getJSON("/api/remotes?" + remotesQuery()).catch(() => ({ remotes: [], truncated: false })),
    getJSON("/api/bookmarks").catch(() => ({ entries: [] })),
    getJSON("/api/shelf").catch(() => ({ entries: [] })),
    getJSON("/api/sessions").catch(() => ({ sessions: [] })),
    getJSON("/api/tasks").catch(() => ({ tasks: [] })),
  ]);
  state.sessions = ag.sessions || [];
  state.tasks = tk.tasks || [];
  takeBranches(b, w);
  // The full array is kept, hidden rows and all: renderBranches drops them at
  // paint time, and the menus (and the drag-and-drop targets) look a branch up
  // by name out of state.branches.
  applyFilterHeader("branches", b.filter);
  state.worktrees = w.worktrees || [];
  if (asked.tags === sideQuery("tags")) takeTags(tg);
  state.stashes = st.stashes || [];
  if (asked.reflog === sideQuery("reflog")) {
    state.reflog = rl.entries || [];
    state.reflogTruncated = !!rl.truncated;
  }
  if (asked.remotes === sideQuery("remotes")) takeRemotes(rm);
  state.bookmarks = bm.entries || [];
  state.shelf = sh.entries || [];
  renderBranches();
  renderRemotes();
  renderWorktrees();
  renderTags();
  renderStashes();
  renderReflog();
  renderBookmarks();
  renderShelf();
}

// fetchWorktreeRows re-reads the worktree rows alone (a paused op moved, live.js):
// the marks on them and on their branches' rows.
async function fetchWorktreeRows() {
  const w = await getJSON("/api/worktrees").catch(() => null);
  if (!w) return;
  state.worktrees = w.worktrees || [];
  renderBranches();
  renderWorktrees();
}

// fetchWorktreeSide re-reads what a worktree switch changes in the sidebar
// — the branches (which one is HEAD, ahead/behind), the worktrees, HEAD's
// reflog — and leaves the repository-wide lists (tags: seconds on a big
// repo; remotes, stashes, bookmarks, shelf) as they are (ops.js softSwitch).
// current: whether its answer is still wanted (a later switch wins).
async function fetchWorktreeSide(current = () => true) {
  const askedReflog = sideQuery("reflog");
  const [b, w, rl] = await Promise.all([
    getJSON("/api/branches"),
    getJSON("/api/worktrees").catch(() => ({ worktrees: [] })),
    getJSON("/api/reflog?" + reflogQuery(reflogWindow)).catch(() => ({ entries: [], truncated: false })),
  ]);
  if (!current()) return;
  takeBranches(b, w);
  applyFilterHeader("branches", b.filter);
  state.worktrees = w.worktrees || [];
  if (askedReflog === sideQuery("reflog")) {
    state.reflog = rl.entries || [];
    state.reflogTruncated = !!rl.truncated;
  }
  renderBranches();
  renderWorktrees();
  renderReflog();
}

// flipHead marks branch as the checked-out one (the ✓ row) — a worktree
// switch knows it from the Worktrees row before /api/branches answers; ""
// (detached) marks none.
function flipHead(branches, branch) {
  return branches.map((b) => Object.assign({}, b, { is_head: !!branch && b.name === branch }));
}


// takeRemotes installs a /api/remotes payload. The rows arrive filtered AND
// capped server-side (filter before cap), so there is nothing to recompute
// here — only the chip's header to remember.
function takeRemotes(rm) {
  state.remotes = rm.remotes || [];
  state.remotesTruncated = !!rm.truncated;
  applyFilterHeader("remotes", rm.filter);
}


// fetchRemotes reloads the remotes list alone — what a new sort order or a
// new filter slot needs, since both are decided by the server.
async function fetchRemotes() {
  const asked = sideQuery("remotes");
  const rm = await getJSON("/api/remotes?" + remotesQuery()).catch(() => null);
  if (asked !== sideQuery("remotes")) return; // retyped meanwhile: a newer fetch owns the list
  if (rm) takeRemotes(rm);
  renderRemotes();
}

// moreRemotes is the section's pager row: one more page, the window kept.
async function moreRemotes() {
  if (remotesLoading || !state.remotesTruncated) return; // one page at a time
  remotesLoading = true;
  const row = $("remotes-list").querySelector("li.more");
  if (row) row.textContent = "… loading";
  const want = remotesWindow + REMOTES_PAGE;
  const asked = sideQuery("remotes");
  const rm = await getJSON("/api/remotes?" + remotesQuery(want)).catch(() => null);
  remotesLoading = false;
  if (asked !== sideQuery("remotes")) return;
  if (rm) {
    remotesWindow = want;
    takeRemotes(rm);
  }
  renderRemotes(); // on a failure this just puts the row back
}

// A typed search starts the list over from its first page.
onSideSearch("remotes", () => {
  remotesWindow = REMOTES_PAGE;
  fetchRemotes();
}, 150);

// fetchTags reloads the tags list alone (a search, a new sort order).
async function fetchTags() {
  const asked = sideQuery("tags");
  const tg = await getJSON("/api/tags?" + tagsQuery()).catch(() => null);
  if (asked !== sideQuery("tags")) return;
  if (tg) takeTags(tg);
  renderTags();
}

// moreTags is the tags section's pager row (moreRemotes' twin).
async function moreTags() {
  if (tagsLoading || !state.tagsTruncated) return;
  tagsLoading = true;
  const row = $("tags-list").querySelector("li.more");
  if (row) row.textContent = "… loading";
  const want = tagsWindow + TAGS_PAGE;
  const asked = sideQuery("tags");
  const tg = await getJSON("/api/tags?" + tagsQuery(want)).catch(() => null);
  tagsLoading = false;
  if (asked !== sideQuery("tags")) return;
  if (tg) {
    tagsWindow = want;
    takeTags(tg);
  }
  renderTags();
}

onSideSearch("tags", () => {
  tagsWindow = TAGS_PAGE;
  fetchTags();
}, 150);

// fetchReflog reloads the reflog alone (a search).
async function fetchReflog() {
  const asked = sideQuery("reflog");
  const rl = await getJSON("/api/reflog?" + reflogQuery(reflogWindow)).catch(() => null);
  if (asked !== sideQuery("reflog")) return;
  if (rl) {
    state.reflog = rl.entries || [];
    state.reflogTruncated = !!rl.truncated;
  }
  renderReflog();
}

onSideSearch("reflog", () => {
  reflogWindow = REFLOG_PAGE;
  fetchReflog();
}, 150);


// __ggRefetchList is the hand-off branchfilter.js reloads a list through: it
// cannot import this module (ops.js already imports it, so the edge would
// close a cycle), the same reason previews.js hands over __ggAddPreview.
window.__ggRefetchList = (list) => (list === "remotes" ? fetchRemotes() : fetchBranches());


// MARK is the one "this is the current one" glyph, shared by every sidebar
// list. Rows without it still reserve the column (mark("") below) so names
// line up down the whole sidebar, section to section.
const MARK = "✓";

function mark(on) {
  return `<span class="mk">${on ? MARK : ""}</span>`;
}


// scopeMark is the TUI's ◉ in a Branches row's gutter: the branch is in the
// commit view (solo, or one of several).
function scopeMark(name) {
  return inScope(state, name) ? `<span class="scope-mark" title="in the commit view">◉</span>` : "";
}


// landedClass is a Branches row's class from the walk landing mark: kind
// "sid" (a session sub-row) or "branch" (a branch row) and its key.
function landedClass(landing, kind, key) {
  return landing && key && landing[kind] === key ? " landed" : "";
}

// land is a walk's landing (the TUI's selectSessionRow /
// selectWorktreeBranch): the mark moves to target ({sid} | {branch} | null)
// and, with reveal, the Branches list comes forward — a folded section
// unfolds and the row scrolls into view. A hidden sidebar stays hidden: the
// mark is there when it shows again.
// Every landing bumps landingGen: an async landing (alt+w's after its
// switch, a console's after its session read) lands only if none came since.
let landGen = 0;
function landingGen() {
  return landGen;
}

function land(target, reveal = true) {
  landGen++;
  state.landing = target;
  renderBranches();
  if (!reveal || !target) return;
  if (isCollapsed("branches")) toggleSection("branches");
  const li = $("branches-list").querySelector("li.landed");
  if (li) li.scrollIntoView({ block: "nearest" });
}

// clearLandingUnless: a click on a Branches row the mark is not on clears it.
function clearLandingUnless(li) {
  if (state.landing && li && !li.classList.contains("landed")) land(null);
}

// listCols is how many monospace columns a sidebar row has to work with:
// the list's own width less the li padding. Used to budget the elided
// worktree path — the same column arithmetic the TUI does.
function listCols(id) {
  const el = $(id);
  const w = el ? el.getBoundingClientRect().width : 0;
  return Math.max(0, Math.floor((w - 20) / charWidth()));
}


// actOnRow runs an action on a row: on another member's row it switches first,
// to worktree, else the member's default; a refused switch stops it.
function actOnRow(member, worktree, run) {
  const m = wsMembers().find((x) => x.path === member);
  const fallback = m ? defaultWorktreeOf(m, (memberRows(m.path) || {}).worktrees) : "";
  return runRowPlan(rowActionPlan(member, liveMemberPath(), worktree, fallback), doReroot, switchLanded, liveMemberPath, run);
}

// branchWorktree is the worktree a branch of member is checked out in ("": none).
function branchWorktree(member, name) {
  return (member && worktreePathForBranch(name, (memberRows(member) || {}).worktrees || [])) || "";
}

// inCursorRepo runs p's or P's action in the repository of the sidebar
// cursor's row: another member's row switches there first, as every action on
// the row does. follow false (Settings), or the keys elsewhere: on screen.
function inCursorRepo(follow, run) {
  // During a switch the lists still show where the page was: whichever
  // repository the key meant, it is not certain, and a push is not undone.
  if (workspaceOpen() && pathKey(switchingWorktree()) !== pathKey(state.worktree)) {
    return opLine("still switching — press it again there");
  }
  const row = follow !== false && workspaceOpen() ? cursorSideRow() : null;
  const list = row && row.closest("#branches-list, #worktrees-list");
  const rows = list ? [...list.querySelectorAll("li")] : [];
  const to = list && cursorRowTarget(rows.map((li) => li.dataset), rows.indexOf(row), branchWorktree);
  if (!to) return run();
  if (opBusy()) return;
  return actOnRow(to.member, to.worktree, run);
}

// adoptMember is a click on a heading: into the member's default worktree. On the
// member on screen it does nothing; a missing one says why, and is read again in
// case it came back.
async function adoptMember(path) {
  const m = wsMembers().find((x) => x.path === path);
  if (!m) return;
  // Where the page is going: during a switch the lists still show where it was,
  // and a click back on that member is a switch back, not "already here".
  const going = memberOfPath(switchingWorktree());
  if (path === (going ? going.path : liveMemberPath())) return;
  let read = memberRows(path) || {};
  const gone = (r) => (r.missing !== undefined ? r.missing : m.missing);
  if (gone(read)) {
    read = await getJSON("/api/workspace/member?path=" + encodeURIComponent(path)).catch(() => read);
    loadMember(path);
    if (gone(read)) return opLine(m.label + " (missing) — right-click its heading for options");
  }
  doReroot(defaultWorktreeOf(m, read.worktrees));
}

// groupHeading is a member's heading row in a grouped list.
// chip: that member's branch-filter chip, on the Branches tab.
function groupHeading(g, chip = "") {
  const cls = "ws-head" + (g.live ? " live" : "") + (g.missing ? " missing" : "");
  return `<li class="${cls}" data-member="${esc(g.path)}"${g.error ? ` title="${esc(g.error)}"` : ""}>${chip ? `<span class="ws-name">${esc(g.label)}</span>${chip}` : esc(g.label)}</li>`;
}

// groups is a grouped list's members and rows: the live member's rows are kept
// first, so they stay in place once it sleeps.
function groups(list, sortFn) {
  const owner = rememberLive();
  const live = owner ? wsMembers().indexOf(owner) : state.ws.live;
  return groupedRows(wsMembers(), live, list, memberRows, sortFn);
}

// detachedRows are the Branches rows of the worktrees on a detached HEAD (the
// TUI's detached row): at the top of the list (of their member's group),
// each with its sessions under it. No data-n and not draggable: the branch
// menu and drops skip them. A branch filter never hides one; a search keeps
// the ones whose text matches.
function detachedRows(member, live, worktrees, cols) {
  return detachedWorktrees(worktrees)
    .filter((w) => sideMatch("branches", detachedLabel(w), w.path))
    .map((w) => {
      const here = live && !!state.worktree && pathKey(w.path) === pathKey(state.worktree);
      const paused = pausedMark(w);
      return (
        `<li class="bdet${here ? " head" : ""}${live ? landedClass(state.landing, "wt", w.path) : ""}"${member ? ` data-member="${esc(member)}"` : ""} data-wt="${esc(w.path)}" data-h="${esc(w.head || "")}"` +
        ` title="${esc(w.path + (paused ? "\n" + paused : ""))}">` +
        `${member ? `<span class="mk">${headMark(here, live)}</span>` : mark(here)}${esc(detachedLabel(w))}` +
        (paused ? `<span class="bpaused${w.conflicted ? " conflict" : ""}">${esc(paused)}</span>` : "") +
        `</li>` + sessionSubRows(w.path, cols, true)
      );
    })
    .join("");
}

// openDetachedRow is a click on a detached worktree's row: into the worktree,
// then its commit — what a branch another worktree holds does.
function openDetachedRow(wt, member, h) {
  const m = wsMembers().find((x) => x.path === member);
  const fallback = m ? defaultWorktreeOf(m, (memberRows(m.path) || {}).worktrees) : "";
  return runRowPlan(branchClickPlan(member, liveMemberPath(), wt, fallback, switchingWorktree()), doReroot, switchLanded, liveMemberPath, () => {
    if (h) gotoBranchTip({ hash: h });
  });
}

function renderBranches() {
  const cols = listCols("branches-list");
  const searching = !!sideQuery("branches");
  const sorted = (rows) => sortedBy("branches", rows, (b) => b.name, (b) => b.time)
    // The active branch filter's verdict, decided server-side. Hidden rows are
    // dropped here rather than upstream so state.branches stays the whole list.
    // A search looks past the filter (the remotes rule: it is "find this
    // one", not a view of the list).
    .filter((b) => (searching ? sideMatch("branches", b.name) : !b.hidden));
  const row = (member, live, worktrees) => (b) => {
      const ab =
        (b.ahead ? "↑" + b.ahead : "") + (b.behind ? (b.ahead ? " " : "") + "↓" + b.behind : "");
      // A branch checked out somewhere shows WHERE, like the TUI's
      // "main (/path/to/worktree)" — middle-elided into whatever the row has
      // left after the marker, the name and the ahead/behind counts. Too
      // narrow to say anything useful (< 4 columns) and it is dropped rather
      // than shown as a bare "…".
      const path = worktreePathForBranch(b.name, worktrees);
      // What is stopped in that worktree: a rebase lists it detached, so go by
      // the branch it holds.
      const held = path ? worktrees.find((w) => heldBranch(w) === b.name) : null;
      const paused = pausedMark(held);
      const pausedHTML = paused ? `<span class="bpaused${held.conflicted ? " conflict" : ""}">${esc(paused)}</span>` : "";
      const budget = cols - 2 - Array.from(b.name).length - (paused ? paused.length + 1 : 0) - (ab ? ab.length + 1 : 0) - 1 - (b.exempt ? 1 : 0) - (inScope(state, b.name) ? 2 : 0) - (live && state.bmarks.includes(b.name) ? 2 : 0);
      const wt = path && budget >= 4 ? elidePath(path, budget) : "";
      // ∗ marks a row the active rule WOULD hide but may not: the checked-out
      // branch and any branch checked out in a worktree are never hidden, or
      // the list would stop showing you where you are.
      const exemptMark = b.exempt
        ? `<span class="exempt-mark" title="the active filter would hide this row; kept because it is checked out">∗</span>`
        : "";
      return (
        `<li class="${b.is_head && live ? "head" : ""}${b.exempt ? " exempt" : ""}${live ? landedClass(state.landing, "branch", b.name) : ""}" draggable="true"${member ? ` data-member="${esc(member)}"` : ""} data-n="${esc(b.name)}"` +
        (path ? ` title="${esc(path + (paused ? "\n" + paused : ""))}"` : "") + `>` +
        `${member ? `<span class="mk">${headMark(b.is_head, live)}</span>` : mark(b.is_head)}${live && state.bmarks.includes(b.name) ? `<span class="bmark" title="marked">◆</span>` : ""}${live || !member ? scopeMark(b.name) : ""}${esc(b.name)}${exemptMark}${pausedHTML}` +
        (wt ? `<span class="wpath">${esc(wt)}</span>` : "") +
        `${ab ? `<span class="ab">${ab}</span>` : ""}</li>` +
        // The branch's AI reviews of its current tip, as sub-rows: no
        // data-n and not draggable, so the branch menu and drops skip them.
        (member && !live ? [] : branchReviews(state.noteCounts.reviews, b))
          .map((r) => `<li class="brev" data-review="${esc(r.id)}" title="${esc(r.summary || "")}">${esc(branchReviewText(r))}</li>`)
          .join("") +
        // …and its permanent overviews of that tip (R5), the same kind of row.
        (member && !live ? [] : branchOverviews(state.noteCounts.overviews, b))
          .map((o) => `<li class="bov" data-overview="${esc(o.id)}" title="${esc(o.title)}">${esc(overviewRowText(o))}</li>`)
          .join("") +
        (path ? sessionSubRows(path, cols, true) : "")
      );
  };
  // A search drops the members with no match (their heading would stand
  // over nothing) and says so when no member has one.
  $("branches-list").innerHTML = workspaceOpen()
    ? groups("branches", sorted)
        .map((g) => ({ g, wts: (memberRows(g.path) || {}).worktrees || [] }))
        .map(({ g, wts }) => ({ g, wts, det: g.missing || g.error ? "" : detachedRows(g.path, g.live, wts, cols) }))
        .filter(({ g, det }) => !searching || g.rows.length || det)
        .map(({ g, wts, det }) => groupHeading(g, g.missing || g.error ? "" : memberChipHTML(g.path)) + det + g.rows.map(row(g.path, g.live, wts)).join(""))
        .join("") || noMatchRow("branches", false)
    : detachedRows("", true, state.worktrees, cols) + sorted(state.branches).map(row("", true, state.worktrees)).join("") || noMatchRow("branches", false);
  // The chip carries the hidden count, so the header has to be redrawn with
  // the rows it counts.
  applySection("branches", isCollapsed("branches"));
}


document.addEventListener("gg:workspace", () => {
  renderWorktrees();
  renderBranches();
});

onSideSearch("branches", () => renderBranches());

function renderRemotes() {
  let html = sortedBy("remotes", state.remotes, (rb) => rb.name, (rb) => rb.time)
    .map((rb) => {
      // ∗ marks a row the active rule WOULD hide but may not — here the
      // current branch's upstream, the row f/find and pull land on. Same
      // marker as the branches list, but the REASON differs: a remote row is
      // never "checked out", so the title names the upstream relation.
      const exemptMark = rb.exempt
        ? `<span class="exempt-mark" title="the active filter would hide this row; kept because it is the current branch's upstream">∗</span>`
        : "";
      return (
        `<li class="${rb.exempt ? "exempt" : ""}" data-n="${esc(rb.name)}" data-h="${esc(rb.hash)}">` +
        `${mark(false)}${esc(rb.name)}${exemptMark}</li>`
      );
    })
    .join("");
  // A search with no local match: the branch may exist on the remote and
  // never have been fetched — one click asks it (the ctrl+p checkout picker,
  // the text carried over).
  if (sideQuery("remotes") && !state.remotes.length) {
    html += `<li class="none">no remote-tracking branch matches</li>` +
      `<li class="rlook">look for “${esc(state.sideSearch.remotes.trim())}” on the remote…</li>`;
  }
  // The last row is the pager, not a notice: clicking it loads the next page.
  if (state.remotesTruncated) html += `<li class="more">… show ${REMOTES_PAGE} more</li>`;
  $("remotes-list").innerHTML = html;
  applySection("remotes", isCollapsed("remotes")); // the chip's hidden count
}


let pausedSig = "";

function renderWorktrees() {
  const cols = listCols("worktrees-list");
  // A worktree's "name" is its branch, falling back to the path for a
  // detached or bare one — the TUI's worktreeList.Name rule.
  const sorted = (rows) =>
    sortedBy("worktrees", rows, (w) => heldBranch(w) || w.path, (w) => w.time)
      .filter((w) => sideMatch("worktrees", heldBranch(w), worktreeLabel(w), w.path));
  const row = (member) => (w) => {
      const label = worktreeLabel(w);
      const cur = state.worktree && w.path === state.worktree ? " cur" : "";
      // The TUI's mark column (⚑ <agent> claimed, ⊘ reserved) before the
      // label; the TUI bar's text for the row is its tooltip, under the path.
      const marks = markPrefix(w);
      const paused = pausedMark(w);
      const tip = w.path + (claimHint(w) ? "\n" + claimHint(w) : "") + (paused ? "\n" + paused : "");
      // Same path treatment as the branch rows: as much of the real path as
      // the row can hold, middle-elided, rather than a bare directory name.
      const budget = cols - 2 - Array.from(marks + label + paused).length - (paused ? 1 : 0) - 1;
      const path = budget >= 4 ? elidePath(w.path, budget) : "";
      // Session sub-rows (web attach): one per agent session in this
      // worktree, a click opens its console. No data-p: the worktree menu
      // and the drop targets skip them.
      const subs = sessionSubRows(w.path, cols) + taskSubRows(w.path, cols);
      return (
        `<li class="${cur.trim()}"${member ? ` data-member="${esc(member)}"` : ""} data-p="${esc(w.path)}" title="${esc(tip)}">` +
        `${mark(!!cur)}${marks ? `<span class="wmark">${esc(marks)}</span>` : ""}${esc(label)}${paused ? `<span class="wpaused${w.conflicted ? " conflict" : ""}">${esc(paused)}</span>` : ""}` +
        (path ? `<span class="wpath">${esc(path)}</span>` : "") + `</li>` + subs
      );
  };
  const searching = !!sideQuery("worktrees");
  $("worktrees-list").innerHTML = workspaceOpen()
    ? groups("worktrees", sorted)
        .filter((g) => !searching || g.rows.length) // the branches rule
        .map((g) => groupHeading(g) + g.rows.map(row(g.path)).join(""))
        .join("") || noMatchRow("worktrees", false)
    : sorted(state.worktrees).map(row("")).join("") || noMatchRow("worktrees", false);
  // A worktree pausing elsewhere is a notice: ask for it when the marks move.
  const sig = (workspaceOpen() ? groups("worktrees", (rows) => rows).flatMap((g) => g.rows) : state.worktrees)
    .map((w) => (w.paused ? w.path + w.paused + !!w.conflicted : ""))
    .join("");
  if (sig !== pausedSig) {
    pausedSig = sig;
    document.dispatchEvent(new CustomEvent("gg:notices"));
  }
}

onSideSearch("worktrees", () => renderWorktrees());

$("worktrees-list").addEventListener("click", (e) => {
  const head = e.target.closest("li.ws-head");
  if (head) return adoptMember(head.dataset.member);
  // A worktree row switches into it: the TUI's enter on the Worktrees tab.
  // Any member's row (a workspace lists every one; doReroot goes there in
  // place). The row on screen does nothing: doReroot would still close the
  // commit filter before finding it is already there.
  const wt = e.target.closest("li[data-p]");
  if (wt && wt.classList.contains("cur")) return;
  if (wt) return doReroot(wt.dataset.p);
  const li = e.target.closest("li.wsess");
  if (li && li.dataset.sid) openConsole(li.dataset.sid);
  // A ◆ row opens the switcher's AI tasks tab on its task (an event: the
  // switcher module must not be imported here).
  else if (li && li.dataset.tid) document.dispatchEvent(new CustomEvent("gg:task", { detail: li.dataset.tid }));
});


// remoteMark is the TUI's ▲ after a tag the default remote is known to have.
// A tag the remote is known NOT to have gets a dim ▵ ("local only") so the
// two states read apart at a glance; a tag with no verdict yet (the remote
// has not answered, or there is none) gets nothing — never a wrong answer.
function remoteMark(t) {
  if (t.remote === true) return `<span class="rtag on" title="on the remote">▲</span>`;
  if (t.remote === false) return `<span class="rtag off" title="local only — not on the remote">▵</span>`;
  return "";
}


// takeTags stores a tags payload. A payload with no remote verdict yet
// (remote_known false: the server has just started its background listing)
// arms ONE short re-fetch, because the hub's "tags" event that normally
// brings the verdict can fire before this page's event stream is even
// connected — a fast remote answers in milliseconds — and a lost event would
// leave the rows unmarked until the next interval. The backoff stops on the
// first verdict; a remote that never answers costs three small requests.
const TAG_VERDICT_RETRY_MS = [1500, 4000, 10000];
let tagVerdictTimer = null;
let tagVerdictTry = 0;

function takeTags(tg) {
  state.tags = tg.tags || [];
  state.tagsTruncated = !!tg.truncated;
  if (tg.remote_known !== false) {
    tagVerdictTry = 0;
    clearTimeout(tagVerdictTimer);
    tagVerdictTimer = null;
    return;
  }
  if (tagVerdictTimer || tagVerdictTry >= TAG_VERDICT_RETRY_MS.length) return;
  tagVerdictTimer = setTimeout(async () => {
    tagVerdictTimer = null;
    tagVerdictTry++;
    const asked = sideQuery("tags");
    const again = await getJSON("/api/tags?" + tagsQuery()).catch(() => null);
    if (!again || asked !== sideQuery("tags")) return;
    takeTags(again);
    renderTags();
  }, TAG_VERDICT_RETRY_MS[tagVerdictTry]);
}


function renderTags() {
  let html = sortedBy("tags", state.tags, (t) => t.name)
    .map(
      (t) =>
        `<li data-h="${esc(t.target)}" data-n="${esc(t.name)}">${mark(false)}${esc(t.name)}${remoteMark(t)}` +
        (t.subject ? `<span class="tsub">${esc(t.subject)}</span>` : "") +
        `</li>`
    )
    .join("");
  html += noMatchRow("tags", state.tags.length);
  // The last row is the pager, not a notice: clicking it loads the next page.
  if (state.tagsTruncated) html += `<li class="more">… show ${TAGS_PAGE} more</li>`;
  $("tags-list").innerHTML = html;
}


// compactRel squeezes git's "13 hours ago" into "13h" so the sidebar row's
// width goes to the subject, not the age. Unrecognized forms pass through.
function compactRel(rel) {
  const m = /^(\d+)\s+(second|minute|hour|day|week|month|year)s?\s+ago$/.exec(rel || "");
  if (!m) return rel || "";
  return m[1] + (m[2] === "month" ? "mo" : m[2][0]);
}


// The reflog section opens on one page and grows by another page each time the
// "show more" row is clicked. reflogWindow — not a fixed 100 — is what every
// later fetch asks for, so a background refresh cannot fold an expanded
// section back down to the first page.
const REFLOG_PAGE = 100;
let reflogWindow = REFLOG_PAGE;
let reflogLoading = false;


async function moreReflog() {
  if (reflogLoading || !state.reflogTruncated) return; // one page at a time
  reflogLoading = true;
  const row = $("reflog-list").querySelector("li.more");
  if (row) row.textContent = "… loading";
  const want = reflogWindow + REFLOG_PAGE;
  const asked = sideQuery("reflog");
  const rl = await getJSON("/api/reflog?" + reflogQuery(want)).catch(() => null);
  reflogLoading = false;
  if (asked !== sideQuery("reflog")) return;
  if (!rl) {
    renderReflog(); // put the row back; the section is unchanged
    return;
  }
  reflogWindow = want;
  state.reflog = rl.entries || [];
  state.reflogTruncated = !!rl.truncated;
  renderReflog();
}


function renderReflog() {
  // Column-ish row: @{N} (the recovery selector, shortened for display —
  // data-s keeps the full form the menus use), short sha, subject
  // (ellipsized), compact age pinned right.
  let html = state.reflog
    .map(
      (e) =>
        `<li data-h="${esc(e.hash)}" data-s="${esc(e.selector)}">` +
        mark(false) +
        `<span class="rsel">${esc(e.selector.replace(/^HEAD@/, "@"))}</span>` +
        `<span class="rsha">${esc(e.short || "")}</span>` +
        `<span class="rsub">${esc(e.subject || "")}</span>` +
        (e.rel ? `<span class="rrel" title="${esc(e.rel)}">${esc(compactRel(e.rel))}</span>` : "") +
        `</li>`
    )
    .join("");
  html += noMatchRow("reflog", state.reflog.length);
  // The last row is the pager, not a notice: clicking it fetches the next page.
  if (state.reflogTruncated) html += `<li class="more">… show ${REFLOG_PAGE} more</li>`;
  $("reflog-list").innerHTML = html;
}


// stashVisible is the TUI stash window's / filter: a case-insensitive
// substring of "<ref>  <subject>" ("" = every stash).
function stashVisible(entries, q) {
  const needle = String(q || "").toLowerCase();
  if (!needle) return entries;
  return entries.filter((e) => (e.ref + "  " + (e.subject || "")).toLowerCase().includes(needle));
}


function renderStashes() {
  const rows = stashVisible(state.stashes, sideQuery("stashes"));
  $("stashes-list").innerHTML = rows
    .map(
      (s) =>
        `<li data-r="${esc(s.ref)}"${s.sha ? ` data-h="${esc(s.sha)}"` : ""}>${mark(false)}${esc(s.ref)}` +
        (s.subject ? `<span class="tsub">${esc(s.subject)}</span>` : "") +
        `</li>`
    )
    .join("") + noMatchRow("stashes", rows.length);
}

// The stash filter (the TUI's / in the stash window) is the section's search
// box (sidesearch.js): typing narrows live, esc clears. The header's /
// control stands in for the key — it puts the caret in the box.
onSideSearch("stashes", () => renderStashes());


// A branch is checked out in at most one worktree, and both lists are
// already in hand (the sidebar fetches them together), so the join is a
// client-side lookup — same shape as the TUI's worktreeAbsPathForBranch.
// No match (the common case) simply omits the row.
function worktreePathForBranch(name, worktrees = state.worktrees) {
  const w = worktrees.find((x) => heldBranch(x) === name);
  return w ? w.path : null;
}




// Deliberately NO backdrop-closes handler, unlike the picker overlays. A
// report is a document you read, and the chip that raised it is cleared the
// moment it opens — so a stray click outside the box used to discard the
// only copy in the UI. Double-clicking the ready chip did exactly that: the
// first click opened the report, the second landed on this backdrop.
// Closing stays explicit: the close button, or esc via the layer stack.

// The global create-branch entry (☰ / palette): same op as the branch
// menu's row, but with no start point on the wire — the server reads that as
// HEAD, which is what "new branch" means with nothing selected.
// openCreateBranchPrompt now lives in ops.js — the commits panel opens it too
// (branch from the selected commit), and commits.js cannot import from here
// without closing a cycle (this module already imports commits.js).


// The rows are grouped by what they do to the repo — navigate, move commits
// around, create things, inspect, scope, copy, and finally the two that change
// the branch itself (rename, delete). Separators are pushed unconditionally;
// showCtxMenu drops the ones a missing row leaves stranded.
// copyBranchSha is the TUI's Copy commit sha: the full id, read when clicked.
// A failed read falls back to the short id the row already has, as there.
function copyBranchSha(b) {
  getJSON("/api/branch-sha?name=" + encodeURIComponent(b.name))
    .then((d) => d.sha, () => b.hash)
    .then((sha) => (sha ? copyText(sha, "commit sha " + sha.slice(0, 7)) : opLine("copy commit sha: no commit id for " + b.name, true)));
}

function showBranchMenu(b, x, y) {
  const items = [{ label: "go to tip", act: () => gotoBranchTip(b) }];
  if (!b.is_head) items.push({ label: "switch to " + b.name, act: () => startSwitch(b.name) });
  if (b.is_head) {
    // The checked-out branch: pulling it rewrites the working tree, so it
    // goes through the confirming current-branch path the header button uses.
    items.push({ label: "pull " + b.name, act: () => doPull() });
  } else {
    items.push({ label: "pull " + b.name + " (stay here)", act: () => doPullBranch(b.name) });
  }
  items.push({ sep: true });
  if (b.is_head) items.push({ label: "push " + b.name, act: () => doPush() });
  else items.push({ label: "push " + b.name, act: () => doPushBranch(b.name) });
  // Not marked danger: the row opens the force-mode modal, where the actual
  // destructive options are the red ones.
  items.push({ label: "force push " + b.name + "…", act: () => doForcePush(b.name) });
  // The DnD pair-menu ops as plain rows against the CURRENT branch — the
  // accessible route to the same startOp calls (drag is the power-user path).
  // Labels spell the direction, and the labelled row is the confirmation (the
  // DnD precedent). Hidden on detached HEAD (no is_head row to pair with).
  const cur = state.branches.find((x) => x.is_head);
  if (!b.is_head && cur) {
    items.push({
      label: "merge " + b.name + " into current (" + cur.name + ")",
      act: () => startOp({ op: "merge", branch: b.name, onto: cur.name }, "merging " + b.name + " into " + cur.name),
    });
    items.push({
      label: "rebase current (" + cur.name + ") onto " + b.name,
      act: () => startOp({ op: "rebase", branch: cur.name, onto: b.name }, "rebasing " + cur.name + " onto " + b.name),
    });
    // ff-only advance of the current branch to this branch's tip: no merge
    // commit, no rewrite; the engine refuses when the tip is not strictly
    // ahead, so the row is safe to offer unconditionally.
    items.push({
      label: "fast-forward current (" + cur.name + ") to " + b.name,
      act: () => startOp({ op: "fast-forward", branch: b.name }, "fast-forwarding " + cur.name + " to " + b.name),
    });
  }
  items.push({ sep: true });
  items.push({
    label: "create branch from here…",
    act: () => openCreateBranchPrompt(b.name),
  });
  // The TUI's w / W: the create-worktree dialog for the branch — offered on
  // every branch, as there: e / p make a NEW branch from one that already
  // has a worktree.
  items.push({ label: "create worktree for this branch…", act: () => openWorktreeDialog({ from: "branch", start: b.name }) });
  items.push({ label: "create worktree & switch…", act: () => openWorktreeDialog({ from: "branch", start: b.name, switchOnCreate: true }) });
  if (!worktreePathForBranch(b.name)) {
    // The reuse counterpart: check the branch out in an existing idle
    // worktree instead of adding one (the TUI's "Recycle a worktree").
    if (recycleCandidates(state.worktrees, state.worktree, state.sessions).length) {
      items.push({
        label: "recycle a worktree…",
        act: () => openRecyclePicker({ branch: b.name }, b.name, x, y),
      });
    }
  }
  // Not gated on "does this branch have versions" — that would cost a read
  // on every menu open; the popup shows the empty state instead (the TUI's
  // branchVersionsRow rule).
  items.push({ sep: true });
  // A feature preflight turned off has nothing to open — the entry point is
  // removed rather than left to fail on click.
  if (!featureDisabled("versions")) {
    items.push({ label: "previous versions…", act: () => openVersions(b.name) });
  }
  items.push({ label: "review " + b.name + " (AI)…", act: () => startReview("branch", b.name) });
  items.push({ sep: true });
  if (state.solo === b.name) {
    items.push({ label: "exit solo (show every branch)", act: () => setSolo("") });
  } else {
    items.push({ label: "solo this branch", act: () => setSolo(b.name) });
  }
  // The TUI's Add / Remove from commit view: the commit list shows the
  // history of a SET of branches; the last one removed shows every branch.
  items.push(
    inScope(state, b.name)
      ? { label: "remove from commit view", act: () => scopeOp("remove", b.name) }
      : { label: "add to commit view", act: () => scopeOp("add", b.name) }
  );
  // Show all branches, while scoped — unless the solo row above already is
  // that act.
  if (state.scope.length && state.solo !== b.name) items.push({ label: "show all branches", act: () => setSolo("") });
  items.push({ sep: true });
  items.push({ label: "copy branch name", act: () => copyText(b.name, "branch name " + b.name) });
  // b.hash is git's abbreviated sha (%(objectname:short)) — the same value
  // the TUI's row copies, and short enough to name in full on the line.
  if (b.hash) items.push({ label: "copy commit id", act: () => copyText(b.hash, "commit id " + b.hash) });
  items.push(...branchLinkRows(b));
  items.push({ label: "copy commit sha", act: () => copyBranchSha(b) });
  const wt = worktreePathForBranch(b.name);
  if (wt) {
    items.push({ label: "copy worktree absolute path", act: () => copyText(wt, "absolute path " + wt) });
    // The TUI's ctrl+s on a branch row: jump to the worktree it is checked
    // out in (this page then shows that worktree).
    if (wt !== state.worktree) items.push({ label: "go to its worktree", act: () => doReroot(wt) });
  }
  // The marks (ctrl+click, m): with two or more marked this menu is not shown.
  items.push({ sep: true });
  items.push({
    label: state.bmarks.includes(b.name) ? "unmark this branch" : "mark this branch (ctrl+click)",
    act: () => setBranchMarks(toggleBMark(state.bmarks, b.name)),
  });
  if (state.bmarks.some((n) => n !== b.name)) items.push({ label: "unmark all branches", act: () => setBranchMarks([]) });
  // Last group: the two rows that act on the branch itself. Rename sits with
  // delete rather than with the ops above — both change what the branch IS,
  // not where its commits are.
  items.push({ sep: true });
  items.push({
    label: "rename branch…",
    act: () =>
      openPrompt({
        title: "Rename " + b.name + " to:",
        value: b.name,
        onSubmit: (name) => {
          if (name === b.name) return; // no-op, and the engine would refuse it
          startOp({ op: "rename-branch", branch: b.name, name }, "renaming " + b.name);
        },
      }),
  });
  if (!b.is_head) {
    items.push({
      label: "delete " + b.name,
      danger: true,
      act: () => startOp({ op: "delete-branch", branch: b.name }, "deleting " + b.name),
    });
  }
  items.push(...extraRows("branch", b));
  showCtxMenu(items, x, y);
}


// --- ◆ marked branches (branchmarks.js: the rules) ---

function setBranchMarks(marks) {
  const had = state.bmarks.length;
  state.bmarks = marks;
  renderBranches();
  if ((marks.length || had) && !state.op) opLine(bmarkHint(marks));
}

const liveRow = (li) => !li.dataset.member || li.dataset.member === liveMemberPath();

// branchLi is the on-screen row of a branch of the repository on screen.
const branchLi = (name) => [...branchesList.querySelectorAll("li[data-n]")].find((li) => liveRow(li) && li.dataset.n === name);

// onLiveBranch runs a marking gesture on li's branch. Marks stay within one
// repository: a row of another workspace member is refused while any branch is
// marked; with none, gg goes to that member first.
function onLiveBranch(li, run) {
  const { n, member } = li.dataset;
  if (liveRow(li)) return run(n);
  if (state.bmarks.length) return opLine("marks stay within one repository");
  actOnRow(member, branchWorktree(member, n), () => {
    if (state.branches.some((b) => b.name === n)) run(n);
  });
}

// growBranchMarks is shift+↑/↓: the cursor's branch and the next one that way
// are marked, and the cursor goes there. Rows that are no branch are passed
// over; a run stops at the edge of its repository.
function growBranchMarks(row, down) {
  const rows = [...branchesList.querySelectorAll("li")];
  let marks = row.dataset.n ? addBMarks(state.bmarks, [row.dataset.n]) : state.bmarks;
  let to = null;
  for (let i = rows.indexOf(row) + (down ? 1 : -1); rows[i] && !to; i += down ? 1 : -1) {
    const { n, wt, member } = rows[i].dataset;
    if ((n || wt) && member && !liveRow(rows[i])) {
      setBranchMarks(marks);
      return opLine("marks stay within one repository");
    }
    if (n) to = n;
  }
  if (to) marks = addBMarks(marks, [to]);
  setBranchMarks(marks);
  if (to) moveSideRow(branchLi(to));
}

function deleteMarkedBranches() {
  const names = [...state.bmarks];
  startOp({ op: "delete-branches", path: state.branchesOf, branches: names }, "deleting " + names.length + " branches", (ev) => {
    if (ev.changed) setBranchMarks(state.bmarks.filter((n) => !names.includes(n)));
  });
}

// openMarkedPair opens the pair menu on two marked branches. Closing it keeps
// the marks, running a row clears them.
function openMarkedPair([a, b], x, y) {
  showBranchPairMenu(a, b, x, y, {
    wanted: () => state.bmarks.length === 2 && state.bmarks[0] === a && state.bmarks[1] === b,
    ran: () => {
      if (state.op) return; // the row is refused, or only reads
      state.bmarks = []; // quietly: the status line is the row's own
      renderBranches();
    },
  });
}

function showMarkedMenu(x, y) {
  const act = {
    delete: deleteMarkedBranches,
    pair: () => openMarkedPair(state.bmarks, x, y),
    unmark: () => setBranchMarks([]),
  };
  showCtxMenu(markedMenu(state.bmarks).map((r) => ({ label: r.label, danger: r.danger, act: act[r.id] })), x, y);
}

// menuAt is where a key opens a row's menu.
function menuAt(row) {
  const r = row.getBoundingClientRect();
  return [r.left + 24, r.bottom];
}

onBranchRowKey((e, row) => {
  const n = state.bmarks.length;
  const run = e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp");
  if (e.shiftKey && !run) return false;
  if (e.key === "Escape") {
    if (n) setBranchMarks([]);
    return n > 0;
  }
  if (n >= 2 && e.key === ".") {
    showMarkedMenu(...menuAt(row));
    return true;
  }
  if (n >= 2 && e.key === "d") {
    deleteMarkedBranches();
    return true;
  }
  if (!run && e.key !== " " && e.key !== "m") return false;
  if (row.dataset.wt && !run) {
    opLine("no branch on this row: the worktree is on a detached HEAD");
    return true;
  }
  if (!row.matches("li") || (!row.dataset.n && !run)) return false;
  if (opBusy()) return true;
  if (run) {
    if (row.dataset.n) onLiveBranch(row, (name) => growBranchMarks(branchLi(name) || row, e.key === "ArrowDown"));
    else growBranchMarks(row, e.key === "ArrowDown");
    return true;
  }
  if (e.key === "m") {
    onLiveBranch(row, (name) => setBranchMarks(toggleBMark(state.bmarks, name)));
    return true;
  }
  onLiveBranch(row, (name) => {
    const r = spaceBMark(state.bmarks, name);
    if (r.refused) return opLine("2 branches already marked — space a marked one to unmark, esc to unmark all");
    setBranchMarks(r.marks);
    if (r.pair) openMarkedPair(r.pair, ...menuAt(branchLi(name) || row));
  });
  return true;
});

// A shift+click marks rows, not text.
$("branches-list").addEventListener("mousedown", (e) => {
  if (e.shiftKey && e.button === 0) e.preventDefault();
});

// markClick is ctrl/cmd+click (mark or unmark) and shift+click (mark the run
// from the cursor), the commit list's gestures; on a row that is no branch it
// does nothing.
function markClick(li, e) {
  if (!li || !li.dataset.n || opBusy()) return;
  if (!e.shiftKey) return onLiveBranch(li, (name) => setBranchMarks(toggleBMark(state.bmarks, name)));
  const from = sideRowBeforePress();
  onLiveBranch(li, (name) => {
    const names = [...branchesList.querySelectorAll("li[data-n]")].filter(liveRow).map((x) => x.dataset.n);
    const start = from && from.dataset.n && liveRow(from) ? from.dataset.n : null;
    setBranchMarks(addBMarks(state.bmarks, branchRun(names, start, name)));
  });
}

$("branches-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  // A heading's filter chip sets THAT repository's filter, without going there.
  const chip = e.target.closest(".filterchip");
  if (chip) return openFilterMenu("branches", e.clientX, e.clientY, chip.dataset.member);
  if (e.ctrlKey || e.metaKey || e.shiftKey) return markClick(li, e);
  clearLandingUnless(li);
  if (li && li.dataset.review) return openReview(li.dataset.review, { kind: "list" });
  if (li && li.dataset.overview) return openPermanentOverview(li.dataset.overview);
  if (li && li.dataset.sid) return openConsole(li.dataset.sid, { fromBranches: true });
  if (li && li.classList.contains("ws-head")) return adoptMember(li.dataset.member);
  if (li && li.dataset.wt) return openDetachedRow(li.dataset.wt, li.dataset.member, li.dataset.h);
  if (!li || !li.dataset.n) return;
  const { n, member } = li.dataset;
  // A branch checked out in another worktree goes there first, in this
  // repository too (the Worktrees row's switch); its tip is then on screen.
  const wt = member ? branchWorktree(member, n) : worktreePathForBranch(n, state.worktrees || []);
  const m = wsMembers().find((x) => x.path === member);
  const fallback = m ? defaultWorktreeOf(m, (memberRows(m.path) || {}).worktrees) : "";
  const plan = branchClickPlan(member, liveMemberPath(), wt, fallback, switchingWorktree());
  runRowPlan(plan, doReroot, switchLanded, liveMemberPath, () => {
    const b = state.branches.find((x) => x.name === n);
    if (b) gotoBranchTip(b);
  });
});

$("branches-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (li && li.classList.contains("ws-head") && li.classList.contains("missing")) {
    e.preventDefault();
    const [x, y, path] = [e.clientX, e.clientY, li.dataset.member];
    return void import("./relink.js").then((r) => r.missingMemberMenu(path, state.ws.name, x, y));
  }
  if (state.bmarks.length >= 2) {
    e.preventDefault();
    return showMarkedMenu(e.clientX, e.clientY);
  }
  if (li && li.dataset.review) {
    e.preventDefault();
    const rid = li.dataset.review;
    return reviewMenu(rid, e.clientX, e.clientY, () => openReview(rid, { kind: "list" }));
  }
  if (li && li.dataset.overview) {
    e.preventDefault();
    return overviewMenu(li.dataset.overview, e.clientX, e.clientY);
  }
  if (sessionRowMenu(li, e)) return;
  if (li && li.dataset.wt) {
    // A detached worktree's row is no branch: its two actions, the TUI's.
    e.preventDefault();
    const { wt, member, h } = li.dataset;
    const [x, y] = [e.clientX, e.clientY];
    const live = !member || member === liveMemberPath();
    const items = [];
    if (!live || pathKey(wt) !== pathKey(switchingWorktree())) items.push({ label: "go to worktree", act: () => doReroot(wt) });
    if (h) items.push({ label: "show commits", act: () => openDetachedRow(wt, member, h) }); // by value: a repaint under the menu detaches li
    return items.length ? showCtxMenu(items, x, y) : undefined;
  }
  if (!li || !li.dataset.n) return;
  e.preventDefault();
  const { n, member } = li.dataset;
  const [x, y] = [e.clientX, e.clientY];
  actOnRow(member, branchWorktree(member, n), () => {
    const b = state.branches.find((row) => row.name === n);
    if (b) showBranchMenu(b, x, y);
  });
});


// Drag a branch onto another to merge or rebase. The drop opens the shared
// ctx-menu naming the pair in both directions — the menu row IS the
// confirmation, the same standing the TUI's pair-op popup has.
const branchesList = $("branches-list");


branchesList.addEventListener("dragstart", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.n) return;
  state.dragBranch = li.dataset.n;
  state.dragMember = li.dataset.member || "";
  // Required for a drag to start at all in Firefox; also gives the browser
  // its default drag image.
  e.dataTransfer.setData("text/plain", li.dataset.n);
  e.dataTransfer.effectAllowed = "move";
});


branchesList.addEventListener("dragover", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.n) return;
  const sameRow = li.dataset.n === state.dragBranch && compareAllowed(state.dragMember, li.dataset.member);
  if (!state.dragBranch || sameRow) return;
  // preventDefault is what marks this element as a valid drop target.
  e.preventDefault();
  e.dataTransfer.dropEffect = "move";
  li.classList.add("drop-target");
});


branchesList.addEventListener("dragleave", (e) => {
  const li = e.target.closest("li");
  if (li) li.classList.remove("drop-target");
});


branchesList.addEventListener("dragend", () => {
  state.dragBranch = null;
  clearDropTargets();
});


branchesList.addEventListener("drop", (e) => {
  const li = e.target.closest("li");
  const src = state.dragBranch;
  state.dragBranch = null;
  clearDropTargets();
  if (!li || !li.dataset.n || !src) return;
  const dst = li.dataset.n;
  if (!compareAllowed(state.dragMember, li.dataset.member)) {
    e.preventDefault();
    return opLine("compare works within one repository");
  }
  if (dst === src) return;
  e.preventDefault();
  // Two branches of a sleeping member: there first, or the menu's merge and
  // rebase run in the repository on screen.
  const { clientX, clientY } = e;
  actOnRow(li.dataset.member, "", () => showBranchPairMenu(src, dst, clientX, clientY));
});


function clearDropTargets() {
  for (const el of $("branches-list").querySelectorAll(".drop-target")) {
    el.classList.remove("drop-target");
  }
}


// showBranchPairMenu offers the two-branch operations on (dragged, dropped-on).
// Directions are spelled out in the labels so the pair never carries implicit
// meaning: merge ends on dst, rebase rewrites and ends on src. Before the
// menu renders, /api/ff-pair says whether one tip is strictly behind the
// other — only then does a fast-forward row appear, naming the direction the
// probe fixed. A probe failure fails open: the menu still shows, without the
// row (the standard ops carry their own guards). marks, for a marked pair:
// wanted() false = it was unmarked while the probe ran, so no menu; ran() runs
// before the picked row.
async function showBranchPairMenu(src, dst, x, y, marks) {
  const items = [
    {
      label: "merge " + src + " into " + dst,
      act: () => startOp({ op: "merge", branch: src, onto: dst }, "merging " + src + " into " + dst),
    },
    {
      label: "rebase " + src + " onto " + dst,
      act: () => startOp({ op: "rebase", branch: src, onto: dst }, "rebasing " + src + " onto " + dst),
    },
  ];
  try {
    const ff = await getJSON("/api/ff-pair?a=" + encodeURIComponent(src) + "&b=" + encodeURIComponent(dst));
    if (ff.ok) {
      // Sits with the tip-movers: it advances ff.behind's ref (no merge
      // commit, no rewrite); the engine re-checks ahead-ness at run time.
      items.push({
        label: "fast-forward " + ff.behind + " to " + ff.ahead,
        act: () =>
          startOp({ op: "fast-forward", branch: ff.behind, onto: ff.ahead }, "fast-forwarding " + ff.behind + " to " + ff.ahead),
      });
    }
  } catch {
    // fail open — no fast-forward row
  }
  items.push({
    // Opens an editor; nothing runs until you start it there, which is
    // why it sits with the ops rather than below the read-only row.
    label: "interactive rebase " + src + " onto " + dst + "…",
    act: () => openRebaseEditor(src, dst),
  });
  // Read-only, so it sits below the ops that rewrite history. The arrow is
  // the comparison's direction (src is the old side); ↔ is one cramped cell
  // in the menu's monospace font and read as a left arrow.
  items.push({ label: "compare " + src + " → " + dst, act: () => openCompare(src, dst) });
  // Read-only: what merging src into dst would bring in — the once / save /
  // swap dialog the TUI's pair row asks (previews.js, through the window).
  items.push({
    label: "merge preview " + src + " → " + dst + "…",
    act: () => window.__ggPreviewPair && window.__ggPreviewPair(src, dst),
  });
  // Read-only too: what src and dst would each bring into a base the user
  // names next (previews.js owns the flow; the handle goes through the window).
  items.push({
    label: "symmetric merge preview " + src + ", " + dst + "…",
    act: () => window.__ggSymmetricPreview && window.__ggSymmetricPreview(src, dst),
  });
  if (marks) {
    if (!marks.wanted()) return;
    for (const it of items) {
      const act = it.act;
      it.act = () => {
        marks.ran();
        act();
      };
    }
  }
  showCtxMenu(items, x, y);
}


// Left-click a remote branch: show its tip commit (a READ, like tags).
$("remotes-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li) return;
  if (li.classList.contains("more")) {
    moreRemotes();
    return;
  }
  if (li.classList.contains("rlook")) {
    openRemoteHeads(state.sideSearch.remotes.trim());
    return;
  }
  if (!li.dataset.h) return;
  openCommitByHash(li.dataset.h, li.dataset.n);
});


// openRecyclePicker turns the menu into one row per candidate worktree (the
// TUI's picker): the path cut in the MIDDLE and padded to one column, then
// the branch it has now. target is the op's branch half ({branch} or
// {ref, name}); onto names the branch the worktree ends on. A worktree in use
// (a running agent session, a claim, a reserve) is the op's own
// recycle.blocked question, answered in the decision modal.
function openRecyclePicker(target, onto, x, y) {
  const cands = recycleCandidates(state.worktrees, state.worktree, state.sessions);
  // Non-breaking: a menu button collapses runs of plain spaces, which would
  // undo both the gap and the column padding.
  const NBSP = "\u00a0";
  const gap = NBSP + NBSP;
  const suffix = (c) => gap + c.branch + (c.live ? gap + "(agent session running)" : "");
  const pathCols = Math.max(12, 72 - Math.max(...cands.map((c) => runes(suffix(c)).length)));
  const paths = cands.map((c) => elidePath(c.path, pathCols));
  const col = Math.max(...paths.map((p) => runes(p).length));
  const items = [{ header: "recycle a worktree onto " + onto }];
  cands.forEach((c, i) => {
    const start = () =>
      startOp({ op: "recycle-worktree", path: c.path, ...target }, "recycling " + c.path + " → " + onto);
    items.push({
      label: paths[i] + NBSP.repeat(col - runes(paths[i]).length) + suffix(c),
      act: start,
    });
  });
  // The menu that picked the row is closing; open the picker on the next tick
  // so its own close does not take the new one with it.
  setTimeout(() => showCtxMenu(items, x, y), 0);
}


function showRemoteMenu(rb, x, y) {
  const cur = state.branches.find((x) => x.is_head);
  const items = [
    { label: "show commit", act: () => openCommitByHash(rb.hash, rb.name) },
    {
      // Materialize under a local name, staying on the current branch. The
      // engine is fast-forward-safe: a diverged local name is refused —
      // rerun with a different name.
      label: "check out " + rb.name + " as…",
      act: () =>
        openPrompt({
          title: "Check out " + rb.name + " as local branch (stay here):",
          value: rb.branch,
          onSubmit: (name) => startOp({ op: "checkout-remote", ref: rb.name, name }, "checking out " + rb.name + " as " + name),
        }),
    },
    {
      label: "switch to " + rb.name + " as…",
      act: () =>
        openPrompt({
          title: "Check out " + rb.name + " as local branch and switch to it:",
          value: rb.branch,
          onSubmit: (name) => startOp({ op: "checkout-remote", ref: rb.name, name, switch: true }, "switching to " + rb.name + " as " + name),
        }),
    },
    // The TUI's "Create worktree from <remote>": a new branch named after
    // the remote one, cut at it, in the create-worktree dialog.
    { label: "create worktree from " + rb.name + "…", act: () => openWorktreeDialog({ from: "remote", start: rb.name, prefill: rb.branch }) },
  ];
  // Recycle onto the remote branch: the op checks it out first under the
  // prompted local name (created tracking it, or fast-forwarded — a diverged
  // one fails; rerun with another name), then recycles the picked worktree.
  // Hidden when that name is already checked out somewhere.
  if (!worktreePathForBranch(rb.branch) && recycleCandidates(state.worktrees, state.worktree, state.sessions).length) {
    items.push({
      label: "recycle a worktree…",
      act: () =>
        openPrompt({
          title: "Recycle a worktree onto " + rb.name + ", as local branch:",
          value: rb.branch,
          onSubmit: (name) => openRecyclePicker({ ref: rb.name, name }, name, x, y),
        }),
    });
  }
  if (cur) {
    items.push({
      label: "merge " + rb.name + " into current (" + cur.name + ")",
      act: () => startOp({ op: "merge", branch: rb.name, onto: cur.name }, "merging " + rb.name + " into " + cur.name),
    });
    items.push({
      label: "rebase current (" + cur.name + ") onto " + rb.name,
      act: () => startOp({ op: "rebase", branch: cur.name, onto: rb.name }, "rebasing " + cur.name + " onto " + rb.name),
    });
  }
  // Only on the CURRENT branch's own remote counterpart — resetting to
  // another branch's remote would move the wrong branch (the TUI rule; the
  // server enforces it too). The preset hard mode skips every engine guard,
  // so this local confirm is the only one.
  if (cur && rb.branch === cur.name) {
    items.push({ sep: true });
    items.push({
      label: "reset current (" + cur.name + ") to " + rb.name + " tip",
      danger: true,
      act: () =>
        showRepoConfirm(
          "Reset " + cur.name + " to " + rb.name + "? This discards local commits and uncommitted changes.",
          ["abort", "reset"],
          (o) => {
            if (o === "reset") startOp({ op: "reset-remote", ref: rb.name }, "resetting " + cur.name + " to " + rb.name);
          }
        ),
    });
  }
  // Fenced on BOTH sides: the copy rows below must not read as part of the
  // red row above them.
  items.push({ sep: true });
  items.push({ label: "copy name", act: () => copyText(rb.name, "name " + rb.name) });
  if (rb.hash) items.push({ label: "copy commit id", act: () => copyText(rb.hash, "commit id " + rb.hash) });
  items.push({ sep: true });
  // Registered rows (check out remote branch…) sit second from the bottom,
  // fenced from the red delete row below them.
  items.push(...extraRows("remote", rb));
  items.push({ sep: true });
  items.push({
    // The engine's own confirm parks in the modal before the deletion is
    // pushed (the delete-branch precedent).
    label: "delete " + rb.name + " from remote",
    danger: true,
    act: () => startOp({ op: "delete-remote-branch", ref: rb.name }, "deleting " + rb.name),
  });
  showCtxMenu(items, x, y);
}

$("remotes-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.n) return;
  e.preventDefault();
  const rb = state.remotes.find((x) => x.name === li.dataset.n);
  if (rb) showRemoteMenu(rb, e.clientX, e.clientY);
});


function showWorktreeMenu(w, x, y) {
  const items = [{ label: "copy path", act: () => copyText(w.path) }];
  // A bare or detached worktree has no branch name to copy.
  if (w.branch) {
    items.push({ label: "copy branch name", act: () => copyText(w.branch, "branch name " + w.branch) });
  }
  // Every row except the served worktree can be switched to (the same
  // exemption the remove row uses). A TUI-hosted page asks the terminal,
  // which switches too.
  if (!(state.worktree && w.path === state.worktree)) {
    items.unshift({ label: "switch here", act: () => doReroot(w.path) });
  }
  // The served worktree's row gets no remove (the engine would refuse it
  // anyway); main is engine-guarded too.
  if (!(state.worktree && w.path === state.worktree)) {
    items.push({ sep: true });
    items.push({
      label: "remove worktree",
      danger: true,
      act: () => startOp({ op: "remove-worktree", path: w.path }, "removing " + w.path.split("/").pop()),
    });
  }
  items.push(...extraRows("worktree", w));
  showCtxMenu(items, x, y);
}

$("worktrees-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li) return;
  if (li && li.classList.contains("ws-head") && li.classList.contains("missing")) {
    e.preventDefault();
    const [x, y, path] = [e.clientX, e.clientY, li.dataset.member];
    return void import("./relink.js").then((r) => r.missingMemberMenu(path, state.ws.name, x, y));
  }
  if (sessionRowMenu(li, e)) return;
  if (!li.dataset.p) return;
  e.preventDefault();
  const { p, member } = li.dataset;
  const [x, y] = [e.clientX, e.clientY];
  actOnRow(member, p, () => {
    const w = state.worktrees.find((row) => row.path === p);
    if (w) showWorktreeMenu(w, x, y);
  });
});

// ONE left click on a sidebar section header folds or unfolds its list - long
// branch/tag lists otherwise force constant scrolling. (It used to take a
// double click, and two of the six lists ignored it entirely.)
//
// COLLAPSED_DEFAULT are the sections a FIRST RUN starts folded: the reference
// lists you consult now and then, so the sidebar opens on what you steer with
// (branches, remotes, worktrees) rather than a screenful of tags. It applies
// only until something is saved - after that, your own layout is what returns.
const COLLAPSED_DEFAULT = ["previews", "prs", "tags", "stashes", "reflog", "bookmarks", "shelf"];

// Every header carries its state as a chevron - pointing down when open,
// right when folded - so a folded section still reads as something you can
// open. The header owns the sort chip too (rather than the chip living in the
// HTML): this function rewrites the header on every fold, so anything it does
// not draw would be wiped the first time the section is toggled.
function applySection(name, collapsed) {
  $(name + "-list").classList.toggle("collapsed", collapsed);
  // Branches also carries the ⌖ locate control (the TUI's f on the Branches
  // tab): the list has no keyboard cursor to jump, so a click scrolls the
  // checked-out row into view instead.
  // Previews carries a + in the same slot: the list is the only one you ADD
  // to from the sidebar itself (the TUI's a on the Previews tab), and an
  // empty folded section otherwise offers no way in.
  const control =
    name === "branches"
      ? `<span class="locate" title="scroll to the current branch (f in the TUI)">\u2316</span>`
      : name === "previews"
        ? `<span class="locate" title="new merge preview (a in the TUI)">+</span>`
        : name === "prs"
          ? `<span class="locate" title="re-read the pull requests from the forge (r in the TUI)">\u27f3</span>`
          : name === "worktrees"
            ? `<span class="locate" title="scroll to the current worktree (f in the TUI)">\u2316</span>`
            : name === "stashes"
            ? `<span class="locate" title="filter the stashes (/ in the TUI)">/</span>`
            : "";
  // The section's id is short ("prs"); its header spells the name out.
  const label = name === "prs" ? "pull requests" : name;
  $(name + "-header").innerHTML =
    `<span class="sh-twist">${collapsed ? "\u25b8" : "\u25be"}\u00a0</span><span class="sh-ico"></span><span class="sh-label">${esc(label)}</span>` + control + filterChipHTML(name) + sortChipHTML(name);
}


// locateCurrentBranch scrolls the checked-out branch's row into view and
// flashes it — unfolding the section first if it is collapsed. Detached HEAD
// has no such row and says so on the op line.
// locateMiss is the TUI's f words when there is no row to land on.
function locateMiss(kind, name) {
  if (kind === "branches") return name ? name + " is hidden by the branch filter" : "no current branch: HEAD is detached";
  return "current worktree unknown";
}

function locateCurrentBranch() {
  if (isCollapsed("branches")) toggleSection("branches");
  const li = $("branches-list").querySelector("li.head");
  if (!li) {
    const head = (state.branches || []).find((b) => b.is_head);
    opLine(locateMiss("branches", head ? head.name : ""), true);
    return;
  }
  li.scrollIntoView({ block: "center" });
  li.classList.add("flash");
  setTimeout(() => li.classList.remove("flash"), 900);
}

// locateCurrentWorktree is locateCurrentBranch for the Worktrees list — the
// TUI's f there: the worktree this page shows, scrolled into view and
// flashed.
function locateCurrentWorktree() {
  if (isCollapsed("worktrees")) toggleSection("worktrees");
  const li = $("worktrees-list").querySelector("li.cur");
  if (!li) return opLine(locateMiss("worktrees", ""), true);
  li.scrollIntoView({ block: "center" });
  li.classList.add("flash");
  setTimeout(() => li.classList.remove("flash"), 900);
}

// revealHintEntry reveals the bookmark or shelf row a navigate's hint (spec
// §3.3) named — live.js's steerNavigate calls this AFTER the navigate has
// landed, unconditionally, never from inside the landing function itself
// (which has several early `return`s; a reveal placed after only one of
// them would silently skip every other shape — the same trap ruling S2
// named one file over). kind is "bookmark", "shelf" or "stash" (the
// server's toSteerWire already validated the closed set); "stash" has no
// producer and no row this page knows how to find, so it degrades with a
// notice rather than throwing (spec §3.3 rule 3: the hint degrades, it
// never fails). Both stores render `data-id` on every row (renderBookmarks/
// renderShelf), so the lookup is a plain attribute selector — escaped,
// since parseLinkHint permits a `"` in an id.
//
// A miss in the LOADED list proves nothing: both lists are pages (200 rows;
// the shelf's is one bucket of several), while a hint names one ENTRY. So a
// miss asks the store by id — /api/bookmarks?id=, /api/shelf?id= (domain's
// ShelfFind scans every bucket) — and only the server's 404 is "gone".
async function revealHintEntry(kind, id) {
  const listName = kind === "bookmark" ? "bookmarks-list" : kind === "shelf" ? "shelf-list" : null;
  if (!listName) {
    opLine("gg link: this page cannot reveal a " + kind + " hint", true);
    return;
  }
  const sectionName = kind === "bookmark" ? "bookmarks" : "shelf";
  let li = $(listName).querySelector('li[data-id="' + CSS.escape(id) + '"]');
  let unchecked = false; // the lookup itself failed, so "is gone" is unprovable
  if (!li) {
    const found = await findEntryByID(kind, id);
    li = found.li;
    unchecked = found.unchecked;
  }
  if (!li) {
    // Absent — the hint degrades, it never fails: the navigate already
    // landed elsewhere (the with-address shape), or, for a hint-only link,
    // the server already hard-refused an absent one before this could ever
    // post (ruling S11) — either way, no popup, just a notice. `unchecked`
    // keeps the two cases apart: a store we could not read is not a store
    // that lacks the entry, and "is gone" would be a claim we cannot make.
    opLine(
      unchecked
        ? "gg link: could not look up " + kind + " " + id + "; the link still landed"
        : "gg link: " + kind + " " + id + " is gone; the link still landed",
      true
    );
    return;
  }
  if (isCollapsed(sectionName)) {
    toggleSection(sectionName);
    li = $(listName).querySelector('li[data-id="' + CSS.escape(id) + '"]') || li; // the unfold redrew the list
  }
  li.scrollIntoView({ block: "center" });
  li.classList.add("flash");
  setTimeout(() => li.classList.remove("flash"), 900);
}

// findEntryByID is revealHintEntry's miss path: one GET for the one entry,
// merged into the loaded list (so a later reveal or an ordinary re-render
// finds it too) and re-rendered, returning the now-present <li>. Only a 404
// is "no such entry"; anything else leaves the question open.
async function findEntryByID(kind, id) {
  const shelf = kind === "shelf";
  let body;
  try {
    body = await getJSON((shelf ? "/api/shelf?id=" : "/api/bookmarks?id=") + encodeURIComponent(id));
  } catch (e) {
    return { li: null, unchecked: e.status !== 404 };
  }
  const hit = (body.entries || []).find((e) => e.id === id);
  if (!hit) return { li: null, unchecked: false };
  const key = shelf ? "shelf" : "bookmarks";
  if (!(state[key] || []).some((e) => e.id === id)) state[key] = (state[key] || []).concat([hit]);
  if (shelf) renderShelf();
  else renderBookmarks();
  return { li: $(shelf ? "shelf-list" : "bookmarks-list").querySelector('li[data-id="' + CSS.escape(id) + '"]'), unchecked: false };
}


// isCollapsed reads the fold straight off the list, so redrawing a header
// (after a sort cycle) cannot flip the chevron by accident.
function isCollapsed(name) {
  return $(name + "-list").classList.contains("collapsed");
}


// cycleListSort advances one list to its next order. The remotes and tags
// payloads are capped server-side, so those two REFETCH under the new order
// (see sortParam); the rest are complete in hand and just re-render.
async function cycleListSort(name) {
  setSortMode(name, nextSortMode(name));
  applySection(name, isCollapsed(name)); // redraw the chip's label
  if (name === "remotes") {
    await fetchRemotes();
    return;
  }
  if (name === "tags") {
    await fetchTags();
    return;
  }
  if (name === "branches") renderBranches();
  if (name === "worktrees") renderWorktrees();
}


function foldedSections() {
  return SECTIONS.filter((n) => $(n + "-list").classList.contains("collapsed"));
}


function toggleSection(name) {
  applySection(name, !isCollapsed(name));
  // A list drawn while folded had no width to cut its paths to.
  if (name === "bookmarks") renderBookmarks();
  if (name === "shelf") renderShelf();
  const folded = foldedSections();
  lsSet("gg.sidebar.collapsed", JSON.stringify(folded)); // same-session cache
  saveUI({ sections: folded }); // the copy that survives a restart
}


// applyStoredSections re-applies a layout that came back from the server. The
// caller passes null on a first run, which leaves COLLAPSED_DEFAULT standing.
function applyStoredSections(names) {
  if (!Array.isArray(names)) return;
  SECTIONS.forEach((n) => applySection(n, names.includes(n)));
}

SECTIONS.forEach((n) => {
  $(n + "-header").addEventListener("click", (e) => {
    // The chip lives INSIDE the header, whose click folds the section — so it
    // claims its own clicks rather than folding what you were re-ordering.
    if (e.target.closest(".filterchip")) {
      openFilterMenu(n, e.clientX, e.clientY);
      return;
    }
    if (e.target.closest(".sortchip")) {
      cycleListSort(n);
      return;
    }
    if (e.target.closest(".locate")) {
      // The previews header's control ADDS instead of locating. previews.js
      // cannot be imported here (files.js/ops.js import this module, so the
      // edge would close a cycle), so it hands the flow over on the window.
      if (n === "previews") {
        if (isCollapsed(n)) toggleSection(n); // the new row must land in view
        if (window.__ggAddPreview) window.__ggAddPreview();
        return;
      }
      // The pull-requests header's control RE-READS the forge (prs.js hands
      // the flow over on the window for the same import-cycle reason).
      if (n === "prs") {
        if (window.__ggRefreshPRs) window.__ggRefreshPRs();
        return;
      }
      if (n === "stashes") {
        focusSideSearch("stashes");
        return;
      }
      if (n === "worktrees") {
        locateCurrentWorktree();
        return;
      }
      locateCurrentBranch();
      return;
    }
    toggleSection(n);
  });
});


// Restore persisted sidebar state (b-key visibility + per-section
// collapse). The collapsed class lives on the persistent <ul> containers,
// so a one-time boot restore survives every re-render.
// A MISSING key is a first run and gets COLLAPSED_DEFAULT; a saved EMPTY list
// means "I opened them all", a decision to honour - so the two are
// deliberately not conflated.
(function restoreSidebar() {
  const saved = lsGet("gg.sidebar.collapsed");
  let names = COLLAPSED_DEFAULT;
  if (saved !== null && saved !== undefined && saved !== "") {
    try {
      const parsed = JSON.parse(saved);
      names = Array.isArray(parsed) ? parsed : COLLAPSED_DEFAULT;
    } catch {
      names = COLLAPSED_DEFAULT;
    }
  }
  SECTIONS.forEach((n) => applySection(n, names.includes(n)));
  if (lsGet("gg.sidebar.hidden") === "1") {
    state.sidebar = false;
    $("panes").classList.add("nosb");
  }
})();


$("tags-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li) return;
  if (li.classList.contains("more")) {
    moreTags();
    return;
  }
  if (!li.dataset.h) return;
  openCommitByHash(li.dataset.h, "🏷 " + li.dataset.n);
});


// refreshRemoteTagStatus is the TUI's Tags "Refresh remote status": one
// listing of the remote's tags now; the ▲ markers follow the tags event.
async function refreshRemoteTagStatus() {
  opLine("listing the remote's tags…");
  try {
    const got = await postJSON("/api/remote-tags/refresh", {});
    opLine(got.remote + " tag" + (got.remote === 1 ? "" : "s") + " on the remote");
  } catch (e) {
    opLine("remote tags: " + (e.message || e), true);
  }
}


function showTagMenu(tg, x, y) {
  showCtxMenu(
    [
      { label: "show commit", act: () => openCommitByHash(tg.target, "🏷 " + tg.name) },
      // The reflog checkout's two explicit lanes, addressed by tag name so
      // the reflog reads "moving to <tag>". Detached is the inspect-only
      // escape hatch; the branch lane prefills the tag name (TUI parity).
      { label: "check out " + tg.name + " (detached)", act: () => startOp({ op: "checkout-tag", tag: tg.name }, "checking out " + tg.name) },
      {
        label: "check out " + tg.name + " as new branch…",
        act: () =>
          openPrompt({
            title: "New branch at " + tg.name + ", then switch to it:",
            value: tg.name,
            onSubmit: (name) => startOp({ op: "checkout-tag", tag: tg.name, name }, "creating " + name + " at " + tg.name),
          }),
      },
      // A tag is a ref to git log like any other, so the branch solo scope
      // machinery carries it; the top-bar chip is the shared exit.
      state.solo === tg.name
        ? { label: "exit solo (show every branch)", act: () => setSolo("") }
        : { label: "solo this tag", act: () => setSolo(tg.name) },
      {
        // The TUI's third checkout lane: a new worktree on a new branch at
        // the tag (the commit menu's create-worktree flow).
        label: "check out " + tg.name + " as a new worktree…",
        act: () => openWorktreeDialog({ from: "tag", start: tg.name, prefill: tg.name }),
      },
      { label: "refresh remote status", act: refreshRemoteTagStatus },
      { label: "copy name", act: () => copyText(tg.name) },
      // target is git's abbreviated sha (the branch-menu copy-id precedent:
      // short enough to name in full on the notice line).
      { label: "copy commit id", act: () => copyText(tg.target, "commit id " + tg.target) },
      {
        // Force-recreates the tag as annotated at its current target (the
        // server re-reads the target itself). Prefilled with the current
        // subject, the TUI popup's prefill.
        label: "annotate " + tg.name + "…",
        act: () =>
          openPrompt({
            title: "Annotate " + tg.name + " — message:",
            value: tg.subject || "",
            onSubmit: (msg) => startOp({ op: "annotate-tag", tag: tg.name, message: msg }, "annotating " + tg.name),
          }),
      },
      // The engine resolves the remote (auto for one, a parked pick for
      // several); delete-from-remote confirms via its own parked decision,
      // so neither row needs a local confirm.
      { label: "push tag", act: () => startOp({ op: "push-tag", tag: tg.name }, "pushing tag " + tg.name) },
      { sep: true },
      // "delete from remote" is offered only while the remote may have the
      // tag: known-absent (▵) hides it, since a row that runs a remote
      // delete against a tag the remote never had is a trap; unknown keeps
      // it (the remote has not answered — the op's own confirm still gates).
      ...(tg.remote === false
        ? []
        : [
            {
              label: "delete " + tg.name + " from remote",
              danger: true,
              act: () => startOp({ op: "delete-remote-tag", tag: tg.name }, "deleting tag " + tg.name + " from remote"),
            },
          ]),
      {
        label: "delete " + tg.name,
        danger: true,
        // engine.DeleteTag is decision-free, so the confirm lives here — a
        // right-click plus one click must never delete a ref unconfirmed.
        act: () =>
          showRepoConfirm("Delete tag " + tg.name + "?", ["abort", "delete"], (o) => {
            if (o === "delete") startOp({ op: "delete-tag", tag: tg.name }, "deleting tag " + tg.name);
          }),
      },
      ...extraRows("tag", tg),
    ],
    x,
    y
  );
}

$("tags-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.n) return;
  e.preventDefault();
  const tg = state.tags.find((x) => x.name === li.dataset.n);
  if (tg) showTagMenu(tg, e.clientX, e.clientY);
});


$("stashes-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.h) return; // a sha-less row ignores left-click
  const st = state.stashes.find((x) => x.ref === li.dataset.r);
  if (st) openStashDetail(st);
});


function showStashMenu(st, x, y) {
  const items = [];
  if (st.sha) items.push({ label: "show changes", act: () => openStashDetail(st) });
  items.push({ label: "apply", act: () => startOp({ op: "stash-apply", ref: st.ref, sha: st.sha || "" }, "applying " + st.ref) });
  items.push({ label: "pop", act: () => startOp({ op: "stash-pop", ref: st.ref, sha: st.sha || "" }, "popping " + st.ref) });
  items.push({ sep: true });
  items.push({
    label: "drop " + st.ref,
    danger: true,
    // engine.StashDrop is decision-free — the confirm lives here (the
    // delete-tag precedent; the TUI confirms drop with y/n too).
    act: () =>
      showRepoConfirm("Drop " + st.ref + "?", ["abort", "drop"], (o) => {
        if (o === "drop") startOp({ op: "stash-drop", ref: st.ref, sha: st.sha || "" }, "dropping " + st.ref);
      }),
  });
  items.push({ label: "copy stash ref", act: () => copyText(st.ref, "stash ref " + st.ref) });
  items.push(...extraRows("stash", st));
  showCtxMenu(items, x, y);
}

$("stashes-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.r) return;
  e.preventDefault();
  const st = state.stashes.find((x) => x.ref === li.dataset.r);
  if (st) showStashMenu(st, e.clientX, e.clientY);
});


// Reflog rows address commits by full sha, so a dangling commit (dropped,
// reset past, rewritten) still opens — git serves it by id on demand.
$("reflog-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li) return;
  if (li.classList.contains("more")) {
    moreReflog();
    return;
  }
  if (!li.dataset.h) return;
  openCommitByHash(li.dataset.h, li.dataset.s || li.dataset.h.slice(0, 8));
});


function showReflogMenu(en, x, y) {
  const short = en.short || en.hash.slice(0, 8);
  showCtxMenu(
    [
      { label: "show commit", act: () => openCommitByHash(en.hash, en.selector) },
      { label: "copy commit sha", act: () => copyText(en.hash, "commit sha " + short) },
      // Both lanes are explicit in the label; the detached one is the escape
      // hatch for inspecting a lost state without inventing a branch name.
      { label: "check out here (detached)", act: () => startOp({ op: "checkout", sha: en.hash }, "checking out " + short) },
      {
        label: "check out as new branch…",
        act: () =>
          openPrompt({
            title: "New branch at " + short + ", then switch to it:",
            placeholder: "branch name",
            onSubmit: (name) => startOp({ op: "checkout", sha: en.hash, name }, "creating " + name + " at " + short),
          }),
      },
      // The TUI's reflog rows: keep a lost commit as a live reference, or
      // freeze its files so they survive the commit being gc'd.
      { label: "bookmark this commit…", act: () => addCommitEntry("bookmarks", en.hash, en.subject) },
      { label: "shelf this commit…", act: () => addCommitEntry("shelf", en.hash, en.subject) },
      { sep: true },
      {
        // Empty mode = the engine's interactive flow: the soft/mixed/hard
        // picker (with cancel, plus the non-ancestor confirm) parks in the
        // modal — that modal IS the confirmation, so no local confirm here.
        label: "reset current branch to this entry…",
        danger: true,
        act: () => startOp({ op: "reset", sha: en.hash }, "resetting to " + short),
      },
      ...extraRows("reflog", en),
    ],
    x,
    y
  );
}

$("reflog-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.h) return;
  e.preventDefault();
  const en = state.reflog.find((x) => x.hash === li.dataset.h && x.selector === li.dataset.s);
  if (en) showReflogMenu(en, e.clientX, e.clientY);
});


// The path budget is measured in COLUMNS of the pane, so widening or narrowing
// the sidebar (drag handle, window resize) has to rebuild those rows —
// otherwise a pane with room to spare keeps showing yesterday's elision.
// rAF-coalesced, because a drag fires this per pixel.
let rowsPending = false;
new ResizeObserver(() => {
  if (rowsPending) return;
  rowsPending = true;
  requestAnimationFrame(() => {
    rowsPending = false;
    renderBranches();
    renderWorktrees();
    renderBookmarks();
    renderShelf();
  });
}).observe($("branches-pane"));


// Bookmarks and the shelf are gg's own stores, not git's: a bookmark is a LIVE
// reference (to a file or a commit), a shelf entry is a FROZEN copy. Both rows
// lead with the name you gave the entry, falling back to the store's own
// display string ("path @ container") when you gave none.
function entryLabel(e) {
  return e.label || e.display || e.id;
}


// entryKind is the row's kind letter: F a file, C a commit, S a shelved
// set of files.
function entryKind(e, store) {
  if (store === "shelf") return e.kind === "commit" ? "C" : e.kind === "files" ? "S" : "F";
  return e.is_commit ? "C" : "F";
}

// entryRowText is the TUI switchers' row: the store's display
// ("<container> / <commit-or-state> / <path>"), then " — <label>" — a commit
// bookmark's subject, any shelf entry's label (bookmarkDisplay,
// shelfEntryDisplay).
function entryRowText(e, store) {
  const base = e.display || e.id;
  const labelled = store === "shelf" ? !!e.label : !!(e.is_commit && e.label);
  return labelled ? base + " — " + e.label : base;
}

// entryShown is the row cut to cols the way a file path is (elidePath:
// whole segments from the middle, the file name kept); a row with no path
// keeps its end cut.
function entryShown(e, store, cols) {
  const text = entryRowText(e, store);
  return e.path && cols ? elidePath(text, cols) : text;
}

// entryTitle is the tooltip: the whole row, and a file bookmark's own name
// (which the row leaves out, as the TUI's does).
function entryTitle(e, store) {
  const text = entryRowText(e, store);
  return e.label && !text.endsWith(" — " + e.label) ? text + " — " + e.label : text;
}

// The letter and the space after it take 2 columns beside the mark's 2.
const ENTRY_LEAD = 4;

function renderBookmarks() {
  const cols = listCols("bookmarks-list");
  const rows = (state.bookmarks || []).filter((e) => sideMatch("bookmarks", entryTitle(e, "bookmarks")));
  $("bookmarks-list").innerHTML = rows
    .map(
      (e) =>
        `<li data-id="${esc(e.id)}" title="${esc(entryTitle(e, "bookmarks"))}">${mark(false)}` +
        `<span class="ekind">${entryKind(e, "bookmarks")}</span>` +
        `${esc(entryShown(e, "bookmarks", Math.max(0, cols - ENTRY_LEAD)))}</li>`
    )
    .join("") + noMatchRow("bookmarks", rows.length);
}
onSideSearch("bookmarks", () => renderBookmarks());


function renderShelf() {
  const cols = listCols("shelf-list");
  const rows = (state.shelf || []).filter((e) => sideMatch("shelf", entryTitle(e, "shelf")));
  $("shelf-list").innerHTML = rows
    .map(
      (e) =>
        `<li data-id="${esc(e.id)}" title="${esc(entryTitle(e, "shelf"))}">${mark(false)}` +
        `<span class="ekind">${entryKind(e, "shelf")}</span>` +
        `${esc(entryShown(e, "shelf", Math.max(0, cols - ENTRY_LEAD - (e.notes > 0 ? String(e.notes).length + 2 : 0))))}` +
        // ◆N: gg left notes on the entry itself (a recycled worktree's deletions).
        (e.notes > 0 ? `<span class="notebadge">◆${e.notes}</span>` : "") +
        `</li>`
    )
    .join("") + noMatchRow("shelf", rows.length);
}
onSideSearch("shelf", () => renderShelf());


// --- adding to either store ------------------------------------------------
// Both stores take an optional NAME, and the TUI prefills it with the commit's
// subject — so the same prompt serves both, and an empty name is impossible
// (a prompt never submits one), which is why the subject is the default rather
// than a placeholder.
function addCommitEntry(store, sha, subject) {
  const what = store === "shelf" ? "Shelve" : "Bookmark";
  openPrompt({
    title: what + " " + sha.slice(0, 8) + " — name it:",
    value: subject || sha.slice(0, 8),
    onSubmit: async (label) => {
      try {
        await postJSON("/api/" + store, { sha, label });
      } catch (e) {
        opLine(store + ": " + (e.message || e), true);
        return;
      }
      opLine(store === "shelf" ? "shelved " + sha.slice(0, 8) : "bookmarked " + sha.slice(0, 8));
      fetchBranches();
    },
  });
}


// A FILE entry carries no name — the address IS the name — so it is one click.
async function addFileEntry(store, path, fileState, sha) {
  try {
    await postJSON("/api/" + store, { path, state: fileState, sha: sha || "" });
  } catch (e) {
    opLine(store + ": " + (e.message || e), true);
    return;
  }
  opLine((store === "shelf" ? "shelved " : "bookmarked ") + path);
  fetchBranches();
}


async function removeEntry(store, id) {
  try {
    // The JSON content type is required, body or no body: these two routes
    // now go through the server's writeGuard like every other mutating
    // route (they were the only four that did not). previews.js's
    // removePreview has carried the same header, and the same comment, since
    // it was written.
    const resp = await fetch("/api/" + store + "?id=" + encodeURIComponent(id), {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({}));
      opLine(store + ": " + (body.error || resp.statusText), true);
      return;
    }
  } catch (e) {
    opLine(store + ": " + (e.message || e), true);
    return;
  }
  fetchBranches();
}


// Opening an entry means showing what it points at: a commit opens the commit,
// a file opens that file's history (the surface that works whether or not the
// file is still in the working tree).
function openEntry(e) {
  if (e.is_commit || e.kind === "commit") {
    if (e.commit) openCommitByHash(e.commit, entryLabel(e));
    else toast("this entry is frozen content, not a commit in git", { err: true });
    return;
  }
  if (e.path) openFileHistory(e.path, e.commit || "");
}


// openBookmark asks FIRST whether the bookmark still points at anything. A
// bookmark is a pointer, not a copy: a rebase plus a gc leaves it naming a
// commit git no longer has, and opening it then was a click that did nothing
// (a file bookmark opened a history overlay reading "error: bad object").
// The answer is domain's BookmarkProbe — the sentence the TUI shows too.
async function openBookmark(b) {
  let got;
  try {
    got = await getJSON("/api/bookmarks/check?id=" + encodeURIComponent(b.id));
  } catch (e) {
    toast("bookmark: " + (e.message || e), { err: true });
    return;
  }
  if (!got.available) {
    toast(got.message || entryLabel(b) + " is no longer available", { err: true, detail: got.detail });
    return;
  }
  openEntry(b);
}


// openShelfEntry: a shelved COMMIT opens its FROZEN FILES, the TUI's enter —
// never the original commit. The shelf exists for commits you are about to
// lose, so "show the original" is the one thing that stops working for
// exactly the entries that matter: its sha 404s after the rebase+gc, and the
// click did nothing. The frozen members open as a comparison against the
// working tree (the TUI's per-row diff), through the same frozen lane an
// entry compare uses, so each file diffs via /api/entry-diff. The live commit
// stays one menu row away ("show the original commit").
async function openShelfEntry(e) {
  // A shelved commit and a shelved file SET are both tars of members: enter
  // browses them against the working tree. A single file opens its history.
  if (e.kind !== "commit" && e.kind !== "files") return openEntry(e);
  let got;
  try {
    got = await getJSON("/api/shelf/files?id=" + encodeURIComponent(e.id));
  } catch (err) {
    entryGone(entryLabel(e), err.message || String(err));
    return;
  }
  // The entry's own notes (what the set could not carry — a recycled
  // worktree's deletions) lead its file list, as in the TUI. Best-effort: the
  // files open either way.
  const notes = e.notes > 0 ? await getJSON("/api/shelf/notes?id=" + encodeURIComponent(e.id)).catch(() => null) : null;
  openEntryCompare({
    left: { label: "shelf: " + entryLabel(e), spec: "shelf:" + e.id },
    right: { label: "working tree", spec: "worktree" },
    // A frozen member has no change of its own to show: "-" holds the
    // status column, so the names line up with the Notes rows above them.
    files: (got.files || []).map((p) => ({ path: p, status: "-" })),
    frozen: true,
    frozen_note: "the files frozen with this shelved commit",
    shelf_notes: (notes && notes.notes) || [],
    shelf_entry: e,
    shelf_label: entryLabel(e),
  });
}


// restorePrompt asks WHERE, prefilled with the entry's own path so the common
// case ("put it back") is one enter. The destination is repo-relative — the
// op writes into the working tree — and the overwrite question, if the file is
// already there and differs, parks in the modal from the engine itself.
function restorePrompt(store, e, innerPath) {
  const path = innerPath || e.path || "";
  openPrompt({
    title: "Restore " + (innerPath || entryLabel(e)) + " to (path in the repo):",
    value: path,
    placeholder: "path/inside/the/repo.txt",
    onSubmit: (dest) =>
      startOp({ op: "restore-entry", store, id: e.id, path: innerPath || "", dest }, "restoring " + dest),
  });
}


// pickShelfFile lists what a shelved COMMIT froze and restores the one picked.
// A menu of paths, because the entry's files are not otherwise visible.
async function pickShelfFile(e, x, y) {
  const got = await getJSON("/api/shelf/files?id=" + encodeURIComponent(e.id)).catch(() => null);
  if (!got || !(got.files || []).length) {
    opLine("this entry lists no files", true);
    return;
  }
  showCtxMenu(
    got.files.map((p) => ({ label: p, act: () => restorePrompt("shelf", e, p) })),
    x,
    y
  );
}


// entryCopyRows are the TUI's y on a bookmark / shelf entry: the path, the
// absolute path — in the worktree the entry came from, else this one — or
// the file's name.
function entryCopyRows(e) {
  const abs = (e.worktree || state.worktree || "").replace(/\/$/, "") + "/" + e.path;
  const name = e.path.split("/").pop();
  return [
    { label: "copy path", act: () => copyText(e.path, "path " + e.path) },
    { label: "copy absolute path", act: () => copyText(abs, "absolute path " + abs) },
    { label: "copy file name", act: () => copyText(name, "file name " + name) },
  ];
}


// --- the menus: the TUI's bookmark (g) and shelf (G) switchers' actions,
// in their order and words (spec 2026-10-24-web-entries) ---

// diffAgainstWorktree is a file entry's enter: its bytes against the
// working-tree file at its path.
function diffAgainstWorktree(store, e) {
  const spec = (store === "shelf" ? "shelf:" : "bookmark:") + e.id;
  openEntryFileDiff({ left: spec, right: "worktree", path: e.path, leftLabel: entryLabel(e), rightLabel: "working tree" });
}

// compareSelectedCommit is a commit bookmark's enter: it against the commit
// under the Commits cursor (the TUI's compareCommitBookmark).
async function compareSelectedCommit(e) {
  const c = state.rows[state.cursor - wtCount()];
  if (!c || !e.commit) return opLine("no commit selected to compare against", true);
  if (c.hash === e.commit || c.hash.startsWith(e.commit) || e.commit.startsWith(c.hash)) {
    return opLine("select a different commit to compare against", true);
  }
  if (!(await bookmarkAlive(e))) return;
  openCompare(e.commit, c.hash, { revs: 1, aLabel: entryLabel(e), bLabel: c.hash.slice(0, 8) });
}

// entryPrimary is the menu's first row, which a left click runs too.
function entryPrimary(store, e) {
  if (store === "bookmarks") return e.is_commit ? compareSelectedCommit(e) : diffAgainstWorktree(store, e);
  return e.kind === "commit" || e.kind === "files" ? openShelfEntry(e) : diffAgainstWorktree(store, e);
}

// bookmarkAlive asks domain's BookmarkProbe before a commit bookmark is
// acted on (the TUI resolves first): a gone commit is the store's sentence,
// or goneMsg, never git's raw error.
async function bookmarkAlive(e, goneMsg) {
  let got;
  try {
    got = await getJSON("/api/bookmarks/check?id=" + encodeURIComponent(e.id));
  } catch (err) {
    toast("bookmark: " + (err.message || err), { err: true });
    return false;
  }
  if (!got.available) {
    toast(goneMsg || got.message || entryLabel(e) + " is no longer available", { err: true, detail: got.detail });
    return false;
  }
  return true;
}

// bookmarkPickPrompt is the TUI's cherry-pick confirm (pick_commit.go).
function bookmarkPickPrompt(e, branch) {
  return ["Cherry-pick", String(e.commit || "").slice(0, 7), e.label || "", "onto", branch + "?"].filter(Boolean).join(" ");
}

// cherryPickBookmark is the TUI's a on a commit bookmark: refused before
// any confirm when the commit is gone.
async function cherryPickBookmark(e) {
  if (!(await bookmarkAlive(e, "commit no longer exists — a bookmark stores no snapshot (shelve commits to keep them applyable)"))) return;
  const branch = (state.repo && state.repo.branch) || "the current branch";
  showRepoConfirm(bookmarkPickPrompt(e, branch), ["Cherry-pick", "Cancel"], (o) => {
    if (o === "Cherry-pick") startOp({ op: "cherry-pick", sha: e.commit }, "cherry-picking " + String(e.commit).slice(0, 7));
  });
}

function cherryPickEntry(e, op) {
  showRepoConfirm("Apply " + entryLabel(e) + " onto the current branch?", ["cherry-pick", "abort"], (o) => {
    if (o === "cherry-pick") startOp(op, "applying " + entryLabel(e));
  });
}

// copyPathMenu is the TUI's y: which of the three to copy, as a second menu
// at the same place.
function copyPathMenu(e, x, y) {
  // The menu that picked the row is closing; open on the next tick so its
  // own close does not take the new one with it (openRecyclePicker's rule).
  setTimeout(() => showCtxMenu(entryCopyRows(e), x, y), 0);
}

function removeRow(store, e) {
  return store === "bookmarks"
    ? {
        label: "remove bookmark",
        danger: true,
        act: () =>
          showLocalConfirm("Remove the bookmark " + entryLabel(e) + "?", ["abort", "remove"], (o) => {
            if (o === "remove") removeEntry("bookmarks", e.id);
          }),
      }
    : {
        label: "remove from the shelf",
        danger: true,
        // A shelf entry is the only copy of its content once the source is
        // gone, so removing one is confirmed even though it costs a click.
        act: () =>
          showLocalConfirm("Remove " + entryLabel(e) + " from the shelf? The frozen copy is deleted.", ["abort", "remove"], (o) => {
            if (o === "remove") removeEntry("shelf", e.id);
          }),
      };
}

function showBookmarkMenu(e, x, y) {
  const items = [];
  if (e.is_commit) {
    items.push({ label: "compare against the selected commit", act: () => compareSelectedCommit(e) });
    items.push({ label: "copy to a new dir under <repo>.tmp…", act: () => copyEntryPrompt("bookmarks", e) });
    if (e.commit) items.push({ label: "cherry-pick onto the current branch", act: () => cherryPickBookmark(e) });
    if (e.commit) items.push({ label: "copy commit id", act: () => copyText(e.commit, "commit id " + e.commit.slice(0, 8)) });
  } else if (e.path) {
    items.push({ label: "diff against the working-tree file", act: () => diffAgainstWorktree("bookmarks", e) });
    // A bookmark is LIVE, so this writes what it points at today — not a
    // snapshot from when you bookmarked it. That is the shelf's job.
    items.push({ label: "paste to a path…", act: () => restorePrompt("bookmarks", e, "") });
    items.push({ label: "copy to a new dir under <repo>.tmp…", act: () => copyEntryPrompt("bookmarks", e) });
    items.push({ label: "copy path…", act: () => copyPathMenu(e, x, y) });
  }
  // The link and compare rows (links.js, conflicts.js): the TUI's L, m and c.
  items.push(...extraRows("bookmark", e));
  items.push({ sep: true });
  if (e.is_commit && e.commit) items.push({ label: "show commit", act: () => openBookmark(e) });
  else if (e.path) items.push({ label: "file history", act: () => openBookmark(e) });
  items.push({ sep: true });
  items.push(removeRow("bookmarks", e));
  showCtxMenu(items, x, y);
}


function showShelfMenu(e, x, y) {
  const items = [];
  if (e.kind === "files" || e.kind === "commit") {
    items.push({ label: "browse the frozen files", act: () => openShelfEntry(e) });
    // The frozen files are the entry's real content; restoring one is picked
    // from a list of them rather than typed from memory.
    items.push({ label: "restore a file…", act: () => pickShelfFile(e, x, y) });
    items.push({ label: "copy to a new dir under <repo>.tmp…", act: () => copyEntryPrompt("shelf", e) });
    // Re-applies the commit: a live cherry-pick while it still exists, else
    // the patch frozen with the files. The server picks the lane. A file SET
    // has nothing in git behind it.
    if (e.kind === "commit") items.push({ label: "cherry-pick onto the current branch", act: () => cherryPickEntry(e, { op: "shelf-cherry-pick", id: e.id }) });
  } else if (e.path) {
    items.push({ label: "diff against the working-tree file", act: () => diffAgainstWorktree("shelf", e) });
    items.push({ label: "restore to a path…", act: () => restorePrompt("shelf", e, "") });
    items.push({ label: "copy to a new dir under <repo>.tmp…", act: () => copyEntryPrompt("shelf", e) });
    items.push({ label: "copy path…", act: () => copyPathMenu(e, x, y) });
  }
  if (e.notes > 0) items.push({ label: "view note", act: () => openShelfNotes(e, entryLabel(e)) });
  // The link, compare and view rows (links.js, conflicts.js, viewer.js).
  items.push(...extraRows("shelf", e));
  items.push({ sep: true });
  if (e.kind === "commit" && e.commit) items.push({ label: "show the original commit", act: () => openEntry(e) });
  else if (e.path) items.push({ label: "file history", act: () => openEntry(e) });
  items.push({ sep: true });
  items.push(removeRow("shelf", e));
  showCtxMenu(items, x, y);
}


$("bookmarks-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.id) return;
  const b = (state.bookmarks || []).find((x) => x.id === li.dataset.id);
  if (b) entryPrimary("bookmarks", b);
});

$("bookmarks-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.id) return;
  e.preventDefault();
  const b = (state.bookmarks || []).find((x) => x.id === li.dataset.id);
  if (b) showBookmarkMenu(b, e.clientX, e.clientY);
});

$("shelf-list").addEventListener("click", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.id) return;
  const s = (state.shelf || []).find((x) => x.id === li.dataset.id);
  if (s) entryPrimary("shelf", s);
});

$("shelf-list").addEventListener("contextmenu", (e) => {
  const li = e.target.closest("li");
  if (!li || !li.dataset.id) return;
  e.preventDefault();
  const s = (state.shelf || []).find((x) => x.id === li.dataset.id);
  if (s) showShelfMenu(s, e.clientX, e.clientY);
});

registerHelp({
  key: "branches: ctrl+click · shift+click",
  html: "<b>mark branches</b> (◆) in the sidebar, one or the run from the cursor; with two or more marked, right-click deletes them together, or opens the merge / rebase / compare menu for exactly two",
});

registerHelp({
  key: "branches: space · m · shift+↑↓ · d · esc",
  html: "on the focused Branches list: <b>space</b> marks a branch and on a second one opens the pair menu (the first marked is the source), <b>m</b> marks any number, <b>shift+↑↓</b> a run, <b>d</b> deletes the marked branches (2+), <b>esc</b> unmarks all",
});

registerHelp({
  key: "sidebar headers",
  html: "the Stashes header's <b>/</b> filters the stashes (ref and subject; enter keeps the filter, esc drops it, × clears it) · the Branches and Worktrees headers' <b>⌖</b> scrolls to the current branch / worktree (the TUI's f)",
});

export { inCursorRepo, addCommitEntry, addFileEntry, applyStoredSections, branchesList, clearDropTargets, fetchBranches, fetchWorktreeRows, fetchWorktreeSide, flipHead, isCollapsed, land, landingGen, locateCurrentBranch, renderBranches, renderReflog, renderRemotes, renderStashes, renderTags, renderWorktrees, revealHintEntry, showBranchMenu, showBranchPairMenu, showReflogMenu, showRemoteMenu, showStashMenu, showTagMenu, showWorktreeMenu, locateCurrentWorktree, takeSessions, takeTasks, toggleSection, worktreePathForBranch };
