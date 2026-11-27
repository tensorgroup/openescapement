package releasecheck

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// goreleaserVersion is the one exact GoReleaser version every file must name.
const goreleaserVersion = "v2.20.2"

const slsaGenerator = "slsa-framework/slsa-github-generator/.github/workflows/generator_generic_slsa3.yml@v2.1.0"

const root = "../../"

func readRoot(t *testing.T, rel string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// goDirective returns the version in go.mod's go directive.
func goDirective(t *testing.T) string {
	t.Helper()
	mod, ok := readRoot(t, "go.mod")
	if !ok {
		t.Fatal("go.mod missing")
	}
	m := regexp.MustCompile(`(?m)^go\s+(\S+)\s*$`).FindStringSubmatch(mod)
	if m == nil {
		t.Fatal("no go directive in go.mod")
	}
	return m[1]
}

// workflowFiles returns path -> content for every workflow file.
func workflowFiles(t *testing.T) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no workflow files found (err %v)", err)
	}
	out := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.ToSlash(strings.TrimPrefix(p, root))] = string(b)
	}
	return out
}

func TestGoToolchainMatchesGoMod(t *testing.T) {
	want := "GOTOOLCHAIN: go" + goDirective(t)
	for name, body := range workflowFiles(t) {
		if !strings.Contains(body, want) {
			t.Errorf("%s lacks %q", name, want)
		}
	}
}

func TestGoReleaserPinnedExact(t *testing.T) {
	versionLine := regexp.MustCompile(`(?m)^\s*version:\s*"?([^"\n]+?)"?\s*$`)
	checked := 0
	for name, body := range workflowFiles(t) {
		// Only the goreleaser-action's own version input counts here.
		for _, blk := range strings.Split(body, "- ")[1:] {
			if !strings.Contains(blk, "goreleaser/goreleaser-action@") {
				continue
			}
			m := versionLine.FindStringSubmatch(blk)
			if m == nil || m[1] != goreleaserVersion {
				t.Errorf("%s: goreleaser version %v, want %s", name, m, goreleaserVersion)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Error("found no goreleaser-action step")
	}
	if cfg, ok := readRoot(t, ".goreleaser.yaml"); ok {
		if strings.Contains(cfg, "goreleaser/v2@latest") || !strings.Contains(cfg, "goreleaser/v2@"+goreleaserVersion) {
			t.Errorf(".goreleaser.yaml header comment must name goreleaser/v2@%s", goreleaserVersion)
		}
	} else {
		t.Error(".goreleaser.yaml missing")
	}
	if got := reproduceVar(t, "GORELEASER_VERSION"); got != goreleaserVersion {
		t.Errorf("tools/reproduce.sh GORELEASER_VERSION=%q, want %q", got, goreleaserVersion)
	}
}

func TestGoVersionAgrees(t *testing.T) {
	want := goDirective(t)
	re := regexp.MustCompile(`GOTOOLCHAIN:\s*go(\S+)`)
	for name, body := range workflowFiles(t) {
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			if m[1] != want {
				t.Errorf("%s: GOTOOLCHAIN go%s, go.mod %s", name, m[1], want)
			}
		}
	}
	if got := reproduceVar(t, "GO_VERSION"); got != want {
		t.Errorf("tools/reproduce.sh GO_VERSION=%q, go.mod %s", got, want)
	}
}

// reproduceVar returns the value of the one top-level NAME=value line in
// tools/reproduce.sh. The file is mandatory: the release gate depends on it.
func reproduceVar(t *testing.T, name string) string {
	t.Helper()
	sh, ok := readRoot(t, "tools/reproduce.sh")
	if !ok {
		t.Fatal("tools/reproduce.sh missing")
	}
	ms := regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(name)+`=(.*)$`).FindAllStringSubmatch(sh, -1)
	if len(ms) != 1 {
		t.Fatalf("tools/reproduce.sh: want exactly one %s= line, found %d", name, len(ms))
	}
	return ms[0][1]
}

