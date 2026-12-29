// settings.js — the web Settings overlay: the TUI Settings popup's
// config-value rows, grouped.
//
// Two commit models, chosen by control kind:
//   - Buttons (toggles, commit sort, the commit-graph action) apply
//     IMMEDIATELY on click — a click is the whole intent.
//   - Text fields (the nine intervals, retention, file width, the hook textarea) apply
//     ONLY on the explicit save button. Editing any of them shows an
//     unsaved-changes bar; save disables every control for the flight of
//     ONE batched POST, then re-renders from a fresh GET (bar gone,
//     controls re-enabled). Nothing auto-commits on blur — auto-commit is
//     what made every re-render fight the user's cursor.
//
// Settings the web itself does not consume (the TUI's background-refresh
// lane; its operation log, unless this standalone server writes it) are
// captioned (TUI). Still TUI-only: language. Identity & profiles, branch
// prefixes, the external-tools wizard and the repo settings location have
// their own overlays (identity.js, prefixes.js, exttools.js, repoloc.js).
import { registerHelp } from "./menus.js";
import { $, esc, getJSON, lsSet, postJSON, state } from "./core.js";
import { fetchHealth } from "./bigrepo.js";
import { closeLayer, pushLayer } from "./layers.js";
import { refreshAfterOp, startOp } from "./ops.js";
import { openExtToolsView } from "./exttools.js";
import { openRepoLocation } from "./repoloc.js";
import { applyGraphMode, loadCommits } from "./commits.js";
import { saveUI } from "./uistate.js";
import { commandCatalog, openCommandPicker } from "./palette.js";
import { renderTopBar } from "./topbar.js";
import { loadWorkspace, workspaceOpen } from "./workspace.js";
import { TOOLBAR_FIXED, TOOLBAR_MAX, resolveToolbar } from "./toolbarfit.js";

const REFRESH_SOURCES = ["status", "branches", "remotes", "worktrees", "tags", "reflog", "feed", "fetch", "remote_tags"];

// The watch-eligible [refresh] sources — the ones gitwatch can drive from
// .git changes instead of a timer (the server's liveWatchSources).
const WATCH_SOURCES = ["worktrees", "branches", "reflog", "remotes"];

async function openSettings() {
  let d;
  try {
    d = await getJSON("/api/settings");
  } catch (e) {
    return; // a failing read leaves nothing to render; the op line is not ours
  }
  state.settings = d;
  state.settingsQuery = "";
  renderSettings({ fresh: true }); // never inherit stale edits from a previous open
  pushLayer("settings", $("settings"), {
    onKey: (e) => {
      if (e.key === "Escape") {
        // The TUI's: the first esc clears an active filter, the next closes.
        if (state.settingsQuery) {
          setSettingsQuery("");
        } else closeLayer("settings");
        e.preventDefault();
        return true;
      }
      // Type to filter (the TUI's): a printable key while no field has the
      // focus goes into the filter — never one typed into a setting.
      const t = document.activeElement;
      const inField = t && (/^(INPUT|TEXTAREA|SELECT|BUTTON)$/.test(t.tagName) || t.isContentEditable);
      if (!inField && e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
        e.preventDefault();
        setSettingsQuery(settingsQueryText((state.settingsQuery || "") + e.key));
        $("settings-filter").focus();
        return true;
      }
      // Swallow WITHOUT preventDefault (the ctx-menu convention): the app's
      // hotkeys must not fire under the overlay, but default behavior must —
      // preventDefault here is what would make every input/textarea deaf.
      return true;
    },
  });
}

$("settings-box").addEventListener("input", (e) => {
  if (e.target.id !== "settings-filter") return;
  const text = settingsQueryText(e.target.value);
  if (text !== e.target.value) e.target.value = text;
  state.settingsQuery = text;
  applySettingsFilter();
});

// setOpt is the BUTTON path: post one patch, re-read, re-render. Pending
// text-field edits survive the rebuild (renderSettings reapplies them).
async function setOpt(patch) {
  const box = $("settings-box");
  try {
    await postJSON("/api/settings", patch);
  } catch (e) {
    const err = box.querySelector(".serr");
    if (err) err.textContent = "not saved: " + e.message;
    return;
  }
  try {
    state.settings = await getJSON("/api/settings");
  } catch {}
  renderSettings();
  renderedDiffNote(patch);
  sessionHistoryNote(patch);
  followsCursorNote(patch);
  applyToPage(patch);
}

