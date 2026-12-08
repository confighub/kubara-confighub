// Package agentmode checks the cub commands a script runs, or tells a person
// to run, against the flags cub requires of an agent.
//
// From ConfigHub v0.11.31, with CONFIGHUB_AGENT set, cub refuses a write that
// does not say why it is made: unit create, unit update and variant create
// without --change-desc, a token or key without --description, and so on.
// Agents run the scripts cub kubara writes, so each of those writes has to
// carry the flag, and so does each command a script prints for someone to run.
package agentmode

import (
	"regexp"
	"strings"
)

// Required is every command cub v0.11.33 marks requireForAgents, with the
// flag it requires. It is cub's own list: with CONFIGHUB_AGENT set, the help
// of each says "(required when CONFIGHUB_AGENT is set)" beside the flag.
// function do and function exec require it only when a function they run is
// mutating; a script is held to it always.
var Required = map[string]string{
	"unit create":                 "--change-desc",
	"unit update":                 "--change-desc",
	"unit revert":                 "--change-desc",
	"unit set-guard":              "--change-desc",
	"unit set-protection":         "--change-desc",
	"variant create":              "--change-desc",
	"variant upload":              "--change-desc",
	"variant revert":              "--change-desc",
	"variant demote":              "--change-desc",
	"function set":                "--change-desc",
	"function do":                 "--change-desc",
	"function exec":               "--change-desc",
	"draft create":                "--change-desc",
	"k8s refresh":                 "--change-desc",
	"k8s appconfig extract":       "--change-desc",
	"invocation invoke set":       "--change-desc",
	"invocation invoke-set":       "--change-desc",
	"serviceaccount token create": "--description",
	"serviceaccount key add":      "--description",
	"trigger create":              "--description",
	"changeset create":            "--description",
	"changeorder create":          "--description",
	"attribute create":            "--description",
}

var cubCall = regexp.MustCompile(`\bcub ([a-z][a-z0-9-]* [a-z][a-z0-9-]*(?: [a-z][a-z0-9-]*)?)`)

// Missing returns each command in script that runs, or tells a person to run,
// a cub write without the flag an agent has to give it. A line ending in a
// backslash continues on the next, as in a shell. Comments are skipped, and so
// are --help and --dry-run, which write nothing.
func Missing(script string) []string {
	var bad []string
	for _, l := range joinContinued(script) {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		for _, m := range cubCall.FindAllStringSubmatchIndex(l, -1) {
			words := l[m[2]:m[3]]
			flag, ok := Required[words]
			end := m[1]
			if !ok {
				f := strings.Fields(words)
				if len(f) < 3 {
					continue
				}
				two := strings.Join(f[:2], " ")
				if flag, ok = Required[two]; !ok {
					continue
				}
				end = m[2] + len(two)
			}
			// The rest of this command: up to the next ; or | or &.
			rest := l[end:]
			if i := strings.IndexAny(rest, ";|&"); i >= 0 {
				rest = rest[:i]
			}
			if strings.Contains(rest, "--help") || strings.Contains(rest, "--dry-run") {
				continue
			}
			if !hasFlag(rest, flag) {
				bad = append(bad, strings.TrimSpace(l))
			}
		}
	}
	return bad
}

func hasFlag(rest, flag string) bool {
	return strings.Contains(rest, flag+" ") || strings.Contains(rest, flag+"=") ||
		strings.HasSuffix(strings.TrimRight(rest, `"' `), flag)
}

func joinContinued(script string) []string {
	var out []string
	var cur strings.Builder
	for _, l := range strings.Split(script, "\n") {
		if cur.Len() > 0 {
			l = strings.TrimLeft(l, " \t")
		}
		if t := strings.TrimRight(l, " "); strings.HasSuffix(t, `\`) {
			cur.WriteString(strings.TrimRight(strings.TrimSuffix(t, `\`), " "))
			cur.WriteString(" ")
			continue
		}
		cur.WriteString(l)
		out = append(out, cur.String())
		cur.Reset()
	}
	return out
}

// Shell returns the shell in a Markdown document: the body of each fenced
// block marked sh, bash or shell.
func Shell(markdown string) string {
	var b strings.Builder
	in := false
	for _, l := range strings.Split(markdown, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case !in && (t == "```sh" || t == "```bash" || t == "```shell"):
			in = true
		case in && strings.HasPrefix(t, "```"):
			in = false
		case in:
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}
