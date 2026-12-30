# Session titles Implementation Plan

**Spec:** `docs/superpowers/specs/2026-12-30-session-titles-design.md`. Executed
in one session, no implementer subagents.

- [ ] **1. alt+r groups (TUI).** `session_log_popup.go` render. Test: the first
  group in the title's column, one empty line before the second, none before the
  first, `>` on the session row, the cursor visible in a short window. Goldens.
- [ ] **2. `domain.SessionTopic(id SessionID) string`.** `session_topics.go`,
  `agenthist.FileStore.Stat()`. Tests: a title written by another process
  arrives and wakes; `/clear` empties it; exit keeps it; a removed session's is
  dropped; a terminal has none; an unchanged file is not read again.
- [ ] **3. TUI rows.** `sessionRowBody`. Tests: with / without title, control
  characters, tooltip shows the whole title.
- [ ] **4. gg web.** `topic` on `sessionWire`, `worktreeSessionRows`,
  `topicFit`, `.slgroup` gap. JS model tests, browser check.
- [ ] **5.** CHANGELOG, README, CLAUDE-details; review; race gate.