// sessionHistoryNote is renderedDiffNote's twin for a switch whose stored key
// is the "off" one: a repository's own settings may keep it off.
function sessionHistoryNote(patch) {
  if (patch.session_history !== true || !state.settings || state.settings.session_history) return;
  const note = $("settings-box").querySelector(".serr");
  if (note) note.textContent = "agent session history saved on globally; this repo's settings turn it off";
}

// followsCursorNote: the same for pull and push in a workspace.
function followsCursorNote(patch) {
  const k = ["pull_follows_cursor", "push_follows_cursor"].find((x) => patch[x] === true);
  if (!k || !state.settings || state.settings[k]) return;
  const note = $("settings-box").querySelector(".serr");
  if (note) note.textContent = "saved globally; this repo's settings keep it on the repository on screen";
}

// renderedDiffNote says why the rendered-diffs row still reads "on" after it
// was switched off: the save writes the GLOBAL file, and a repository whose
// own settings turn the setting on keeps it on (a true in any layer wins).
// Called after the fresh GET and the re-render — state.settings is the value
// in effect.
function renderedDiffNote(patch) {
  if (patch.rendered_diff !== false || !state.settings || !state.settings.rendered_diff) return;
  const note = $("settings-box").querySelector(".serr");
  if (note) note.textContent = "rendered diffs saved off globally; this repo's settings turn them on";
}

// applyToPage makes the two keys the web itself consumes take effect on the
// page that just changed them — storing them was never the whole intent.
//   - show_graph: the commit list redraws in the new mode, and the browser's
//     own graph pref (uistate + the same-session cache, what the g key
//     writes) is brought in line, or the next boot would silently undo the
//     click: a saved layout outranks the repo default at boot.
//   - commit_sort: the server dropped its feed; re-read it from the top or
//     the old order stays on screen until something else reloads.
function applyToPage(patch) {
  if ("show_graph" in patch) {
    const mode = patch.show_graph === "off" ? "off" : "svg";
    applyGraphMode(mode);
    lsSet("gg.graph", mode);
    saveUI({ graph: mode });
  }
  if ("commit_sort" in patch) loadCommits(false, true).catch(() => {});
  if ("pull_follows_cursor" in patch || "push_follows_cursor" in patch) fetchHealth(); // the next p / P follows the value in effect
  if ("toolbar" in patch) {
    state.toolbar = state.settings.toolbar || [];
    renderTopBar();
  }
}

// ── top bar buttons ────────────────────────────────────────────────────────
//
// The commands topbar.js shows after refresh. Each click writes the whole list
// (the button path: it applies at once), and the list is always re-read from
// the server, so a refused write changes nothing here.

const TOOLBAR_NOTES = { unavailable: "not available here", unknown: "unknown command" };

function toolbarSection(d) {
  const list = resolveToolbar(d.toolbar, commandCatalog());
  const rows = list.map((r, i) => `
    <div class="srow"><span class="slbl">${esc(r.label)}</span>
      <button class="sact" data-act="tb-move" data-i="${i}" data-by="-1" title="move up"${i === 0 ? " disabled" : ""}>↑</button>
      <button class="sact" data-act="tb-move" data-i="${i}" data-by="1" title="move down"${i === list.length - 1 ? " disabled" : ""}>↓</button>
      <button class="sact" data-act="tb-remove" data-i="${i}" title="remove">✕</button>
      ${TOOLBAR_NOTES[r.status] ? `<span class="snote">${TOOLBAR_NOTES[r.status]}</span>` : ""}</div>`).join("");
  const full = list.length >= TOOLBAR_MAX;
  return `
    <h3>top bar buttons</h3>${rows}
    <div class="srow"><button class="sact" data-act="tb-add"${full ? " disabled" : ""}>add…</button><span class="snote">${full ? `all ${TOOLBAR_MAX} in use — remove one to add another · ` : `commands from the palette, up to ${TOOLBAR_MAX}, after refresh · `}global — applies to every repository</span></div>`;
}

function toolbarList() {
  return (state.settings && state.settings.toolbar) || [];
}

