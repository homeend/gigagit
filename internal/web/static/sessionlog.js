// sessionlog.js — the agent sessions window (the TUI's alt+r): every agent
// session ever started in gg, by day or by repository, searched as you type,
// resumed with enter. The server groups and searches (sessionlog_http.go).
import { $, elidePath, esc, getJSON, postJSON, ssGet, ssSet, state } from "./core.js";
import { closeLayer, mountOverlay, popFoot, pushFoot, pushLayer, topLayer } from "./layers.js";
import { registerHelp } from "./menus.js";
import { openConsole } from "./console.js";
import { measure } from "./sessions.js";
import { doReroot, opBusy, opLine, showLocalConfirm } from "./ops.js";
import { toast } from "./toast.js";
import { pathKey } from "./walk.js";
import { allWorktreePaths } from "./workspace.js";

// --- session log model (pure; guarded against Go) ---
// moveSel steps n sessions from line i, over the headings; it stays when
// there is none further.
function moveSel(lines, i, n) {
  const step = n < 0 ? -1 : 1;
  let at = i;
  for (let j = i + step, left = Math.abs(n); j >= 0 && j < lines.length && left > 0; j += step) {
    if (lines[j].row) {
      at = j;
      left--;
    }
  }
  return at;
}

// landSel: the cursor stays on its session; one that left the list, or a
// new search (keep=false), goes to the best match.
function landSel(lines, best, key, keep) {
  const i = keep && key ? lines.findIndex((l) => l.row && l.row.key === key) : -1;
  return i >= 0 ? i : best;
}

function logTitle(view, scoped, workspace) {
  return "Agent sessions ─ " + (view === "repo" ? "by repository" : "by day") + " · " + (!scoped ? "all repositories" : workspace ? "this workspace" : "this repository");
}

// resumeStep is what a refused resume asks for next.
function resumeStep(data, req) {
  if (data.needs_approval) return { ask: "approve" };
  if (data.reason === "worktree_gone" && !req.main_checkout) return { ask: "main" };
  if (data.reason === "switch" && !req.switched) return { go: data.worktree };
  return { say: data.error || "could not resume the session" };
}
// --- end session log model ---

const PAGE = 12; // the TUI's popup page
const RELOAD = 2000;
let win = null; // { q, view, scoped, lines, sel, key, total, loaded, note, seq, busy }

const root = mountOverlay("sesslog");
root.innerHTML =
  `<div id="sesslog-box"><div id="sesslog-title"></div>` +
  `<input id="sesslog-q" placeholder="search every session" autocomplete="off" spellcheck="false">` +
  `<div id="sesslog-list"></div><div id="sesslog-note"></div><div id="sesslog-btns"></div></div>`;

root.addEventListener("click", (e) => {
  if (!win) return;
  if (e.target === root) return close();
  const li = e.target.closest("[data-i]");
  if (li) {
    // A click repaints the rows, so no element ever gets a dblclick: the
    // second click on the same session is one.
    const again = e.detail === 2 && win.key;
    select(Number(li.dataset.i));
    if (again && again === win.key) act("resume");
  }
  const b = e.target.closest("button[data-act]");
  if (b) act(b.dataset.act);
  refocus();
});
$("sesslog-q").addEventListener("input", () => {
  if (!win) return;
  win.q = $("sesslog-q").value;
  load(false);
});

function openSessionLog() {
  if (win) return;
  win = { q: "", view: "", scoped: false, lines: [], sel: -1, key: "", total: 0, loaded: false, note: "", seq: 0, busy: false };
  $("sesslog-q").value = "";
  pushLayer("sesslog", root, { onKey, onClose: closed });
  pushFoot("sesslog", "<span>enter open/resume · ctrl+y other mode · tab day/repository · ctrl+s scope · ctrl+x remove · esc close</span>");
  render();
  $("sesslog-q").focus();
  load(false);
  win.timer = setInterval(() => load(true), RELOAD);
}

function close() {
  closeLayer("sesslog");
}

function closed() {
  if (!win) return;
  clearInterval(win.timer);
  win = null;
  $("sesslog-q").blur(); // the keys go back to what is under the window
  popFoot("sesslog");
}

// load reads the list for the search and the view; an answer an own newer
// request overtook is dropped.
async function load(keep) {
  const w = win;
  const seq = ++w.seq;
  let got;
  try {
    got = await getJSON("/api/session-log?view=" + w.view + "&scope=" + (w.scoped ? "open" : "all") + "&q=" + encodeURIComponent(w.q));
  } catch (e) {
    if (win !== w || seq !== w.seq) return;
    w.note = "cannot read the session history: " + (e.message || e);
    return render();
  }
  if (win !== w || seq !== w.seq) return;
  Object.assign(w, { loaded: true, view: got.view, lines: got.lines, total: got.total });
  w.sel = landSel(w.lines, got.best, w.key, keep);
  w.key = current() ? current().key : "";
  render();
}

