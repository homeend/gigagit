package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/app"
	"github.com/homeend/gigagit/internal/buildinfo"
	"github.com/homeend/gigagit/internal/cli"
	"github.com/homeend/gigagit/internal/diagram"
	"github.com/homeend/gigagit/internal/domain"
	"github.com/homeend/gigagit/internal/mcp"
	"github.com/homeend/gigagit/internal/model"
	"github.com/homeend/gigagit/internal/observ"
	"github.com/homeend/gigagit/internal/repos"
	"github.com/homeend/gigagit/internal/shellinit"
	"github.com/homeend/gigagit/internal/steer"
	"github.com/homeend/gigagit/internal/tui"
	"github.com/homeend/gigagit/internal/web"
)

func main() {
	// The Mermaid drawer runs as a child of gg itself (internal/diagram:
	// the library cannot be cancelled, so it gets a process to be killed in).
	if len(os.Args) > 1 && os.Args[1] == "__mermaid" {
		os.Exit(diagram.MermaidChild(os.Stdin, os.Stdout))
	}
	// An agent started by gg reports its conversation through this (the
	// session history); it prints nothing and never fails.
	if len(os.Args) > 1 && os.Args[1] == "__session-hook" {
		os.Exit(domain.SessionHook(os.Args[2:], os.Stdin, os.Getenv))
	}
	if exe, err := os.Executable(); err == nil {
		diagram.SetMermaidChild(exe, "__mermaid")
	}
	cli.RepoStatePath = repos.DefaultStatePath()
	if home, err := os.UserHomeDir(); err == nil {
		cli.InitHomeDir = home
	}
	cwdFile, args := extractCwdFile(os.Args[1:])
	timeTrack, args := extractTimeTrack(args)
	recordPath, args := extractRecord(args)
	webOn, webAddr, args := extractWebFlags(args)
	wsName, args, wsErr := extractWorkspaceFlag(args)
	if wsErr != nil {
		fmt.Fprintln(os.Stderr, "gg:", wsErr)
		os.Exit(2)
	}
	// `gg open <link>` with no live session in the link's checkout launches the
	// TUI there. internal/cli must not import internal/tui, so the launcher is
	// installed here — and it is the SAME launchTUI the no-subcommand path runs,
	// so the two can never drift (preflight, the error log, the panic dump).
	// recordPath/cwdFile are threaded through too, so a TUI started this way
	// still records under `gg --record` and still cd's the shell on exit under
	// the `gg shell-init` wrapper after a worktree switch.
	cli.LaunchTUI = func(checkout string, at model.Link) int {
		return launchTUI(checkout, at, recordPath, cwdFile, false, "", "", "", false)
	}
	// The TUI's own web page: the same server `gg web` runs, hosted in the
	// TUI process so the browser and the terminal share agent sessions.
	// Services the hosted server opens itself take the TUI's ssh-batch
	// runner, so no ssh prompt can reach the raw-mode terminal.
	tui.NewWebHost = func(svc *domain.Service) tui.WebHost { return web.NewHost(svc, domain.OpenTUI, true) }
	tui.NewAgentHost = func() tui.AgentHost { return agentHostAdapter{mcp.NewAgentHost()} }
	// `gg open --web <link>` with no live page in the link's checkout starts
	// gg web there — the same runWeb the `web` subcommand runs, browser opened,
	// the resolved command as the page's start-at (zero = a bare link).
	cli.LaunchWeb = func(checkout string, at steer.Command) int {
		var startAt *steer.Command
		if at.Cmd != "" {
			startAt = &at
		}
		return runWeb(checkout, "", true, startAt, "")
	}
	if timeTrack != "" {
		if err := setupTimeTrack(timeTrack, args); err != nil {
			fmt.Fprintln(os.Stderr, "gg: --time-track:", err)
			os.Exit(2)
		}
	}
	if workspaceFlagMisuse(wsName, args) { // before every subcommand, `version` included
		fmt.Fprintln(os.Stderr, "gg: --workspace <name> applies to a launch only: run `gg --workspace <name>` with no subcommand, or `gg web --workspace <name>`")
		os.Exit(2)
	}
	if len(args) > 0 && isVersionRequest(args[0]) {
		fmt.Fprintln(os.Stdout, buildinfo.String())
		return
	}
	if len(args) > 0 && args[0] == "shell-init" {
		runShellInit(args[1:])
		return
	}
	// Everything past here touches the repo; a shell sitting in a deleted
	// directory would only get git's raw getcwd failure, so explain it here.
	if msg := staleCwdMessage(); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
	if len(args) > 0 && args[0] == "inspect" {
		runInspect(args[1:])
		return
	}
	if len(args) > 0 && args[0] == "mcp" {
		if err := mcp.Serve(context.Background(), "."); err != nil {
			fmt.Fprintln(os.Stderr, "gg mcp:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && args[0] == "web" {
		addr, open, workspace := parseWebArgs(args[1:], flag.ExitOnError)
		os.Exit(runWeb(".", addr, open, nil, workspace))
	}
	if len(args) > 0 && args[0] == "__rebase-seq" {
		if err := runRebaseSeq(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "gg __rebase-seq:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && args[0] == "__rebase-message" {
		if err := runRebaseMessage(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "gg __rebase-message:", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && cli.IsCommand(args[0]) {
		os.Exit(cli.Run(".", args, os.Stdin, os.Stdout, os.Stderr, cwdFile))
	}
	// A mistyped/unknown subcommand should error, not silently open the TUI.
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(os.Stderr, "gg: unknown command %q\n", args[0])
		// Kept in sync with cli.commands (plus the commands main routes itself:
		// shell-init, inspect, mcp, web, version).
		fmt.Fprintln(os.Stderr, "commands: status commit pull push switch checkout branch stash undo merge rebase fast-forward cherry-pick revert reset discard add unstage log diff show compare preview shelf bookmark prefix worktree remote tag note session agent link links open versions migrate review apply unlock config repo init skill batch mcp web shell-init inspect version (run `gg` with no arguments for the TUI)")
		os.Exit(2)
	}
	// No subcommand: launch the TUI in the current directory, or — when that is
	// in no repository — in the one picked on the start screen.
	code := launchTUI(".", model.Link{}, recordPath, cwdFile, webOn, webAddr, wsName, "", true)
	if code != exitNoRepo {
		os.Exit(code)
	}
	dir, quit, err := startFolder(wsName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gg:", err)
		os.Exit(1)
	}
	if quit {
		return
	}
	if dir != "" { // files named from here, before launchTUI enters dir
		recordPath, cwdFile = absFlagPath(recordPath), absFlagPath(cwdFile)
	}
	os.Exit(launchTUI(dir, model.Link{}, recordPath, cwdFile, webOn, webAddr, wsName, dir, false))
}

// parseWebArgs reads the flags of `gg web`.
func parseWebArgs(args []string, onError flag.ErrorHandling) (addr string, open bool, workspace string) {
	fs := flag.NewFlagSet("web", onError)
	a := fs.String("addr", "", "listen address (loopback only; default 127.0.0.1:0)")
	o := fs.Bool("open", false, "open the system browser at the served URL")
	w := fs.String("workspace", "", "open this workspace (the repository must be a member)")
	_ = fs.Parse(args)
	if fs.NArg() > 0 { // flags after a positional are not read: never serve past what was asked
		fmt.Fprintf(os.Stderr, "gg web: unexpected argument %q (flags only)\n", fs.Arg(0))
		os.Exit(2)
	}
	return *a, *o, *w
}

// runWeb runs `gg web` for dir: the always-on error log, then web.Serve on
// addr, optionally opening the browser, positioned at startAt. Shared by the
// `web` subcommand and by `gg open --web`'s launcher seam, so a checkout
// served either way gets the same startup. dir is entered first (like
// launchTUI), so nothing under internal/web has to reason about a cwd that
// is not the served checkout.
func runWeb(dir, addr string, open bool, startAt *steer.Command, workspace string) int {
	if dir != "" && dir != "." {
		if err := os.Chdir(dir); err != nil {
			fmt.Fprintln(os.Stderr, "gg web:", err)
			return 1
		}
	}
	// The always-on error log the TUI keeps (errors.log beside
	// operations.log): the web server's genuine failures were previously
	// ring-only — /api/session-errors shows the ring either way, but the
	// durable file should not depend on which frontend ran.
	if ef, _, eerr := tui.OpenErrorLog(); eerr == nil && ef != nil {
		observ.SetFailureSink(ef)
		defer func() { observ.SetFailureSink(nil); _ = ef.Close() }()
	}
	if err := web.Serve(context.Background(), ".", addr, open, startAt, workspace); err != nil {
		fmt.Fprintln(os.Stderr, "gg web:", err)
		return 1
	}
	return 0
}

// launchTUI runs the whole TUI startup sequence for dir: the runner stack, the
// panic dump, the friendly preflight, the always-on error log, and tui.Run
// positioned at `at` (the zero Link = nowhere in particular). It is shared by
// the no-subcommand path and by `gg open`'s launcher seam, so a checkout
// reached either way gets the same startup. shellDir is where the wrapping
// shell goes afterwards when the session itself switched nowhere ("" = it
// stays put): the repository picked on the start screen. With orStart a folder
// git finds no working tree for returns exitNoRepo, unreported, so the caller
// can offer the start screen; a launch in a repository pays nothing for it.
func launchTUI(dir string, at model.Link, recordPath, cwdFile string, webOn bool, webAddr, wsName, shellDir string, orStart bool) int {
	if dir != "" && dir != "." {
		if err := os.Chdir(dir); err != nil {
			fmt.Fprintln(os.Stderr, "gg:", err)
			return 1
		}
	}
	// The runner stack (LimitRunner + ssh BatchMode) is built by domain — one
	// construction site shared with the repo switcher's reRoot (domain.OpenTUI);
	// only the span ring is kept here so the panic dump below can include the
	// session's git spans.
	ring := observ.NewRing(200)
	svc := domain.OpenTUIWithRing(".", ring)
	repo := svc.Repo()
	defer func() {
		if r := recover(); r != nil {
			path := filepath.Join(os.TempDir(), fmt.Sprintf("gg-panic-%d.json", time.Now().Unix()))
			_ = app.DumpRepo(context.Background(), path, repo, ring, []string{fmt.Sprintf("panic: %v", r)})
			fmt.Fprintf(os.Stderr, "gg panicked; debug dump written to %s\n", path)
			panic(r)
		}
	}()
	// Pre-flight: surface the common "not a git repository" / missing-git case as
	// a friendly message instead of launching the TUI only for it to fail with a
	// raw "git status failed (exit 128): fatal: …" dump.
	top, err := svc.TopLevel(context.Background())
	if err != nil && orStart {
		return exitNoRepo
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, friendlyGitError(err))
		return 1
	}
	// Lossless migrations run before any surface reads a store: they need no
	// decision from the user, and a surface that read first would read the
	// old layout. A failure is REPORTED and does not stop gg — a store that
	// could not be converted is a degraded surface, not a broken repository.
	if err := svc.RunAutoMigrations(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "warning: migrating stores:", err)
	}
	proceed, err := tui.Preflight(svc, os.Stdin, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if !proceed {
		return 0
	}
	// A new user is asked once whether to install gg's skills for their AI
	// agents (yes = the gg init dialog); the TUI starts after either answer.
	cli.FirstRunInit(top, os.Stdin, os.Stdout, os.Stderr)
	if ef, _, eerr := tui.OpenErrorLog(); eerr == nil && ef != nil {
		observ.SetFailureSink(ef)
		defer func() { observ.SetFailureSink(nil); _ = ef.Close() }()
	}
	if recordPath != "" {
		if err := checkRecordPath(recordPath); err != nil {
			fmt.Fprintln(os.Stderr, "gg: --record:", err)
			return 2
		}
	}
	cwd, err := tui.Run(svc, tui.RunOptions{RecordPath: recordPath, At: at, Web: webOn, WebAddr: webAddr, Workspace: wsName})
	if err != nil {
		fmt.Fprintln(os.Stderr, friendlyGitError(err))
		return 1
	}
	writeCwdFile(cwdFile, cwd, shellDir)
	return 0
}

// extractCwdFile pulls a global --cwd-file flag (in either "--cwd-file path" or
// "--cwd-file=path" form) out of args, returning its value and the remaining
// args. A trailing "--cwd-file" with no value is dropped.
func extractCwdFile(args []string) (string, []string) {
	path := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--cwd-file":
			if i+1 < len(args) {
				path = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--cwd-file="):
			path = strings.TrimPrefix(a, "--cwd-file=")
		default:
			rest = append(rest, a)
		}
	}
	return path, rest
}

// workspaceFlagMisuse reports --workspace given ahead of a subcommand: the
// flag belongs to the TUI launch and must not be dropped silently.
func workspaceFlagMisuse(wsName string, args []string) bool {
	return wsName != "" && len(args) > 0 && (!strings.HasPrefix(args[0], "-") || isVersionRequest(args[0]))
}

// extractWorkspaceFlag pulls the TUI launch flag --workspace <name> (or
// --workspace=<name>) out of args — only ahead of any subcommand, so a
// subcommand's own flags pass through untouched. A trailing "--workspace"
// with no value is dropped.
func extractWorkspaceFlag(args []string) (name string, rest []string, err error) {
	rest = make([]string, 0, len(args))
	seen := false
	take := func(v string) error {
		if seen {
			return errors.New("--workspace given twice")
		}
		if strings.TrimSpace(v) == "" {
			return errors.New("--workspace needs a workspace name")
		}
		name, seen = v, true
		return nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		leading := true // only among the launch flags ahead of any subcommand
		for _, r := range rest {
			if !strings.HasPrefix(r, "-") {
				leading = false
			}
		}
		switch {
		case leading && a == "--workspace":
			v := ""
			if i+1 < len(args) {
				v = args[i+1]
				i++
			}
			if err := take(v); err != nil {
				return "", nil, err
			}
		case leading && strings.HasPrefix(a, "--workspace="):
			if err := take(strings.TrimPrefix(a, "--workspace=")); err != nil {
				return "", nil, err
			}
		default:
			rest = append(rest, a)
		}
	}
	return name, rest, nil
}

// extractWebFlags pulls the TUI launch flags --web (serve the web page from
// this process at startup) and --web-addr <host:port> (its listen address;
// implies --web) out of args, returning them and the remaining args. A
// trailing "--web-addr" with no value is dropped. `gg web --addr` is a
// different flag and passes through untouched.
func extractWebFlags(args []string) (web bool, addr string, rest []string) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--web":
			web = true
		case a == "--web-addr":
			if i+1 < len(args) {
				addr = args[i+1]
				web = true
				i++
			}
		case strings.HasPrefix(a, "--web-addr="):
			addr = strings.TrimPrefix(a, "--web-addr=")
			web = true
		default:
			rest = append(rest, a)
		}
	}
	return web, addr, rest
}

