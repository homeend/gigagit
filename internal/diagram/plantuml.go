package diagram

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PlantUML is a separate program (Java), and its language can read files and
// URLs (!include, !includeurl, %load_json …). gg runs it only with
// PLANTUML_SECURITY_PROFILE=SANDBOX, which refuses both — tested against
// 1.2026.10 and back to 1.2020.26; 1.2020.02 (what Ubuntu 24.04's apt has)
// ignores the profile and shows an included file in the picture, so anything
// older than the floor is refused rather than run.
var plantumlFloor = [3]int{1, 2020, 26}

var (
	plantumlLimit   = 20 * time.Second
	plantumlProgram = "plantuml" // a test points this at a stand-in
)

// Tool is what is known about the installed PlantUML.
type Tool struct {
	Path    string // "" when not installed
	Version string // "1.2026.10"; "" when it would not say
	Usable  bool   // installed and at or above the floor
}

var (
	toolMu   sync.Mutex
	toolSeen bool
	toolIs   Tool
	toolGen  int // bumped by forgetTool: a probe started before it is not kept
)

func forgetTool() {
	toolMu.Lock()
	toolSeen = false
	toolGen++
	toolMu.Unlock()
}

// PlantUMLTool looks the program up (once per process, until Reset or
// Recheck). It starts a JVM to ask the version: never call it on a UI
// thread. The lock is not held while the JVM runs, so forgetting never
// waits.
func PlantUMLTool(ctx context.Context) Tool {
	toolMu.Lock()
	if toolSeen {
		defer toolMu.Unlock()
		return toolIs
	}
	gen := toolGen
	toolMu.Unlock()

	t := Tool{}
	if p, err := exec.LookPath(plantumlProgram); err == nil {
		t.Path = p
		c, cancel := context.WithTimeout(ctx, plantumlLimit)
		out, _ := plantumlCmd(c, p, "-version").Output()
		cancel()
		if ctx.Err() != nil {
			return t // cut short: ask again next time
		}
		if v, ok := parseVersion(string(out)); ok {
			t.Version = strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
			t.Usable = !versionLess(v, plantumlFloor)
		}
	}
	toolMu.Lock()
	if gen == toolGen {
		toolSeen, toolIs = true, t
	}
	toolMu.Unlock()
	return t
}

var versionRe = regexp.MustCompile(`(\d+)\.(20\d\d)\.(\d+)`)

