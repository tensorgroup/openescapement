package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
)

// overrideInitInput makes init see a terminal that would answer yes to the
// placement gate and the position question.
func overrideInitInput(t *testing.T) {
	t.Helper()
	old := initInput
	initInput = func() (io.Reader, bool) { return strings.NewReader("y\na\n"), true }
	t.Cleanup(func() { initInput = old })
}

func TestInitJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	overrideInitInput(t)
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "config", "user.email", "t@e.com")
	gitIn(t, root, "config", "user.name", "T")
	gitIn(t, root, "config", "commit.gpgsign", "false")
	const claude = "# Team notes\n\nOur build uses pnpm.\n"
	writeFiles(t, root, map[string]string{"CLAUDE.md": claude})
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "x")

	stdout, stderr, code := runSplit(t, root, "init", "--json")
	if code != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "Initialized") {
		t.Errorf("stdout has human text:\n%s", stdout)
	}
	v := decodeOnlyObject(t, stdout)
	if v["schema"] != float64(1) || v["command"] != "init" || v["config"] != ".escapement/config.json" {
		t.Errorf("header fields wrong: %v", v)
	}
	got, _ := json.Marshal(v["targets"])
	if string(got) != `["claude","rules"]` {
		t.Errorf("targets = %s", got)
	}
	got, _ = json.Marshal(v["detected"])
	if string(got) != `[{"path":"CLAUDE.md","target":"claude"}]` {
		t.Errorf("detected = %s", got)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	wrote, _ := json.Marshal(cfg.Targets)
	if string(wrote) != string(mustJSON(t, v["targets"])) {
		t.Errorf("targets %s differ from config.json targets %s", mustJSON(t, v["targets"]), wrote)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md")); string(b) != claude {
		t.Errorf("CLAUDE.md changed:\n%s", b)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestInitJSONEmptyRepo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	stdout, _, code := runSplit(t, root, "init", "--json")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	for _, want := range []string{`"targets": []`, `"detected": []`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %s:\n%s", want, stdout)
		}
	}
	decodeOnlyObject(t, stdout)
	b, _ := os.ReadFile(config.Path(root))
	if strings.Contains(string(b), `"targets"`) {
		t.Errorf("config.json has a targets key:\n%s", b)
	}
}

func TestUpdateJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repo := newPackRepo(t, "1.0.0")
	publishV2(t, repo)
	root := newGoverned(t, repo, "v1.0.0")
	runEsc(t, root, "sync")
	writeFiles(t, root, map[string]string{".escapement/update-log.jsonl": overdueLog})
	overrideMaybe(t, true, "y\n")

	var out, errOut bytes.Buffer
	code := Run(root, []string{"update", "--ref", "v2.0.0", "--json"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errOut.String())
	}
	src := "file://" + repo + "//org"
	want, _ := json.Marshal(map[string]any{"schema": 1, "command": "update", "source": src, "from": "v1.0.0", "to": "v2.0.0"})
	var gotV, wantV map[string]any
	if err := json.Unmarshal(out.Bytes(), &gotV); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out.String())
	}
	if err := json.Unmarshal(want, &wantV); err != nil {
		t.Fatal(err)
	}
	if string(mustJSON(t, gotV)) != string(mustJSON(t, wantV)) {
		t.Errorf("stdout = %s, want %s", out.String(), want)
	}
	decodeOnlyObject(t, out.String())
	cfg, err := config.Load(root)
	if err != nil || cfg.Packs[0].Ref != "v2.0.0" {
		t.Errorf("config pin = %v (err %v), want v2.0.0", cfg, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".escapement", "update-log.jsonl")); string(b) != overdueLog {
		t.Errorf("update log changed, so the check ran:\n%s", b)
	}
}

// TestJSONConsumedFlagValues (R7): a --json that the flag package consumes
// as a value is a value, not JSON mode.
func TestJSONConsumedFlagValues(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	overrideMaybe(t, false, "")
	cases := []struct {
		name string
		args []string
		json bool
		kind string
	}{
		{"source then ref", []string{"update", "--source", "--json", "--ref", "v2"}, false, ""},
		{"ref then source", []string{"update", "--ref", "v2", "--source", "--json"}, false, ""},
		{"json as ref", []string{"update", "--ref", "--json"}, false, ""},
		{"json mode plus ref --json", []string{"update", "--json", "--ref", "--json"}, true, "fetch"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := setupGovernedRepo(t)
			stdout, stderr, code := runSplit(t, root, c.args...)
			if code != 4 {
				t.Fatalf("exit %d, want 4\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			if !c.json {
				if strings.Contains(stdout, `"error"`) {
					t.Errorf("stdout has an error object in human mode:\n%s", stdout)
				}
				if !strings.Contains(stderr, "esc: ") {
					t.Errorf("stderr lacks the esc: line:\n%s", stderr)
				}
				return
			}
			body := errorBodyOf(t, decodeOnlyObject(t, stdout))
			if body["kind"] != c.kind {
				t.Errorf("kind = %v, want %s (detail %v)", body["kind"], c.kind, body["detail"])
			}
			noEscLine(t, stderr)
		})
	}
}

// TestJSONHelpIsUsageObject: -h with --json gives a usage object, not the
// flag listing.
func TestJSONHelpIsUsageObject(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, c := range []struct {
		args []string
		exit int
	}{
		{[]string{"init", "--json", "-h"}, 2},
		{[]string{"sync", "-h", "--json"}, 2},
		{[]string{"status", "-h", "--json"}, 2},
		{[]string{"update", "--json", "-h"}, 4},
	} {
		stdout, stderr, code := runSplit(t, t.TempDir(), c.args...)
		if code != c.exit {
			t.Errorf("%v: exit %d, want %d", c.args, code, c.exit)
		}
		if body := errorBodyOf(t, decodeOnlyObject(t, stdout)); body["kind"] != "usage" {
			t.Errorf("%v: kind %v", c.args, body["kind"])
		}
		if stderr != "" {
			t.Errorf("%v: stderr %q", c.args, stderr)
		}
	}
}

// TestInitJSONSymlinkNoticeQuiet: in --json mode the scaffold symlink notice
// does not go to stderr; stderr stays empty.
func TestInitJSONSymlinkNoticeQuiet(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".escapement"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "signers"), filepath.Join(root, ".escapement", "allowed_signers")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	stdout, stderr, code := runSplit(t, root, "init", "--json")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	decodeOnlyObject(t, stdout)
	if stderr != "" {
		t.Errorf("stderr is not empty in --json mode:\n%s", stderr)
	}
}