// extractTimeTrack pulls the global --time-track flag (in either
// "--time-track path" or "--time-track=path" form) out of args, returning its
// value and the remaining args. A trailing "--time-track" with no value is
// dropped.
func extractTimeTrack(args []string) (string, []string) {
	path := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--time-track":
			if i+1 < len(args) {
				path = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--time-track="):
			path = strings.TrimPrefix(a, "--time-track=")
		default:
			rest = append(rest, a)
		}
	}
	return path, rest
}

// extractRecord pulls the global --record flag (in either "--record path" or
// "--record=path" form) out of args, returning its value and the remaining
// args. A trailing "--record" with no value is dropped.
func extractRecord(args []string) (string, []string) {
	path := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--record":
			if i+1 < len(args) {
				path = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--record="):
			path = strings.TrimPrefix(a, "--record=")
		default:
			rest = append(rest, a)
		}
	}
	return path, rest
}

// checkRecordPath verifies the --record file can be created, so a bad path is
// reported cleanly before the TUI takes over the screen.
func checkRecordPath(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// setupTimeTrack opens path for appending (creating it if missing), routes
// every span there, and emits the run-delimiting "gg start" span carrying the
// (redacted) argv and the build version. The file is never explicitly closed:
// each span is one unbuffered line, and process exit releases the handle.
func setupTimeTrack(path string, argv []string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	observ.SetSpanSink(f)
	observ.EmitSpan(observ.Span{
		Name:  "gg start",
		Args:  append(append([]string{}, argv...), "version="+buildinfo.Version),
		Start: time.Now(),
	})
	return nil
}

// isVersionRequest reports whether tok asks for the build version, so cmd/gg can
// print buildinfo.String() and exit before touching a repo or launching the TUI.
func isVersionRequest(tok string) bool {
	switch tok {
	case "version", "--version", "-v", "-V":
		return true
	default:
		return false
	}
}

func runShellInit(args []string) {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: gg shell-init [bash|zsh|fish]")
		os.Exit(2)
	}
	script, err := shellinit.Script(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Fprint(os.Stdout, script)
}

func runInspect(args []string) {
	fs := flag.NewFlagSet("inspect", flag.ExitOnError)
	dumpPath := fs.String("debug-dump", "", "write a debug dump JSON file to this path")
	trace := fs.Bool("trace", false, "enable verbose timing trace to stderr")
	_ = fs.Parse(args)

	opts := app.Options{WorkDir: ".", Stdout: os.Stdout, DumpPath: *dumpPath}
	if *trace || os.Getenv("GG_TRACE") == "1" {
		opts.Trace = os.Stderr
	}
	if err := app.Inspect(context.Background(), opts); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// agentHostAdapter converts the TUI's starter func to mcp.Starter (the two
// frontends never import each other).
type agentHostAdapter struct{ h *mcp.AgentHost }

func (a agentHostAdapter) Start(s func(context.Context, domain.AgentStartRequest) (domain.AgentStartResult, error)) (string, error) {
	return a.h.Start(mcp.Starter(s))
}

func (a agentHostAdapter) Close() { a.h.Close() }