function current() {
  return (win && win.lines[win.sel] && win.lines[win.sel].row) || null;
}

function select(i) {
  if (!win.lines[i] || !win.lines[i].row) return;
  win.sel = i;
  win.key = win.lines[i].row.key;
  win.note = "";
  render();
}

function lineHTML(l, i) {
  const pad = ` style="padding-left:${12 + 16 * l.depth}px"`;
  if (l.kind === "session") {
    const r = l.row;
    const state = r.run === "here" ? "running" : r.run === "elsewhere" ? "runs in another gg" : r.time;
    return `<div class="slrow${i === win.sel ? " sel" : ""}${r.refusal && !r.run ? " dim" : ""}" data-i="${i}"${pad}>` +
      `<span class="slmark">${r.run ? "●" : "○"}</span><span class="slwho">${esc(r.label)}</span>` +
      `<span class="sltitle">${esc(r.title || "(no title yet)")}</span>` +
      (r.yolo ? `<span class="slyolo">yolo</span>` : "") + `<span class="slstate">${esc(state)}</span></div>`;
  }
  if (l.kind === "branch")
    return `<div class="slbranch"${pad}><span>${esc(l.text)}</span><span class="slpath" title="${esc(l.path)}">${l.gone ? "(worktree removed)" : esc(elidePath(l.path, 70))}</span></div>`;
  return `<div class="slhead${l.depth === 0 && i > 0 ? " slgroup" : ""}"${pad}>${l.kind === "repo" ? "[" + esc(l.text) + "]" : esc(l.text)}</div>`;
}

function render() {
  const r = current();
  $("sesslog-title").textContent = logTitle(win.view, win.scoped, !!state.ws);
  const list = $("sesslog-list");
  if (!win.loaded) list.innerHTML = `<div class="slempty">Loading…</div>`;
  else if (!win.total) list.innerHTML = `<div class="slempty">No sessions yet. Agents you start here will be listed.</div>`;
  else if (!win.lines.length) list.innerHTML = `<div class="slempty">(no match)</div>`;
  else list.innerHTML = win.lines.map(lineHTML).join("");
  const sel = list.querySelector(".sel");
  if (sel) sel.scrollIntoView({ block: "nearest" });
  $("sesslog-note").textContent = win.note || (r && !r.run && r.refusal) || "";
  const off = (no) => (no ? " disabled" : "");
  const idle = r && !r.run && !r.refusal;
  $("sesslog-btns").innerHTML =
    `<button data-act="view">${win.view === "repo" ? "By day" : "By repository"}</button>` +
    `<button data-act="scope">${win.scoped ? "All repositories" : "Only what is open"}</button>` +
    `<button data-act="forget"${off(!r || r.run)}>Remove…</button><span class="slgap"></span>` +
    `<button data-act="other"${off(!idle || r.one_mode)}>${r && r.yolo ? "Resume without yolo" : "Resume in yolo mode"}</button>` +
    `<button data-act="resume" class="primary"${off(!idle && !(r && r.run === "here"))}>${r && r.run === "here" ? "Open" : "Resume"}</button>`;
}

function onKey(e) {
  if (sessionLogKey(e)) return true;
  const ctrl = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey;
  const plain = !e.ctrlKey && !e.metaKey && !e.altKey;
  let name = "";
  if (ctrl) name = { KeyS: "scope", KeyX: "forget", KeyY: "other" }[e.code] || "";
  else if (plain && !e.isComposing) name = { Enter: "resume", Tab: "view", ArrowDown: "down", ArrowUp: "up", PageDown: "pgdn", PageUp: "pgup", Escape: "esc" }[e.key] || "";
  if (!name) return false; // typing is the field's
  e.preventDefault();
  // a held enter acts once
  if (e.repeat && !["down", "up", "pgdn", "pgup"].includes(name)) return true;
  act(name);
  return true;
}

function act(name) {
  const step = { down: 1, up: -1, pgdn: PAGE, pgup: -PAGE }[name];
  if (step) return select(moveSel(win.lines, win.sel, step));
  win.note = "";
  switch (name) {
    case "esc":
      if (!win.q) return close();
      win.q = $("sesslog-q").value = "";
      return load(false);
    case "view":
      win.view = win.view === "repo" ? "day" : "repo";
      postJSON("/api/session-log-view", { view: win.view }).catch((e) => toast("could not save: " + (e.message || e), { err: true }));
      return load(true);
    case "scope":
      win.scoped = !win.scoped;
      return load(true);
    case "forget":
      return forget();
    case "resume":
    case "other":
      return resumeRow(name === "other");
  }
}