function toolbarAct(act, i, by) {
  const list = [...toolbarList()];
  if (act === "tb-add") {
    const rows = commandCatalog()
      .filter((r) => !list.includes(r.label) && !TOOLBAR_FIXED.includes(r.label))
      .map((r) => ({ label: r.label, detail: r.available ? r.detail : TOOLBAR_NOTES.unavailable }));
    openCommandPicker(rows, (label) => setOpt({ toolbar: [...toolbarList(), label] }));
    return;
  }
  if (act === "tb-remove") list.splice(i, 1);
  else list.splice(i + by, 0, list.splice(i, 1)[0]);
  setOpt({ toolbar: list });
}

// afterRelocation is the TUI's full reload after a Repo settings location
// move: the panel re-reads (the settings-file row names the active file), a
// changed graph mode applies, and the page reloads (an overwrite can change
// the active content; a move can dirty a tracked .gg.toml).
async function afterRelocation() {
  const before = state.settings;
  try {
    state.settings = await getJSON("/api/settings");
  } catch {}
  renderSettings();
  if (before && state.settings && before.show_graph !== state.settings.show_graph) {
    applyToPage({ show_graph: state.settings.show_graph ? "on" : "off" });
  }
  refreshAfterOp(true).catch(() => {});
}

// pendingEdits maps field key → raw typed value for every text field whose
// content differs from the server state. Drives the unsaved bar, and lets a
// toggle's re-render carry the user's typing across the rebuild.
function pendingEdits() {
  const box = $("settings-box");
  const d = state.settings;
  const out = {};
  if (!d || !box.firstChild) return out;
  for (const src of REFRESH_SOURCES) {
    const inp = box.querySelector(`input[data-rate="${src}"]`);
    if (inp && inp.value !== String(d.refresh[src] ?? 0)) out["rate:" + src] = inp.value;
  }
  const ret = document.getElementById("s-retention");
  if (ret && ret.value !== String(d.versions_max_age_days)) out.retention = ret.value;
  const fw = document.getElementById("s-file-width");
  if (fw && fw.value !== String(d.file_width)) out.fileWidth = fw.value;
  const hook = document.getElementById("s-hook");
  if (hook && hook.value.trim() !== (d.hook || "").trim()) out.hook = hook.value;
  return out;
}

// savePatch turns the pending edits into the wire patch: only parseable
// values are sent; an emptied field is NOT a value and simply reverts to
// the server state when the save re-renders.
function savePatch() {
  const d = state.settings;
  const edits = pendingEdits();
  const patch = {};
  const refresh = {};
  for (const [k, raw] of Object.entries(edits)) {
    if (k.startsWith("rate:")) {
      const v = parseInt(raw, 10);
      if (Number.isInteger(v) && v >= 0) refresh[k.slice(5)] = v;
    } else if (k === "retention") {
      const v = parseInt(raw, 10);
      if (Number.isInteger(v) && v !== d.versions_max_age_days) patch.versions_max_age_days = v;
    } else if (k === "fileWidth") {
      const v = parseInt(raw, 10);
      if (Number.isInteger(v) && v !== d.file_width) patch.file_width = v;
    } else if (k === "hook") {
      patch.hook = raw;
    }
  }
  if (Object.keys(refresh).length) patch.refresh = refresh;
  return patch;
}

function updateSaveBar() {
  const bar = $("settings-box").querySelector(".ssave");
  if (bar) bar.classList.toggle("hidden", Object.keys(pendingEdits()).length === 0);
}

// saveSettings: one batched POST for every edited field, with EVERY control
// locked for the flight. Success re-renders from a fresh GET — bar gone,
// controls new and enabled. Failure unlocks and names the refusal.
async function saveSettings() {
  const box = $("settings-box");
  const patch = savePatch();
  if (!Object.keys(patch).length) {
    renderSettings({ fresh: true }); // only unusable edits (emptied fields) — restore
    return;
  }
  const controls = [...box.querySelectorAll("input, textarea, button")];
  controls.forEach((el) => (el.disabled = true));
  try {
    await postJSON("/api/settings", patch);
  } catch (e) {
    controls.forEach((el) => (el.disabled = false));
    const err = box.querySelector(".serr");
    if (err) err.textContent = "not saved: " + e.message;
    return;
  }
  try {
    state.settings = await getJSON("/api/settings");
  } catch {}
  if ("file_width" in patch) fetchHealth(); // the open views take the width in effect (a repo's own wins)
  if ("rendered_diff" in patch) fetchHealth(); // the next file opened follows the value in effect
  const err = box.querySelector(".serr");
  if (err) err.textContent = "";
  // Fresh render: the edits were just saved, so the server state IS the truth.
  renderSettings({ fresh: true });
  // The field shows the width in effect: a repo's own [ui] file_width wins
  // over the global one just written — say so, or the save looks ignored.
  renderedDiffNote(patch);
  sessionHistoryNote(patch);
  if ("file_width" in patch && state.settings && state.settings.file_width !== patch.file_width) {
    const note = box.querySelector(".serr");
    if (note) note.textContent = `file width saved globally; this repo's settings set ${state.settings.file_width}`;
  }
}

