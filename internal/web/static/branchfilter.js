// branchfilter.js — part of gg's web client. The five branch-filter slots
// (alt+1…5 in the TUI) on the branches and remotes lists: a chip in each
// section header shows the active slot and opens a menu of the five; the
// keys alt+1…5 (branches) and alt+shift+1…5 (remotes) toggle a slot the TUI
// way — the active slot's key clears it. Evaluation is SERVER-SIDE (one
// matcher, Go RE2): this module only remembers the header the server sent
// and asks it to change the slot. Matching on e.code, not e.key: with alt
// held, e.key is a dead or accented character on several layouts.
//
// Imports stay down to core/layers/ops: sidebar.js imports THIS module, and
// ops.js already imports sidebar.js, so an edge back to sidebar.js would be
// a cycle whose evaluation order nothing guarantees. The list refetch goes
// through window.__ggRefetchList instead — the same hand-off the previews
// header uses (window.__ggAddPreview).
import { esc, getJSON, state } from "./core.js";
import { showCtxMenu } from "./layers.js";
import { opLine } from "./ops.js";
import { sideQuery } from "./sidesearch.js";
import { liveMemberPath, loadMember, memberRows, memberTag, samePath, workspaceOpen, wsMembers } from "./workspace.js";

const LISTS = new Set(["branches", "remotes"]);

state.branchFilter = state.branchFilter || { branches: null, remotes: null };

// applyFilterHeader remembers the filter block a list fetch returned.
function applyFilterHeader(list, filter) {
  if (!LISTS.has(list)) return;
  state.branchFilter[list] = filter || null;
}


// filterChipHTML is the control itself, drawn at the right of the section
// header next to the sort chip. Its label is the TUI's panel-header
// decoration ("▾2 stale · 12 hidden"), so the two surfaces read the same. In a
// workspace the branches list is grouped and each repository has its own
// filter: the section header shows none and each group's heading carries that
// member's (memberChipHTML).
function filterChipHTML(list) {
  if (!LISTS.has(list) || (list === "branches" && workspaceOpen())) return "";
  return chipHTML(list, state.branchFilter[list], "");
}

function memberChipHTML(member) {
  return chipHTML("branches", activeFilter("branches", member), member);
}

// activeFilter is the filter block of list in member ("" = the repository on
// screen).
function activeFilter(list, member) {
  if (!member || samePath(member, liveMemberPath())) return state.branchFilter[list];
  return (memberRows(member) || {}).filter || null;
}

function chipHTML(list, f, member) {
  // While the section's search box has text the search shows the rows the
  // filter hides (sidesearch.js), so nothing is counted as hidden.
  const hidden = f && !sideQuery(list) ? f.hidden : 0;
  const label = f ? `▾${f.slot} ${f.name}${hidden ? " · " + hidden + " hidden" : ""}` : "▾";
  // The title carries the hidden count too: a narrow sidebar ellipsizes the
  // chip, and that suffix is the first thing to go.
  const title = f
    ? `branch filter ${f.slot} (${f.mode === "show" ? "show only" : "hide"} ${f.name})` +
      `${hidden ? ` — ${hidden} row${hidden === 1 ? "" : "s"} hidden` : ""}` +
      `${sideQuery(list) ? " — the search shows hidden rows too" : ""} — click to change`
    : "branch filter: none — click to pick one (alt+1…5)";
  return `<span class="filterchip${f ? " on" : ""}" data-filter="${esc(list)}"${member ? ` data-member="${esc(member)}"` : ""} title="${esc(title)}">${esc(label)}</span>`;
}


// setBranchFilterSlot asks the server to activate slot (0 = none) for list,
// then refetches that list so the rows and the chip agree with the server.
// member: the workspace repository it is for ("" = the one on screen).
async function setBranchFilterSlot(list, slot, member = "") {
  const here = !member || samePath(member, liveMemberPath());
  let f = null;
  try {
    const resp = await fetch("/api/branch-filter", {
      method: "PUT",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(member ? { list, slot, member } : { list, slot }),
    });
    if (!resp.ok) {
      let msg = String(resp.status);
      try {
        msg = (await resp.json()).error || msg;
      } catch {}
      opLine("branch filter: " + msg, true);
      return false;
    }
    f = (await resp.json()).filter;
  } catch (e) {
    opLine("branch filter: " + e.message, true);
    return false;
  }
  if (!here) await loadMember(member);
  else if (window.__ggRefetchList) await window.__ggRefetchList(list);
  const tag = list === "branches" ? memberTag(wsMembers().find((m) => samePath(m.path, member || liveMemberPath()))) : "";
  opLine(tag + (f ? `${list} filter ${f.slot}: ${f.name}` : `${list} filter off`));
  return true;
}


// toggleSlot is the radio rule shared with the TUI: the active slot's own
// key clears it, any other one switches to it.
function toggleSlot(list, slot) {
  const cur = state.branchFilter[list];
  return setBranchFilterSlot(list, cur && cur.slot === slot ? 0 : slot);
}


// openFilterMenu lists none + the five slots at the pointer. The slots are
// fetched EVERY time (and awaited before the menu opens) on purpose: they
// come from .gg.toml, which the settings view and a text editor both edit
// under a running server — and the await is also what keeps the opening
// click from closing the menu again, since layers.js hides the context menu
// on any document click that is not inside it.
async function openFilterMenu(list, x, y, member = "") {
  if (!LISTS.has(list)) return;
  let slots = [];
  try {
    slots = (await getJSON("/api/branch-filters" + (member ? "?member=" + encodeURIComponent(member) : ""))).slots || [];
  } catch (e) {
    opLine("branch filters: " + e.message, true);
    return;
  }
  state.branchFilterSlots = slots;
  const cur = activeFilter(list, member);
  // The marker column is padded with NO-BREAK spaces: #ctx-menu button has no
  // white-space rule, so ordinary leading spaces collapse and the ✓ rows would
  // sit two columns right of the rest.
  const tick = (on) => (on ? "✓ " : "  ");
  const rows = [
    { label: tick(!cur) + "none", act: () => setBranchFilterSlot(list, 0, member) },
    // An unusable slot (invalid regex, or nothing set) is shown rather than
    // dropped — five numbered slots always exist, and a gap would read as a
    // bug rather than as "nothing is defined there". It renders as a
    // non-clickable header row: the server refuses it with 409 anyway.
    ...slots.map((s) =>
      s.usable
        ? {
            label: `${tick(!!cur && cur.slot === s.slot)}${s.slot}  ${s.label} — ${s.summary}`,
            act: () => setBranchFilterSlot(list, s.slot, member),
          }
        : { header: `${s.slot} (${s.summary})` }
    ),
  ];
  showCtxMenu(rows, x, y);
}


// branchFilterKey routes alt+DigitN / alt+shift+DigitN and returns true when
// it consumed the key. keys.js calls it only OUTSIDE a form field: a digit
// typed into the commit box must stay a digit.
function branchFilterKey(e) {
  if (!e.altKey || e.ctrlKey || e.metaKey) return false;
  const m = /^Digit([1-5])$/.exec(e.code || "");
  if (!m) return false;
  e.preventDefault();
  toggleSlot(e.shiftKey ? "remotes" : "branches", Number(m[1]));
  return true;
}


export { applyFilterHeader, branchFilterKey, filterChipHTML, memberChipHTML, openFilterMenu, setBranchFilterSlot };
