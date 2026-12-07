package security

import (
	"runtime"
	"strings"
	"unicode"

	"cyberstrike-ai/internal/config"
)

// BundledPythonCommand returns the portable interpreter path when it can be
// found. It never returns "python3": on Windows that name often resolves to
// the Microsoft Store app-execution alias.
func BundledPythonCommand() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	return config.PortablePythonPath()
}

// RewritePythonCommand replaces command-position Python launchers with the
// bundled interpreter path. This covers agent exec/execute commands, the
// terminal API, and any tool that still carries a bare python/python3/py
// launcher. Arguments, file names and quoted strings are left untouched, and
// explicit virtualenv activation is respected so venv commands keep working.
func RewritePythonCommand(command string) string {
	if runtime.GOOS != "windows" || strings.TrimSpace(command) == "" {
		return command
	}
	python := BundledPythonCommand()
	if python == "" {
		return command
	}
	if commandActivatesPythonEnv(command) {
		return command
	}
	replacement := quoteCommandToken(python)

	var out strings.Builder
	cursor := 0
	for _, seg := range splitShellSegments(command) {
		start, end, ok := pythonSegmentReplacement(command, seg, replacement)
		if !ok {
			continue
		}
		out.WriteString(command[cursor:start])
		out.WriteString(replacement)
		cursor = end
	}
	if cursor == 0 {
		return command
	}
	out.WriteString(command[cursor:])
	return out.String()
}

// RewritePython3Command is kept for callers written before bare python/py were
// handled; it now rewrites every Python launcher, not only python3.
func RewritePython3Command(command string) string {
	return RewritePythonCommand(command)
}

func quoteCommandToken(path string) string {
	if strings.ContainsAny(path, " \t") {
		return `"` + path + `"`
	}
	return path
}