// ── branch filters ────────────────────────────────────────────────────────
//
// The five slots the ▾ chip activates. This section owns its own save
// button, separate from the panel's batched one: a rule is a form, not a
// field, and half a rule is not a value the panel could sensibly carry in
// its unsaved bar.
//
// The clause inputs are prefilled from the slot's RAW fields (never the
// rendered summary), so opening and saving a slot round-trips what is in
// the file.

// BF_CLAUSES is the text-clause vocabulary, in form order. Every set clause
// must hold (AND) for a branch to match — the engine's rule, echoed in the
// section note.
const BF_CLAUSES = [
  ["name", "name", "shown on the chip"],
  ["older_than", "older than", "90d · 6m · 1y"],
  ["younger_than", "younger than", "7d · 2w"],
  ["prefix", "prefix", "feat/"],
  ["suffix", "suffix", "-wip"],
  ["contains", "contains", "release"],
  ["regex", "regex", "^(feat|fix)/"],
];

function bfSlot(slot) {
  return ((state.settings && state.settings.branch_filters) || []).find((s) => s.slot === slot);
}

// bfScopeOf is the form's default scope: the layer the repo already defines
// the slot at, and GLOBAL for a slot nothing defines yet — the TUI popup's
// rule, and the one that never drops a brand-new rule into a committed
// .gg.toml unasked. (Remove peels its own way: a "both" slot loses its repo
// block first.)
function bfScopeOf(s) {
  const inRepo = s && (s.scope === "repo" || s.scope === "both");
  return inRepo && state.settings && state.settings.repo_config_path ? "repo" : "global";
}

function bfRemoveLabel(s) {
  if (s.scope === "both") return "remove (repo)";
  if (s.scope === "global") return "remove (global)";
  return "remove";
}

function bfSlotValue(s) {
  if (s.usable) return esc(s.label) + " — " + esc(s.summary);
  if (s.error) return "invalid — " + esc(s.error);
  return s.scope ? esc(s.summary) : "—";
}

// sectionRepo names the repository a section writes to, with a workspace open.
function sectionRepo(d, section) {
  const repo = d.section_repos && d.section_repos[section];
  return repo ? ` <span class="snote">— ${esc(repo)}</span>` : "";
}

function bfSection(d) {
  const warn = (d.branch_filter_warnings || []).length
    ? `<div class="srow"><span class="swarn">${esc(d.branch_filter_warnings.join(" · "))}</span></div>`
    : "";
  const rows = (d.branch_filters || [])
    .map((s) => {
      const rm =
        s.scope || s.usable || s.error
          ? `<button class="sact" data-act="bf-remove" data-slot="${s.slot}">${esc(bfRemoveLabel(s))}</button>`
          : "";
      return (
        `<div class="srow sbf" data-slot="${s.slot}"><span class="slbl">slot ${s.slot}</span>` +
        `<span class="sval">${bfSlotValue(s)}</span>` +
        `<button class="sact" data-act="bf-edit" data-slot="${s.slot}">edit…</button>${rm}</div>`
      );
    })
    .join("");
  return `
    <h3>branch filters${sectionRepo(d, "branch filters")}</h3>
    <div class="srow"><span class="snote">five slots for the branches / remotes lists (alt+1…5 · alt+shift+1…5, or the ▾ chip). a repo block replaces the global block for the same slot</span></div>
    ${warn}${rows}
    <div id="bf-form" class="hidden"></div>`;
}

function bfField(s, key, label, hint) {
  return (
    `<label class="bffield"><span>${esc(label)}</span>` +
    `<input type="text" data-bf="${key}" spellcheck="false" value="${esc(s[key] || "")}" placeholder="${esc(hint)}"></label>`
  );
}

