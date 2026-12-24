package termprocs

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// stat is the part of /proc/<pid>/stat List needs.
type stat struct {
	ppid, pgrp, tty, tpgid int
	ticks                  int64 // start, in USER_HZ since boot
}

func readStat(pid int) (stat, bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return stat{}, false
	}
	s := string(raw)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:]) // the name may hold spaces and parens
	if len(f) < 20 || f[0] == "Z" {
		return stat{}, false
	}
	n := func(i int) int { v, _ := strconv.Atoi(f[i]); return v }
	ticks, _ := strconv.ParseInt(f[19], 10, 64)
	return stat{ppid: n(1), pgrp: n(2), tty: n(4), tpgid: n(5), ticks: ticks}, true
}

func list(root int) ([]Proc, error) {
	top, ok := readStat(root)
	if root <= 0 || !ok || top.tty == 0 {
		return nil, errors.New("termprocs: no such terminal program")
	}
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	names, err := dir.Readdirnames(-1)
	dir.Close()
	if err != nil {
		return nil, err
	}
	children, stats := map[int][]int{}, map[int]stat{}
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		if st, ok := readStat(pid); ok && st.tty == top.tty {
			stats[pid] = st
			children[st.ppid] = append(children[st.ppid], pid)
		}
	}
	boot := bootTime()
	var out []Proc
	seen := map[int]bool{root: true}
	for queue := children[root]; len(queue) > 0; {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue // a pid reused while /proc was read
		}
		seen[pid] = true
		queue = append(queue, children[pid]...)
		argv, err := args(pid)
		if err != nil {
			continue
		}
		cwd, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
		st := stats[pid]
		out = append(out, Proc{
			PID: pid, PPID: st.ppid, Cwd: cwd,
			Args:       argv,
			Started:    boot.Add(time.Duration(st.ticks) * (time.Second / 100)),
			Foreground: st.pgrp == st.tpgid,
		})
	}
	return out, nil
}

func args(pid int) ([]string, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("termprocs: no command line")
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00"), nil
}

func bootTime() time.Time {
	raw, _ := os.ReadFile("/proc/stat")
	for _, line := range strings.Split(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return time.Unix(n, 0)
		}
	}
	return time.Time{}
}
