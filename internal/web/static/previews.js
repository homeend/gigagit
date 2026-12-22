// previews.js — saved merge previews: the GitHub-PR "files changed" view for
// a (source → target) pair, recomputed from the live tips. This module owns
// the sidebar list, its menus, the add flow, and the open page (the existing
// compare screen over the two hashes /api/preview/open resolves).
//
// It deliberately does NOT import sidebar.js: files.js and ops.js already
// import it, so a sidebar → previews → files edge would close an import cycle
// with top-level code on both ends. previews.js therefore owns its own fetch,
// and live.js / ops.js / app.js call it beside fetchBranches.
import { $, esc, getJSON, postJSON, runOnce, state } from "./core.js";
import { openPrompt, showCtxMenu } from "./layers.js";
import { opLine, showLocalConfirm, showRepoConfirm } from "./ops.js";
import { applyCompareFilter, drillOut, noteBadgeHTML, openCompare, renderFiles } from "./files.js";
import { extraRows, registerHelp, registerRows } from "./menus.js";
import { copyLink, previewRowLink } from "./links.js";
import { openLinkCompareDialog, runLinkCompare } from "./linkcompare.js";
import { isCollapsed, toggleSection } from "./sidebar.js";
import { noMatchRow, onSideSearch, sideMatch, sideQuery } from "./sidesearch.js";
// reviews.js reaches previews.js only through ops.js (the cycle this module
// already has with ops.js); every name is a hoisted function called from a
// handler, so evaluation order cannot bite.
import { openReview, previewReviewText, reviewMenu } from "./reviews.js";

// fetchPreviews loads the list and renders it. A failure leaves an EMPTY list
// rather than the previous one: a stale row invites a click that opens a pair
// the server no longer knows.
export async function fetchPreviews() {
  try {
    const body = await getJSON("/api/preview");
    state.previews = body.entries || [];
    state.previewsDisabled = !!body.disabled;
    state.previewsStale = false;
  } catch (e) {
    // A failed request is NOT "the previews are gone". Blanking the list here
    // would make reopenPreviewIfMoved read the open preview's missing row as a
    // removal and close the screen on one transient error, so the rows stand
    // and the pass is marked stale instead; the next good fetch clears it.
    state.previewsStale = true;
    return;
  }
  await fetchSavedCompares();
  renderPreviews();
}

// revealSavedSet honours a navigate's `?preview=<id>` hint once the link has
// landed: the saved row it was copied from is scrolled into view and flashed.
// The id is a LOOKUP — by id, else by the row naming the same set as the
// landing (the id hashes link TEXT, which spells the repository differently
// on another machine), else a notice: the link landed "show once" and nothing
// here holds it. A two-link comparison is never named by a hint. One re-fetch
// before a miss is believed: the row may have been saved since the last load.
export async function revealSavedSet(s) {
  const find = () => {
    const rows = (state.previews || []).concat((state.savedCompares || []).filter((e) => e.kind === "pair"));
    return (
      rows.find((e) => e.id === s.hint_id) ||
      (s.state === "preview" ? (state.previews || []).find((e) => e.source === s.source && e.target === s.target) : null) ||
      (s.state === "pair" ? (state.savedCompares || []).find((e) => e.kind === "pair" && e.a === s.a && e.b === s.b) : null)
    );
  };
  let e = find();
  if (!e) {
    await fetchPreviews();
    e = find();
  }
  const li = e ? $("previews-list").querySelector('li[data-id="' + CSS.escape(e.id) + '"]') : null;
  if (!li) {
    opLine("gg link: preview " + s.hint_id + " is not saved here; the link still landed", true);
    return;
  }
  if (isCollapsed("previews")) toggleSection("previews");
  li.scrollIntoView({ block: "center" });
  li.classList.add("flash");
  setTimeout(() => li.classList.remove("flash"), 900);
}

// fetchSavedCompares loads the tab's other two kinds (/api/saved-compares):
// commit PAIRS — one saved link holding @a..b — and COMPARISONS — two saved
// links. A failure keeps the rows standing, for the reason above; it never
// fails the merge previews' own load.
async function fetchSavedCompares() {
  try {
    const body = await getJSON("/api/saved-compares");
    state.savedCompares = body.disabled ? [] : body.entries || [];
  } catch {
    // keep what is there
  }
}
const refresh = () => fetchPreviews();


// stateText is the row's right-hand cell: the counts when the pair is
// previewable, else why it is not (the TUI's previewStateText).
function stateText(e) {
  switch (e.state) {
    case "merged": return "merged";
    case "missing-source": return "missing: " + e.source;
    case "missing-target": return "missing: " + e.target;
    case "no-base": return "no common base";
    case "error": return "error: " + (e.error || "");
  }
  // Singular for one file, as the TUI's previewStateText renders it.
  return (e.files === 1 ? "1 file" : e.files + " files") + " ↑" + e.ahead;
}


// pairStateText is a commit pair's right-hand cell (the TUI's pair row).
function pairStateText(e) {
  switch (e.state) {
    case "missing-a": return "missing: " + e.a.slice(0, 8);
    case "missing-b": return "missing: " + e.b.slice(0, 8);
    case "error": return "error: " + (e.error || "");
  }
  return e.files === 1 ? "1 file" : e.files + " files";
}