function bfOption(value, label, cur) {
  return `<option value="${value}"${value === cur ? " selected" : ""}>${esc(label)}</option>`;
}

// openBfForm draws the editor for one slot under the list. Cancel simply
// re-renders the panel: nothing is written until save.
function openBfForm(slot) {
  const s = bfSlot(slot);
  const box = document.getElementById("bf-form");
  if (!s || !box) return;
  const d = state.settings;
  const scope = bfScopeOf(s);
  box.classList.remove("hidden");
  box.innerHTML = `
    <div class="bfhead">slot ${s.slot}</div>
    ${BF_CLAUSES.map(([k, label, hint]) => bfField(s, k, label, hint)).join("")}
    <label class="bffield"><span>mode</span><select data-bf="mode">
      ${bfOption("hide", "hide matches", s.mode === "show" ? "show" : "hide")}${bfOption("show", "show only matches", s.mode === "show" ? "show" : "hide")}
    </select></label>
    <label class="bffield"><span>scope</span><select data-bf="scope">
      ${bfOption("repo", "this repo (" + (d.repo_config_path || "no repo file") + ")", scope)}${bfOption("global", "global (" + (d.global_config_path || "") + ")", scope)}
    </select></label>
    <div class="srow"><span class="snote">every clause you set must hold (AND); leave a clause empty to drop it</span></div>
    <div class="bfbtns"><button class="sact" data-act="bf-save" data-slot="${s.slot}">save rule</button><button class="sact" data-act="bf-cancel">cancel</button></div>
    <div class="bferr"></div>`;
  const first = box.querySelector("input[data-bf]");
  if (first) first.focus();
}

// bfRefresh re-reads the settings payload and redraws, then reloads BOTH
// sidebar lists: an active slot whose rule just changed must re-evaluate,
// and a list may be filtered by a slot other than the one just edited.
async function bfRefresh() {
  try {
    state.settings = await getJSON("/api/settings");
  } catch {}
  // NOT a fresh render: the panel's own text fields (the intervals, retention,
  // the hook textarea) may hold unsaved typing, and saving a filter rule is no
  // reason to throw it away without a word. pendingEdits sees DOM != server and
  // restores them; the form still closes, because the section re-emits an empty
  // #bf-form.
  renderSettings();
  if (window.__ggRefetchList) {
    await window.__ggRefetchList("branches").catch(() => {});
    await window.__ggRefetchList("remotes").catch(() => {});
  }
  if (workspaceOpen()) await loadWorkspace(true); // a global rule is every member's
}

async function saveBfForm(slot) {
  const box = document.getElementById("bf-form");
  if (!box) return;
  const edit = { slot, scope: box.querySelector('[data-bf="scope"]').value, mode: box.querySelector('[data-bf="mode"]').value };
  for (const [k] of BF_CLAUSES) edit[k] = box.querySelector(`[data-bf="${k}"]`).value.trim();
  const err = box.querySelector(".bferr");
  const controls = [...box.querySelectorAll("input, select, button")];
  controls.forEach((el) => (el.disabled = true));
  try {
    await postJSON("/api/settings", { branch_filters: [edit] });
  } catch (e) {
    controls.forEach((el) => (el.disabled = false));
    if (err) err.textContent = "not saved: " + e.message;
    return;
  }
  await bfRefresh();
}

// removeBfSlot peels ONE layer, the TUI's d: the repo block when the repo
// defines it (including a "both" slot, whose global rule then takes over),
// the global block otherwise. A repo's settings page never deletes a global
// rule as a side effect.
async function removeBfSlot(slot) {
  const s = bfSlot(slot);
  if (!s) return;
  const scope = s.scope === "global" ? "global" : "repo";
  try {
    await postJSON("/api/settings", { branch_filters: [{ slot, scope, remove: true }] });
  } catch (e) {
    const err = $("settings-box").querySelector(".serr");
    if (err) err.textContent = "not removed: " + e.message;
    return;
  }
  await bfRefresh();
}

const onOff = (b) => (b ? "on" : "off");
const toggleBtn = (key, val) => `<button class="stgl${val ? " on" : ""}" data-k="${key}">${onOff(val)}</button>`;

