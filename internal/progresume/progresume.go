// Package progresume reads the Program Resume Protocol (OSC 7577): a program
// tells its terminal the command that brings it back. gg takes from it which
// conversation an agent holds and never runs the command. Pure: no I/O, no
// clock. DAG leaf, stdlib only.
package progresume

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TokenEnv hands the terminal's token to the program: a report signed with it
// comes from something the terminal started, not from text that passes through.
const TokenEnv = "OSC7577_TOKEN"

// MaxPayload bounds what follows "7577;" (the protocol asks for 2048 at least).
const MaxPayload = 4096

// Command is one report; without Argv the program took its command back.
type Command struct {
	PID  int
	Time int64 // seconds since the epoch
	Argv []string
	Cwd  string
}

// Parse reads what follows "7577;". ok=false: not signed with token, or not a
// report as the protocol writes it.
func Parse(payload, token string) (Command, bool) {
	body, mac, signed := strings.Cut(payload, ":mac=")
	if !signed || token == "" || len(payload) > MaxPayload {
		return Command{}, false
	}
	sum := sha256.Sum256([]byte(body + ":" + token))
	if subtle.ConstantTimeCompare([]byte(mac), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return Command{}, false
	}
	keys := map[string]string{}
	for _, pair := range strings.Split(body, ":") {
		k, v, ok := strings.Cut(pair, "=")
		if _, twice := keys[k]; !ok || twice {
			return Command{}, false
		}
		keys[k] = v
	}
	if _, ok := keys["need"]; ok {
		return Command{}, false // of a later version of the protocol
	}
	var c Command
	pid, err := strconv.Atoi(keys["pid"])
	at, terr := strconv.ParseInt(keys["time"], 10, 64)
	if err != nil || terr != nil || pid <= 0 || at <= 0 {
		return Command{}, false
	}
	c.PID, c.Time = pid, at
	argv, runs := keys["argv"]
	clear, cleared := keys["clear"]
	if cleared && !runs && clear == "1" {
		return c, true
	}
	if cleared || !runs {
		return Command{}, false
	}
	for _, a := range strings.Split(argv, ",") {
		s, ok := text(a)
		if !ok {
			return Command{}, false
		}
		c.Argv = append(c.Argv, s)
	}
	cwd, ok := text(keys["cwd"])
	if !ok || c.Argv[0] == "" {
		return Command{}, false
	}
	c.Cwd = cwd
	return c, true
}

func text(b64 string) (string, bool) {
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(b64, "="))
	if err != nil || !utf8.Valid(raw) || strings.ContainsFunc(string(raw), unicode.IsControl) {
		return "", false
	}
	return string(raw), true
}
