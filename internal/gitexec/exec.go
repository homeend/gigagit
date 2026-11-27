package gitexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/homeend/gigagit/internal/observ"
)

// waitDelay bounds two things Wait would otherwise do forever.
//
// First, how long Wait lingers for the stdout/stderr pipes to close after the
// git process itself has exited. A large checkout can spawn a long-lived
// background daemon (fsmonitor, `gc --auto`, `git maintenance`) that inherits
// the subprocess's stdout fd and outlives it; without this bound the pipe
// never reaches EOF and a reader blocks forever even though git is done.
//
// Second, how long a cancelled git gets to honour the graceful terminate
// signal before Wait escalates to a hard kill. Git's lockfile cleanup runs
// from its signal handler, so it needs those milliseconds — but a git wedged
// inside the handler must not hold the repo gate indefinitely.
const waitDelay = 2 * time.Second

// compile-time assertion that ExecRunner satisfies Runner.
var _ Runner = (*ExecRunner)(nil)

// ExecRunner runs the real git binary and records a span per invocation.
type ExecRunner struct {
	gitPath  string
	workDir  string
	recorder observ.Recorder
	now      func() time.Time
	sshBatch bool
	// waitDelay overrides the package const; tests shorten it to keep the
	// escalation path fast. Zero means use waitDelay.
	waitDelay time.Duration
}

// cancelDelay is the effective grace period for this runner.
func (r *ExecRunner) cancelDelay() time.Duration {
	if r.waitDelay > 0 {
		return r.waitDelay
	}
	return waitDelay
}

// prepare applies the settings every git invocation shares. The Cancel hook is
// the important one: without it os/exec SIGKILLs git on context cancellation,
// which strands whatever lockfiles it held (see terminate's doc comment). gg
// cancels git routinely — startOp preempts the background refresh lane on every
// user action — so this is a hot path, not an edge case.
func (r *ExecRunner) prepare(cmd *exec.Cmd, env []string) {
	cmd.Dir = r.workDir
	cmd.Env = r.gitEnv(env)
	cmd.WaitDelay = r.cancelDelay()
	cmd.Cancel = func() error { return terminate(cmd.Process) }
}

// NewExecRunner returns a runner that invokes gitPath in workDir, recording
// spans to rec (may be nil to disable recording).
func NewExecRunner(gitPath, workDir string, rec observ.Recorder) *ExecRunner {
	if gitPath == "" {
		gitPath = "git"
	}
	return &ExecRunner{gitPath: gitPath, workDir: workDir, recorder: rec, now: time.Now}
}

// WithSSHBatchMode makes every git subprocess force ssh into BatchMode (no
// interactive prompts) via GIT_SSH_COMMAND, on top of the always-on
// GIT_TERMINAL_PROMPT=0. The interactive TUI sets it so an ssh host-key or
// passphrase prompt fails fast instead of opening /dev/tty and freezing the
// raw-mode UI; the scriptable CLI does NOT (a real terminal can service the
// prompt). Returns the receiver for chaining at construction.
func (r *ExecRunner) WithSSHBatchMode() *ExecRunner {
	r.sshBatch = true
	return r
}

func (r *ExecRunner) record(name string, argv []string, exit int, dur time.Duration, start time.Time, runErr error) {
	if r.recorder == nil {
		return
	}
	errStr := ""
	if runErr != nil {
		errStr = runErr.Error()
	}
	r.recorder.Record(observ.Span{
		Name:     name,
		Args:     observ.Redact(argv),
		ExitCode: exit,
		Err:      errStr,
		Start:    start,
		Duration: dur,
	})
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if asExit(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func asExit(err error, target **exec.ExitError) bool {
	for err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			*target = ee
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// runFailure formats the error for a git invocation that returned non-nil
// without ctx cancellation. When git ran and exited non-zero it prints to
// stderr, which is the useful message. But when git never produced a normal
// exit — it failed to start (fork/exec, chdir into a missing dir) or was
// killed by a signal — exit is -1 and stderr is empty; the only diagnostic is
// runErr itself. Dropping it (the old behaviour) left users a bare
// "failed (exit -1): " with nothing to act on, so fall back to runErr then.
func runFailure(name string, exit int, stderr string, runErr error) error {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return fmt.Errorf("%s failed (exit %d): %s", name, exit, msg)
	}
	return fmt.Errorf("%s failed (exit %d): %w", name, exit, runErr)
}

// gitEnv builds the environment for a git subprocess: the inherited process
// environment, any caller-supplied vars, then GIT_TERMINAL_PROMPT=0 appended
// last so it always wins. gg runs inside a TUI that owns the terminal in raw
// mode, so git must never fall back to an interactive credential/terminal
// prompt (e.g. "Username for 'https://github.com':") — that opens /dev/tty and
// blocks the process forever, freezing the UI. With prompting disabled git
// fails fast with a clear error instead, leaving the UI responsive. Credential
// helpers and ssh-agent are unaffected.
func (r *ExecRunner) gitEnv(extra []string) []string {
	env := os.Environ()
	env = append(env, extra...)
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	if r.sshBatch {
		env = append(env, "GIT_SSH_COMMAND="+sshBatchCommand(os.Getenv("GIT_SSH_COMMAND")))
	}
	return env
}

// sshBatchCommand wraps a base ssh command with BatchMode=yes so ssh never
// blocks on an interactive prompt: an unknown host key or a passphrase not held
// by an agent fails fast instead of reading /dev/tty. base is the inherited
// GIT_SSH_COMMAND (a user's custom ssh wrapper) when set, else plain "ssh", so
// the user's command is preserved and only the BatchMode option is added. Note:
// a core.sshCommand set only in git config (not the env) is overridden by the
// resulting GIT_SSH_COMMAND — acceptable since this is the TUI-only runner.
func sshBatchCommand(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "ssh"
	}
	return base + " -o BatchMode=yes"
}

func (r *ExecRunner) Run(ctx context.Context, name string, argv []string) (Result, error) {
	return r.RunEnv(ctx, name, argv, nil)
}

type ownGroupKey struct{}

// WithOwnGroup marks the git runs under ctx as cancellable as a GROUP: git
// and every helper it started are terminated together, so a cancelled run
// lets go of the repository at once instead of after WaitDelay. For a run
// nobody watches (a background fetch): a process in its own group cannot
// read the terminal. No effect on Windows.
func WithOwnGroup(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownGroupKey{}, true)
}

