// ops.js — part of gg's web client. Split from the original app.js;
// see app.js (the entry module) for the load order.
import { $, DANGER_OPTIONS, esc, getJSON, lsSet, postJSON, runOnce, ssSet, state } from "./core.js";
import { focusPane } from "./panefocus.js";
import { closeLayer, closePrompt, copyText, openPrompt, pushLayer, scrollLayerKey, showCtxMenu } from "./layers.js";
import { openPrefixPicker } from "./prefixes.js";
import { applyStatus, fetchStatus, wtCount } from "./status.js";
import { saveUI } from "./uistate.js";
import { fetchBranches, fetchWorktreeSide, flipHead, renderBranches, renderWorktrees } from "./sidebar.js";
import { closeCommitFilter, loadCommits, renderCommits } from "./commits.js";
import { drillOut, exitStatusToList, reconcileStatusView, refreshNoteCounts, stage } from "./files.js";
import { applyStartAt } from "./live.js";
import { fetchPreviews, reopenPreviewIfMoved } from "./previews.js";
import { allWorktreePaths, allWorktreeRows, memberOfPath, memberTag, noteLeaving, onLeftLine, repoTag } from "./workspace.js";
import { fetchPRs } from "./prs.js";
import { fetchHealth } from "./bigrepo.js";
import { checkDrift, hideDrift } from "./versions.js";
import { baseOf, fetchLocks } from "./locks.js";
import { heldBranch, listedPath, pathKey, switchTarget } from "./walk.js";
import { fetchNotifications } from "./notifications.js";
import { clearHelpSearch, helpSearchKey, openHelpSearch } from "./helpsearch.js";
import { sendDecision } from "./sendplan.js";

// --- op transport client ---

let opLineTimer = null;

function hideOpLine() {
  clearTimeout(opLineTimer);
  $("op-text").textContent = "";
  $("op-line").classList.add("hidden");
}

// clearOpLine takes the line down only while it still says text: a notice
// that stopped being true goes, a newer one stays.
function clearOpLine(text) {
  if (!$("op-line").classList.contains("hidden") && $("op-text").textContent === text) hideOpLine();
}


function opLine(text, isErr) {
  if (state.uiBlocked && isErr) return; // a request caught by the flip: the re-read on return replaces it
  // A layer that covers the page shows a failure in its own notice (mddiff.js).
  if (text && isErr) document.dispatchEvent(new CustomEvent("gg:operr", { detail: text }));
  const el = $("op-line");
  $("op-text").textContent = text || "";
  el.classList.toggle("err", !!isErr);
  el.classList.toggle("hidden", !text);
  clearTimeout(opLineTimer);
  if (!text) return;
  // every message expires after 30s — but never while its op still runs
  // (each op event overwrites the line and re-arms the timer anyway)
  opLineTimer = setTimeout(() => {
    // NOT opBusy(): that reports, and reporting re-arms this timer.
    if (state.op) return;
    hideOpLine();
  }, 30000);
}


// Double-click anywhere in the strip dismisses it immediately (the error
// header advertises this).
$("op-line").addEventListener("dblclick", () => hideOpLine());


// startOp is the transport client, op-agnostic: POST /api/op, then follow
// the SSE stream. state.op.kind lets done-handling react per op (a commit
// clears the message box; a switch must not eat a draft).
// opBusy is the shared "an operation is already running" guard for every op
// entry point. It REPORTS rather than returning silently: a button that does
// nothing without saying why reads as broken.
function opBusy() {
  if (!state.op) return false;
  opLine("an operation is already running", true);
  return true;
}


// driftArmFor decides which branch, if any, a successful op should be
// checked for post-op drift (domain.DriftAfter) once it finishes — the same
// rule the TUI's driftArmFor (internal/tui/notify.go) applies: merge/
// rebase/pull default to the currently checked-out branch when the request
// left it implicit, interactive-rebase is always explicit (its op refuses
// an empty Branch), and resuming a paused merge/rebase (continue) attributes
// the branch the same way domain.conflictState does — merge snapshots the
// branch merged INTO (target), rebase snapshots the rebased branch itself
// (source). state.conflict must still reflect the PAUSED state at this
// instant (read before the dispatch, not after) since the resume clears it.
// Anything else arms nothing. Cherry-pick/revert never record a two-branch
// version, so a continue resuming one of those (state.conflict.op is
// neither "merge" nor "rebase") arms nothing either.
//
// Returns {branch, paused}. paused is the spec's SECOND trigger: the summary
// is due when the change set drifted OR when the operation paused for
// conflicts before completing, and a resume (op "continue") is by definition
// the tail of an op that paused. The TUI carries the same flag as
// m.pendingDriftPaused; the CLI has no resume verb and so can only ever
// report the drifted case.
function driftArmFor(body) {
  const cur = (state.repo && state.repo.branch) || "";
  const arm = (branch, paused) => ({ branch: branch || "", paused: !!paused });
  switch (body.op) {
    case "merge":
      return arm(body.onto || cur, false);
    case "rebase":
    case "pull":
      return arm(body.branch || cur, false);
    case "interactive-rebase":
      return arm(body.branch, false);
    case "continue":
      if (!state.conflict) return arm("", false);
      if (state.conflict.op === "merge") return arm(state.conflict.target, true);
      if (state.conflict.op === "rebase") return arm(state.conflict.source, true);
      return arm("", false);
    default:
      return arm("", false);
  }
}


