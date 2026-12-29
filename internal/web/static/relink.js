// relink.js — a repository whose folder was renamed, moved or deleted (spec
// 2026-12-29-repo-relink): the TUI's reconnect window (relink_popup.go) and
// the menu on a missing member's heading. Opened from there and from the
// notification centre; nothing changes before the question is answered.
import { $, esc, postJSON } from "./core.js";
import { closeLayer, mountOverlay, pushLayer, showCtxMenu, topLayer } from "./layers.js";
import { registerHelp } from "./menus.js";
import { opBusy, opLine } from "./ops.js";
import { loadWorkspace } from "./workspace.js";

// w: { old, state: searching|picking|asking|notfound|input|running|failed,
// sel, found, target, saved, truncated, note, err, back }
let w = null;

function relinkBase(p) {
  return String(p).split(/[\\/]/).filter(Boolean).pop() || p;
}

// relinkOptions is what a state offers; the first is the default: Reconnect
// only where gg is sure it is the same repository.
function relinkOptions(w) {
  const yes = { label: "Reconnect", act: "run" };
  const no = { label: "Cancel", act: "back" };
  if (w.state === "asking") return w.target.certain && !w.target.parent_gone ? [yes, no] : [no, yes];
  if (w.state === "notfound") return [{ label: "Choose its folder…", act: "choose" }, no];
  if (w.state === "failed") return [{ label: "Close", act: "back" }];
  if (w.state === "picking") return w.found.map((c) => ({ label: c.path, act: "pick" }));
  return [];
}

function relinkText(w) {
  const name = relinkBase(w.old);
  switch (w.state) {
    case "searching":
      return ["Looking for " + name + "…"];
    case "picking":
      return ["Several repositories carry the ID of " + name + ": one is it, the others are copies. Which one is it?"];
    case "notfound": {
      const out = [name + " was not found.", "gg looked in the folders beside " + w.old + " and in the repositories it knows."];
      if (w.truncated) out.push("There are too many folders there: not all were looked into.");
      return out;
    }
    case "input":
      return w.note ? [w.note] : [];
    case "running":
      return ["Reconnecting " + name + "…"];
    case "failed":
      return [w.err];
  }
  const out = ["was  " + w.old, "now  " + w.target.path];
  out.push(w.saved ? "Saved for it: " + w.saved : "Nothing is saved for it but its place in the lists.");
  if (!w.target.certain) out.push("gg cannot confirm that this is the same repository.");
  if (w.target.parent_gone) out.push("The folder that held the old path is gone too: its drive may only be unmounted, and this one a copy.");
  return out;
}

function relinkTitle(w) {
  const name = relinkBase(w.old);
  if (w.state === "asking") return "Reconnect " + name + "?";
  if (w.state === "input") return "Where is " + name + " now?";
  return name;
}

const HINTS = {
  searching: "esc stops",
  running: "this cannot be interrupted; it takes a moment",
  input: "enter checks the folder · esc goes back",
};

const win = mountOverlay("relink");
win.innerHTML = `<div id="relink-box"></div>`;

function render() {
  const lines = relinkText(w).map((l) => `<div class="rk-line">${esc(l)}</div>`).join("");
  const field = w.state === "input" ? `<input id="relink-input" autocomplete="off" spellcheck="false" placeholder="full path of the folder" value="${esc(w.value || "")}">` : "";
  const err = w.state === "input" && w.err ? `<div class="rk-line rk-err">${esc(w.err)}</div>` : "";
  const opts = relinkOptions(w).map((o, i) => `<li class="${i === w.sel ? "sel" : ""}" data-i="${i}">${esc(o.label)}</li>`).join("");
  $("relink-box").innerHTML = `<h2>${esc(relinkTitle(w))}</h2>${lines}${field}${err}${opts ? `<ul>${opts}</ul>` : ""}<div class="ws-hint">${esc(HINTS[w.state] || "↑ ↓ select · enter chooses · esc goes back")}</div>`;
  if (field) $("relink-input").focus();
}

function show(next) {
  w = { sel: 0, ...next };
  if (!topLayer() || topLayer().id !== "relink") pushLayer("relink", win, { onKey });
  render();
}

function close() {
  w = null;
  closeLayer("relink");
}

