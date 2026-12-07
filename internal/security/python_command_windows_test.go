//go:build windows

package security

import (
	"os"
	"path/filepath"
	"testing"
)

func pythonRewriteFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "python home")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir fixture: %v", err)
	}
	python := filepath.Join(dir, "python.exe")
	if err := os.WriteFile(python, []byte("stub"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	t.Setenv("CYBERSTRIKE_PYTHON", python)
	return python, `"` + python + `"`
}

func TestRewritePythonCommand(t *testing.T) {
	_, q := pythonRewriteFixture(t)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"bare python", `python -c "print(1)"`, q + ` -c "print(1)"`},
		{"python3", `python3 x.py`, q + ` x.py`},
		{"python.exe", `python.exe x.py`, q + ` x.py`},
		{"python3.12", `python3.12 x.py`, q + ` x.py`},
		{"py -3", `py -3 x.py`, q + ` x.py`},
		{"py -3.12", `py -3.12 x.py`, q + ` x.py`},
		{"py -3 -m", `py -3 -m pip --version`, q + ` -m pip --version`},
		{"py -2 untouched", `py -2 x.py`, `py -2 x.py`},
		{"quoted launcher", `"python" x.py`, q + ` x.py`},
		{"after and", `echo hi && python x.py`, `echo hi && ` + q + ` x.py`},
		{"after pipe", `type a | python x.py`, `type a | ` + q + ` x.py`},
		{"two commands", `python a.py && python b.py`, q + ` a.py && ` + q + ` b.py`},
		{"cmd wrapper", `cmd /d /c python x.py`, `cmd /d /c ` + q + ` x.py`},
		{"env assignment", `FOO=1 python x.py`, `FOO=1 ` + q + ` x.py`},
		{"argument untouched", `pip install python-dotenv`, `pip install python-dotenv`},
		{"echo untouched", `echo python`, `echo python`},
		{"quoted argument untouched", `python -c "print('python')"`, q + ` -c "print('python')"`},
		{"explicit path untouched", `.\python\python.exe x.py`, `.\python\python.exe x.py`},
		{"python2 untouched", `python2 x.py`, `python2 x.py`},
		{"venv untouched", `venv\Scripts\activate && python x.py`, `venv\Scripts\activate && python x.py`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := RewritePythonCommand(tc.in); got != tc.want {
				t.Fatalf("RewritePythonCommand(%q)\n got %q\nwant %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRewritePythonCommandWithoutBundledPythonIsNoop(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing", "python.exe")
	t.Setenv("CYBERSTRIKE_PYTHON", missing)
	in := `python -c "print(1)"`
	if got := RewritePythonCommand(in); got != in {
		t.Fatalf("expected no rewrite, got %q", got)
	}
}