// after, when given, sees the run's done event too: unlike followOp's onDone it
// replaces nothing.
async function startOp(body, label, after) {
  if (opBusy()) return; // one live op; the server would 409 anyway
  const driftArm = driftArmFor(body);
  let resp;
  try {
    resp = await postJSON("/api/op", body);
  } catch (e) {
    opLine(repoTag() + "error: " + (e.message || e), true);
    return;
  }
  followOp(resp.op_id, label, body.op, null, driftArm);
  if (after) state.op.after = after;
}


// followOp attaches the SSE client to an already-started run. Split out of
// startOp because the review lane starts its run at a different endpoint but
// wants the identical stream handling — including the lost-connection rules.
// onDone, when given, REPLACES the generic done handling for that run.
// driftArm, when given, arms the post-op drift check (see driftArmFor) —
// {branch, paused}; every call site but startOp's own leaves it unset, since
// none of those kinds (commit-squash, set-git-config, move-worktree, …) can
// drift or pause.
function followOp(opID, label, kind, onDone, driftArm) {
  const tag = repoTag(); // the member it starts in: named by its lines and its questions
  opLine("⟳ " + tag + label + "…");
  const es = new EventSource("/api/op/" + opID + "/events");
  state.op = {
    id: opID, es, kind, onDone: onDone || null,
    repoTag: tag,
    driftBranch: (driftArm && driftArm.branch) || "",
    driftPaused: !!(driftArm && driftArm.paused),
  };
  $("pull-btn").disabled = true;
  $("push-btn").disabled = true;
  $("refresh-btn").disabled = true;
  es.onmessage = (m) => handleOpEvent(JSON.parse(m.data));
  // EventSource auto-retries transient drops (readyState CONNECTING) and
  // the server replays full history on reconnect. A permanent failure
  // (readyState CLOSED — e.g. the server restarted and the op id is gone)
  // or 5 straight failed retries declares the op lost: unlock the UI and
  // refresh so panels show whatever the op actually did.
  let errCount = 0;
  es.onopen = () => { errCount = 0; };
  es.onerror = () => {
    if (!state.op || state.op.es !== es) return; // stale source after done
    errCount++;
    if (es.readyState === EventSource.CLOSED || errCount >= 5) {
      es.close();
      state.op = null;
      $("pull-btn").disabled = false;
      $("push-btn").disabled = false;
      $("refresh-btn").disabled = false;
      hideModal();
      opLine(tag + "error: lost connection to operation — repo state refreshed", true);
      refreshAfterOp();
    } else {
      opLine("⟳ " + tag + "reconnecting…");
    }
  };
}


function startSwitch(branch) {
  // git will not check out a branch that is already checked out in another
  // worktree, and answering that with an error is a dead end — the TUI asks
  // whether to GO THERE instead, and so does this. Re-rooting the server at
  // that worktree is what "switch" means here; doReroot carries the
  // cross-environment repair offer, the analog of the TUI's guardedReRoot.
  const wt = (state.worktrees || []).find((w) => heldBranch(w) === branch && w.path !== state.worktree);
  if (wt) {
    showRepoConfirm(branch + " is checked out in another worktree:\n" + wt.path, ["go to worktree", "cancel"], (opt) => {
      if (opt === "go to worktree") doReroot(wt.path);
    });
    return;
  }
  startOp({ op: "switch", branch }, "switching " + branch);
}


function doCommit() {
  const message = $("commit-msg").value;
  // report instead of a dead click — a silent return here read as
  // "commit is broken" the first time someone hit it mid-merge
  if (!message.trim()) { opLine("write a commit message first", true); return; }
  startOp({ op: "commit", message }, "committing");
}


function doPull() {
  if (opBusy()) return;
  // TUI parity: pull is confirmed up front (it may rewrite the working
  // tree); esc maps to abort via the modal's existing rule.
  const branch = $("repo-branch").textContent || "current branch";
  showRepoConfirm("Pull " + branch + "? This may rewrite the working tree.", ["pull", "abort"], (o) => {
    if (o === "pull") startOp({ op: "pull" }, "pulling");
  });
}


// Pulling a branch you are NOT standing on updates its ref without checking
// it out, so there is nothing to rewrite and nothing to confirm — unlike
// doPull above. The server sends the current branch down the ordinary
// pull-and-stay lane if the two happen to coincide.
function doPullBranch(name) {
  if (opBusy()) return;
  startOp({ op: "pull", branch: name }, "pulling " + name);
}


// Force push. The wire flag does NOT force anything: engine.Push{Force} asks
// the push-force decision (force-with-lease / force / abort) and pushes what
// comes back, so this row's only effect is reaching that modal without
// waiting for a rejection. Hence no client confirm — the modal IS the
// confirm, and its two force options render red via DANGER_OPTIONS.
function doForcePush(name) {
  startOp({ op: "push", branch: name, force: true }, "force-pushing " + name);
}


function doPushBranch(name) {
  if (opBusy()) return;
  startOp({ op: "push", branch: name }, "pushing " + name);
}


function doFetch() {
  if (opBusy()) return;
  startOp({ op: "fetch" }, "fetching");
}