// rowLink is the ONE gg:// link a row stands for — what its "copy gg link"
// copies: a pair's saved link, a merge preview's target...source. A comparison
// is TWO links, so it has none, and neither has a merge row whose ref names
// the link grammar cannot carry. A row without a link takes no part in a drag
// & drop compare, on either end (the TUI's previewRowLink refusal).
function rowLink(e) {
  if (e.kind === "compare") return "";
  return e.kind === "pair" ? e.link || "" : previewRowLink(e);
}
// The attribute is decided by KIND alone: the first paint can land before the
// repo identity a merge row's link is built from, and a row that silently
// stayed undraggable until the next refresh would be a heisenbug. A row whose
// link turns out unbuildable is refused by the listeners instead.
const dragAttr = (e) => (e.kind === "compare" ? "" : ' draggable="true"');

// savedRowHTML paints a pair or a comparison. data-kind tells the click and
// the menu which list the row's id belongs to: the three kinds share one
// store, so an id alone does not say.
function savedRowHTML(e) {
  // A symmetric merge preview (the server recognised it; the page parses no
  // link) names its three branches instead of the two link descriptions.
  const sym = e.kind === "compare" && e.symmetric;
  const sub =
    e.kind === "pair"
      ? e.a.slice(0, 8) + ".." + e.b.slice(0, 8)
      : sym
        ? sym.a + " vs " + sym.b + " · base: " + sym.base
        : e.left_desc + " ↔ " + e.right_desc;
  const tip = e.kind === "pair" ? e.link : e.left + "\n" + e.right;
  return (
    `<li data-id="${esc(e.id)}" data-kind="${esc(e.kind)}"${dragAttr(e)} title="${esc(tip)}"><span class="mk"></span>` +
    (sym ? `<span class="psub">sym</span> ` : "") +
    `${esc(e.label)}<span class="psub">${esc(sub)}</span>` +
    (e.kind === "pair" ? `<span class="psub">${esc(pairStateText(e))}</span>` : "") +
    // The pair's review-note total — the merge rows' badge, one painter.
    (e.kind === "pair" ? noteBadgeHTML(e.notes) : "") +
    `</li>` +
    (e.kind === "pair" ? reviewSubRows(e) : "")
  );
}

// reviewSubRows paints a row's AI reviews under it (spec R3), the Branches
// sub-row's shape: no data-id and not draggable, so every preview handler and
// drag & drop pass them by; data-review routes click and right-click.
function reviewSubRows(e) {
  return (e.reviews || [])
    .map((r) => `<li class="brev" data-review="${esc(r.id)}" title="${esc(r.summary || "")}">${esc(previewReviewText(r))}</li>`)
    .join("");
}

function renderPreviews() {
  if (state.previewsDisabled) {
    $("previews-list").innerHTML = `<li class="none">previews are unavailable here</li>`;
    return;
  }
  // The section's search box (sidesearch.js): a row's label and the names it
  // compares.
  const hit = (e) =>
    sideMatch("previews", e.label, e.source, e.target, e.left_desc, e.right_desc, e.symmetric && e.symmetric.a, e.symmetric && e.symmetric.b);
  const previews = (state.previews || []).filter(hit);
  const saved = (state.savedCompares || []).filter(hit);
  $("previews-list").innerHTML = previews
    .map(
      (e) =>
        `<li data-id="${esc(e.id)}" data-kind="preview"${dragAttr(e)} title="${esc(e.source + " → " + e.target)}"><span class="mk"></span>` +
        `${esc(e.label)}<span class="psub">${esc(e.source + " → " + e.target)}</span>` +
        `<span class="psub">${esc(stateText(e))}</span>` +
        // The pair's review-note total, the ◆N the TUI paints on the row. Its
        // own field, not part of stateText: the counts cell says what the
        // preview IS, the badge what has been said about it. The markup is
        // files.js's noteBadgeHTML — one badge painter for every list, so a
        // preview row can never drift from a file row.
        noteBadgeHTML(e.notes) +
        `</li>` +
        reviewSubRows(e)
    )
    // Merge previews first, then pairs, then comparisons (the server's order).
    .concat(saved.map(savedRowHTML))
    .join("") + noMatchRow("previews", previews.length + saved.length);
}
onSideSearch("previews", () => renderPreviews());


// previewShowing reports whether the compare screen is still the one an open
// preview put there. state.filesMode alone is not enough: a branch ↔ branch
// compare or a shelf comparison opened afterwards is also "compare" mode, and
// a moved tip must never replace what the user is looking at now. The
// preview's own compare has the SOURCE tip on the b side (openPreviewBody
// opens merge-base → source). Nor is it enough that a comparison is LOADED:
// drillOut (esc) returns to the commit list without clearing filesMode or
// state.compare, and a tip that moves afterwards must not drag the user back
// into a screen they closed — hence the layout check.
function previewShowing() {
  const po = state.previewOpen;
  if (!po || state.layout === "list") return false; // esc'd back to the commit list
  return state.filesMode === "compare" && !!state.compare && state.compare.bHash === po.sourceHash;
}