// commandActivatesPythonEnv reports whether the command explicitly switches to
// a virtualenv. Rewriting python there would bypass the venv on purpose, so the
// whole command is left to PATH resolution (the venv prepends itself).
func commandActivatesPythonEnv(command string) bool {
	lower := strings.ToLower(command)
	for _, marker := range []string{
		`\scripts\activate`,
		`/scripts/activate`,
		`/bin/activate`,
		"virtual_env",
		"python-envs",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

type shellSegment struct {
	start, end int
}

// splitShellSegments splits a command line at unquoted shell control operators.
func splitShellSegments(s string) []shellSegment {
	var segs []shellSegment
	start := 0
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && !inSingle {
			escaped = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			continue
		}
		switch c {
		case '\n', '\r', ';', '(', ')':
			segs = append(segs, shellSegment{start: start, end: i})
			start = i + 1
		case '&':
			j := i
			if i+1 < len(s) && s[i+1] == '&' {
				j = i + 1
			}
			segs = append(segs, shellSegment{start: start, end: i})
			start = j + 1
			i = j
		case '|':
			j := i
			if i+1 < len(s) && (s[i+1] == '|' || s[i+1] == '&') {
				j = i + 1
			}
			segs = append(segs, shellSegment{start: start, end: i})
			start = j + 1
			i = j
		}
	}
	segs = append(segs, shellSegment{start: start, end: len(s)})
	return segs
}

type shellToken struct {
	text       string // unquoted value
	start, end int    // raw span in the command
}

func scanShellTokens(s string, seg shellSegment) []shellToken {
	var tokens []shellToken
	i := seg.start
	for i < seg.end {
		for i < seg.end && unicode.IsSpace(rune(s[i])) {
			i++
		}
		if i >= seg.end {
			break
		}
		start := i
		var b strings.Builder
		inSingle, inDouble, escaped := false, false, false
		for i < seg.end {
			c := s[i]
			if escaped {
				b.WriteByte(c)
				escaped = false
				i++
				continue
			}
			if c == '\\' && !inSingle {
				escaped = true
				i++
				continue
			}
			if c == '\'' && !inDouble {
				inSingle = !inSingle
				i++
				continue
			}
			if c == '"' && !inSingle {
				inDouble = !inDouble
				i++
				continue
			}
			if !inSingle && !inDouble && unicode.IsSpace(rune(c)) {
				break
			}
			b.WriteByte(c)
			i++
		}
		tokens = append(tokens, shellToken{text: b.String(), start: start, end: i})
	}
	return tokens
}

func pythonSegmentReplacement(command string, seg shellSegment, replacement string) (int, int, bool) {
	tokens := scanShellTokens(command, seg)
	idx := firstCommandTokenIndex(tokens)
	if idx < 0 || idx >= len(tokens) {
		return 0, 0, false
	}
	name := strings.ToLower(strings.TrimSpace(tokens[idx].text))
	if isPythonLauncherName(name) {
		return tokens[idx].start, tokens[idx].end, true
	}
	if name != "py" && name != "py.exe" {
		return 0, 0, false
	}
	// py -3 / py -3.12 / py -3.12-64: replace the launcher and its version
	// selector with the bundled interpreter. py -2 must stay untouched.
	end := tokens[idx].end
	for j := idx + 1; j < len(tokens); j++ {
		sel := strings.ToLower(tokens[j].text)
		if strings.HasPrefix(sel, "-2") {
			return 0, 0, false
		}
		if !isPy3VersionSelector(sel) {
			break
		}
		end = tokens[j].end
	}
	return tokens[idx].start, end, true
}

func firstCommandTokenIndex(tokens []shellToken) int {
	idx := 0
	for idx < len(tokens) {
		if strings.TrimSpace(tokens[idx].text) == "" {
			idx++
			continue
		}
		switch strings.ToLower(strings.TrimSpace(tokens[idx].text)) {
		case "@":
			idx++
		case "call":
			idx++
		case "start":
			idx++
			for idx < len(tokens) && (strings.TrimSpace(tokens[idx].text) == "" || strings.HasPrefix(tokens[idx].text, "/")) {
				idx++
			}
		case "time", "nohup", "exec", "command", "sudo":
			idx++
		case "cmd", "cmd.exe":
			j := idx + 1
			for j < len(tokens) && strings.HasPrefix(tokens[j].text, "/") {
				flag := strings.ToLower(tokens[j].text)
				j++
				if flag == "/c" || flag == "/k" {
					return j
				}
			}
			return -1
		case "powershell", "powershell.exe", "pwsh", "pwsh.exe":
			j := idx + 1
			for j < len(tokens) {
				flag := strings.ToLower(tokens[j].text)
				if flag == "-command" || flag == "-c" || flag == "/c" {
					return j + 1
				}
				if !strings.HasPrefix(flag, "-") {
					return -1
				}
				j++
			}
			return -1
		default:
			if isEnvAssignment(tokens[idx].text) {
				idx++
				continue
			}
			return idx
		}
	}
	return -1
}

func isPythonLauncherName(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".exe")
	if name == "python" || name == "python3" {
		return true
	}
	if !strings.HasPrefix(name, "python3.") {
		return false
	}
	minor := strings.TrimPrefix(name, "python3.")
	if minor == "" {
		return false
	}
	for _, r := range minor {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isPy3VersionSelector(sel string) bool {
	sel = strings.ToLower(strings.TrimSpace(sel))
	if !strings.HasPrefix(sel, "-3") {
		return false
	}
	rest := strings.TrimPrefix(sel, "-3")
	if rest == "" || rest == "-32" || rest == "-64" || rest == "-arm64" {
		return true
	}
	if !strings.HasPrefix(rest, ".") {
		return false
	}
	rest = strings.TrimPrefix(rest, ".")
	digits := rest
	if idx := strings.IndexByte(rest, '-'); idx >= 0 {
		switch rest[idx:] {
		case "-32", "-64", "-arm64":
		default:
			return false
		}
		digits = rest[:idx]
	}
	if digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isEnvAssignment(token string) bool {
	idx := strings.IndexByte(token, '=')
	if idx <= 0 {
		return false
	}
	name := token[:idx]
	for i, r := range name {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}