func TestUsesPinnedBySHA(t *testing.T) {
	sha := regexp.MustCompile(`@[0-9a-f]{40}$`)
	uses := regexp.MustCompile(`^\s*(?:-\s+)?uses:\s*(\S+)`)
	files := workflowFiles(t)
	action, ok := readRoot(t, "action.yml")
	if !ok {
		t.Fatal("action.yml missing")
	}
	files["action.yml"] = action
	for name, body := range files {
		for _, line := range strings.Split(body, "\n") {
			m := uses.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if m[1] == slsaGenerator || sha.MatchString(m[1]) {
				continue
			}
			t.Errorf("%s: not pinned by SHA: %s", name, strings.TrimSpace(line))
		}
	}
}

func TestVulnJobPresent(t *testing.T) {
	files := workflowFiles(t)
	for _, name := range []string{".github/workflows/ci.yml", ".github/workflows/release.yml"} {
		body := files[name]
		if !strings.Contains(body, "go -C tools run ./vulngate ..") {
			t.Errorf("%s does not run tools/vulngate", name)
		}
		if !strings.Contains(body, "go -C tools test ./...") {
			t.Errorf("%s does not test the tools module", name)
		}
	}
	ci := files[".github/workflows/ci.yml"]
	if !strings.Contains(ci, `cron: "17 6 * * 1"`) {
		t.Error("ci.yml lacks the weekly vuln schedule")
	}
	if !strings.Contains(ci, "Weekly govulncheck failed") {
		t.Error("ci.yml lacks the weekly failure issue step")
	}
	if _, ok := readRoot(t, "govulncheck.allow"); !ok {
		t.Error("govulncheck.allow missing")
	}
}

// TestReleaseNeedsReproduce guards the release gate: the job that publishes
// must wait for both rebuilds and for the job that compares them.
func TestReleaseNeedsReproduce(t *testing.T) {
	body, ok := readRoot(t, ".github/workflows/release.yml")
	if !ok {
		t.Fatal("release.yml missing")
	}
	var wf struct {
		Jobs map[string]struct {
			Needs yaml.Node `yaml:"needs"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(body), &wf); err != nil {
		t.Fatal(err)
	}
	job, ok := wf.Jobs["goreleaser"]
	if !ok {
		t.Fatal("release.yml has no goreleaser job")
	}
	var needs []string
	switch job.Needs.Kind {
	case yaml.ScalarNode:
		needs = []string{job.Needs.Value}
	case yaml.SequenceNode:
		if err := job.Needs.Decode(&needs); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"reproduce", "reproduce-compare"} {
		found := false
		for _, n := range needs {
			if n == want {
				found = true
			}
		}
		if !found {
			t.Errorf("goreleaser job needs %v, want it to include %q", needs, want)
		}
	}
	for _, want := range []string{"reproduce", "reproduce-compare"} {
		if _, ok := wf.Jobs[want]; !ok {
			t.Errorf("release.yml has no %s job", want)
		}
	}
}

// TestReleaseStaysDraftUntilChecked guards the two settings that keep
// GoReleaser from publishing anything before the workflow's binary diff:
// the release starts as a draft, and the cask is never pushed by GoReleaser
// (v2.20.2 pushes a cask even for a draft release).
func TestReleaseStaysDraftUntilChecked(t *testing.T) {
	body, ok := readRoot(t, ".goreleaser.yaml")
	if !ok {
		t.Fatal(".goreleaser.yaml missing")
	}
	var cfg struct {
		Release struct {
			Draft *bool `yaml:"draft"`
		} `yaml:"release"`
		Casks []struct {
			Name       string  `yaml:"name"`
			SkipUpload *string `yaml:"skip_upload"`
		} `yaml:"homebrew_casks"`
	}
	if err := yaml.Unmarshal([]byte(body), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Release.Draft == nil || !*cfg.Release.Draft {
		t.Error(".goreleaser.yaml: release.draft must be true")
	}
	if len(cfg.Casks) == 0 {
		t.Error(".goreleaser.yaml: no homebrew_casks entry to check")
	}
	for _, c := range cfg.Casks {
		if c.SkipUpload == nil || *c.SkipUpload != "true" {
			t.Errorf(".goreleaser.yaml: cask %q skip_upload must be true", c.Name)
		}
	}
}