// closePreviewView drops the compare screen the way esc does — an open diff
// first, then the file list — so a preview that stopped being previewable
// does not leave a stale diff standing under a one-line notice (the TUI's
// closePreviewView).
function closePreviewView() {
  state.previewOpen = null;
  drillOut();
  if (state.layout !== "list") drillOut();
}


// openPreviewBody opens the compare page over the resolved hashes and
// remembers what is showing, so a later refresh can tell whether the tips
// moved. `moved` is the ref whose tip moved on a re-open, and it is announced
// only when the screen really changes: a target commit off the fork point
// moves neither the merge base nor the source tip, so the diff is identical
// and saying "updated" would be noise (TUI parity).
// armPreview records the pair the compare screen is showing, so the next
// refresh can tell whether its tips moved.
function armPreview(body) {
  const was = state.previewOpen;
  const samePair = !!was && was.source === body.source && was.target === body.target;
  state.previewOpen = {
    id: body.id || "",
    source: body.source,
    target: body.target,
    sourceHash: body.source_hash,
    targetHash: body.target_hash,
    // The source tip IS the note write target: a preview note is an ordinary
    // committed note on it (spec §1.1). The page never computes this itself.
    tip: body.source_hash,
    // A pull request's diff (prs.js) rides this same screen. Its source and
    // target are DISPLAY names — the head may live in a fork — so nothing may
    // send them back to the server as refs.
    pr: body.pr || 0,
    // …and the pair a gg:// link to this PR's diff names instead
    // (refs/gg/pr/<n> against the base). Copied into links, never sent back.
    linkSource: body.link_source || "",
    linkTarget: body.link_target || "",
  };
  // The previous PAIR's per-file numbers must not survive onto this one's file
  // list; loadPreviewCounts fills them in again a moment later. Re-arming the
  // same pair (a tip that moved) keeps the numbers standing meanwhile, so the
  // badges do not blink off on every refresh.
  if (!samePair) {
    state.previewCounts = null;
    state.previewGroups = null;
    state.previewReviews = [];
    state.previewOverviews = [];
  }
  // /api/preview/notes resolves branch NAMES; a PR's would 404 (a fork) or,
  // worse, read a same-named local pair's notes — a PR asks by its number.
  if (state.previewOpen.pr) loadPRCounts(state.previewOpen.pr);
  else loadPreviewCounts(body.source, body.target);
}


// loadPRCounts is loadPreviewCounts for a pull request: its local notes plus
// the review threads the server has cached, per file.
export async function loadPRCounts(n) {
  let d;
  try {
    d = await getJSON("/api/pr/notes?n=" + n);
  } catch {
    return; // decoration: no badge beats a wrong badge
  }
  const po = state.previewOpen;
  if (!po || po.pr !== n) return; // superseded
  state.previewCounts = d.counts || {};
  state.previewGroups = d.groups || {}; // a PR's per-file group slots (the badges' stripes)
  state.previewReviews = d.reviews || []; // the PR's stored reviews (R4): the Reviews block
  state.previewOverviews = d.overviews || []; // the PR's permanent overviews (R10): the Overviews block
  renderFiles();
}


// loadPreviewCounts fetches the pair's per-file note totals with NO path, so
// the file list carries its ◆N badges from the first paint rather than only
// after a file has been opened (openFile's own fetch refreshes them).
async function loadPreviewCounts(source, target) {
  let d;
  try {
    d = await getJSON(
      "/api/preview/notes?source=" + encodeURIComponent(source) + "&target=" + encodeURIComponent(target)
    );
  } catch {
    return; // decoration: no badge beats a wrong badge
  }
  const po = state.previewOpen;
  if (!po || po.source !== source || po.target !== target) return; // superseded
  state.previewCounts = d.counts || {};
  state.previewGroups = d.groups || {}; // a PR's per-file group slots (the badges' stripes)
  state.previewReviews = d.reviews || [];
  renderFiles();
}


function previewTitle(body) {
  if (body.pr) return body.label + " (" + body.source + " → " + body.target + ")";
  return "merge preview: " + body.source + " → " + body.target;
}