// Pushing the CURRENT branch asks about tags sitting on its tip that the
// remote does not have — the TUI's P, option for option. The check is bounded
// server-side (5s) and reports nothing on a timeout, so an unreachable remote
// never turns a push into a wait; a branch with no tip tags makes no network
// call at all. Pushing a NAMED branch (the branch menu) skips this, as the TUI
// does — that lane is not the current branch and has no tip-tag prompt.
//
// The check is a round trip to the remote, and against a slow one those
// seconds are VISIBLE: the TUI's "checking remote tags…" line goes up and the
// button is held, because a page that shows nothing for a click reads as a
// dead button (user report: pushed, tagged the tip, hit push, "nothing
// happened", reloaded, hit push again, got the tag prompt). A repeat press
// during the check lands on the running one via the runOnce gate instead of
// fanning a second ls-remote at the same remote.
async function doPush() {
  if (opBusy()) return;
  const run = runOnce("push-check", () => getJSON("/api/push-tag-check"));
  opLine("⟳ " + repoTag() + "checking remote tags…");
  if (!run) return; // a check is already in flight — the line above says so
  $("push-btn").disabled = true;
  let tags = [];
  try {
    const got = await run;
    tags = got.tags || [];
  } catch {
    tags = []; // the check is an offer, never a gate
  }
  // The TUI's two guards for what may have happened during the wait: never
  // start a push under an op that began meanwhile (that op owns the button
  // now), and never clobber a dialog that opened meanwhile.
  if (state.op) {
    opLine("push cancelled (an operation is running) — press P again", true);
    return;
  }
  $("push-btn").disabled = false;
  if (!$("modal").classList.contains("hidden")) {
    opLine("push cancelled (another dialog opened) — press P again", true);
    return;
  }
  opLine("");
  if (!tags.length) {
    startOp({ op: "push" }, "pushing");
    return;
  }
  const branch = (state.repo && state.repo.branch) || "the current branch";
  const prompt =
    tags.length === 1
      ? "Push " + branch + ": branch tip has tag " + tags[0] + " not on the remote. Push too?"
      : "Push " + branch + ": branch tip has tags " + tags.join(", ") + " not on the remote. Push too?";
  showRepoConfirm(prompt, ["Push branch + tags", "Push branch only", "Cancel"], (opt) => {
    if (opt === "Push branch + tags") startOp({ op: "push", tags }, "pushing " + branch + " + tags");
    else if (opt === "Push branch only") startOp({ op: "push" }, "pushing");
  });
}


// doReroot points the server at another root. The whole client state is
// repo-scoped, so a clean reload is the honest reset on success
// (localStorage prefs survive); errors land on the status strip.
// The repo-switch veil: shown from the request until the reload replaces the
// page (a hosted page's switch also waits for the terminal to switch), taken
// down on any failure so the page is usable again.
function showSwitching(path) {
  $("switching-to").textContent = baseOf(path) || path;
  $("switching").classList.remove("hidden");
}
function hideSwitching() {
  if (switchReloading) return; // the page is going away onto the new repo
  $("switching").classList.add("hidden");
}
// reloadForSwitch: the one way a switch reloads. Once it runs, a request the
// reload aborts (doReroot's own POST, when the live "switched" message beat
// its reply) must not take the veil down on its way out.
let switchReloading = false;
// switchCarry: an agent tour (overview id) the switch in flight was asked
// for, or {resume}: the session it was asked to resume (sessionlog.js).
// Only the reload writes it down for boot (openPendingTour, openPendingResume);
// a switch that is refused, busy or cancelled drops it, so no unrelated
// reload ever opens a stale tour.
let switchCarry = null;
function reloadForSwitch() {
  switchReloading = true;
  if (switchCarry) ssSet(switchCarry.resume ? "gg-resume" : "gg-open-tour", switchCarry.resume || switchCarry);
  location.reload();
}
function isSwitching() {
  return !$("switching").classList.contains("hidden");
}
// Keys under the veil would act on the repo being left: swallow them (the
// server-down veil's rule, serverdown.js).
window.addEventListener("keydown", (e) => { if (isSwitching()) { e.preventDefault(); e.stopImmediatePropagation(); } }, true);

// --- the in-place worktree switch ---------------------------------------
// A switch to another worktree of THIS repository never reloads the page
// (the TUI's slot swap is instant; a reload froze the page, veiled it and
// repainted everything): the server re-roots, then softSwitch paints what
// the page already knows and re-reads only what a worktree changes. A
// switch to another repository still reloads — everything changes.

function listedPaths() {
  return allWorktreePaths(); // a workspace: every member's, a switch between them stays in place
}

// swapDraft keeps one commit-box draft per worktree (the TUI's slots keep
// theirs): the leaving one's text is stored, the arriving one's returned.
function swapDraft(drafts, from, to, value) {
  if (value) drafts.set(from, value);
  else drafts.delete(from);
  return drafts.get(to) || "";
}

onLeftLine((line) => opLine(line));

const drafts = new Map();
let landedAt = Promise.resolve();
let softGen = 0;
let switchingTo = ""; // the worktree a switch in flight goes to (alt+w steps from it)

// softSwitch: the server already serves path (a listed worktree). At once:
// the header, the ✓ marks, the commit draft, the attention bands. Then, in
// the background: status, the worktree side of the sidebar, health, note
// counts, the notification centre (the server reset its session), the lock
// bar, and the feed (the server dropped it) with the cursor kept on its
// commit — refreshAfterOp's rules. Repository-wide lists (tags, remotes,
// stashes, bookmarks, shelf, previews, PRs) stay. Idempotent on the path:
// the reroot's reply, the live "switched" message and the next hello all
// land here. line: the walk's status line, shown instead of "switching".
function softSwitch(path, line = "") {
  path = listedPath(path, listedPaths()) || path;
  if (!path || pathKey(path) === pathKey(state.worktree)) {
    if (line) opLine(line);
    return;
  }
  const gen = ++softGen;
  const from = state.worktree;
  const fromMember = memberOfPath(from);
  const member = memberOfPath(path);
  const crossing = !!(state.ws && fromMember && member && fromMember !== member);
  const box = $("commit-msg");
  box.value = swapDraft(drafts, from, path, box.value);
  state.worktree = path;
  $("repo-worktree").textContent = path;
  const wt = allWorktreeRows().find((w) => w.path === path);
  if (wt) $("repo-branch").textContent = wt.branch || "(detached)";
  if (!crossing) state.branches = flipHead(state.branches || [], wt && !wt.detached ? wt.branch : "");
  if (crossing) state.bmarks = []; // branch marks belong to the repository left behind
  renderBranches();
  renderWorktrees();
  state.attention.clear();
  // The commit the cursor sits on, read before anything below moves it.
  const at = state.rows[state.cursor - wtCount()];
  const keep = at && at.hash;
  // The leaving worktree's working-tree view (its list, an open diff and
  // its hunk picks) and marks belong to it: a diff of A's foo.go beside B's
  // list would stage B's hunks by A's positions; a file marked in A would
  // be discarded in B.
  if (state.filesMode === "status") exitStatusToList();
  state.marked.clear();
  state.cmarks.delete("@worktree");
  state.cmarks.delete("@staged");
  if (crossing) {
    state.cmarks.clear(); // commit and compare marks belong to the repository left behind
    // So does a commit, its files, its diff: none of it exists over there.
    for (let i = 0; i < 4 && state.layout !== "list"; i++) drillOut();
  }
  const busy = "switching to " + baseOf(path) + "…";
  opLine(line || busy);
  landedAt = rereadWorktree(gen, keep, busy, crossing);
}