// openRelink: how = find (search), choose (type the folder), here (the
// repository on the page is it).
function openRelink(how, old) {
  if (opBusy()) return opLine("an operation is running", true);
  if (how === "choose") return show({ old, state: "input" });
  const mine = { old, state: "searching" };
  show(mine);
  return how === "here" ? check(old, "", null) : find(old);
}

async function find(old) {
  const at = w;
  let r;
  try {
    r = await postJSON("/api/relink/find", { old });
  } catch (e) {
    if (w === at) show({ old, state: "failed", err: e.message || String(e) });
    return;
  }
  if (w !== at) return; // stopped
  const found = r.candidates || [];
  if (r.no_id) show({ old, state: "input", note: "gg never gave " + relinkBase(old) + " an ID, so there is nothing to search for." });
  else if (!found.length) show({ old, state: "notfound", truncated: r.truncated });
  else if (found.length === 1) show({ old, state: "asking", target: found[0], saved: r.saved });
  else show({ old, state: "picking", found, saved: r.saved });
}

// check looks at one folder and asks about it; a refused one returns to the
// field it was typed in.
async function check(old, path, field) {
  const at = w;
  try {
    const r = await postJSON("/api/relink/check", { old, path });
    if (w === at) show({ old, state: "asking", target: r, saved: r.saved, back: field });
  } catch (e) {
    if (w !== at) return;
    const err = e.message || String(e);
    show(field ? { ...field, value: path, err } : { old, state: "failed", err });
  }
}

async function run() {
  const at = { ...w, state: "running" };
  show(at);
  try {
    const r = await postJSON("/api/relink/run", { old: at.old, new: at.target.path });
    close();
    opLine(r.status);
    loadWorkspace();
    document.dispatchEvent(new CustomEvent("gg:notices"));
  } catch (e) {
    show({ old: at.old, state: "failed", err: e.message || String(e) });
  }
}

function back() {
  if (w.state === "running") return;
  if (w.state === "asking" && w.found) return show({ ...w, state: "picking" });
  if (w.back) return show({ ...w.back, err: "" });
  close();
}

function choose(i) {
  const o = relinkOptions(w)[i];
  if (!o) return;
  if (o.act === "back") return back();
  if (o.act === "choose") return show({ old: w.old, state: "input", back: w });
  if (o.act === "pick") return show({ ...w, state: "asking", sel: 0, target: w.found[i] });
  if (opBusy()) return opLine("an operation is running", true);
  run();
}

function onKey(e) {
  if (!w) return false;
  if (w.state === "input" && e.key !== "Enter" && e.key !== "Escape") return true; // the field's
  e.preventDefault();
  if (e.key === "Escape") back();
  else if (w.state === "input") {
    const path = $("relink-input").value.trim();
    if (!path) return true;
    const field = w;
    show({ old: field.old, state: "searching" });
    check(field.old, path, field);
  } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
    const n = relinkOptions(w).length;
    w.sel = Math.max(0, Math.min(n - 1, w.sel + (e.key === "ArrowUp" ? -1 : 1)));
    render();
  } else if (e.key === "Enter") choose(w.sel);
  return true;
}

win.addEventListener("click", (e) => {
  if (!w) return;
  if (e.target === win) return w.state === "input" || w.state === "running" ? undefined : close();
  const li = e.target.closest("li[data-i]");
  if (li) choose(Number(li.dataset.i));
});

// missingMemberMenu is the menu on a missing member's heading.
function missingMemberMenu(path, workspace, x, y) {
  showCtxMenu(
    [
      { label: "find the renamed repository", act: () => openRelink("find", path) },
      { label: "choose its folder…", act: () => openRelink("choose", path) },
      { sep: true },
      { label: "remove from this workspace", act: async () => (await import("./workspacewin.js")).removeMember(workspace, path) },
    ],
    x,
    y
  );
}

registerHelp({
  key: "right-click a [name] (missing) heading",
  html:
    "a repository whose folder was renamed, moved or deleted: <b>find the renamed repository</b> (gg knows it by an ID " +
    "in its .git folder), <b>choose its folder…</b> by hand, or <b>remove from this workspace</b>. Reconnecting moves its " +
    "notes, bookmarks, shelves and private config to the new path; the bell (<b>!</b>) offers the same",
});

export { missingMemberMenu, openRelink };