export async function openPreviewBody(body, moved) {
  const po = state.previewOpen;
  if (body.state !== "ok") {
    // A pull request names itself; a merge preview is named by its pair.
    const what = body.pr ? body.label : "merge preview " + body.source + " → " + body.target;
    opLine(what + ": " + stateText(body), true);
    // Only the pair that is actually on screen closes: a notice about another
    // row must not take someone else's view down.
    if (po && po.source === body.source && po.target === body.target && previewShowing()) closePreviewView();
    return;
  }
  const same =
    previewShowing() && state.compare.aHash === body.left && state.compare.bHash === body.right;
  if (same) {
    // The endpoints did not change: keep the screen (and the file cursor) and
    // just reconcile the hashes, or every later refresh would announce the
    // same movement again. The title is still rewritten — two pairs can
    // resolve to the same two commits (main and origin/main in step), and the
    // header must name the one that is showing.
    $("files-title").textContent = previewTitle(body);
    armPreview(body);
    return;
  }
  await openCompare(body.left, body.right, {
    revs: 1,
    aLabel: "merge-base(" + body.target + ")",
    bLabel: body.source,
  });
  // openCompare bails on a failed fetch or a superseded open, leaving
  // state.compare as it was — nothing below may claim that screen then.
  if (state.filesMode !== "compare" || !state.compare || state.compare.bHash !== body.right) return;
  $("files-title").textContent = previewTitle(body);
  // The per-side origin filter is meaningless over merge-base → tip ("only
  // merge-base(x)" is empty by construction), so it goes off the same way a
  // missing merge base turns it off — with the reason on the buttons.
  state.compare.originsError = "a merge preview is already merge-base → tip";
  state.compare.previewPR = body.pr || 0;
  state.compare.previewBar = body.pr
    ? body.source + " → " + body.target + " · read-only"
    : "merge-base(" + body.target + ") → " + body.source;
  applyCompareFilter();
  armPreview(body);
  if (moved) opLine("preview updated: " + moved + " moved");
}


export async function openPreviewEntry(e, moved) {
  try {
    const body = await getJSON("/api/preview/open?id=" + encodeURIComponent(e.id));
    body.id = e.id;
    await openPreviewBody(body, moved);
  } catch (err) {
    opLine("preview: " + (err.message || err), true);
  }
}


// openPreviewForPair opens the preview a steering command named. A saved row
// for the pair takes the record path (so the page shows the label and the row
// stays selected); an unsaved pair opens transiently, exactly as the sidebar's
// "show once" does. Nothing here is saved — a steer must not write to the
// user's preview list.
export async function openPreviewForPair(source, target) {
  const e = (state.previews || []).find((p) => p.source === source && p.target === target);
  if (e) {
    await openPreviewEntry(e, "");
    return;
  }
  await openOnce(source, target, "");
}


// openOnce is the transient preview: no record, resolved by NAME every time.
async function openOnce(source, target, moved) {
  try {
    await openPreviewBody(
      await getJSON(
        "/api/preview/diff?source=" + encodeURIComponent(source) + "&target=" + encodeURIComponent(target)
      ),
      moved
    );
  } catch (err) {
    opLine("preview: " + (err.message || err), true);
  }
}


async function savePreview(source, target, label, open) {
  let entry;
  try {
    entry = (await postJSON("/api/preview", { source, target, label: label || "" })).entry;
  } catch (err) {
    // 409: this pair is already saved — open the record that exists rather
    // than making the user hunt for it.
    if (err.data && err.data.id) entry = { id: err.data.id };
    else {
      opLine("preview: " + (err.message || err), true);
      return;
    }
  }
  refresh();
  if (open && entry && entry.id) openPreviewEntry(entry);
}


// openPreviewPair is the once/save dialog (the TUI's branch pair picker row).
export function openPreviewPair(source, target) {
  showRepoConfirm(
    "Preview merging " + source + " into " + target + "?",
    ["show once", "show and save", "swap direction", "abort"],
    (o) => {
      if (o === "show once") openOnce(source, target, "");
      else if (o === "show and save") savePreview(source, target, "", true);
      else if (o === "swap direction") openPreviewPair(target, source);
    }
  );
}


// The two hash forms this module has to reconcile: the sidebar's branch and
// remote rows carry ABBREVIATED ids (for-each-ref's %(objectname:short)),
// while a preview's source_hash/target_hash come from rev-parse and are the
// full 40 characters. Comparing them with === is always false, so a
// "show once" preview would re-resolve on every refresh and always claim its
// source moved. sameHash compares the shorter one as a prefix instead.
function sameHash(a, b) {
  if (!a || !b) return false;
  return a.length < b.length ? b.startsWith(a) : a.startsWith(b);
}


// tipOf is the hash the sidebar last saw for a ref name — SHORT, see
// sameHash. "" when this page has no row for it (a deleted branch, or a
// remote list capped at 100).
function tipOf(name) {
  const b = (state.branches || []).find((x) => x.name === name);
  if (b) return b.hash || "";
  const r = (state.remotes || []).find((x) => x.name === name);
  return r ? r.hash || "" : "";
}


// knownName gates the add flow against the lists this page has loaded, so a
// typo is refused here rather than as a 404. The remotes list is capped
// server-side — and narrowed while its search box has text — so an unknown
// name is let through then: the server resolves it against the full list
// either way.
function knownName(n) {
  if (!n) return false;
  if (tipOf(n)) return true;
  return !!state.remotesTruncated || !!sideQuery("remotes");
}


// branchCheck is a branch prompt's validate: the in-box refusal for a name
// this page does not know ("" accepts). others are names the answer must
// differ from, each with its own words.
const branchCheck = (others) => (n) => {
  if (!knownName(n)) return "unknown branch " + n;
  for (const [name, why] of others) if (n === name) return why;
  return "";
};

