package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/render"
)

const skillsAddedLine = "Added the esc skills (builtin:esc). `esc sync` writes them to .claude/skills.\n"

// noTTY makes init see a non-interactive stdin, whatever the test process
// has on its own stdin.
func noTTY(t *testing.T) {
	t.Helper()
	old := initInput
	initInput = func() (io.Reader, bool) { return strings.NewReader(""), false }
	t.Cleanup(func() { initInput = old })
}

// ttyMustNotBeRead fails the test if init consults the interactive seam.
func ttyMustNotBeRead(t *testing.T) {
	t.Helper()
	old := initInput
	initInput = func() (io.Reader, bool) {
		t.Error("init consulted the interactive seam")
		return strings.NewReader("y\ny\na\n"), true
	}
	t.Cleanup(func() { initInput = old })
}

// notARepo makes root a directory git does not find a repository for, even
// when the test temp dir sits under a git work tree.
func notARepo(t *testing.T, root string) {
	t.Helper()
	ceiling, err := filepath.EvalSymlinks(filepath.Dir(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", ceiling)
}

// committedRepo makes root a git repo with files committed.
func committedRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, files)
	initGitRepo(t, root)
	commitAll(t, root, "init")
	return root
}

func loadPacks(t *testing.T, root string) []config.PackRef {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Packs
}

func isBuiltinOnly(packs []config.PackRef) bool {
	return len(packs) == 1 && packs[0].Source == config.BuiltinSource && packs[0].Ref == ""
}

func TestInitWithSkillsGreenfield(t *testing.T) {
	noTTY(t)
	root := t.TempDir()
	code, out := run(t, root, "init", "--with-skills")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	raw, err := os.ReadFile(config.Path(root))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if got := string(mustJSON(t, doc["packs"])); got != `[{"source":"builtin:esc"}]` {
		t.Errorf("packs = %s, want [{\"source\":\"builtin:esc\"}]\n%s", got, raw)
	}
	if strings.Contains(string(raw), `"ref"`) || strings.Contains(string(raw), `"targets"`) {
		t.Errorf("config.json has a ref or targets key:\n%s", raw)
	}
	want := "Initialized " + config.Path(root) + "\n" + skillsAddedLine
	if !strings.HasPrefix(out, want) {
		t.Errorf("output =\n%q\nwant prefix\n%q", out, want)
	}
}

func TestInitWithSkillsAddsSkillsTarget(t *testing.T) {
	noTTY(t)
	root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
	if code, out := run(t, root, "init", "--with-skills"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Targets, ","); got != "claude,skills,rules" {
		t.Errorf("targets = %s, want claude,skills,rules", got)
	}
	if !isBuiltinOnly(cfg.Packs) {
		t.Errorf("packs = %+v, want only builtin:esc", cfg.Packs)
	}
}