// switchLanded answers once the last in-place switch's reads are in: a row
// action on another member acts on the arriving member's lists.
function switchLanded() {
  return landedAt;
}

// rereadWorktree is softSwitch's reads: every panel again, on the worktree
// the server says. gen makes it the latest; keep is the commit to stay on.
function rereadWorktree(gen, keep, busy, crossing = false) {
  // A slower switch's answers must never paint over a later one's: every
  // write checks it is still the latest switch.
  const current = () => gen === softGen;
  fetchLocks();
  if (crossing) {
    fetchPRs();
    fetchPreviews();
  }
  return Promise.allSettled([
    loadRepo(current),
    getJSON("/api/status").then((b) => { if (current()) applyStatus(b); }),
    crossing ? fetchBranches() : fetchWorktreeSide(current), // another repository: its tags, remotes, stashes, bookmarks and shelf too
    fetchHealth(false),
    refreshNoteCounts(),
  ])
    .then(() => {
      if (!current()) return;
      fetchNotifications(); // after the status scan: beside it, its index.lock read as a stranded lock
      reconcileStatusView();
      renderCommits(); // the working-tree row follows the new status
      return loadCommits(false, true);
    })
    .then(() => {
      if (!current()) return;
      const last = state.rows.length + wtCount() - 1;
      const i = keep ? state.rows.findIndex((r) => r.hash === keep) : -1;
      if (i >= 0) state.cursor = i + wtCount();
      else if (state.cursor > last) state.cursor = Math.max(0, last);
      renderCommits();
      clearOpLine(busy);
      applyStartAt(); // an agent's navigate the switch was asked for ("switch to X and show")
    })
    .catch(() => {});
}

// rereadActive is a page becoming the active interface again: the same reads
// on the same worktree, with no reload (uiblock.js).
function rereadActive() {
  if (state.filesMode === "status") exitStatusToList();
  const at = state.rows[state.cursor - wtCount()];
  const busy = "refreshing…";
  opLine(busy);
  rereadWorktree(++softGen, at && at.hash, busy);
}

// softReroot is doReroot's in-place lane: the server re-roots (a hosted
// one asks its terminal, which has switched when this answers), then
// softSwitch. Switches run one after another: the last asked wins.
let rerootChain = Promise.resolve();
function softReroot(path, line) {
  const run = rerootChain.then(async () => {
    if (pathKey(path) === pathKey(state.worktree)) {
      if (line) opLine(line);
      return true;
    }
    switchingTo = path;
    opLine("switching to " + baseOf(path) + "…");
    try {
      await postJSON("/api/reroot", { path });
    } catch (e) {
      if (e.data && e.data.repairable) {
        askRepair(path); // the cross-environment repair re-roots elsewhere: the reload lane
        return true;
      }
      opLine("error: " + (e.message || e), true);
      return false; // the switch did not happen
    } finally {
      switchingTo = "";
    }
    softSwitch(path, line);
    return true;
  });
  rerootChain = run.catch(() => {});
  return run;
}

// doReroot switches the page to path: a listed worktree of this repository
// in place (softReroot), anything else through a reload. It answers false
// when the switch did not happen (busy, refused, failed) — a caller with
// something to show shows it here instead — and true otherwise. line: what
// an in-place switch says when it lands (alt+w's "wt-b — 2 of 3 worktrees").
async function doReroot(path, carry = null, line = "") {
  closeCommitFilter();
  state.gotoGen++;
  if (opBusy()) {
    switchCarry = null;
    return false; // the switch did not happen
  }
  const listed = switchTarget(path, state.worktree, listedPaths());
  if (listed && !carry) return softReroot(listed, line);
  if (!carry && pathKey(path) === pathKey(state.worktree)) return true; // already here
  noteLeaving(path);
  switchCarry = carry;
  showSwitching(path);
  try {
    await postJSON("/api/reroot", { path });
    reloadForSwitch();
    return true;
  } catch (e) {
    if (switchReloading) return true;
    hideSwitching();
    // Cross-environment worktree (WSL path seen from Windows gg, or vice
    // versa): the server answers 409 repairable and waits for an explicit
    // confirm — repairing rebinds the link records, so the worktree stops
    // working in the other environment until repaired back.
    if (e.data && e.data.repairable) {
      askRepair(path);
      return true;
    }
    switchCarry = null;
    opLine("error: " + (e.message || e), true);
    return false; // the switch did not happen
  }
}