// addPreviewFlow: two prompts (source, then the branch it would be merged
// into), each completing branch names and refusing an unknown one in place.
function addPreviewFlow() {
  openPrompt({
    title: "Merge preview — source branch:",
    value: "",
    suggest: true,
    validate: branchCheck([]),
    onSubmit: (source) => {
      const cur = (state.branches || []).find((b) => b.is_head);
      openPrompt({
        title: "Merge preview — merge " + source + " into:",
        value: cur && cur.name !== source ? cur.name : "main",
        suggest: true,
        validate: branchCheck([[source, "source and target are the same branch"]]),
        onSubmit: (target) => savePreview(source, target, "", true),
      });
    },
  });
}

// symmetricPreviewFlow asks for the BASE of a symmetric merge preview of a
// and b — what each would bring into it, compared: two branches that fix the
// same thing. The prompt starts EMPTY and is never filled in (the base is
// not guessed); it completes branch names like the TUI's base popup, and a
// refused answer is said inside the box, which stays open. The save and the
// two-sided compare after it can take a minute on a big repo, so the whole
// task runs under runOnce: a second submit is dropped, not stacked.
function symmetricPreviewFlow(a, b) {
  openPrompt({
    title: "Symmetric merge preview — " + a + " and " + b + " — base branch:",
    value: "",
    suggest: true,
    validate: branchCheck([
      [a, "the base must differ from " + a + " and " + b],
      [b, "the base must differ from " + a + " and " + b],
    ]),
    onSubmit: (base) => {
      if (!runOnce("symmetric-preview", () => saveSymmetric(a, b, base))) {
        opLine("a symmetric merge preview is already being saved…");
      }
    },
  });
}

// saveSymmetric stores the comparison (a duplicate is the existing row, and
// opens like a new one) and opens it through the one link-compare path,
// whose op line says "comparing…" until the view lands.
async function saveSymmetric(a, b, base) {
  opLine("saving symmetric merge preview " + a + " vs " + b + " (base: " + base + ")…");
  let id;
  try {
    id = (await postJSON("/api/saved-compares/symmetric", { a, b, base, label: "" })).entry.id;
  } catch (err) {
    if (!(err.data && err.data.id)) {
      opLine("symmetric merge preview: " + (err.message || err), true);
      return;
    }
    id = err.data.id;
  }
  refresh();
  await runLinkCompare("id=" + encodeURIComponent(id));
}

// newSymmetricFlow is the Previews menu's entry: the first branch, the
// second, then the base — each prompt empty and completing branch names.
function newSymmetricFlow() {
  openPrompt({
    title: "Symmetric merge preview — first branch:",
    value: "",
    suggest: true,
    validate: branchCheck([]),
    onSubmit: (a) =>
      openPrompt({
        title: "Symmetric merge preview — second branch (compared with " + a + "):",
        value: "",
        suggest: true,
        validate: branchCheck([[a, "the two branches are the same"]]),
        onSubmit: (b) => symmetricPreviewFlow(a, b),
      }),
  });
}
// The branch drop menu starts the flow from a dragged pair. sidebar.js cannot
// import this module (see __ggAddPreview below), so the handle goes through
// the window.
window.__ggSymmetricPreview = (a, b) => symmetricPreviewFlow(a, b);
// The same menu's merge preview row asks the once / save / swap question.
window.__ggPreviewPair = openPreviewPair;

// The sidebar header's + control starts the flow. sidebar.js cannot import
// this module (the cycle above), so the handle goes through the window.
window.__ggAddPreview = addPreviewFlow;
// reviews.js returns to a preview (esc from a review opened in its Reviews
// block) through this: importing previews.js there would close a cycle.
window.__ggOpenPreviewForPair = openPreviewForPair;


async function removePreview(e) {
  try {
    // DELETE goes through the server's writeGuard, which requires the JSON
    // content type on every mutating request — body or no body.
    const resp = await fetch("/api/preview?id=" + encodeURIComponent(e.id), {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({}));
      opLine("preview: " + (body.error || resp.statusText), true);
      return;
    }
  } catch (err) {
    opLine("preview: " + (err.message || err), true);
    return;
  }
  if (state.previewOpen && state.previewOpen.id === e.id) state.previewOpen = null;
  refresh();
}


// reviewRows are a row's AI-review menu rows: "review (AI)…" while the
// preview is previewable (the server refuses the rest anyway), "show review"
// when it has a review of its current tip.
function reviewRows(e) {
  const rows = [];
  if (e.state === "ok") rows.push({ label: "review (AI)…", act: () => window.__ggStartReview("preview", "", "", e.id) });
  const cur = (e.reviews || []).find((r) => !r.older);
  if (cur) rows.push({ label: "show review", act: () => openReview(cur.id, { kind: "list" }) });
  return rows;
}

function showPreviewMenu(e, x, y) {
  const items = [
    { label: "open merge preview", act: () => openPreviewEntry(e) },
    {
      label: "rename…",
      act: () =>
        openPrompt({
          title: "Rename " + e.label + " to:",
          value: e.label,
          onSubmit: async (label) => {
            try {
              await postJSON("/api/preview/rename", { id: e.id, label });
            } catch (err) {
              opLine("preview: " + (err.message || err), true);
              return;
            }
            refresh();
          },
        }),
    },
    { label: "save reversed (" + e.target + " → " + e.source + ")", act: () => savePreview(e.target, e.source, "", false) },
    ...reviewRows(e),
  ];
  items.push(...extraRows("preview", e));
  items.push(...compareWithRows(e));
  items.push({ sep: true });
  items.push({
    label: "remove preview",
    danger: true,
    act: () =>
      showLocalConfirm("Remove the preview " + e.label + "?", ["abort", "remove"], (o) => {
        if (o === "remove") removePreview(e);
      }),
  });
  showCtxMenu(items, x, y);
}