function commitGraphRow(d) {
  if (!d.commit_graph_known) return `<span class="sval">checking…</span>`;
  if (d.commit_graph_present && d.commit_graph_auto) return `<span class="sval">present, auto-refresh on</span>`;
  const label = d.commit_graph_present ? "keep it fresh (fetch.writeCommitGraph)" : "write + keep fresh";
  const stateTxt = d.commit_graph_present ? "present, auto-refresh off" : "missing";
  return `<span class="sval">${stateTxt}</span> <button class="sact" data-act="commit-graph">${esc(label)}</button>`;
}

function renderSettings(opts = {}) {
  const d = state.settings;
  if (!d) return;
  // A toggle's re-render must not destroy typing in progress: carry the
  // pending text-field edits and the focused control across the rebuild.
  // fresh renders (open, after a save, after an emptied-fields restore)
  // drop them — the server state is the truth there.
  const pending = opts.fresh ? {} : pendingEdits();
  const active = document.activeElement;
  let restore = null;
  if (active && $("settings-box").contains(active)) {
    restore = active.dataset && active.dataset.rate ? { rate: active.dataset.rate } : { id: active.id };
  }
  // One label+input per line (a vertical list, not a flow) — nine wrapped
  // pairs read as noise; a column scans.
  //
  // type=text + a keystroke sanitizer, NOT type=number: a number input
  // whose content goes invalid ("12e", letters on some platforms) reports
  // value="" — and Number("") is 0, so a save would silently write 0 over
  // the real value. Text inputs always report what is shown.
  // Watch-eligible rows carry a file-watch toggle: on, the source refreshes
  // on .git change and its interval is ignored (the TUI's [w] column).
  const rates = REFRESH_SOURCES.map((src) => {
    const watch = WATCH_SOURCES.includes(src)
      ? `<span class="swatch">file watch ${toggleBtn("watch:" + src, !!(d.refresh_watch || {})[src])}</span>`
      : "";
    return `<div class="sraterow"><label class="srate"><span>${esc(src.replace("_", " "))}</span><input type="text" inputmode="numeric" data-rate="${src}" value="${d.refresh[src] ?? 0}"></label>${watch}</div>`;
  }).join("");
  const watchNote = d.watch_supported
    ? "file watch: refresh on .git change instead of the interval"
    : "file watch unsupported on this filesystem (9p) — the interval is used";
  $("settings-box").innerHTML = `
    <h2>settings</h2>
    <input id="settings-filter" type="text" placeholder="type to filter" autocomplete="off" spellcheck="false" value="${esc(state.settingsQuery || "")}">
    <div id="settings-nomatch" class="srow sfhide"><span class="snote">(no match)</span></div>
    <h3>display${sectionRepo(d, "commits")}</h3>
    <div class="srow"><span class="slbl">show graph</span>${toggleBtn("show_graph", d.show_graph)}<span class="snote">lane graph vs flat list (per repo)</span></div>
    <div class="srow"><span class="slbl">commit sort</span><button class="sact" data-act="commit-sort">${esc(d.commit_sort)}</button><span class="snote">date-order: perfect lanes · plain: fastest (per repo)</span></div>
    <div class="srow"><span class="slbl">file width</span><input type="text" inputmode="numeric" id="s-file-width" value="${d.file_width}"><span class="snote">characters of text in View file, the F preview and blame; -1 = unlimited, min 20 (global)</span></div>
    <div class="srow"><span class="slbl">rendered diffs</span>${toggleBtn("rendered_diff", d.rendered_diff)}<span class="snote">a markdown or HTML file you open (enter, a click) shows its diff rendered at once — M shows the source; also the TUI's (global)</span></div>
    <h3>branches &amp; worktrees${sectionRepo(d, "repo")}</h3>
    <div class="srow shook"><span class="slbl">worktree post-create hook</span><textarea id="s-hook" rows="3" spellcheck="false">${esc(d.hook || "")}</textarea></div>
    <div class="srow"><span class="snote">runs after create-worktree; shown for approval before it ever executes</span></div>
    <div class="srow"><span class="slbl">pull (p) follows the cursor</span>${toggleBtn("pull_follows_cursor", d.pull_follows_cursor)}<span class="snote">on: with the cursor on another repository's row, p goes there first and pulls that repository; off: it pulls the one on screen; also the TUI's (global)</span></div>
    <div class="srow"><span class="slbl">push (P) follows the cursor</span>${toggleBtn("push_follows_cursor", d.push_follows_cursor)}<span class="snote">the same for P (global)</span></div>
    ${bfSection(d)}
    <h3>refresh${sectionRepo(d, "refresh")}</h3>
    <div class="srow"><span class="slbl">auto-refresh</span>${toggleBtn("auto_refresh", d.auto_refresh)}<span class="snote">background refresh master switch (global)</span></div>
    <div class="srow srates"><span class="slbl">intervals (s)</span><span class="sratewrap">${rates}</span></div>
    <div class="srow"><span class="snote">0 = off · min 10 · per repo · applies to the TUI and to this page · ${watchNote}</span></div>
    <div class="srow"><span class="slbl">fetch on start</span>${toggleBtn("fetch_on_start", d.fetch_on_start)}<span class="snote">fetch all remotes once when a repository is opened, in the background (global)</span></div>
    <div class="srow"><span class="slbl">auto remote-tag refresh <span class="stui">(TUI)</span></span>${toggleBtn("remote_tags_auto", d.remote_tags_auto)}<span class="snote">▲ markers after each fetch (global)</span></div>
    <h3>agents, tools &amp; web</h3>
    <div class="srow"><span class="slbl">external tools</span><button class="sact" data-act="exttools">open…</button><span class="snote">catalog commands for the tools detected here (global)</span></div>
    <div class="srow"><span class="slbl">agent session history</span>${toggleBtn("session_history", d.session_history)}<span class="snote">record the agent sessions you start, for alt+r; off: new ones are not recorded, listed ones stay; also the TUI's (global)</span></div>
    ${toolbarSection(d)}
    <h3>repository${sectionRepo(d, "repo")}</h3>
    <div class="srow"><span class="slbl">settings file</span><span class="sval">${esc(d.repo_config_path)}</span><span class="snote">${d.repo_config_private ? "machine-local (private)" : "committed .gg.toml"}</span></div>
    <div class="srow"><span class="slbl">repo settings location</span><button class="sact" data-act="repoloc">move…</button><span class="snote">copy or move it between .gg.toml and the private file</span></div>
    <div class="srow"><span class="slbl">commit-graph file</span>${commitGraphRow(d)}<span class="snote">speeds up history walks on big repos</span></div>
    <h3>history &amp; logs${sectionRepo(d, "history")}</h3>
    <div class="srow"><span class="slbl">operations history</span>${toggleBtn("versions_enabled", d.versions_enabled)}<span class="snote">pre-operation branch snapshots (per repo)</span></div>
    <div class="srow"><span class="slbl">history retention</span><input type="text" inputmode="numeric" id="s-retention" value="${d.versions_max_age_days}"><span class="snote">days; -1 = keep forever</span></div>
    <div class="srow"><span class="slbl">operation log${d.op_log_here ? "" : ` <span class="stui">(TUI)</span>`}</span>${toggleBtn("op_log", d.op_log)}<span class="snote">${esc(d.op_log_path || "")}</span></div>
    <div class="ssave hidden"><span class="swarn">unsaved changes — nothing is applied until you save</span><button data-act="save">save</button></div>
    <div class="serr"></div>
    <div class="sfoot">toggles apply on click · edited fields need <b>save</b> · identity &amp; profiles, branch prefixes, external tools: also in the ☰ git group · language: in the TUI settings (,) · esc closes</div>`;
  for (const [k, raw] of Object.entries(pending)) {
    const el = k.startsWith("rate:")
      ? $("settings-box").querySelector(`input[data-rate="${k.slice(5)}"]`)
      : document.getElementById(k === "retention" ? "s-retention" : k === "fileWidth" ? "s-file-width" : "s-hook");
    if (el) el.value = raw;
  }
  updateSaveBar();
  if (restore) {
    const el = restore.rate
      ? $("settings-box").querySelector(`input[data-rate="${restore.rate}"]`)
      : restore.id && document.getElementById(restore.id);
    if (el && el.focus) {
      el.focus();
      if (el.select && el.id !== "settings-filter") el.select();
    }
  }
  applySettingsFilter();
}