// askRepair: the target is linked for another environment. Repairing
// rebinds the link records, so the worktree stops working there until
// repaired back — an explicit confirm, then the reload lane.
function askRepair(path) {
  // The target may be another member's worktree, not yet switched to.
  showLocalConfirm(
    memberTag(memberOfPath(path)) +
    "This worktree is linked for another environment. Repair it for this one? It will stop working there until repaired back.",
    ["repair", "cancel"],
    (opt) => {
      if (opt !== "repair") {
        switchCarry = null;
        return;
      }
      showSwitching(path);
      postJSON("/api/reroot", { path, repair: true })
        .then(() => reloadForSwitch())
        .catch((err) => {
          switchCarry = null; // a reload already wrote it down (reloadForSwitch)
          if (switchReloading) return;
          hideSwitching();
          opLine("error: " + (err.message || err), true);
        });
    }
  );
}

// switchingWorktree is the worktree the page is on or going to (alt+w steps
// from it while a switch is in flight).
function switchingWorktree() {
  return switchingTo || state.worktree;
}


// toggleSidebar and stageFocused are shared by their keys (t, s/u) and the
// clickable footer chips.
//
// state.sidebar is VISIBILITY and applySidebarHidden takes HIDDENNESS, so the
// argument is state.sidebar itself: "hide it if it is currently shown". It
// used to read `!state.sidebar`, which asserts the state the sidebar is
// already in — the toggle became idempotent, and the key, the footer chip and
// the ☰ row all did nothing at all.
function toggleSidebar() {
  if (state.layout === "diff") return; // no sidebar on the diff screen to toggle
  applySidebarHidden(state.sidebar);
  // Both writes read state.sidebar AFTER the flip, so they persist the state
  // the sidebar is now in.
  lsSet("gg.sidebar.hidden", state.sidebar ? "0" : "1"); // same-session cache
  saveUI({ sidebar_hidden: !state.sidebar }); // the copy that survives a restart
}


// applySidebarHidden is the shared "put the sidebar in this state" step, used
// by the toggle and by the layout restored from the server at boot.
function applySidebarHidden(hidden) {
  state.sidebar = !hidden;
  $("panes").classList.toggle("nosb", hidden);
  renderCommits(); // list width changed
  focusPane(); // a hidden sidebar gives up the keys
}


function stageFocused(unstage) {
  if (state.pane !== "files" || state.filesMode !== "status") return;
  const f = state.statusEntries[state.fileCursor];
  if (!f || f.section === "conflicts") return;
  if (!unstage && f.section !== "staged") stage({ paths: [f.path] });
  else if (unstage && f.section === "staged") stage({ paths: [f.path], unstage: true });
}


function doStash() {
  // Same paused-op gate as every other stash surface: mid-merge the working
  // tree belongs to the sequencer and git refuses the stash anyway.
  if (state.op || !state.wt || state.conflict) return;
  const message = $("commit-msg").value.trim();
  showRepoConfirm("Stash all working-tree changes?", ["stash", "abort"], (o) => {
    if (o === "stash") startOp({ op: "stash", message }, "stashing");
  });
}


function handleOpEvent(ev) {
  if (ev.type === "progress") {
    opLine("⟳ " + ((state.op && state.op.repoTag) || "") + ev.step + (ev.detail ? " " + ev.detail : "") + "…");
  } else if (ev.type === "decision") {
    // A GitHub send started on this page kept its plan (prsend.js): the
    // confirm draws what will be posted, not the engine's English summary.
    const plan = state.op && state.op.sendPlan;
    const shown = plan && ev.id === "forge.send" ? sendDecision(ev, plan, esc, (state.op && state.op.repoTag) || "") : ev;
    // A plain question names the repository the op started in (workspace tag);
    // a built body (the send confirm) is drawn as built.
    showModal(shown.html ? shown : { ...shown, prompt: ((state.op && state.op.repoTag) || "") + shown.prompt });
  } else if (ev.type === "resolved") {
    hideModal(); // this decision was answered (another tab, or a replay)
  } else if (ev.type === "done") {
    const op = state.op;
    const kind = op && op.kind;
    const tag = (op && op.repoTag) || "";
    // done is terminal: close the source (EventSource would auto-reconnect
    // and replay the history otherwise) and any open modal (covers
    // notify-only decisions whose op already returned).
    if (op) op.es.close();
    state.op = null;
    $("pull-btn").disabled = false;
    $("push-btn").disabled = false;
    $("refresh-btn").disabled = false;
    hideModal();
    fetchLocks(); // an op can leave a lock behind (a cancelled git killed after its grace): the bar's two looks show it
    // A run with its own done handler (the review lane) owns the outcome
    // entirely — it changes nothing in the repo, so none of the refreshing
    // below applies to it.
    if (op && op.onDone) {
      op.onDone(ev, kind);
      return;
    }
    if (op && op.after) op.after(ev);
    if (ev.ok && (kind === "commit" || kind === "stash")) $("commit-msg").value = "";
    if (ev.ok) opLine(tag + (ev.summary || "done"));
    // commit-graph's !ok-but-changed is a genuine partial failure (the graph
    // write landed, a later step in the chain didn't) — NOT the keep-conflicts
    // shape below, so it must not print the success summary and swallow ev.error.
    else if (!ev.ok && ev.changed && kind === "commit-graph") opLine(tag + "error: " + (ev.error || "operation failed"), true);
    // changed && !ok is the engine's deliberate success-with-conflicts shape
    // (a chosen keep-conflicts on merge/rebase/pull/apply-patch/stash-pop):
    // conflicts were left in the tree on purpose, not a failure — the
    // summary already reads as "…has conflicts (left in tree)" etc.
    else if (ev.changed) opLine(tag + (ev.summary || "left conflicts in the working tree — resolve them, then commit"));
    else opLine(tag + "error: " + (ev.error || "operation failed") + lockHint(ev), true);
    if (kind === "commit-graph" || kind === "commit-graph-auto") fetchHealth(); // retires the banner group
    // Post-op drift summary: only for the drift-eligible kinds driftArmFor
    // armed (op.driftBranch), and only when the op actually COMPLETED —
    // ev.ok AND ev.changed. ev.changed alone is not enough: changed && !ok is
    // the engine's deliberate success-with-conflicts shape (see the comment
    // above), and a paused rebase leaves refs/heads/<branch> at the old tip
    // with HEAD detached, so the after-side diff would report every path the
    // other side contributed as D — the same false flood an aborted op used
    // to produce. An aborted op has no "after" side to compare either. Any
    // other op result clears a stale panel from an earlier one.
    if (op && ev.ok && ev.changed && op.driftBranch) checkDrift(op.driftBranch, op.driftPaused);
    else hideDrift();
    if (ev.changed) refreshAfterOp();
    else fetchStatus().then(renderCommits); // a failed switch may still have moved HEAD/stash state
  }
}