// --- commit pairs and comparisons (/api/saved-compares) ---
// Both open through /api/compare-links?id= — the server's one door — and both
// are renamed and removed through routes that look the id's KIND up themselves.
const openSaved = (e) => runLinkCompare("id=" + encodeURIComponent(e.id));

function renameSaved(e) {
  openPrompt({
    title: "Rename " + e.label + " to:",
    value: e.label,
    onSubmit: async (label) => {
      try {
        await postJSON("/api/saved-compares/rename", { id: e.id, label });
      } catch (err) {
        opLine("rename: " + (err.message || err), true);
        return;
      }
      refresh();
    },
  });
}

// saveSaved posts a new pair or comparison; "already saved" names the row.
async function saveSaved(body) {
  try {
    const out = await postJSON("/api/saved-compares", body);
    opLine("saved " + out.entry.label);
  } catch (err) {
    if (err.data && err.data.id) opLine("already saved as " + err.data.label);
    else opLine("save: " + (err.message || err), true);
    return;
  }
  refresh();
}

async function removeSaved(e) {
  try {
    // DELETE goes through writeGuard: the JSON content type, body or no body.
    const resp = await fetch("/api/saved-compares?id=" + encodeURIComponent(e.id), {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({}));
      opLine("remove: " + (body.error || resp.statusText), true);
      return;
    }
  } catch (err) {
    opLine("remove: " + (err.message || err), true);
    return;
  }
  refresh();
}

function confirmRemoveSaved(e, what) {
  showLocalConfirm("Remove the " + what + " " + e.label + "?", ["abort", "remove"], (o) => {
    if (o === "remove") removeSaved(e);
  });
}

function showPairMenu(e, x, y) {
  showCtxMenu(
    [
      { label: "open commit pair", act: () => openSaved(e) },
      { label: "rename…", act: () => renameSaved(e) },
      { label: "save reversed (" + e.b.slice(0, 8) + ".." + e.a.slice(0, 8) + ")", act: () => saveSaved({ a: e.b, b: e.a, label: "" }) },
      { label: "copy gg link", act: () => copyLink(e.link, e.desc) },
      ...reviewRows(e),
      ...compareWithRows(e),
      { sep: true },
      { label: "remove pair", danger: true, act: () => confirmRemoveSaved(e, "pair") },
    ],
    x,
    y
  );
}

// A comparison is TWO links, so there is no one link to copy: each half is
// offered by name.
function showComparisonMenu(e, x, y) {
  showCtxMenu(
    [
      { label: "open comparison", act: () => openSaved(e) },
      // A symmetric row is made of two merge previews: open either one.
      ...(e.symmetric
        ? [e.symmetric.a, e.symmetric.b].map((src) => ({
            label: "open merge preview " + src + " → " + e.symmetric.base,
            act: () => openPreviewForPair(src, e.symmetric.base),
          }))
        : []),
      { label: "rename…", act: () => renameSaved(e) },
      { label: "save reversed", act: () => saveSaved({ left: e.right, right: e.left, label: "" }) },
      { label: "copy gg link — left", act: () => copyLink(e.left, e.left_desc) },
      { label: "copy gg link — right", act: () => copyLink(e.right, e.right_desc) },
      { sep: true },
      { label: "remove comparison", danger: true, act: () => confirmRemoveSaved(e, "comparison") },
    ],
    x,
    y
  );
}

// rowEntry finds a row in the list its KIND names: the three kinds share one
// store and one <ul>, and a merge preview's handlers must never be handed a
// pair.
function rowEntry(li) {
  return findRow(li.dataset.id, li.dataset.kind);
}

// findRow looks a row up by id in the list its kind names. The drag & drop
// handlers use it at DROP time: renderPreviews replaces the list's innerHTML
// on every live refresh, so an element held across a drag would be stale.
function findRow(id, kind) {
  const list = kind === "pair" || kind === "compare" ? state.savedCompares : state.previews;
  return (list || []).find((x) => x.id === id);
}

$("previews-list").addEventListener("click", (ev) => {
  const li = ev.target.closest("li");
  // A review sub-row opens its review (it has no data-id: no preview handler).
  if (li && li.dataset.review) return openReview(li.dataset.review, { kind: "list" });
  if (!li || !li.dataset.id) return;
  const e = rowEntry(li);
  if (!e) return;
  if (li.dataset.kind === "pair" || li.dataset.kind === "compare") openSaved(e);
  else openPreviewEntry(e);
});