// settingsQueryText drops a leading "/": the key that opens a filter
// elsewhere, never text to look for.
function settingsQueryText(raw) {
  return raw.replace(/^\//, "");
}

// settingsRowMatch is the TUI Settings menu's type-to-filter (a
// case-insensitive substring of the row); on this page a row also stays when
// its heading matches.
function settingsRowMatch(q, heading, text) {
  const needle = String(q || "").toLowerCase();
  if (!needle) return true;
  return heading.toLowerCase().includes(needle) || text.toLowerCase().includes(needle);
}

// applySettingsFilter hides the rows the filter drops, a heading with no row
// left, and says (no match) when nothing is.
function applySettingsFilter() {
  const box = $("settings-box");
  const q = state.settingsQuery || "";
  let heading = null;
  let headingShown = false;
  let any = false;
  const settle = () => {
    if (heading) heading.classList.toggle("sfhide", !headingShown);
  };
  for (const el of box.children) {
    if (el.tagName === "H3") {
      settle();
      heading = el;
      headingShown = false;
      continue;
    }
    if (!el.classList.contains("srow") || el.id === "settings-nomatch") continue;
    const keep = settingsRowMatch(q, heading ? heading.textContent : "", el.textContent);
    el.classList.toggle("sfhide", !keep);
    if (keep) {
      headingShown = true;
      any = true;
    }
  }
  settle();
  $("settings-nomatch").classList.toggle("sfhide", !q || any);
}

function setSettingsQuery(q) {
  state.settingsQuery = q;
  $("settings-filter").value = q;
  applySettingsFilter();
}

$("settings-box").addEventListener("click", (e) => {
  const t = e.target.closest("button");
  if (!t || t.disabled) return;
  if (t.dataset.k && t.dataset.k.startsWith("watch:")) {
    const src = t.dataset.k.slice(6);
    const cur = !!(state.settings.refresh_watch || {})[src];
    setOpt({ refresh_watch: { [src]: !cur } });
    return;
  }
  if (t.dataset.k) {
    const cur = !!state.settings[t.dataset.k];
    // show_graph is an enum on the wire ("on"/"off"), a bool in the GET.
    setOpt(t.dataset.k === "show_graph" ? { show_graph: cur ? "off" : "on" } : { [t.dataset.k]: !cur });
    return;
  }
  switch (t.dataset.act) {
    case "tb-add":
    case "tb-remove":
    case "tb-move":
      toolbarAct(t.dataset.act, Number(t.dataset.i), Number(t.dataset.by));
      break;
    case "commit-sort":
      setOpt({ commit_sort: state.settings.commit_sort === "plain" ? "date-order" : "plain" });
      break;
    case "save":
      saveSettings();
      break;
    case "bf-edit":
      openBfForm(Number(t.dataset.slot));
      break;
    case "bf-save":
      saveBfForm(Number(t.dataset.slot));
      break;
    case "bf-cancel":
      renderSettings(); // nothing was written; drop the form, keep panel edits
      break;
    case "bf-remove":
      removeBfSlot(Number(t.dataset.slot));
      break;
    case "exttools":
      openExtToolsView(); // over this panel; esc comes back here
      break;
    case "repoloc":
      openRepoLocation(afterRelocation);
      break;
    case "commit-graph":
      // The op writes the graph then sets fetch.writeCommitGraph — the same
      // chain the big-repo banner runs. Close first: the op line narrates.
      closeLayer("settings");
      startOp({ op: "commit-graph" }, "writing commit-graph");
      break;
  }
});

// Keystroke-level sanitizing: digits only for the rates, digits plus one
// leading minus for retention. A letter never lands, so there is no invalid
// state to validate later — paste included ("input" fires for both). Every
// edit re-evaluates the unsaved bar.
$("settings-box").addEventListener("input", (e) => {
  const inp = e.target;
  if (inp instanceof HTMLInputElement) {
    if (inp.dataset.rate) {
      const clean = inp.value.replace(/\D/g, "");
      if (clean !== inp.value) inp.value = clean;
    } else if (inp.id === "s-retention" || inp.id === "s-file-width") {
      const clean = inp.value.replace(/[^0-9-]/g, "").replace(/(?!^)-/g, "");
      if (clean !== inp.value) inp.value = clean;
    }
  }
  updateSaveBar();
});

// Backdrop click closes (the picker-overlay convention — settings is a
// control panel, not a report; every value is re-readable, and the bar has
// warned about anything unsaved).
$("settings").addEventListener("click", (e) => {
  if (e.target === $("settings")) closeLayer("settings");
});

registerHelp({
  key: "settings filter",
  html: "type in Settings to filter its rows (a heading's name keeps its whole section); the first esc clears the filter, the next closes",
});

export { openSettings, renderSettings, saveSettings, setOpt };