// lockHint points a failure a git lock caused at the centre that removes it
// (the TUI's maybeStaleLockNotice); the server brought the notice back.
function lockHint(ev) {
  return ev.lock_error ? "  — press ! to remove the lock" : "";
}


// manualRefresh is the ☰ menu's (and r's) reload: the TUI's `r`, which says
// out loud that it is working and starts the commit list CLEAN. Without the
// notice a refresh over unchanged data looks like a dead button; without the
// clean start it cannot recover a deep tail that a rewrite made stale.
//
// One reload at a time, whichever surface asks for it (runOnce, keyed on the
// task type): a second press while one is in flight is DROPPED, not queued.
// Overlapping reloads do not finish sooner — every one of them fans the same
// requests at a server that serialises them under the repo gate, so they
// stack up (each press pushed /api/status ~2s further out) and each extra
// `reset` walk throws away the pages the previous one had just walked.
// Dropping is honest here because a reload is idempotent: the running one
// fetches the same state the second press was asking for.
//
// The press is not swallowed silently — the notice is re-shown, so the
// keyboard still answers and a reload that is already under way keeps saying
// so instead of looking like a dead key.
async function manualRefresh() {
  if (state.op) return; // an op owns the data; its own refresh follows
  const run = runOnce("refresh", async () => {
    opLine("⏳ reloading…");
    try {
      await refreshAfterOp(true);
      opLine("reloaded");
    } catch (e) {
      opLine("reload failed: " + (e.message || e), true);
    }
  });
  if (!run) {
    opLine("⏳ reloading…");
    return;
  }
  await run;
}


async function refreshAfterOp(hardFeed) {
  // Which commit the cursor sits on, read BEFORE anything refreshes: the
  // status fetch below can add or remove the working-tree row, and that
  // shifts every display index by one — reading it afterwards anchors to the
  // neighbouring commit.
  const at = state.rows[state.cursor - wtCount()];
  const keep = at && at.hash;
  // Previews are recomputed from the tips an op just moved, so they reload
  // beside the branches — this is also what the manual `r` reaches them
  // through (manualRefresh runs this).
  await Promise.all([loadRepo(), fetchBranches(), fetchStatus(), fetchPreviews()]);
  // The op just moved the tips an open preview is computed from, and live.js
  // DROPS the SSE events that arrived while the op ran (this refresh is what
  // stands in for them) — so the preview is re-armed here too, or it would
  // sit stale with nothing to correct it.
  await reopenPreviewIfMoved();
  // an op can change the working tree while its status screen is open
  // (commit empties it) — reconcile instead of showing stale rows
  reconcileStatusView();
  // The reload RECONCILES server-side (new commits prepend, a vanished tip is
  // trimmed, everything paged in stays), so the list is NOT cleared here: the
  // old rows stay on screen while the request is in flight — which is also
  // what keeps the scroll position, since a zero-height list would reset it —
  // and the cursor is re-anchored to the SAME commit afterwards rather than
  // snapping to the top.
  await loadCommits(false, !!hardFeed);
  const last = state.rows.length + wtCount() - 1;
  const i = keep ? state.rows.findIndex((r) => r.hash === keep) : -1;
  if (i >= 0) state.cursor = i + wtCount();
  else if (state.cursor > last) state.cursor = Math.max(0, last);
  renderCommits();
}


// Files edited while the page is in the background are otherwise invisible
// (no polling; ops are the only other refresh trigger) — re-read the
// status when the tab regains focus, throttled, never during a live op.
let lastFocusRefresh = 0;

window.addEventListener("focus", () => {
  if (state.op || Date.now() - lastFocusRefresh < 2000) return;
  lastFocusRefresh = Date.now();
  fetchStatus()
    .then(() => {
      reconcileStatusView();
      renderCommits();
    })
    .catch(() => {});
});


// --- modal escape rule (pure; guarded) ---
// escapeOption says what esc answers for a given option list. The modal owns
// the keyboard while it is up, so esc MUST land somewhere or the user is
// trapped until they reach for the mouse. The engine's decisions carry a
// literal "abort" (the TUI's esc rule); the client-side confirms use plain
// words. Any non-committal word counts; an "abort merge" style ACTION does
// not. A list with no safe reading (ours/theirs) keeps esc inert.
const ESCAPE_WORDS = /^(abort|cancel|no|stop|keep|skip|stay|not now)$/i;

function escapeOption(opts) {
  if (!opts || !opts.length) return null;
  if (opts.includes("abort")) return "abort";
  return opts.find((o) => ESCAPE_WORDS.test(String(o).trim())) ?? null;
}