function say(note) {
  if (!win) return toast(note, { err: true });
  win.note = note;
  render();
}

function forget() {
  const r = current();
  if (!r) return;
  if (r.run) return say("it is running: end it first");
  showLocalConfirm("Remove this session from the list? The agent keeps its conversation.\n\n" + r.label + (r.title ? " — " + r.title : ""), ["cancel", "remove"], async (opt) => {
    if (opt !== "remove") return refocus();
    try {
      await postJSON("/api/session-forget", { key: r.key });
    } catch (e) {
      say(e.message || String(e));
    }
    if (win) load(true);
    refocus();
  });
}

function refocus() {
  if (win && topLayer().id === "sesslog") $("sesslog-q").focus();
}

function resumeRow(other) {
  const r = current();
  if (!r || win.busy) return;
  if (other && r.run === "here") return say("it is running: end it first");
  resume({ key: r.key, yolo: r.yolo !== other });
}

// resume asks the server to open the session, and answers what it asks back:
// an approval, the main checkout for a removed worktree, or a switch first.
async function resume(req) {
  const w = win;
  if (w) w.busy = true;
  let got;
  try {
    got = await postJSON("/api/session-resume", Object.assign({}, req, measure()));
  } catch (e) {
    if (w) w.busy = false;
    const next = resumeStep(e.data || { error: e.message || String(e) }, req);
    if (next.ask === "approve") return askApproval(req, e.data);
    if (next.ask === "main") return askMain(req, e.data);
    if (next.go) return switchThenResume(req, next.go);
    return say(next.say);
  }
  close();
  if (got.warning) toast(got.warning, { err: true });
  if (got.note) toast(got.note);
  openConsole(got.session.id);
}

function askApproval(req, data) {
  showLocalConfirm(
    "Resume this session?  (" + data.tool + ")\n\n" + data.command + "\n\nThis runs on your machine with your permissions. Approval is remembered for this repo until the command text changes." + (data.hook ? " gg adds a hook that records this session for alt+r." : ""),
    ["run", "cancel"],
    (opt) => (opt === "run" ? resume({ ...req, approve: true }) : refocus())
  );
}

function askMain(req, data) {
  showLocalConfirm(data.error, ["cancel", "resume in main checkout"], (opt) => (opt === "resume in main checkout" ? resume({ ...req, main_checkout: true }) : refocus()));
}

// switchThenResume shows the session's worktree first. One the page lists is
// switched to in place; another repository reloads the page, which picks the
// request up again (openPendingResume).
async function switchThenResume(req, dir) {
  if (opBusy()) return say("an operation is running — switch once it has finished");
  const next = { ...req, switched: true };
  close();
  if (allWorktreePaths().some((p) => pathKey(p) === pathKey(dir))) {
    if (await doReroot(dir)) resume(next);
    return;
  }
  doReroot(dir, { resume: JSON.stringify(next) });
}

// takePendingResume: the request a switch's reload carried, read once.
function takePendingResume() {
  const raw = ssGet("gg-resume");
  if (raw) ssSet("gg-resume", "");
  return raw;
}

// openPendingResume resumes it once the page is up.
function openPendingResume(raw) {
  if (!raw) return;
  try {
    resume(JSON.parse(raw));
  } catch {
    opLine("could not resume the session", true);
  }
}

// sessionLogKey is alt+r: it opens the window, and closes it again. By the
// key's place, as every alt key of the page.
function sessionLogKey(e) {
  if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.code !== "KeyR" || (e.getModifierState && e.getModifierState("AltGraph"))) return false;
  e.preventDefault();
  if (e.repeat) return true;
  if (!win) openSessionLog();
  else if (topLayer() && topLayer().id === "sesslog") close();
  return true;
}

registerHelp({
  key: "agent sessions",
  html:
    "<b>alt+r</b> (also from a console), or ☰ → <b>agent sessions…</b>: every agent session started in gg — with Start agent, or typed into a gg terminal — kept after gg is closed. " +
    "Type to search the title, agent, name, branch, repository and <i>yolo</i>; <b>tab</b> groups by day or by repository; <b>ctrl+s</b> keeps only the open repository or workspace. " +
    "<b>enter</b> (or a double click) opens a running session and resumes an ended one in its worktree, in the mode it had; <b>ctrl+y</b> resumes it in the other mode, with or without yolo (Pi has only one). <b>ctrl+x</b> removes it from the list — the agent keeps its conversation.",
});

export { openPendingResume, openSessionLog, sessionLogKey, takePendingResume };
