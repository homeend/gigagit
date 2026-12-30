# Start screen: gg outside a repository

**Why:** `gg` can only be started inside a git repository; anywhere else it
prints an error and exits. It should offer a way to a repository instead.

## What the user gets

`gg` with no subcommand, in a folder that is in no repository, opens a menu. In
a repository nothing changes: the normal session opens at once.

```
 Open a repository

 > Open recent
   Open a path
   Explore folders
   Quit

 [enter] select  [q] quit
```

Arrows (`j`/`k` too) and enter. `q`, esc and ctrl+c quit. The menu does not say
that the folder is no repository (user ruling), and the recent list is never on
this first screen (user ruling): each choice opens a screen of its own. On those,
esc returns to the menu, with the cursor on the choice it came from.

Every screen is a window in the middle of the terminal, in the frame gg's popups
have (user ruling, 2026-12-30; the sketches here show the contents only). A list
window keeps its size from folder to folder, and a message moves nothing. On a
small terminal the window fills it.

**Open recent**

```
 Open recent

 > gigagit      /work/gigagit          (2h ago)
   api (shop)   /work/shop/api         (1d ago)

 [enter] open  [/] filter  [esc] back
```

Every repository gg remembers (the `R` switcher's list), newest first. One whose
folder is gone is left out. With none, it says "No known repositories yet".

**Open a path**

A text field. `~` works, a relative path counts from the current folder, and any
folder inside a repository opens that repository. An error shows under the field
and the text stays for correction.

**Explore folders**

```
 Explore folders — /home/you/downloads

 > ..
   my-project/    git repository
   old-stuff/
   photos/

 [enter] open  [←] up  [/] filter  [.] hidden folders  [esc] back
```

- Starts in the current folder. Folders only, by name; links to folders count.
- Enter goes into a folder; on one marked "git repository" it opens it in gg.
- `←`, backspace, or enter on `..` goes up, with the cursor on the folder just
  left. At the root there is no `..`; on Windows, above a drive's root is the
  list of drives.
- Hidden (dot) folders are left out until `.` is pressed.
- A folder that cannot be read shows a message; the list stays where it was.

**Filter** (`/`, recent and explore) works as gg's other filters: typing narrows
the list, arrows move while typing, enter locks the filter, the next enter opens.
esc clears the filter first, then goes back. Entering a folder clears it.

**After a choice** gg starts as if it had been run in that repository. With the
shell wrapper, the shell is in that repository after gg quits, or in the worktree
switched to later. If gg cannot open the choice (no repository any more, unsafe
ownership), the reason shows on the same screen and nothing is lost.

The screen uses the global config's theme and language. It is keyboard only.

## Not in scope: these keep today's message

- git missing, a repository git refuses as unsafe, a deleted current folder.
- A linked worktree whose repository is gone or was made on another system: git
  names the broken path there, which a menu would hide.
- Subcommands, `gg web`, `gg --workspace <name>`, `gg open <link>`, and any run
  whose input or output is not a terminal.
- Left out: saved workspaces, creating or cloning a repository, files in
  Explore, forgetting an entry in Open recent.

## Approaches

1. **A small screen of its own before the main one** (picked): it returns a
   folder and the normal start-up runs on it.
2. The main screen with no repository: nearly all of it assumes one; a large and
   risky change for the same result.
3. Text questions in the terminal: no list to move in, so no exploring.