// modalStep moves the modal's option cursor along its row of n buttons:
// ←/shift+tab back, →/tab on. null = the key does not move the cursor.
function modalStep(sel, n, key, shift) {
  if (!n) return null;
  const back = key === "ArrowLeft" || (key === "Tab" && shift);
  const on = key === "ArrowRight" || (key === "Tab" && !shift);
  if (back) return (sel - 1 + n) % n;
  if (on) return (sel + 1) % n;
  return null;
}

// modalScroll is how far a key scrolls a question longer than its box; 0 =
// not a scrolling key.
function modalScroll(key, page) {
  return key === "PageDown" ? page : key === "PageUp" ? -page : 0;
}
// --- end modal escape rule ---


// showModal shows a decision: its prompt as text — or ev.html, markup the
// caller built and escaped (the GitHub send confirm) — and one button per
// option, worded by ev.labels when given (the answer is still the option).
function showModal(ev) {
  // A built body (the send confirm's file paths and review text) widens the
  // box to the viewport; what still does not fit wraps (style.css).
  $("modal-box").classList.toggle("wide", !!ev.html);
  if (ev.html) $("modal-prompt").innerHTML = ev.html;
  else $("modal-prompt").textContent = ev.prompt;
  $("modal-options").innerHTML = (ev.options || [])
    .map((o) => `<button data-o="${esc(o)}"${DANGER_OPTIONS.has(o) ? ' class="danger"' : ""}>${esc((ev.labels && ev.labels[o]) || o)}</button>`)
    .join("");
  $("modal").dataset.opts = JSON.stringify(ev.options || []);
  modalSel = 0; // the first option is the safe one (the TUI's default cursor)
  markModalSel();
  const prompt = $("modal-prompt");
  pushLayer("modal", $("modal"), {
    onKey: (e) => {
      const opts = JSON.parse($("modal").dataset.opts || "[]");
      const step = modalStep(modalSel, opts.length, e.key, e.shiftKey);
      if (step !== null) {
        modalSel = step;
        markModalSel();
      } else if (e.key === "Enter" && opts.length) answerModal(opts[modalSel]);
      else if (e.key === "Escape") {
        const esc = escapeOption(opts);
        if (esc !== null) answerModal(esc);
      } else prompt.scrollTop += modalScroll(e.key, Math.max(20, prompt.clientHeight - 20));
      e.preventDefault();
      return true; // the modal owns the keyboard — even over a focused form field
    },
  });
  prompt.scrollTop = 0; // a shown box only: a hidden one does not scroll
}


// modalSel is the option under the modal's keyboard cursor (enter answers it).
let modalSel = 0;

function markModalSel() {
  $("modal-options").querySelectorAll("button").forEach((b, i) => b.classList.toggle("sel", i === modalSel));
}


// modalLocalCb, when set, routes the next modal answer to a CLIENT-side
// callback instead of the op decide endpoint — pre-flight confirms (pull)
// reuse the one modal without touching the transport.
let modalLocalCb = null;


function showLocalConfirm(prompt, options, cb) {
  modalLocalCb = cb;
  showModal({ prompt, options });
}

// showRepoConfirm is showLocalConfirm for a question about the repository's
// git state: in a workspace it starts with the member's tag ("[api] …").
function showRepoConfirm(prompt, options, cb) {
  showLocalConfirm(repoTag() + prompt, options, cb);
}


function hideModal() {
  modalLocalCb = null; // a done-driven close must not leak the callback to the next modal
  closeLayer("modal");
}


function openHelp() {
  openHelpSearch(); // a fresh open starts unsearched, over the rows as they are now
  pushLayer("help", $("help"), {
    onKey: (e) => {
      // A key typed into the search bar is the query's (its own listener
      // takes enter and esc) — and must NOT be preventDefault'ed below, or
      // the character never lands in the input.
      if (e.target === $("help-search-input")) return true;
      if (helpSearchKey(e)) return true;
      // the TUI's help scrolls: ↑↓ / j k / pgup pgdn / home end
      if (scrollLayerKey($("help-body"), e, true)) return true;
      if (e.key === "Escape" || e.key === "?") closeHelp();
      e.preventDefault();
      return true; // help owns the keyboard until closed
    },
  });
}


function closeHelp() {
  clearHelpSearch(); // a kept query's tint must not outlive the overlay
  closeLayer("help");
}


async function answerModal(option) {
  if (modalLocalCb) {
    const cb = modalLocalCb; // capture first — hideModal clears it
    hideModal();
    cb(option);
    return;
  }
  if (!state.op) return hideModal();
  hideModal();
  try {
    await postJSON("/api/op/" + state.op.id + "/decide", { option });
  } catch (e) {
    opLine("error: " + (e.message || e), true);
  }
}


$("modal-options").addEventListener("click", (e) => {
  const btn = e.target.closest("button");
  if (btn) answerModal(btn.dataset.o);
});

// --- the message box's size ---------------------------------------------
// Three rows is the everyday size; a longer message gets the whole box in
// one press. The choice is remembered in /api/uistate, NOT in browser
// storage: gg web binds a random port each run, so localStorage starts empty
// every time.
const COMMIT_ROWS_TALL = 12;

function applyCommitRows() {
  const tall = !!(state.ui && state.ui.commit_tall);
  $("commit-msg").rows = tall ? COMMIT_ROWS_TALL : 3;
  const b = $("commit-grow");
  b.textContent = tall ? "⤡" : "⤢";
  b.setAttribute("aria-expanded", tall ? "true" : "false");
  b.title = tall ? "back to three lines" : "write a longer message (the size is remembered)";
}