func TestInitWithSkillsKeepsSkillsTarget(t *testing.T) {
	noTTY(t)
	root := committedRepo(t, map[string]string{
		"CLAUDE.md":                 "# P\n\nrules\n",
		".claude/skills/x/SKILL.md": "---\nname: x\n---\n",
	})
	if code, out := run(t, root, "init", "--with-skills"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tg := range cfg.Targets {
		if tg == "skills" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("targets = %v, want skills exactly once", cfg.Targets)
	}
}

// Without the flag and without a TTY, init adds nothing and prints exactly
// what it printed before this task.
func TestInitNonTTYWithoutFlagAddsNothing(t *testing.T) {
	noTTY(t)
	for _, files := range []map[string]string{nil, {"CLAUDE.md": "# P\n\nrules\n"}} {
		root := t.TempDir()
		writeFiles(t, root, files)
		code, out := run(t, root, "init")
		if code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		if p := loadPacks(t, root); len(p) != 0 {
			t.Errorf("packs = %+v, want []", p)
		}
		var want string
		if len(files) == 0 {
			want = "Initialized " + config.Path(root) + "\nAdd pack sources to the config, then run `esc sync`.\n"
		} else {
			want = "Initialized " + config.Path(root) + "\n\n" +
				"Found CLAUDE.md (3 lines).\n\n" +
				"`esc sync` will insert a managed block at the top of CLAUDE.md. Your current content is preserved byte for byte and reported as a local amendment.\n\n" +
				"To place the block somewhere else, put " + render.Placeholder + " where you want it before syncing.\n"
		}
		if out != want {
			t.Errorf("output =\n%q\nwant\n%q", out, want)
		}
	}
}

func TestInitTTYSkillsQuestion(t *testing.T) {
	const intro = "esc can add three skills to this repo: esc-setup, esc-configure, and esc-maintain. They let a coding agent run esc for you, and esc sync keeps them current.\n"
	const prompt = "Add the esc skills to this repo? [y/N] "
	for _, detected := range []bool{false, true} {
		for _, tc := range []struct {
			input string
			want  bool
		}{{"y\n", true}, {"yes\n", true}, {"\n", false}, {"n\n", false}, {"", false}, {"maybe\n", false}} {
			t.Run(fmt.Sprintf("detected=%v/%q", detected, tc.input), func(t *testing.T) {
				var root string
				if detected {
					// A declined placement gate follows the skills answer.
					root = committedRepo(t, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
					fakeStdin(t, tc.input+"n\n")
				} else {
					root = t.TempDir()
					fakeStdin(t, tc.input)
				}
				code, out := run(t, root, "init")
				if code != 0 {
					t.Fatalf("exit %d:\n%s", code, out)
				}
				if !strings.HasPrefix(out, intro+prompt) {
					t.Errorf("output does not open with the question:\n%q", out)
				}
				if got := isBuiltinOnly(loadPacks(t, root)); got != tc.want {
					t.Errorf("builtin added = %v, want %v", got, tc.want)
				}
				if got := strings.Contains(out, skillsAddedLine); got != tc.want {
					t.Errorf("added line printed = %v, want %v:\n%s", got, tc.want, out)
				}
			})
		}
	}
}

// One reader serves every question: answers that arrive together are not
// lost between the skills question and the placement questions.
func TestInitTTYOneReaderForAllQuestions(t *testing.T) {
	root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
	fakeStdin(t, "y\ny\ne\n")
	code, out := run(t, root, "init")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !isBuiltinOnly(loadPacks(t, root)) {
		t.Errorf("skills not added:\n%s", out)
	}
	b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if string(b) != "# P\n\nrules\n"+render.Placeholder+"\n" {
		t.Errorf("CLAUDE.md = %q, want the marker at the end", b)
	}
}

func TestInitYesDeclinesSkills(t *testing.T) {
	ttyMustNotBeRead(t)
	root := t.TempDir()
	if code, out := run(t, root, "init", "--yes"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if p := loadPacks(t, root); len(p) != 0 {
		t.Errorf("--yes packs = %+v, want []", p)
	}
	root = t.TempDir()
	if code, out := run(t, root, "init", "--yes", "--with-skills"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !isBuiltinOnly(loadPacks(t, root)) {
		t.Errorf("--yes --with-skills did not add builtin:esc")
	}
}

func TestInitJSONWithSkills(t *testing.T) {
	ttyMustNotBeRead(t)
	for _, tc := range []struct {
		args []string
		want bool
	}{{[]string{"init", "--json", "--with-skills"}, true}, {[]string{"init", "--json"}, false}} {
		root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
		stdout, stderr, code := runSplit(t, root, tc.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d\n%s\n%s", tc.args, code, stdout, stderr)
		}
		if stderr != "" {
			t.Errorf("%v: stderr not empty:\n%s", tc.args, stderr)
		}
		if strings.Contains(stdout, "Add the esc skills") {
			t.Errorf("%v: prompted in JSON mode:\n%s", tc.args, stdout)
		}
		v := decodeOnlyObject(t, stdout)
		if v["skills"] != tc.want {
			t.Errorf("%v: skills = %v, want %v", tc.args, v["skills"], tc.want)
		}
		if got := string(mustJSON(t, v["marked"])); got != "[]" {
			t.Errorf("%v: marked = %s, want []", tc.args, got)
		}
		if got := isBuiltinOnly(loadPacks(t, root)); got != tc.want {
			t.Errorf("%v: builtin in config = %v, want %v", tc.args, got, tc.want)
		}
		if tc.want {
			if got := string(mustJSON(t, v["targets"])); got != `["claude","skills","rules"]` {
				t.Errorf("targets = %s", got)
			}
		}
	}
}

func markerRepo(t *testing.T) string {
	t.Helper()
	root := committedRepo(t, map[string]string{
		"CLAUDE.md": "# P\n\nrules\n",
		"AGENTS.md": "# A\n\nrules\n",
	})
	writeFiles(t, root, map[string]string{
		"AGENTS.md": "# A\n\nrules\nedited\n",
		"GEMINI.md": "# G\n\nrules\n",
	})
	return root
}

func TestInitMarkerFlag(t *testing.T) {
	noTTY(t)
	root := markerRepo(t)
	stdout, stderr, code := runSplit(t, root, "init", "--json", "--marker", "above")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	v := decodeOnlyObject(t, stdout)
	if got := string(mustJSON(t, v["marked"])); got != `["CLAUDE.md"]` {
		t.Errorf("marked = %s, want [\"CLAUDE.md\"]", got)
	}
	if stderr != "" {
		t.Errorf("stderr not empty:\n%s", stderr)
	}
	for name, want := range map[string]string{
		"CLAUDE.md": render.Placeholder + "\n# P\n\nrules\n",
		"AGENTS.md": "# A\n\nrules\nedited\n",
		"GEMINI.md": "# G\n\nrules\n",
	} {
		if b, _ := os.ReadFile(filepath.Join(root, name)); string(b) != want {
			t.Errorf("%s = %q, want %q", name, b, want)
		}
	}

	// The human run names each skip reason.
	root = markerRepo(t)
	code, out := run(t, root, "init", "--marker", "end")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for _, want := range []string{
		"AGENTS.md: uncommitted changes",
		"GEMINI.md: not tracked by git",
		"CLAUDE.md: wrote " + render.Placeholder,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md")); string(b) != "# P\n\nrules\n"+render.Placeholder+"\n" {
		t.Errorf("CLAUDE.md = %q", b)
	}
}

// An ignored file has no git undo either: git status prints nothing for it,
// so only the tracked check keeps it out.
func TestInitMarkerSkipsIgnoredFile(t *testing.T) {
	noTTY(t)
	root := committedRepo(t, map[string]string{".gitignore": "GEMINI.md\n"})
	writeFiles(t, root, map[string]string{"GEMINI.md": "# G\n"})
	code, out := run(t, root, "init", "--marker", "above")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "GEMINI.md: not tracked by git") {
		t.Errorf("output lacks the skip reason:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "GEMINI.md")); string(b) != "# G\n" {
		t.Errorf("GEMINI.md changed: %q", b)
	}
}

func TestInitMarkerSkipsSymlinkedFile(t *testing.T) {
	noTTY(t)
	root := committedRepo(t, map[string]string{
		"CLAUDE.md": "# P\n\nrules\n",
		"real.md":   "# R\n",
	})
	if err := os.Remove(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, "real.md", filepath.Join(root, "CLAUDE.md"))
	code, out := run(t, root, "init", "--marker", "above")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "CLAUDE.md: not a regular file") {
		t.Errorf("output lacks the skip reason:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "real.md")); string(b) != "# R\n" {
		t.Errorf("the link target changed: %q", b)
	}
	if fi, err := os.Lstat(filepath.Join(root, "CLAUDE.md")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("CLAUDE.md is no longer a symlink (err %v)", err)
	}
}

func TestInitMarkerBadValue(t *testing.T) {
	ttyMustNotBeRead(t)
	root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n"})
	stdout, _, code := runSplit(t, root, "init", "--json", "--marker", "middle")
	if code != 2 {
		t.Fatalf("exit %d, want 2\n%s", code, stdout)
	}
	body := errorBodyOf(t, decodeOnlyObject(t, stdout))
	if body["kind"] != "usage" {
		t.Errorf("kind = %v, want usage", body["kind"])
	}
	if d, _ := body["detail"].(string); !strings.Contains(d, "above") || !strings.Contains(d, "end") {
		t.Errorf("detail %q does not name the valid values", d)
	}
	if _, err := os.Lstat(filepath.Join(root, ".escapement")); !os.IsNotExist(err) {
		t.Errorf(".escapement exists after a usage error (err %v)", err)
	}
	if code, out := run(t, root, "init", "--marker", "middle"); code != 2 {
		t.Errorf("human run exit %d, want 2:\n%s", code, out)
	}
}

func TestInitMarkerNeedsGit(t *testing.T) {
	ttyMustNotBeRead(t)
	for _, tc := range []struct {
		name, want string
		setup      func(t *testing.T, root string)
	}{
		{"plain dir", "not a git repository", notARepo},
		{"git missing", "git", func(t *testing.T, root string) { t.Setenv("PATH", t.TempDir()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"CLAUDE.md": "# P\n"})
			tc.setup(t, root)
			stdout, stderr, code := runSplit(t, root, "init", "--json", "--marker", "above")
			if code != 2 {
				t.Fatalf("exit %d, want 2\n%s\n%s", code, stdout, stderr)
			}
			body := errorBodyOf(t, decodeOnlyObject(t, stdout))
			if body["kind"] != "usage" {
				t.Errorf("kind = %v, want usage", body["kind"])
			}
			if d, _ := body["detail"].(string); !strings.Contains(d, tc.want) {
				t.Errorf("detail %q, want it to contain %q", d, tc.want)
			}
			if _, err := os.Lstat(filepath.Join(root, ".escapement")); !os.IsNotExist(err) {
				t.Errorf(".escapement exists after a usage error (err %v)", err)
			}
			if b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md")); string(b) != "# P\n" {
				t.Errorf("CLAUDE.md changed: %q", b)
			}
			if code, out := run(t, root, "init", "--marker", "end"); code != 2 || !strings.Contains(out, tc.want) {
				t.Errorf("human run exit %d, want 2 and %q:\n%s", code, tc.want, out)
			}
		})
	}
}

// The TTY path applies the same tracked check as the flag path.
func TestInitTTYSkipsUntrackedFile(t *testing.T) {
	root := committedRepo(t, map[string]string{"README.md": "x\n"})
	writeFiles(t, root, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
	fakeStdin(t, "n\ny\na\n")
	code, out := run(t, root, "init")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if strings.Contains(out, "Place the marker now?") {
		t.Errorf("an untracked file was offered:\n%s", out)
	}
	if !strings.Contains(out, "CLAUDE.md: not tracked by git") {
		t.Errorf("the skip reason is not printed:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md")); string(b) != "# P\n\nrules\n" {
		t.Errorf("CLAUDE.md changed: %q", b)
	}
}

func TestApplyMarkerDefaultRunsNoGit(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"CLAUDE.md": "# P\n"})
	t.Setenv("PATH", t.TempDir())
	var out bytes.Buffer
	marked, err := applyMarker(context.Background(), root, &out, []Detected{{Target: render.TargetClaude, Path: "CLAUDE.md"}}, placeDefault)
	if marked != nil || err != nil {
		t.Errorf("applyMarker(placeDefault) = %v, %v; want nil, nil", marked, err)
	}
	if out.Len() != 0 {
		t.Errorf("applyMarker(placeDefault) printed:\n%s", out.String())
	}
}

func TestMarkerEligibleOrder(t *testing.T) {
	root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n", "AGENTS.md": "# A\n"})
	writeFiles(t, root, map[string]string{"AGENTS.md": "# A\nedit\n", "GEMINI.md": "# G\n"})
	ctx := context.Background()
	for _, tc := range []struct {
		d      Detected
		ok     bool
		reason string
	}{
		{Detected{Target: render.TargetClaude, Path: "CLAUDE.md"}, true, ""},
		{Detected{Target: render.TargetAgents, Path: "AGENTS.md"}, false, "uncommitted changes"},
		{Detected{Target: render.TargetGemini, Path: "GEMINI.md"}, false, "not tracked by git"},
		{Detected{Target: render.TargetGovernance, Path: "GOVERNANCE.md"}, false, ""},
		{Detected{Target: render.TargetClaude, Path: "CLAUDE.md", HasBlock: true}, false, ""},
		{Detected{Target: render.TargetClaude, Path: "CLAUDE.md", HasPlaceholder: true}, false, ""},
		{Detected{Target: render.TargetClaude, Path: "CLAUDE.md", UnusablePlaceholder: true}, false, ""},
		{Detected{Target: render.TargetMCP, Path: ".mcp.json"}, false, ""},
	} {
		ok, reason, err := markerEligible(ctx, root, tc.d)
		if err != nil {
			t.Fatalf("%+v: %v", tc.d, err)
		}
		if ok != tc.ok || !strings.HasPrefix(reason, tc.reason) || (tc.reason == "" && reason != "") {
			t.Errorf("%+v: got %v %q, want %v %q", tc.d, ok, reason, tc.ok, tc.reason)
		}
	}
}

func TestInitOverExistingConfigStaysUsage4(t *testing.T) {
	ttyMustNotBeRead(t)
	root := t.TempDir()
	if code, out := run(t, root, "init", "--yes"); code != 0 {
		t.Fatalf("first init exit %d:\n%s", code, out)
	}
	before, _ := os.ReadFile(config.Path(root))
	stdout, _, code := runSplit(t, root, "init", "--json", "--with-skills")
	if code != 4 {
		t.Fatalf("exit %d, want 4\n%s", code, stdout)
	}
	body := errorBodyOf(t, decodeOnlyObject(t, stdout))
	if body["kind"] != "usage" {
		t.Errorf("kind = %v, want usage", body["kind"])
	}
	if d, _ := body["detail"].(string); !strings.Contains(d, "already exists") {
		t.Errorf("detail %q does not say the config already exists", d)
	}
	after, _ := os.ReadFile(config.Path(root))
	if !bytes.Equal(before, after) {
		t.Errorf("config.json changed:\n%s", after)
	}
}

// Moved here from Task 3: a greenfield init with the skills, then a sync,
// writes the three skill directories and the .escapement files, and nothing
// else (no managed block, no GOVERNANCE.md, no rule file).
func TestInitWithSkillsThenSyncWritesOnlySkills(t *testing.T) {
	noTTY(t)
	t.Setenv("ESC_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	if code, out := run(t, root, "init", "--with-skills"); code != 0 {
		t.Fatalf("init exit %d:\n%s", code, out)
	}
	if code, out := run(t, root, "sync"); code != 0 {
		t.Fatalf("sync exit %d:\n%s", code, out)
	}
	var top []string
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		top = append(top, e.Name())
	}
	sort.Strings(top)
	if got := strings.Join(top, ","); got != ".claude,.escapement" {
		t.Errorf("top-level entries = %s, want .claude,.escapement", got)
	}
	claude, err := os.ReadDir(filepath.Join(root, ".claude"))
	if err != nil {
		t.Fatal(err)
	}
	if len(claude) != 1 || claude[0].Name() != "skills" {
		t.Errorf(".claude holds %v, want only skills", claude)
	}
	skillDirs, err := os.ReadDir(filepath.Join(root, ".claude", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range skillDirs {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, ","); got != "esc-configure,esc-maintain,esc-setup" {
		t.Errorf("skill dirs = %s, want esc-configure,esc-maintain,esc-setup", got)
	}
	if code, out := run(t, root, "status", "--check"); code != 0 {
		t.Errorf("status --check exit %d:\n%s", code, out)
	}
}

// The line after the added line tells the next step: sync writes the
// skills, and a policy pack is optional. Without skills the base line stays.
func TestInitGreenfieldNextStepLine(t *testing.T) {
	noTTY(t)
	const base = "Add pack sources to the config, then run `esc sync`.\n"
	const withSkills = "Run `esc sync` to write them. Add pack sources to the config for policy.\n"
	root := t.TempDir()
	code, out := run(t, root, "init", "--with-skills")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if want := "Initialized " + config.Path(root) + "\n" + skillsAddedLine + withSkills; out != want {
		t.Errorf("with skills: output =\n%q\nwant\n%q", out, want)
	}
	root = t.TempDir()
	code, out = run(t, root, "init")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if want := "Initialized " + config.Path(root) + "\n" + base; out != want {
		t.Errorf("without skills: output =\n%q\nwant\n%q", out, want)
	}
}

func TestInitNotesNameAddedTargets(t *testing.T) {
	noTTY(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"init", "--with-skills"}, "targets lists what esc init found in this repo, plus what it added."},
		{[]string{"init"}, "targets lists what esc init found in this repo. Remove an entry to stop managing that target."},
	} {
		root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n"})
		if code, out := run(t, root, tc.args...); code != 0 {
			t.Fatalf("%v: exit %d:\n%s", tc.args, code, out)
		}
		cfg, err := config.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Notes != tc.want {
			t.Errorf("%v: notes = %q, want %q", tc.args, cfg.Notes, tc.want)
		}
	}
}

// Ctrl-D (EOF) at the skills question ends the TTY session: init adds no
// skills and asks no placement question.
func TestInitEOFAtSkillsQuestionEndsSession(t *testing.T) {
	for _, input := range []string{"", "y"} {
		t.Run(fmt.Sprintf("%q", input), func(t *testing.T) {
			root := committedRepo(t, map[string]string{"CLAUDE.md": "# P\n\nrules\n"})
			fakeStdin(t, input)
			code, out := run(t, root, "init")
			if code != 0 {
				t.Fatalf("exit %d:\n%s", code, out)
			}
			if strings.Contains(out, "Place the marker now?") {
				t.Errorf("the placement question was asked after EOF:\n%s", out)
			}
			if p := loadPacks(t, root); len(p) != 0 {
				t.Errorf("packs = %+v, want [] after EOF", p)
			}
			if b, _ := os.ReadFile(filepath.Join(root, "CLAUDE.md")); string(b) != "# P\n\nrules\n" {
				t.Errorf("CLAUDE.md changed: %q", b)
			}
		})
	}
}