func (r *ExecRunner) RunEnv(ctx context.Context, name string, argv, env []string) (Result, error) {
	start := r.now()
	ctx, id, cancel := trackProc(ctx, name, argv, start)
	defer cancel()
	defer untrackProc(id)
	cmd := exec.CommandContext(ctx, resolveBinary(r.gitPath), argv...)
	r.prepare(cmd, env)
	if ctx.Value(ownGroupKey{}) != nil {
		setOwnGroup(cmd)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Start()
	if runErr == nil {
		setProcPID(id, cmd.Process.Pid)
		runErr = cmd.Wait()
	}
	untrackProc(id) // off the list as soon as it exits
	dur := r.now().Sub(start)
	exit := exitCodeOf(runErr)
	if cmd.ProcessState != nil {
		exit = cmd.ProcessState.ExitCode()
	}
	r.record(name, argv, exit, dur, start, runErr)

	res := Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: exit, Duration: dur}
	// A clean exit whose pipes a detached child held open returns ErrWaitDelay.
	if errors.Is(runErr, exec.ErrWaitDelay) && exit == 0 {
		return res, nil
	}
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, fmt.Errorf("%s cancelled: %w", name, ctxErr)
		}
		return res, runFailure(name, exit, stderr.String(), runErr)
	}
	return res, nil
}

func (r *ExecRunner) Stream(ctx context.Context, name string, argv []string, onLine func(string)) (Result, error) {
	start := r.now()
	ctx, id, cancel := trackProc(ctx, name, argv, start)
	defer cancel()
	defer untrackProc(id)
	cmd := exec.CommandContext(ctx, resolveBinary(r.gitPath), argv...)
	r.prepare(cmd, nil)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Stream stdout through a line-splitting writer rather than StdoutPipe() + a
	// manual reader goroutine. With a writer, os/exec runs its OWN stdout copier
	// goroutine and cmd.Wait() blocks until that copier drains — so there is no
	// race where Wait closes the read end out from under a reader still mid-Read
	// (the source of the "read |0: file already closed" flake on low-stdout
	// commands like `git worktree add`). WaitDelay still bounds a detached
	// grandchild that inherited the pipe: Wait force-closes after the delay and
	// returns ErrWaitDelay, handled below. This mirrors RunEnv's writer model.
	lw := &lineWriter{onLine: onLine}
	cmd.Stdout = lw
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}
	setProcPID(id, cmd.Process.Pid)
	runErr := cmd.Wait()
	untrackProc(id) // off the list as soon as it exits
	lw.flush()      // emit a final line not terminated by '\n' (matches bufio.ScanLines)
	dur := r.now().Sub(start)
	exit := exitCodeOf(runErr)
	if cmd.ProcessState != nil {
		// On the WaitDelay path runErr is ErrWaitDelay (not an ExitError), but
		// the process did exit — read its real status from ProcessState.
		exit = cmd.ProcessState.ExitCode()
	}
	r.record(name, argv, exit, dur, start, runErr)

	res := Result{Stdout: lw.text(), Stderr: stderr.String(), ExitCode: exit, Duration: dur}
	// A detached child holding the pipe makes Wait force-close it after
	// WaitDelay and return ErrWaitDelay even though git exited cleanly. A clean
	// exit is a success regardless of the lingering pipe.
	if errors.Is(runErr, exec.ErrWaitDelay) && exit == 0 {
		return res, nil
	}
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, fmt.Errorf("%s cancelled: %w", name, ctxErr)
		}
		return res, runFailure(name, exit, stderr.String(), runErr)
	}
	return res, nil
}

// lineWriter is an io.Writer that splits incoming bytes into lines, invoking
// onLine for each complete line and accumulating the full text for Result.Stdout.
// It mirrors bufio.ScanLines: lines split on '\n' and a trailing '\r' is stripped.
// os/exec writes to it from a single internal copier goroutine, and cmd.Wait()
// joins that goroutine before Stream calls flush/text, so it needs no locking.
type lineWriter struct {
	onLine func(string)
	buf    []byte          // bytes since the last '\n', not yet a complete line
	all    strings.Builder // full normalized stdout: each emitted line + '\n'
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// flush emits any final line not terminated by '\n' (git output often isn't).
// Call once after cmd.Wait(), when the copier goroutine has finished.
func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.emit(w.buf)
		w.buf = nil
	}
}

// emit normalizes one line (strips a trailing '\r'), accumulates it, and calls
// onLine. line is copied into a string before onLine, so the caller never
// aliases w.buf.
func (w *lineWriter) emit(line []byte) {
	line = bytes.TrimSuffix(line, []byte{'\r'})
	w.all.Write(line)
	w.all.WriteByte('\n')
	if w.onLine != nil {
		w.onLine(string(line))
	}
}

// text returns the accumulated normalized stdout. Call after Wait()+flush().
func (w *lineWriter) text() string { return w.all.String() }