$("commit-grow").addEventListener("click", () => {
  const tall = !(state.ui && state.ui.commit_tall);
  saveUI({ commit_tall: tall });
  applyCommitRows();
  $("commit-msg").focus();
});

$("commit-btn").addEventListener("click", doCommit);

$("pull-btn").addEventListener("click", doPull);

$("push-btn").addEventListener("click", doPush);

// The same reload as the footer button and r — an op owns the data while it
// runs, so the button follows pull/push into the disabled state.
$("refresh-btn").addEventListener("click", () => void manualRefresh());

$("stash-btn").addEventListener("click", doStash);

$("conflict-continue").addEventListener("click", () => {
  if (opBusy() || !state.conflict) return;
  startOp({ op: "continue" }, "continue " + state.conflict.op);
});

$("conflict-abort").addEventListener("click", () => {
  if (opBusy() || !state.conflict) return;
  const op = state.conflict.op;
  showRepoConfirm(
    "Abort the paused " + op + "? Conflict resolutions so far are discarded.",
    ["cancel", "abort " + op],
    (o) => { if (o !== "cancel") startOp({ op: "abort" }, "abort " + op); }
  );
});

$("conflict-discard").addEventListener("click", () => {
  if (opBusy() || !state.conflict) return;
  showRepoConfirm(
    "Discard the conflicted application? Conflicted files return to HEAD; other local changes and the stash are kept, so the apply can be retried.",
    ["cancel", "discard"],
    (o) => { if (o !== "cancel") startOp({ op: "abort-apply" }, "discarding conflicted apply"); }
  );
});

// current: a caller racing other requests (softSwitch) says whether its
// answer is still wanted.
async function loadRepo(current = () => true) {
  const repo = await getJSON("/api/repo");
  if (!current()) return;
  state.repo = repo; // {name, worktree, branch} — the palette repo-picker filters out the served root
  state.hosted = !!repo.hosted; // a switch here asks the terminal, which switches too
  state.toolbar = repo.toolbar || []; // the top bar's custom buttons (topbar.js)
  $("repo-name").textContent = repo.name;
  $("repo-branch").textContent = repo.branch;
  $("repo-worktree").textContent = repo.worktree;
  document.title = "gg web — " + repo.name;
  state.worktree = repo.worktree;
}

// The worktree path at the top right copies: a double-click copies it whole
// (and drops the one word the browser just highlighted), a right-click offers
// the same as a menu row — plus the highlighted part, when there is one.
$("repo-worktree").addEventListener("dblclick", () => {
  if (!state.worktree) return;
  window.getSelection()?.removeAllRanges();
  copyText(state.worktree, "path");
});
$("repo-worktree").addEventListener("contextmenu", (e) => {
  if (!state.worktree) return; // nothing loaded yet: the browser's own menu
  // Read now: clicking a menu row moves focus and clears the selection.
  const sel = window.getSelection();
  const text = sel && !sel.isCollapsed && $("repo-worktree").contains(sel.anchorNode) ? sel.toString() : "";
  e.preventDefault();
  const rows = [{ label: "copy path", act: () => copyText(state.worktree, "path") }];
  if (text && text !== state.worktree) rows.push({ label: "copy selection", act: () => copyText(text, "selection") });
  showCtxMenu(rows, e.clientX, e.clientY);
});


// openCreateBranchPrompt: the one create-branch dialog — ☰/palette start from
// HEAD, the branch menu passes its branch, the commits menu passes the
// selected commit's sha. "use prefix…" mirrors the TUI popup's ctrl+p: pick a
// saved prefix, fill its <user:…> labels, and the resolved name seeds the
// input — still editable; plain typing needs no prefix at all. A completed
// pick rides along on the submit as the prefix identity, so its <seq>
// counters advance only when the create succeeds; canceling the picker
// restores the prompt with whatever was typed.
//
// It lives HERE rather than in sidebar.js because the commits panel opens it
// too, and commits.js cannot import from sidebar.js (sidebar imports commits).
function openCreateBranchPrompt(start, seed, label) {
  const at = label || start;
  openPrompt({
    title: at ? "New branch, starting at " + at + ":" : "New branch, starting at the current HEAD:",
    placeholder: "branch name",
    value: seed ? seed.value : "",
    extra: {
      label: "use prefix…",
      run: (typed) => {
        closePrompt();
        openPrefixPicker((resolved, p) => {
          if (resolved == null) {
            openCreateBranchPrompt(start, typed ? { value: typed } : undefined, label);
            return;
          }
          openCreateBranchPrompt(start, { value: resolved, prefix: p }, label);
        }, { parent: start }); // <parent-branch> = this dialog's start, not the active branch
      },
    },
    onSubmit: (name) => {
      const body = { op: "create-branch", name };
      if (start) body.branch = start;
      if (seed && seed.prefix) {
        body.prefix_id = seed.prefix.id;
        body.prefix_scope = seed.prefix.scope;
      }
      startOp(body, "creating " + name);
    },
  });
}


export { switchLanded };
export { rereadActive, reloadForSwitch, showSwitching, softSwitch, switchingWorktree, applySidebarHidden, answerModal, clearOpLine, manualRefresh, doCommit, doFetch, doForcePush, doPull, doPullBranch, doPush, doPushBranch, doReroot, doStash, followOp, handleOpEvent, hideModal, hideOpLine, lastFocusRefresh, loadRepo, modalLocalCb, opBusy, opLine, opLineTimer, openCreateBranchPrompt, openHelp, refreshAfterOp, showLocalConfirm, showModal, showRepoConfirm, stageFocused, startOp, startSwitch, toggleSidebar, applyCommitRows };