// parseVersion reads PlantUML's own version ("PlantUML version 1.2020.02
// (…)") or a package's ("1:1.2020.2+ds-6build1").
func parseVersion(s string) ([3]int, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func versionLess(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// plantumlEnvKeep are the variables of gg's environment PlantUML gets: what
// a JVM needs to start and find its home, nothing else — a diagram must not
// be able to print the user's tokens into its picture.
var plantumlEnvKeep = []string{
	"PATH", "HOME", "JAVA_HOME", "LANG", "LC_ALL", "LC_CTYPE", "TMPDIR", "TMP", "TEMP",
	"SystemRoot", "SYSTEMROOT", "USERPROFILE", "PATHEXT", "ComSpec", "COMSPEC", "windir", "WINDIR",
	"ProgramFiles", "ProgramData", "LOCALAPPDATA", "APPDATA", "SCOOP", "HOMEBREW_PREFIX",
}

// plantumlCmd is the program with the sandbox around it: the profile (as
// the environment variable AND as the system property, so a wrapper script
// cannot lose it), no display, a small environment, the whole process group
// killed at the limit, and an empty directory to run in (set by the caller
// that reads a source).
func plantumlCmd(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	for _, k := range plantumlEnvKeep {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Env = append(cmd.Env,
		"PLANTUML_SECURITY_PROFILE=SANDBOX",
		"JAVA_TOOL_OPTIONS=-Djava.awt.headless=true -DPLANTUML_SECURITY_PROFILE=SANDBOX",
	)
	cmd.WaitDelay = 2 * time.Second
	killGroup(cmd)
	return cmd
}

// plantumlSlots bounds the JVMs running at once, whoever asks.
var plantumlSlots = make(chan struct{}, 2)

func drawPlantUML(ctx context.Context, src string, o Options) Drawn {
	t := PlantUMLTool(ctx)
	switch {
	case t.Path == "":
		return Drawn{Reason: ToolMissing}
	case !t.Usable:
		return Drawn{Reason: ToolOld, Detail: t.Version}
	}
	if !strings.Contains(src, "@start") {
		src = "@startuml\n" + src + "\n@enduml\n"
	}
	if o.Format == Text && !plantumlSequence(src) {
		return Drawn{Reason: SequenceOnly}
	}
	select {
	case plantumlSlots <- struct{}{}:
		defer func() { <-plantumlSlots }()
	case <-ctx.Done():
		return Drawn{Reason: TimedOut, transient: true}
	}
	dir, err := os.MkdirTemp("", "gg-plantuml-")
	if err != nil {
		return Drawn{Reason: Failed, Detail: firstLine(err.Error())}
	}
	defer os.RemoveAll(dir)
	c, cancel := context.WithTimeout(ctx, plantumlLimit)
	defer cancel()
	format := "-tutxt"
	if o.Format == Picture {
		format = "-tsvg"
	}
	cmd := plantumlCmd(c, t.Path, "-pipe", "-charset", "UTF-8", format)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(src)
	var out capped
	out.max = MaxPicture
	var errOut capped
	errOut.max = 8 << 10
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		return Drawn{Reason: TimedOut, transient: true}
	case c.Err() != nil:
		return Drawn{Reason: TimedOut}
	case out.over:
		return Drawn{Reason: TooLarge}
	case err != nil:
		return Drawn{Reason: Failed, Detail: plantumlError(errOut.buf.String(), err)}
	}
	if o.Format == Picture {
		svg := strings.TrimSpace(out.buf.String())
		if !safeSVG(svg) {
			return Drawn{Reason: Failed, Detail: "the picture is not a plain SVG"}
		}
		return Drawn{SVG: svg}
	}
	return textDrawing(out.buf.String())
}

// plantumlSequence reports whether a source is one PlantUML can draw as
// text: a sequence diagram. Every other diagram type needs Graphviz to come
// out as text at all, and comes out unreadable. It reads the source the way
// PlantUML guesses the type: by the first line that says something.
func plantumlSequence(src string) bool {
	for _, l := range strings.Split(src, "\n") {
		l = strings.TrimSpace(l)
		low := strings.ToLower(l)
		switch {
		case l == "" || strings.HasPrefix(l, "'") || strings.HasPrefix(l, "!") || strings.HasPrefix(low, "skinparam") ||
			strings.HasPrefix(low, "title") || strings.HasPrefix(low, "header") || strings.HasPrefix(low, "footer") ||
			strings.HasPrefix(low, "hide ") || strings.HasPrefix(low, "autonumber") || strings.HasPrefix(low, "scale "):
			continue
		case strings.HasPrefix(low, "@start"):
			if low != "@startuml" && !strings.HasPrefix(low, "@startuml ") {
				return false // @startmindmap, @startgantt, @startjson …
			}
			continue
		case strings.HasPrefix(low, "participant ") || strings.HasPrefix(low, "actor ") || strings.HasPrefix(low, "boundary ") ||
			strings.HasPrefix(low, "control ") || strings.HasPrefix(low, "entity ") || strings.HasPrefix(low, "database ") ||
			strings.HasPrefix(low, "collections ") || strings.HasPrefix(low, "queue ") || strings.HasPrefix(low, "activate ") ||
			strings.HasPrefix(low, "== ") || strings.HasPrefix(low, "box ") || strings.HasPrefix(low, "group ") ||
			strings.HasPrefix(low, "alt ") || strings.HasPrefix(low, "loop ") || strings.HasPrefix(low, "note over") ||
			strings.HasPrefix(low, "note left of") || strings.HasPrefix(low, "note right of"):
			return true
		}
		return sequenceMessage.MatchString(l)
	}
	return false
}

// sequenceMessage is a message line: two names around an arrow, then a
// colon or the end (`Alice -> Bob: hi`, `A ->> B`). A class or state
// relation has no colon-led text after a plain arrow… but may: so the names
// must not be followed by a class/state marker either. It is a guess, the
// one PlantUML itself makes.
var sequenceMessage = regexp.MustCompile(`^[\w". ]+?\s*(<<?-+|-+>>?|<-+>|-+\\|-+/|\\-+|/-+|-+>[xo]|[xo]<-+|\.\.+>|<\.\.+)\s*[\w". ]*\s*(:.*)?$`)

func plantumlError(stderr string, err error) string {
	// stderr: "ERROR", the line number, then what is wrong.
	var keep []string
	for _, l := range strings.Split(stderr, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l == "ERROR" || strings.HasPrefix(l, "Picked up JAVA_TOOL_OPTIONS") || strings.HasPrefix(l, "Picked up _JAVA_OPTIONS") {
			continue
		}
		if _, e := strconv.Atoi(l); e == nil {
			keep = append(keep, "line "+l)
			continue
		}
		keep = append(keep, l)
		if len(keep) >= 2 {
			break
		}
	}
	if len(keep) == 0 {
		return firstLine(err.Error())
	}
	return firstLine(strings.Join(keep, ": "))
}

// safeSVG is the last check on a picture before it is handed to a page: an
// SVG document with nothing in it that could act (the page shows it as an
// image, where nothing can — this is the second lock).
func safeSVG(s string) bool {
	if !strings.HasPrefix(s, "<svg") && !strings.HasPrefix(s, "<?xml") {
		return false
	}
	low := strings.ToLower(s)
	for _, bad := range []string{"<script", "<foreignobject", "javascript:", "<iframe", "<object", "<embed"} {
		if strings.Contains(low, bad) {
			return false
		}
	}
	return strings.Contains(low, "<svg")
}

// capped is a writer that keeps at most max bytes and notes the overflow.
type capped struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); len(p) > room {
		c.over = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return c.buf.Write(p)
}

// ---- installing ----

// lookPath and isWSL are seams for the install tests.
var (
	lookPath = exec.LookPath
	goos     = runtime.GOOS
	isWSL    = func() bool {
		b, err := os.ReadFile("/proc/sys/kernel/osrelease")
		return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
	}
	scoopExtras = func() bool {
		root := os.Getenv("SCOOP")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return false
			}
			root = filepath.Join(home, "scoop")
		}
		st, err := os.Stat(filepath.Join(root, "buckets", "extras"))
		return err == nil && st.IsDir()
	}
	aptCandidate = func(ctx context.Context) string {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(c, "apt-cache", "policy", "plantuml").Output()
		if err != nil {
			return ""
		}
		for _, l := range strings.Split(string(out), "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Candidate:"); ok {
				return strings.TrimSpace(rest)
			}
		}
		return ""
	}
)