$("previews-list").addEventListener("contextmenu", (ev) => {
  const li = ev.target.closest("li");
  // A review sub-row's menu is the review row menu (R6): open, copy, delete.
  if (li && li.dataset.review) {
    ev.preventDefault();
    const rid = li.dataset.review;
    return reviewMenu(rid, ev.clientX, ev.clientY, () => openReview(rid, { kind: "list" }));
  }
  if (!li || !li.dataset.id) return;
  ev.preventDefault();
  const e = rowEntry(li);
  if (!e) return;
  if (li.dataset.kind === "pair") showPairMenu(e, ev.clientX, ev.clientY);
  else if (li.dataset.kind === "compare") showComparisonMenu(e, ev.clientX, ev.clientY);
  else showPreviewMenu(e, ev.clientX, ev.clientY);
});


// --- drag & drop compare ---
// Drag a row onto another to compare the two change-sets — the branch list's
// gesture (sidebar.js), and like it the drop opens the shared ctx-menu naming
// the pair in both directions: the menu row IS the confirmation. Only rows
// with ONE link take part (rowLink); the client never screens what the two
// links ARE — the server is the one judge, and its refusal goes to the op line.
const previewsList = $("previews-list");

previewsList.addEventListener("dragstart", (ev) => {
  const li = ev.target.closest("li");
  const e = li && li.dataset.id ? rowEntry(li) : null;
  if (!e || !rowLink(e)) {
    ev.preventDefault(); // no link, no drag
    return;
  }
  state.dragPreview = { id: li.dataset.id, kind: li.dataset.kind };
  // Required for a drag to start at all in Firefox.
  ev.dataTransfer.setData("text/plain", rowLink(e));
  ev.dataTransfer.effectAllowed = "move";
});

previewsList.addEventListener("dragover", (ev) => {
  const li = ev.target.closest("li");
  const src = state.dragPreview;
  if (!li || !li.dataset.id || !src) return;
  if (li.dataset.id === src.id && li.dataset.kind === src.kind) return;
  const e = rowEntry(li);
  if (!e || !rowLink(e)) return;
  // preventDefault is what marks this row as a valid drop target; a row that
  // returned above keeps the browser's own "no drop" cursor.
  ev.preventDefault();
  ev.dataTransfer.dropEffect = "move";
  li.classList.add("drop-target");
});

previewsList.addEventListener("dragleave", (ev) => {
  const li = ev.target.closest("li");
  if (li) li.classList.remove("drop-target");
});

previewsList.addEventListener("dragend", () => {
  state.dragPreview = null;
  clearPreviewDropTargets();
});

previewsList.addEventListener("drop", (ev) => {
  const li = ev.target.closest("li");
  const from = state.dragPreview;
  state.dragPreview = null;
  clearPreviewDropTargets();
  if (!li || !li.dataset.id || !from) return;
  // Both ends are looked up NOW: a live refresh may have removed either.
  const src = findRow(from.id, from.kind);
  const dst = rowEntry(li);
  if (!src || !dst || src === dst || !rowLink(src) || !rowLink(dst)) return;
  ev.preventDefault();
  showPreviewPairMenu(src, dst, ev.clientX, ev.clientY);
});

function clearPreviewDropTargets() {
  for (const el of previewsList.querySelectorAll(".drop-target")) el.classList.remove("drop-target");
}

const compareRows = (l, r) => runLinkCompare(new URLSearchParams({ left: rowLink(l), right: rowLink(r) }).toString());

// showPreviewPairMenu offers the comparison of (dragged, dropped-on). The two
// rows differ ONLY in direction, so the label draws it: old → new, the arrow the
// symmetric view's direction bar uses. (↔ is one cramped cell in the menu's
// monospace font and read as a left arrow.)
function showPreviewPairMenu(src, dst, x, y) {
  showCtxMenu(
    [
      { label: "compare " + src.label + " → " + dst.label, act: () => compareRows(src, dst) },
      { label: "compare " + dst.label + " → " + src.label, act: () => compareRows(dst, src) },
      { sep: true },
      { label: "compare and save…", act: () => compareAndSave(src, dst) },
      { sep: true },
      { label: "cancel", act: () => {} },
    ],
    x,
    y
  );
}

// compareAndSave saves the two links as a comparison, then opens it BY ID —
// the saved row's own door, so the screen is the one a later click reopens.
// An already-saved pair of links opens the row that holds it.
function compareAndSave(l, r) {
  openPrompt({
    title: "Save the comparison as:",
    value: l.label + " vs " + r.label,
    onSubmit: async (label) => {
      let id;
      try {
        const out = await postJSON("/api/saved-compares", { left: rowLink(l), right: rowLink(r), label });
        id = out.entry.id;
        opLine("saved " + out.entry.label);
      } catch (err) {
        if (!(err.data && err.data.id)) {
          opLine("save: " + (err.message || err), true);
          return;
        }
        id = err.data.id;
        opLine("already saved as " + err.data.label);
      }
      await refresh();
      runLinkCompare("id=" + encodeURIComponent(id));
    },
  });
}

// compareWithRows is the drag's menu twin (drag is the power-user path): the
// compare-with-link dialog, its LEFT field holding this row's link.
function compareWithRows(e) {
  const link = rowLink(e);
  return link ? [{ label: "compare with…", act: () => openLinkCompareDialog({ left: link }) }] : [];
}