// ErrNoInstaller is InstallCommand's answer when gg knows no command that
// would install a usable PlantUML here.
var ErrNoInstaller = errors.New("no known way to install PlantUML on this system")

// InstallCommand is the command that installs PlantUML on this system, as
// argv — only a command known to exist and to bring a usable version:
// Homebrew on macOS and Linux, apt when its candidate is at or above the
// floor, scoop on Windows when its extras bucket is added. Under WSL a scoop on PATH is the Windows one
// (seen through /mnt/c) and is never offered. It may run apt-cache: not for
// a UI thread.
func InstallCommand(ctx context.Context) ([]string, error) {
	has := func(name string) bool { _, err := lookPath(name); return err == nil }
	switch goos {
	case "darwin":
		if has("brew") {
			return []string{"brew", "install", "plantuml"}, nil
		}
	case "linux":
		if has("brew") {
			return []string{"brew", "install", "plantuml"}, nil
		}
		if has("apt-get") && has("apt-cache") {
			if v, ok := parseVersion(aptCandidate(ctx)); ok && !versionLess(v, plantumlFloor) {
				return []string{"sudo", "apt-get", "install", "plantuml"}, nil
			}
		}
	case "windows":
		// PlantUML lives in scoop's "extras" bucket (checked 2026-12-03: no
		// manifest in main); without that bucket the install would only
		// fail, so it is offered only when the bucket is there.
		if has("scoop") && !isWSL() && scoopExtras() {
			return []string{"scoop", "install", "extras/plantuml"}, nil
		}
	}
	return nil, ErrNoInstaller
}