// Branch row: preview merging THIS branch into the checked-out one.
registerRows("branch", (b) => {
  const cur = (state.branches || []).find((x) => x.is_head);
  if (!b || !b.name || !cur || b.is_head) return [];
  return [
    { sep: true },
    { label: "merge preview " + b.name + " → " + cur.name + "…", act: () => openPreviewPair(b.name, cur.name) },
  ];
});

registerRows("menu", () => [
  { label: "new merge preview…", act: addPreviewFlow },
  { label: "new symmetric merge preview…", act: newSymmetricFlow },
]);


// reopenPreviewIfMoved runs after a sidebar refresh: an open preview whose
// tips moved re-opens itself, one whose pair vanished or stopped being
// previewable closes with a notice, and an unchanged one costs nothing.
export async function reopenPreviewIfMoved() {
  const po = state.previewOpen;
  if (!po) return;
  if (state.previewsStale) return; // the list this pass would reason from never arrived
  // A pull request's head moves only when the user fetches it again, and its
  // names are not branches: there is no tip here to watch.
  if (po.pr) return;
  if (!previewShowing()) {
    state.previewOpen = null; // something else owns the screen now
    return;
  }
  if (po.id) {
    const row = (state.previews || []).find((e) => e.id === po.id);
    if (!row) {
      closePreviewView();
      opLine("preview removed");
      return;
    }
    // "error" is not a fact about the pair — it is one summary call that
    // failed (a slow merge-base). The list degrades that row instead of
    // blanking itself; the open screen does the same, by asking the server
    // again rather than tearing the diff down (TUI parity: a summary error
    // leaves the zero State, so its refresh re-resolves too).
    if (row.state === "error") {
      await openPreviewEntry(row, "");
      return;
    }
    if (row.state !== "ok") {
      closePreviewView();
      opLine("merge preview " + row.source + " → " + row.target + ": " + stateText(row), true);
      return;
    }
    // Both sides are rev-parse output here (the row comes from the server),
    // so this is a plain comparison — sameHash only matters for tipOf.
    if (sameHash(row.source_hash, po.sourceHash) && sameHash(row.target_hash, po.targetHash)) {
      // The tips did not move, but the reviews may have (a review run that
      // finished, one deleted): the row carries them, so the open preview's
      // Reviews block takes them without another fetch.
      state.previewReviews = row.reviews || [];
      renderFiles();
      return;
    }
    await openPreviewEntry(row, sameHash(row.source_hash, po.sourceHash) ? po.target : po.source);
    return;
  }
  // A "show once" preview has no row: the tips come from the lists this
  // refresh just reloaded — abbreviated, hence sameHash. Unknown names (a
  // deleted branch, a capped remotes list) fall through to the server, which
  // answers with the real state.
  const s = tipOf(po.source);
  const t = tipOf(po.target);
  if (s && t && sameHash(s, po.sourceHash) && sameHash(t, po.targetHash)) {
    loadPreviewCounts(po.source, po.target); // no row to read: re-read the badges and the Reviews block
    return;
  }
  // Name the moved ref only when both tips are actually known here; otherwise
  // the re-open speaks for itself (and stays silent if nothing changed).
  const moved = s && t ? (sameHash(s, po.sourceHash) ? po.target : po.source) : "";
  await openOnce(po.source, po.target, moved);
}


registerHelp({
  key: "previews",
  html:
    "saved <b>merge previews</b> — what a source branch would bring into a target (GitHub's " +
    "files-changed diff). <b>+</b> on the section header adds one (or drag one branch onto " +
    "another → <b>merge preview…</b>); right-click a row for " +
    "rename / save reversed / remove. The section also lists saved <b>commit pairs</b> (two frozen " +
    "commits, <b>a..b</b>) and saved <b>comparisons</b> (two gg links — see <b>compare with link</b>): " +
    "click to open, right-click for rename / save reversed / copy gg link / remove. A commit pair " +
    "carries <b>review notes</b> like a merge preview does: ◆ badges on its files, <b>c</b> on a " +
    "new-side line (a note is stored on <b>b</b>). <b>Drag</b> a merge preview or a commit pair onto " +
    "another to compare the two change-sets: the drop offers both directions and <b>compare and " +
    "save…</b>; <b>compare with…</b> in the row's menu is the same without a drag. A <b>symmetric " +
    "merge preview</b> (the menu's <b>new symmetric merge preview…</b>, or drag one branch onto " +
    "another) compares what two branches would each bring into a base you name — saved as one " +
    "<b>sym</b> row; its menu also opens either side's merge preview. Right-click a merge preview " +
    "or a commit pair → <b>review (AI)…</b>: an agent reviews the whole preview as ONE document " +
    "(an overview, then remarks per file), stored with the preview; <b>show review</b> opens the " +
    "newest one. A preview's reviews list under it (<b>└ Review:</b> date agent tally, <b>· older " +
    "tip</b> once the preview has moved on — it still opens exactly what was reviewed; hidden once " +
    "its commits are gone): click opens the review, right-click → open / copy gg link / delete. " +
    "The opened preview lists them under <b>Reviews</b> above its files, and back from a review " +
    "returns to the preview",
});
