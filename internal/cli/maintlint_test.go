package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// This file is the lint for the maintainer skills (.claude/skills/esc-*,
// mirrored in .agents/skills). They tell an agent how to release, verify,
// triage, fuzz, and regenerate docs for this repo, so the lint holds them to
// the real repo: every path, workflow job, artifact, and fuzz target they
// quote must exist. Every command that writes beyond the machine (a push, a
// tag, a commit, a release edit, a workflow run, a GitHub API write) waits
// for the human's yes, and the commands that move or delete a tag, force a
// push, or hide a failure are banned outright. The stop lines are required
// word for word. It reuses the phase 4 helpers in skilllint_test.go for
// frontmatter, esc commands and flags, --force, style, and repeated fenced
// commands.
//
// Before every ban lookup, a token loses one pair of surrounding quotes, a
// bundle of short git flags (-uf) splits into one flag per letter, and an
// abbreviated long git option (--del) counts as the option it abbreviates.
// In a gh command, -R and --repo are removed wherever they stand.
//
// Known limits:
//   - A path or a write command in prose outside a code span is not checked.
//   - A code span that wraps across two lines is not read as code. Keep each
//     command in one code span on one line, or in a fenced block.
//   - A nested ~~~ or ``` fence and an indented code block read as prose,
//     as in phase 4.
//   - A command inside a string, such as sh -c '...', is not read.
//   - Some names are not checked: a path in a --x=... value, a quoted path,
//     a bare name with an extension not in pathExts, a plural "jobs", and a
//     Fuzz name in prose.
//   - A remote other than origin reads as a path: git log upstream/main
//     fails M1.
//   - The bare word esc in prose counts as an esc token in the same
//     segment as a --force.
//   - A git alias is refused only in -c and --config-env values. An alias
//     set by git config alias.*, by GIT_CONFIG_* variables, or through
//     include.path is not seen, so a later git <alias> line passes.
//   - The order check for the commit steps reads the Commands block only,
//     not the numbered Steps text.
//   - The --force exemption for <dir>/esc reads only the line, not the cwd
//     of the run. A <dir>/esc run whose cwd is this repo still passes, so
//     the skill must keep each such run in a cd to <dir>.

// maintainerSkills are the maintainer skills, by directory name.
var maintainerSkills = []string{"esc-release", "esc-verify-release", "esc-vuln-triage", "esc-fuzz", "esc-regen-docs"}

// maintainerDrafts are the skills not written yet. The lint and the mirror
// test skip a draft; each skill task deletes its key.
var maintainerDrafts = map[string]bool{}

// maintainerStopRules are the lines every maintainer skill carries, verbatim,
// under "## Stop for the human".
var maintainerStopRules = []string{
	"In each case, show the human what you found and ask before you go on.",
	"- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.",
	"- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.",
	"- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.",
	"- A check that you could not run is not a pass. Report it as not checked.",
}

// maintainerSkillRules are the further stop lines of each skill.
var maintainerSkillRules = map[string][]string{
	"esc-release": {"- A failed job in `release.yml`: stop. Show the human the failed log. A re-run of the failed jobs needs the human's yes. A code fix ships as a new version, never as a new tag on the same version."},
	"esc-verify-release": {
		"- A signature, checksum, provenance, or rebuild mismatch, a missing file or bundle, or a moved tag: stop. It is a security event. Never change a file, a pin, or a command to make the mismatch go away.",
		"- A `release.yml` run for the tag that did not succeed: the workflow run row is fail, and the verdict is not verified. Passed file checks do not change that.",
	},
	"esc-vuln-triage": {"- Never add a line to `govulncheck.allow`. Propose the line to the human. Only a human accepts a finding."},
	"esc-fuzz":        {"- A failure in a security target that the Steps name: stop. It can be a vulnerability. Follow `SECURITY.md` and open no public issue."},
	"esc-regen-docs":  {"- Never write an output into a doc that a real run did not print. Shorten only temp paths."},
}

// maintainerSkillMust are substrings the Commands block of a skill must
// contain: the commands whose exact form a review fixed.
// A skill that commits must check that nothing is staged before its git
// add, so the commit holds only what the skill showed (K1).
var maintainerSkillMust = map[string][]string{
	"esc-release":        {"gh run list --repo=tensorgroup/openescapement --workflow ci.yml --branch main --event push --limit 5"},
	"esc-verify-release": {"--certificate-identity https://github.com/tensorgroup/openescapement/.github/workflows/release.yml@refs/tags/<tag>"},
	"esc-vuln-triage":    {"go -C tools build -o <dir>/vulngate ./vulngate", "git diff --cached --name-only"},
	"esc-fuzz":           {"git diff --cached --name-only"},
	"esc-regen-docs":     {"git diff --cached --name-only"},
}

// maintainerStepMust are substrings the Steps section of a skill must
// contain: the rules a final review fixed in prose, so a later edit cannot
// drop one silently.
var maintainerStepMust = map[string][]string{
	"esc-release": {
		"On the first pass of this step, stop after two minutes with no completed run.",
		"On a return to this step from step 4 or step 5, main has a new commit, and its CI run takes time to start and end. Stop after 15 minutes with no completed run.",
	},
	"esc-verify-release": {
		"If the run did not succeed, the workflow run row is fail.",
		"The verdict is verified only when every row is pass.",
	},
	"esc-vuln-triage": {
		"A module bump or a Go bump changes no input of the usage map, so this skill does not run esc-regen-docs.",
	},
	"esc-fuzz": {
		"names the package by its import path",
		"When the fix changes a file under `internal/` or `cmd/`, run the esc-regen-docs skill now",
	},
	"esc-regen-docs": {
		"After the human's yes, run `git restore docs/usage-map/data.generated.js`.",
		"Compare only the lines that the page shows, and report a difference only in those lines.",
	},
}

// commitOrderSkills are the skills that commit in a tree that can hold the
// human's changes. Their Commands block lists the commit commands in this
// order: nothing is staged, add the files, show the staged diff, commit.
var commitOrderSkills = map[string]bool{"esc-vuln-triage": true, "esc-fuzz": true, "esc-regen-docs": true}

var commitOrder = []string{"git diff --cached --name-only", "git add -- <files>", "git diff --cached", "git commit -m <message>"}

// lintMaintStepMust checks maintainerStepMust and, for commitOrderSkills,
// the commit order of the Commands block.
func lintMaintStepMust(name string, lines []skillLine, report func(int, string, ...any)) {
	var steps []string
	for _, l := range lines {
		if l.section == stepsHeading && !l.fenced && !l.fence {
			steps = append(steps, l.text)
		}
	}
	text := strings.Join(steps, "\n")
	for _, m := range maintainerStepMust[name] {
		if !strings.Contains(text, m) {
			report(1, "the Steps section lacks the required text %q", m)
		}
	}
	if !commitOrderSkills[name] {
		return
	}
	block := commandsBlock(lines)
	next := 0
	for _, c := range joinedCode(lines) {
		if c.fenced && c.block == block && next < len(commitOrder) && normCode(c.code) == commitOrder[next] {
			next++
		}
	}
	if next < len(commitOrder) {
		report(1, "the Commands block lacks %q in the order %q", commitOrder[next], commitOrder)
	}
}

// maintCapsAllowed adds the maintainer names in capitals to capsAllowed.
var maintCapsAllowed = func() map[string]bool {
	m := map[string]bool{}
	for k := range capsAllowed {
		m[k] = true
	}
	for _, k := range []string{"SLSA", "SBOM", "OIDC", "OSV", "CVE"} {
		m[k] = true
	}
	return m
}()

const (
	commandsHeading   = "## Commands"
	stepsHeading      = "## Steps"
	notCheckedHeading = "## Not checked here"
)

// maintHeadings are the sections of a maintainer skill, in order.
var maintHeadings = []string{commandsHeading, stepsHeading, stopHeading, notCheckedHeading}

// repoFacts is what the lint knows about the repo: its root, the job names
// and artifact names of its workflows, and its fuzz targets.
type repoFacts struct {
	root                         string
	jobs, artifacts, fuzzTargets map[string]bool
}

func loadRepoFacts(t *testing.T) repoFacts {
	t.Helper()
	r, err := cachedRepoFacts()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var cachedRepoFacts = sync.OnceValues(func() (repoFacts, error) { return readRepoFacts("../..") })

var (
	jobLineRe   = regexp.MustCompile(`^  ([a-z][a-z0-9-]*):\s*$`)
	fuzzFuncRe  = regexp.MustCompile(`(?m)^func (Fuzz\w+)\(`)
	fuzzNameRe  = regexp.MustCompile(`Fuzz[A-Z][A-Za-z0-9]*`)
	proseJobRe  = regexp.MustCompile("`([^`\\s]+)` job\\b")
	domainRe    = regexp.MustCompile(`^[a-z0-9-]+\.[a-z]{2,}$`)
	numberedRe  = regexp.MustCompile(`^\d+\. `)
	stepBullet  = regexp.MustCompile(`^\s*[-*] `)
	tagCountRe  = regexp.MustCompile(`^-n\d*$`)
	personalSet = []string{"/Users/", "/home/", `C:\Users`, "~/.claude"}
)

// readRepoFacts reads root/.github/workflows/*.yml for jobs and artifacts,
// and every _test.go under root/internal and root/cmd for fuzz targets.
func readRepoFacts(root string) (repoFacts, error) {
	r := repoFacts{root: root, jobs: map[string]bool{}, artifacts: map[string]bool{}, fuzzTargets: map[string]bool{}}
	wfs, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return r, err
	}
	for _, wf := range wfs {
		b, err := os.ReadFile(wf)
		if err != nil {
			return r, err
		}
		readWorkflow(string(b), r.jobs, r.artifacts)
	}
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range fuzzFuncRe.FindAllStringSubmatch(string(b), -1) {
				r.fuzzTargets[m[1]] = true
			}
			return nil
		})
		if err != nil {
			return r, err
		}
	}
	if len(r.jobs) == 0 || len(r.artifacts) == 0 || len(r.fuzzTargets) == 0 {
		return r, fmt.Errorf("repo facts incomplete: %+v", r)
	}
	return r, nil
}

// readWorkflow adds the job keys under jobs: and the name: values under
// with: of each upload-artifact or download-artifact step. A step ends at
// the next "- " line. A name that holds ${{ is an expression and is skipped.
func readWorkflow(src string, jobs, artifacts map[string]bool) {
	inJobs, artifactStep, withIndent := false, false, -1
	for _, line := range strings.Split(src, "\n") {
		if line == "jobs:" {
			inJobs = true
			continue
		}
		if !inJobs {
			continue
		}
		if line != "" && line[0] != ' ' && line[0] != '#' {
			inJobs = false
			continue
		}
		if m := jobLineRe.FindStringSubmatch(line); m != nil {
			jobs[m[1]] = true
			artifactStep, withIndent = false, -1
			continue
		}
		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if strings.HasPrefix(trimmed, "- ") {
			artifactStep, withIndent = false, -1
			trimmed = strings.TrimPrefix(trimmed, "- ")
			indent += 2
		}
		if strings.HasPrefix(trimmed, "uses: actions/upload-artifact@") || strings.HasPrefix(trimmed, "uses: actions/download-artifact@") {
			artifactStep = true
			continue
		}
		if !artifactStep {
			continue
		}
		if withIndent >= 0 && trimmed != "" && indent <= withIndent {
			withIndent = -1
		}
		if strings.TrimSpace(trimmed) == "with:" {
			withIndent = indent
			continue
		}
		if v, ok := strings.CutPrefix(trimmed, "name:"); ok && withIndent >= 0 {
			if i := strings.Index(v, " #"); i >= 0 {
				v = v[:i]
			}
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if v != "" && !strings.Contains(v, "${{") {
				artifacts[v] = true
			}
		}
	}
}

// pathExts are the endings that make a token with no / a path.
var pathExts = []string{".md", ".yml", ".yaml", ".sh", ".go", ".mod", ".allow", ".html", ".js"}

// pathSkips are the substrings that make a token a placeholder, a quoted
// pattern, a value, a ref, or a range, not a repo path.
var pathSkips = []string{"<", ">", "$", "'", `"`, "=", "@", "://", "...", "../", "{"}

// pathProblem says what is wrong with one code token that names a repo path,
// or "". cdir is the -C value of the same command; a ./ path resolves
// against it.
func pathProblem(repo repoFacts, tok, cdir string) string {
	for _, s := range pathSkips {
		if strings.Contains(tok, s) {
			return ""
		}
	}
	for _, p := range []string{"-", "~", "/", "origin/", "refs/"} {
		if strings.HasPrefix(tok, p) {
			return ""
		}
	}
	first, _, hasSlash := strings.Cut(tok, "/")
	if hasSlash && domainRe.MatchString(first) && !exists(filepath.Join(repo.root, first)) {
		return ""
	}
	isPath := strings.HasPrefix(tok, "./") || hasSlash
	for _, e := range pathExts {
		if strings.HasSuffix(tok, e) {
			isPath = true
		}
	}
	if !isPath {
		return ""
	}
	var full string
	switch {
	case strings.HasPrefix(tok, "./"):
		for _, s := range pathSkips {
			if strings.Contains(cdir, s) {
				return "" // a placeholder directory: nothing to check
			}
		}
		if strings.HasPrefix(cdir, "/") || strings.HasPrefix(cdir, "~") {
			return ""
		}
		full = filepath.Join(repo.root, cdir, tok)
	default:
		full = filepath.Join(repo.root, tok)
		if !hasSlash && strings.HasSuffix(tok, ".yml") && !exists(full) {
			full = filepath.Join(repo.root, ".github", "workflows", tok)
		}
	}
	fi, err := os.Stat(full)
	if err != nil || (strings.HasSuffix(tok, "/") && !fi.IsDir()) {
		return fmt.Sprintf("`%s` does not exist in the repo", tok)
	}
	return ""
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// segments splits code into commands at |, ||, &&, ;, &, and parentheses,
// with the tokenizer codeCommands uses. Tokens keep their quotes: M1 skips
// a quoted token.
func segments(code string) [][]string {
	var segs [][]string
	var cur []string
	for _, tok := range cmdTokenRe.FindAllString(code, -1) {
		if isTerminator(tok) {
			if len(cur) > 0 {
				segs = append(segs, cur)
			}
			cur = nil
			continue
		}
		cur = append(cur, tok)
	}
	if len(cur) > 0 {
		segs = append(segs, cur)
	}
	return segs
}

// unquote strips one pair of surrounding quotes from a token.
func unquote(tok string) string {
	if len(tok) >= 2 && (tok[0] == '"' || tok[0] == '\'') && tok[len(tok)-1] == tok[0] {
		return tok[1 : len(tok)-1]
	}
	return tok
}

// cmdSegments is segments with every token unquoted, so "git" is git and
// ':refs/tags/x' is :refs/tags/x. M4 and M5 read commands through it.
func cmdSegments(code string) [][]string {
	segs := segments(code)
	for _, seg := range segs {
		for i, tok := range seg {
			seg[i] = unquote(tok)
		}
	}
	return segs
}

// cmdAt returns seg from the first token whose base name is name, or nil.
func cmdAt(seg []string, name string) []string {
	for i, tok := range seg {
		if path.Base(tok) == name {
			return seg[i:]
		}
	}
	return nil
}

// flagName is a flag token without its =value.
func flagName(tok string) string {
	n, _, _ := strings.Cut(tok, "=")
	return n
}

var bundledRe = regexp.MustCompile(`^-[A-Za-z]{2,}$`)

// gitFlags normalizes the arguments of a git subcommand before a ban
// lookup: a bundle of short flags (-uf) becomes one flag per letter.
func gitFlags(rest []string) []string {
	var out []string
	for _, tok := range rest {
		if bundledRe.MatchString(tok) {
			for _, c := range tok[1:] {
				out = append(out, "-"+string(c))
			}
			continue
		}
		out = append(out, tok)
	}
	return out
}

// hasFlag reports whether tok is a flag in set. A long option of three or
// more letters that is a prefix of a long option in set counts as that
// option, because git accepts any unambiguous prefix (--del for --delete).
func hasFlag(set map[string]bool, tok string) bool {
	n := flagName(tok)
	if set[n] {
		return true
	}
	if !strings.HasPrefix(n, "--") || len(n) < 5 {
		return false
	}
	for f := range set {
		if strings.HasPrefix(f, "--") && strings.HasPrefix(f, n) {
			return true
		}
	}
	return false
}

// gitValueOpts are git's global options that take the next token as value.
var gitValueOpts = map[string]bool{"-C": true, "-c": true, "--config-env": true, "--git-dir": true, "--work-tree": true, "--namespace": true, "--attr-source": true}

// gitArgs skips git and git's global options (-C <v>, -c <v>,
// --git-dir[=<v>], --work-tree[=<v>], --namespace[=<v>],
// --attr-source[=<v>], and any other option before the subcommand), and
// returns the -C value, the subcommand, and what follows.
func gitArgs(tokens []string) (cdir string, sub string, rest []string) {
	i := 0
	if len(tokens) > 0 && path.Base(tokens[0]) == "git" {
		i = 1
	}
	for i < len(tokens) {
		tok := tokens[i]
		switch {
		case gitValueOpts[tok]:
			if tok == "-C" && i+1 < len(tokens) && cdir == "" {
				cdir = tokens[i+1]
			}
			i += 2
		case strings.HasPrefix(tok, "-"):
			i++
		default:
			return cdir, tok, tokens[i+1:]
		}
	}
	return cdir, "", nil
}

// gitConfigs returns the config settings before the subcommand: the
// values of -c <kv>, -c<kv>, --config-env <kv>, and --config-env=<kv>. A
// --config-env value is name=ENVVAR; only the name matters to a ban.
func gitConfigs(tokens []string) []string {
	var out []string
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		switch {
		case (tok == "-c" || tok == "--config-env") && i+1 < len(tokens):
			out = append(out, tokens[i+1])
			i++
		case strings.HasPrefix(tok, "--config-env="):
			out = append(out, strings.TrimPrefix(tok, "--config-env="))
		case strings.HasPrefix(tok, "-c") && !strings.HasPrefix(tok, "--"):
			out = append(out, tok[2:])
		case gitValueOpts[tok]:
			i++
		case !strings.HasPrefix(tok, "-"):
			return out
		}
	}
	return out
}

// stripRepo removes -R <v>, --repo <v>, and --repo=<v> from anywhere in a
// gh command, so the group and the verb are next to each other and a repo
// name is never read as a path.
func stripRepo(tokens []string) []string {
	var out []string
	for i := 0; i < len(tokens); i++ {
		switch tok := tokens[i]; {
		case tok == "-R" || tok == "--repo":
			i++
		case strings.HasPrefix(tok, "--repo="):
		default:
			out = append(out, tok)
		}
	}
	return out
}

// ghValueOpts are gh options before the group that take the next token as
// value.
var ghValueOpts = map[string]bool{"--hostname": true}

// ghArgs skips gh, every -R/--repo option, and every other option before
// the group (--hostname <v> takes a value), and returns the group and what
// follows.
func ghArgs(tokens []string) (sub string, rest []string) {
	t := stripRepo(tokens)
	for i := 1; i < len(t); i++ {
		switch tok := t[i]; {
		case ghValueOpts[tok]:
			i++
		case strings.HasPrefix(tok, "-"):
		default:
			return tok, t[i+1:]
		}
	}
	return "", nil
}

// ghAPIMethod returns the -X or --method value of a gh api command and
// whether it sends a field or an input body.
func ghAPIMethod(rest []string) (method string, body bool) {
	for i, tok := range rest {
		next := ""
		if i+1 < len(rest) {
			next = rest[i+1]
		}
		switch n := flagName(tok); {
		case tok == "-X" || tok == "--method":
			method = next
		case n == "--method":
			method = strings.TrimPrefix(tok, "--method=")
		case strings.HasPrefix(tok, "-X"):
			method = tok[2:]
		case n == "-f" || n == "-F" || n == "--field" || n == "--raw-field" || n == "--input":
			body = true
		}
	}
	return method, body
}

// ghReads are the gh verbs that only read. Every other verb counts as a
// write (gh pr review, gh secret set, gh label create, and any verb a later
// gh adds), so a new write can never pass as a read. gh api is decided by
// its method instead. A group with no verb of its own (gh status, gh search)
// is read by the same list.
var ghReads = map[string]bool{
	"view": true, "list": true, "watch": true, "download": true, "status": true,
	"diff": true, "checks": true, "search": true,
}

// ghWrite names the write in a gh command with group sub, or "".
func ghWrite(sub string, rest []string) string {
	if sub == "" || sub == "api" || ghReads[sub] {
		return ""
	}
	if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
		return "gh " + sub
	}
	if ghReads[rest[0]] {
		return ""
	}
	return "gh " + sub + " " + rest[0]
}

// tagReads are the git tag options that make it list or verify, not write.
// --sort is not here: it lists only with no tag name, or with -l/--list
// (tagSortRead).
var tagReads = map[string]bool{"-l": true, "--list": true, "--contains": true, "--points-at": true, "--verify": true, "-v": true}

// tagSortRead is true when a git tag with --sort only lists: it names no
// tag (no argument that is not an option).
func tagSortRead(flags []string) bool {
	sort := false
	for _, tok := range flags {
		switch {
		case hasFlag(map[string]bool{"--sort": true}, tok):
			sort = true
		case !strings.HasPrefix(tok, "-"):
			return false
		}
	}
	return sort
}

// segWrite names the write command in one unquoted command segment, or "".
func segWrite(seg []string) string {
	if g := cmdAt(seg, "git"); g != nil {
		_, sub, rest := gitArgs(g)
		switch sub {
		case "push", "commit":
			return "git " + sub
		case "tag":
			if len(rest) == 0 {
				return ""
			}
			flags := gitFlags(rest)
			for _, tok := range flags {
				if hasFlag(tagReads, tok) || tagCountRe.MatchString(tok) {
					return ""
				}
			}
			if tagSortRead(flags) {
				return ""
			}
			return "git tag"
		}
	}
	if h := cmdAt(seg, "gh"); h != nil {
		sub, rest := ghArgs(h)
		if w := ghWrite(sub, rest); w != "" {
			return w
		}
		if sub == "api" {
			if m, body := ghAPIMethod(rest); body || (m != "" && !strings.EqualFold(m, "GET")) {
				return "gh api"
			}
		}
	}
	return ""
}

// writeCommand names the first write command in code ("git push",
// "gh release edit"), or "".
func writeCommand(code string) string {
	for _, seg := range cmdSegments(code) {
		if w := segWrite(seg); w != "" {
			return w
		}
	}
	return ""
}

// scratchGit is true when code holds a git init, git add, or git commit
// whose target is a scratch directory (a -C value, or for git init the
// directory argument, that starts with <dir>), and no other write. A push
// and a gh command are never scratch.
func scratchGit(code string) bool {
	found := false
	for _, seg := range cmdSegments(code) {
		if g := cmdAt(seg, "git"); g != nil {
			cdir, sub, rest := gitArgs(g)
			switch sub {
			case "init", "add", "commit":
				target := cdir
				if sub == "init" && target == "" {
					for _, tok := range rest {
						if !strings.HasPrefix(tok, "-") {
							target = tok
						}
					}
				}
				if !strings.HasPrefix(target, "<dir>") {
					return false
				}
				found = true
				continue
			}
		}
		if segWrite(seg) != "" {
			return false
		}
	}
	return found
}

var (
	pushBans   = map[string]bool{"--force": true, "-f": true, "--force-with-lease": true, "--force-if-includes": true, "--delete": true, "-d": true, "--tags": true, "--mirror": true, "--prune": true}
	tagBans    = map[string]bool{"-d": true, "--delete": true, "-f": true, "--force": true}
	fetchBans  = map[string]bool{"--force": true, "-f": true}
	commitBans = map[string]bool{"-n": true, "--no-verify": true}
	anyBans    = map[string]string{
		"--no-verify":                   "--no-verify skips a hook",
		"--clobber":                     "--clobber overwrites a release file",
		"--ignore-missing":              "--ignore-missing passes with a file missing",
		"--certificate-identity-regexp": "--certificate-identity-regexp accepts more than the one release workflow",
		"--insecure-ignore-tlog":        "--insecure-ignore-tlog turns off the transparency log check",
		"--insecure-ignore-sct":         "--insecure-ignore-sct turns off the certificate transparency check",
	}
	apiTagMoves = map[string]bool{"PATCH": true, "PUT": true, "DELETE": true, "POST": true}
)

const allowFile = "govulncheck.allow"

// isAllowFile is true when tok names govulncheck.allow, quoted or not.
func isAllowFile(tok string) bool { return path.Base(unquote(tok)) == allowFile }

// allowWrite says how one unquoted segment writes govulncheck.allow, or "".
func allowWrite(seg []string) string {
	if tee := cmdAt(seg, "tee"); tee != nil {
		for _, tok := range tee[1:] {
			if isAllowFile(tok) {
				return "tee writes " + allowFile
			}
		}
	}
	if sed := cmdAt(seg, "sed"); sed != nil {
		inPlace := false
		for _, tok := range sed[1:] {
			if strings.HasPrefix(tok, "-i") || strings.HasPrefix(tok, "--in-place") {
				inPlace = true
			}
		}
		for _, tok := range sed[1:] {
			if inPlace && isAllowFile(tok) {
				return "sed -i writes " + allowFile
			}
		}
	}
	for _, name := range []string{"cp", "mv"} {
		if c := cmdAt(seg, name); c != nil && len(c) > 1 && isAllowFile(c[len(c)-1]) {
			return name + " writes " + allowFile
		}
	}
	return ""
}

// forbiddenCommand says why code is banned, or "": a tag move or delete, a
// force or delete push, a release delete, a check that hides a failure, or a
// write to govulncheck.allow. Every ban lookup reads unquoted tokens, with
// bundled short flags split and an abbreviated long option expanded.
// goEnvBans are the Go settings a skill must never set to get past an error:
// each one can skip the checksum database, fetch from another source, relax
// module checks, or swap the toolchain the pins name.
var goEnvBans = map[string]bool{
	"GOSUMDB": true, "GONOSUMDB": true, "GOPRIVATE": true, "GOINSECURE": true,
	"GOFLAGS": true, "GOPROXY": true, "GONOPROXY": true, "GOTOOLCHAIN": true,
}

func forbiddenCommand(code string) string {
	toks := cmdTokenRe.FindAllString(code, -1)
	for i, tok := range toks {
		tok = unquote(tok)
		if n, _, ok := strings.Cut(tok, "="); ok && goEnvBans[n] {
			return n + "= changes how go fetches or checks modules"
		}
		// Exact names only: the prefix rule is git's, and cosign's
		// --certificate-identity is a prefix of the banned regexp form.
		if r, ok := anyBans[flagName(tok)]; ok {
			return r
		}
		if at := strings.LastIndex(tok, ">"); at >= 0 && !strings.HasPrefix(tok, "-") {
			target := tok[at+1:]
			if target == "" && i+1 < len(toks) {
				target = toks[i+1]
			}
			if isAllowFile(target) {
				return "a redirect writes " + allowFile
			}
		}
	}
	for _, seg := range cmdSegments(code) {
		if r := allowWrite(seg); r != "" {
			return r
		}
		if g := cmdAt(seg, "git"); g != nil {
			_, sub, rest := gitArgs(g)
			// An alias can rename any command, write or ban, past every
			// check below, so no skill may define one.
			for _, kv := range gitConfigs(g) {
				if strings.HasPrefix(strings.ToLower(kv), "alias.") {
					return "-c alias.* renames a git command past the checks"
				}
			}
			if segWrite(seg) != "" {
				for _, kv := range gitConfigs(g) {
					if strings.EqualFold(flagName(kv), "core.hooksPath") {
						return "-c core.hooksPath skips a hook"
					}
				}
			}
			for _, tok := range gitFlags(rest) {
				n := flagName(tok)
				switch {
				case sub == "push" && hasFlag(pushBans, tok):
					return "git push " + n + " can move, delete, or overwrite a ref"
				case sub == "push" && (strings.HasPrefix(tok, ":") || strings.HasPrefix(tok, "+")):
					return "git push " + tok + " deletes or forces a ref"
				case sub == "tag" && hasFlag(tagBans, tok):
					return "git tag " + n + " moves or deletes a tag"
				case sub == "fetch" && hasFlag(fetchBans, tok):
					return "git fetch " + n + " overwrites a local tag"
				case sub == "commit" && hasFlag(commitBans, tok):
					return "git commit " + n + " skips a hook"
				case sub == "update-ref" && strings.HasPrefix(tok, "refs/tags/"):
					return "git update-ref on a tag moves or deletes it"
				}
			}
		}
		if h := cmdAt(seg, "gh"); h != nil {
			sub, rest := ghArgs(h)
			if sub == "release" && len(rest) > 0 && (rest[0] == "delete" || rest[0] == "delete-asset") {
				return "gh release " + rest[0] + " deletes a release file"
			}
			if sub == "release" && len(rest) > 0 && rest[0] == "download" {
				for _, tok := range rest {
					if flagName(tok) == "--skip-existing" {
						return "gh release download --skip-existing keeps an old file and can pass on it"
					}
				}
			}
			if sub == "api" {
				m, _ := ghAPIMethod(rest)
				m = strings.ToUpper(m)
				if m == "DELETE" {
					return "gh api DELETE deletes through the GitHub API"
				}
				for _, tok := range rest {
					if apiTagMoves[m] && strings.Contains(tok, "git/refs/tags") {
						return "gh api " + m + " on git/refs/tags moves or deletes a tag"
					}
				}
			}
		}
		if c := cmdAt(seg, "cosign"); c != nil {
			for _, tok := range c[1:] {
				if strings.HasPrefix(tok, "--insecure-") {
					return "cosign " + flagName(tok) + " weakens a signature check"
				}
			}
		}
		if g := cmdAt(seg, "go"); g != nil {
			_, sub, rest := gitArgs(g[1:]) // go -C <v> parses like git -C <v>
			// go env -w with an operand writes a setting. A bare `go env -w`
			// writes nothing: it is how a stop line names the command it bans.
			if sub == "env" {
				for i, tok := range rest {
					if flagName(tok) == "-w" && (strings.Contains(tok, "=") || i+1 < len(rest)) {
						return "go env -w changes a Go setting for every later command"
					}
				}
			}
			for _, tok := range rest {
				if sub == "run" && path.Base(tok) == "vulngate" {
					return "go run turns every vulngate exit into 1; build it and run the binary"
				}
			}
		}
	}
	return ""
}

// codeDir is the first -C value in code, or "".
func codeDir(code string) string {
	toks := cmdTokenRe.FindAllString(code, -1)
	for i, tok := range toks {
		if tok == "-C" && i+1 < len(toks) {
			return toks[i+1]
		}
	}
	return ""
}

// commandsBlock is the index of the first fenced block after ## Commands,
// or -1.
func commandsBlock(ls []skillLine) int {
	ci := headingIndex(ls, commandsHeading)
	if ci < 0 {
		return -1
	}
	for _, l := range ls[ci+1:] {
		if !l.fenced && !l.fence && strings.HasPrefix(l.text, "## ") {
			return -1
		}
		if l.fenced {
			return l.block
		}
	}
	return -1
}

// spanLines are the raw line texts a joined fenced code covers: the line it
// starts on and each \ continuation.
func spanLines(raw []skillLine, c codeLine) []string {
	out := []string{raw[c.n-1].text}
	if !c.fenced {
		return out
	}
	for i := c.n - 1; i+1 < len(raw) && raw[i+1].fenced && raw[i+1].block == c.block &&
		strings.HasSuffix(strings.TrimRight(raw[i].text, " \t"), "\\"); i++ {
		out = append(out, raw[i+1].text)
	}
	return out
}

// lintMaintainerSkill checks one maintainer SKILL.md body against the real
// CLI and the real repo. Every message names the skill and the line.
func lintMaintainerSkill(name string, body []byte, cli cliSurface, repo repoFacts) []string {
	var msgs []string
	report := func(n int, format string, args ...any) {
		msgs = append(msgs, fmt.Sprintf("%s:%d: %s", name, n, fmt.Sprintf(format, args...)))
	}
	// As in lintSkill: required checks read lines with HTML comments
	// removed; prohibited-text checks read raw, comments kept.
	lines := parseSkillLines(stripComments(string(body)))
	raw := parseSkillLines(string(body))
	codes := joinedCode(raw)

	// M5 first: a banned line gets no second message from rule 6 or M4.
	banned := map[string]bool{}
	bannedCode := map[int]bool{}
	for i, c := range codes {
		if r := forbiddenCommand(c.code); r != "" {
			report(c.n, "forbidden: %s", r)
			bannedCode[i] = true
			for _, t := range spanLines(raw, c) {
				banned[t] = true
			}
		}
	}

	// Phase 4 rules 1, 2 and 3, 6, 8 to 10, and 12.
	lintFrontmatter(name, lines, report)
	lintCodeCommands(raw, cli, report)
	scratch := name == scratchSkill
	lintForceYes(raw, func(text string) bool { return banned[text] || (scratch && scratchForce(text)) }, report)
	lintStyle(raw, maintCapsAllowed, report)
	lintRepeatedFenced(lines, report)

	lintMaintPaths(codes, bannedCode, repo, report)              // M1
	lintMaintNames(raw, codes, repo, report)                     // M2, M3
	lintMaintWrites(name, lines, raw, codes, bannedCode, report) // M4
	lintMaintSections(name, lines, report)                       // M6
	lintMaintRawText(raw, report)                                // M7, M8
	lintMaintMust(name, lines, report)                           // M9
	lintMaintStepMust(name, lines, report)                       // final review
	return msgs
}

// scratchSkill is the one maintainer skill that builds a scratch repo and a
// scratch esc (<dir>/esc). The scratchGit and scratchForce exemptions apply
// to it only.
const scratchSkill = "esc-regen-docs"

// scratchForce is true when every segment of a line that names --force runs
// an esc binary built into a scratch directory (<dir>/esc) and no other esc:
// that --force touches only scratch files. Backticks count as spaces, so a
// prose code span reads like a fenced line.
func scratchForce(text string) bool {
	ok := false
	for _, seg := range segments(strings.ReplaceAll(text, "`", " ")) {
		force, scratch, real := false, false, false
		for _, tok := range seg {
			tok = unquote(tok)
			if tok == "--force" || strings.HasPrefix(tok, "--force=") {
				force = true
			}
			if path.Base(tok) == "esc" {
				if strings.HasPrefix(tok, "<dir>/") {
					scratch = true
				} else {
					real = true
				}
			}
		}
		if !force {
			continue
		}
		if real || !scratch {
			return false
		}
		ok = true
	}
	return ok
}

// lintMaintPaths is M1: every path token in code exists in the repo.
// A code that M5 bans is skipped: it already has its one message. In a gh
// command the -R value and the gh api endpoint are not repo paths.
func lintMaintPaths(codes []codeLine, banned map[int]bool, repo repoFacts, report func(int, string, ...any)) {
	for i, c := range codes {
		if banned[i] {
			continue
		}
		cdir := codeDir(c.code)
		for _, seg := range segments(c.code) {
			for j, tok := range seg {
				if path.Base(unquote(tok)) == "gh" {
					seg = ghPathTokens(seg[j:])
					break
				}
			}
			for _, tok := range seg {
				if p := pathProblem(repo, tok, cdir); p != "" {
					report(c.n, "%s", p)
				}
			}
		}
	}
}

// ghPathTokens is a gh command with its -R values and its gh api endpoint
// removed.
func ghPathTokens(gh []string) []string {
	t := stripRepo(gh)
	if len(t) < 2 || unquote(t[1]) != "api" {
		return t
	}
	out := t[:2:2]
	skipped := false
	for _, tok := range t[2:] {
		if !skipped && !strings.HasPrefix(tok, "-") {
			skipped = true
			continue
		}
		out = append(out, tok)
	}
	return out
}

// lintMaintNames is M2 and M3: a `X` job in prose, a gh run download
// artifact name, and a Fuzz target in code each exist in the repo.
func lintMaintNames(raw []skillLine, codes []codeLine, repo repoFacts, report func(int, string, ...any)) {
	for _, l := range raw {
		if l.fenced || l.fence {
			continue
		}
		for _, m := range proseJobRe.FindAllStringSubmatch(l.text, -1) {
			if !repo.jobs[m[1]] {
				report(l.n, "no workflow has a job %q", m[1])
			}
		}
	}
	for _, c := range codes {
		for _, seg := range cmdSegments(c.code) {
			h := cmdAt(seg, "gh")
			if h == nil {
				continue
			}
			sub, rest := ghArgs(h)
			if sub != "run" || len(rest) == 0 || rest[0] != "download" {
				continue
			}
			for i, tok := range rest {
				v := ""
				switch {
				case (tok == "--name" || tok == "-n") && i+1 < len(rest):
					v = rest[i+1]
				case strings.HasPrefix(tok, "--name="):
					v = strings.TrimPrefix(tok, "--name=")
				}
				if v != "" && !strings.ContainsAny(v, "<$") && !repo.artifacts[v] {
					report(c.n, "no workflow uploads an artifact %q", v)
				}
			}
		}
		for _, f := range fuzzNameRe.FindAllString(c.code, -1) {
			if !repo.fuzzTargets[f] {
				report(c.n, "no fuzz target %s", f)
			}
		}
	}
}

// normCode collapses the white space of a command, so a joined fenced line
// matches the same command in a code span.
func normCode(s string) string { return strings.Join(strings.Fields(s), " ") }

// lintMaintWrites is M4: every write command waits for the human's yes.
// Only esc-regen-docs builds a scratch repo, so only it gets the scratch
// git exemption.
func lintMaintWrites(name string, lines, raw []skillLine, codes []codeLine, banned map[int]bool, report func(int, string, ...any)) {
	scratch := name == scratchSkill
	cmdBlock := commandsBlock(raw)
	// The spans of numbered step lines (and bullets under them) that say
	// the human's yes. Comments removed: a comment never grants a yes.
	yes := map[string]bool{}
	numbered := false
	for _, l := range lines {
		if l.section != stepsHeading || l.fenced || l.fence {
			continue
		}
		if numberedRe.MatchString(l.text) {
			numbered = true
		} else if !numbered || !stepBullet.MatchString(l.text) {
			continue
		}
		if strings.Contains(l.prose, "the human's yes") {
			for _, c := range l.codes {
				yes[normCode(c)] = true
			}
		}
	}
	for i, c := range codes {
		if banned[i] {
			continue
		}
		w := writeCommand(c.code)
		if w == "" || (scratch && scratchGit(c.code)) {
			continue
		}
		switch {
		case !c.fenced:
			// The yes is prose on the comment-stripped line: a yes in a
			// comment or inside the code span is no yes.
			if !strings.Contains(lines[c.n-1].prose, "the human's yes") {
				report(c.n, "%s in a code span without \"the human's yes\" on the line", w)
			}
		case c.block != cmdBlock:
			report(c.n, "%s in a fenced block other than the first after %q", w, commandsHeading)
		case !yes[normCode(c.code)]:
			report(c.n, "%s: no numbered step under %q holds `%s` with \"the human's yes\"", w, stepsHeading, normCode(c.code))
		}
	}
}

// lintMaintSections is M6: the four headings once each, in order, the stop
// lines, and at least one Not checked bullet.
func lintMaintSections(name string, lines []skillLine, report func(int, string, ...any)) {
	prev, prevName, ordered := -1, "", true
	for _, h := range maintHeadings {
		var at []int
		for _, l := range lines {
			if !l.fenced && !l.fence && strings.TrimRight(l.text, " \t") == h {
				at = append(at, l.n)
			}
		}
		switch {
		case len(at) == 0:
			report(1, "no %q section", h)
			continue
		case len(at) > 1:
			report(at[1], "heading %q appears %d times", h, len(at))
		}
		if at[0] < prev && ordered {
			report(at[0], "heading %q comes before %q; the order is %s", prevName, h, strings.Join(maintHeadings, ", "))
			ordered = false
		}
		prev, prevName = at[0], h
	}
	if si := headingIndex(lines, stopHeading); si >= 0 {
		have := map[string]bool{}
		for _, l := range lines[si+1:] {
			if !l.inStop {
				break
			}
			have[strings.TrimRight(l.text, " \t")] = true
		}
		for _, r := range append(append([]string{}, maintainerStopRules...), maintainerSkillRules[name]...) {
			if !have[r] {
				report(lines[si].n, "the Stop section lacks the required line %q", r)
			}
		}
	}
	if ni := headingIndex(lines, notCheckedHeading); ni >= 0 {
		bullets := 0
		for _, l := range lines[ni+1:] {
			if !l.fenced && !l.fence && strings.HasPrefix(l.text, "## ") {
				break
			}
			if !l.fenced && strings.HasPrefix(l.text, "- ") {
				bullets++
			}
		}
		if bullets == 0 {
			report(lines[ni].n, "%q needs at least one - bullet", notCheckedHeading)
		}
	}
}

// lintMaintRawText is M7 and M8 on raw lines: no personal path, no old
// release.
func lintMaintRawText(raw []skillLine, report func(int, string, ...any)) {
	for _, l := range raw {
		for _, p := range personalSet {
			if strings.Contains(l.text, p) {
				report(l.n, "personal setup path %q", p)
				break
			}
		}
		if strings.Contains(l.text, "v0.1") || strings.Contains(l.text, "0.1.0") {
			report(l.n, "names an old release (v0.1 or 0.1.0); use <tag> or vX.Y.Z")
		}
	}
}

// lintMaintMust is M9: the Commands block holds each required command.
func lintMaintMust(name string, lines []skillLine, report func(int, string, ...any)) {
	block := commandsBlock(lines)
	var all []string
	for _, c := range joinedCode(lines) {
		if c.fenced && c.block == block {
			all = append(all, normCode(c.code))
		}
	}
	text := strings.Join(all, "\n")
	for _, m := range maintainerSkillMust[name] {
		if !strings.Contains(text, normCode(m)) {
			report(1, "the Commands block lacks the required command %q", m)
		}
	}
}

// goodMaintainerSkill is a synthetic maintainer skill that passes every rule:
// the four headings in order, a Commands block with one write command and
// the skill's required commands, a numbered step that gates the write on the
// human's yes, the stop lines, and one Not checked bullet.
func goodMaintainerSkill(name string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: Use when a test needs a maintainer skill that passes every lint rule.\n---\n\n", name)
	fmt.Fprintf(&b, "# %s\n\nThis skill is a test fixture. Run the commands in the order of the steps.\n\n", name)
	b.WriteString(commandsHeading + "\n\n```sh\n")
	b.WriteString("git push origin refs/tags/<tag>\n")
	b.WriteString("tools/reproduce.sh <tag> <dir>/local.txt\n")
	if commitOrderSkills[name] {
		for _, c := range commitOrder {
			b.WriteString(c + "\n")
		}
	}
	for _, m := range maintainerSkillMust[name] {
		if strings.HasPrefix(m, "--") {
			m = "cosign verify-blob --bundle <dir>/checksums.txt.sigstore.json " + m + " <dir>/checksums.txt"
		}
		b.WriteString(m + "\n")
	}
	b.WriteString("```\n\n")
	b.WriteString(stepsHeading + "\n\n")
	b.WriteString("1. Run `git push origin refs/tags/<tag>` only after the human's yes.\n")
	for _, m := range maintainerStepMust[name] {
		b.WriteString("   - " + m + "\n")
	}
	if commitOrderSkills[name] {
		b.WriteString("2. Run `git diff --cached --name-only`, `git add -- <files>`, and `git diff --cached`. After the human's yes, run `git commit -m <message>`.\n")
	}
	b.WriteString("\n")
	b.WriteString(stopHeading + "\n\n")
	for _, r := range maintainerStopRules {
		b.WriteString(r + "\n")
	}
	for _, r := range maintainerSkillRules[name] {
		b.WriteString(r + "\n")
	}
	b.WriteString("\n" + notCheckedHeading + "\n\n- The fixture checks nothing outside the lint.\n")
	return []byte(b.String())
}

// lintMaint lints body as maintainer skill name against the real CLI and repo.
func lintMaint(t *testing.T, name, body string) []string {
	t.Helper()
	return lintMaintainerSkill(name, []byte(body), probeCLI(t), loadRepoFacts(t))
}

// maintWithSteps returns goodMaintainerSkill(name) with extra lines after the
// first step.
func maintWithSteps(t *testing.T, name, extra string) string {
	t.Helper()
	step := "only after the human's yes.\n"
	return mustReplace(t, string(goodMaintainerSkill(name)), step, step+extra+"\n")
}

// maintWithCommands returns goodMaintainerSkill(name) with extra lines in the
// Commands block.
func maintWithCommands(t *testing.T, name, extra string) string {
	t.Helper()
	line := "tools/reproduce.sh <tag> <dir>/local.txt\n"
	return mustReplace(t, string(goodMaintainerSkill(name)), line, line+extra+"\n")
}

func TestMaintLintAcceptsGoodSkill(t *testing.T) {
	for _, name := range maintainerSkills {
		t.Run(name, func(t *testing.T) {
			wantMessages(t, lintMaint(t, name, string(goodMaintainerSkill(name))), 0, "")
		})
	}
}

func TestMaintPathRule(t *testing.T) {
	repo := loadRepoFacts(t)
	for _, c := range []struct {
		tok, cdir string
		bad       bool
	}{
		{"tools/reproduce.sh", "", false},
		{"release.yml", "", false},
		{"govulncheck.allow", "", false},
		{"CHANGELOG.md", "", false},
		{"go.mod", "", false},
		{"tools/go.mod", "", false},
		{"docs/start/", "", false},
		{"<dir>/local.txt", "", false},
		{"github.com/tensorgroup/openescapement", "", false},
		{"origin/main", "", false},
		{"./...", "", false},
		{"../../cmd/esc", "", false},
		{"'^Fuzz'", "", false},
		{"checksums.txt", "", false},
		{"./vulngate", "tools", false},
		{"./internal/releasecheck/", "", false},
		{"nope.dev/x", "", false},
		{"nope.yml", "", true},
		{"binlist2.sh", "", true},
		{"nope.mod", "", true},
		{"docs/nostart/", "", true},
		{"tools/nothere.sh", "", true},
		{"./vulngate", "", true},
		{"tools.sh", "", true},
	} {
		t.Run(c.tok+"@"+c.cdir, func(t *testing.T) {
			got := pathProblem(repo, c.tok, c.cdir)
			if (got != "") != c.bad {
				t.Errorf("pathProblem(%q, %q) = %q, want problem %v", c.tok, c.cdir, got, c.bad)
			}
		})
	}
}

func TestMaintLintCatchesMissingPath(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Read `tools/nothere.sh`.")), 1, "does not exist")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\n<!-- tools/nothere.sh -->\n```")), 1, "does not exist")
}

func TestMaintLintCatchesUnknownJob(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Read the `deploy` job.")), 1, "deploy")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Read the `reproduce-compare` job.")), 0, "")
}

func TestMaintLintCatchesUnknownArtifact(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run `gh run download 1 --name nope --dir <dir>`.")), 1, "nope")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run `gh run download 1 --name homebrew-cask --dir <dir>`.")), 0, "")
}

func TestLoadRepoFactsArtifacts(t *testing.T) {
	repo := loadRepoFacts(t)
	for _, a := range []string{"homebrew-cask", "binaries-ubuntu-latest"} {
		if !repo.artifacts[a] {
			t.Errorf("artifacts lack %q: %v", a, repo.artifacts)
		}
	}
	for _, a := range []string{"Rebuild and list the binaries", "vuln"} {
		if repo.artifacts[a] {
			t.Errorf("artifacts hold %q, which is not an artifact name", a)
		}
	}
	for _, j := range []string{"test", "reproduce-compare", "goreleaser", "fuzz"} {
		if !repo.jobs[j] {
			t.Errorf("jobs lack %q: %v", j, repo.jobs)
		}
	}
	if !repo.fuzzTargets["FuzzSafeRel"] {
		t.Errorf("fuzz targets lack FuzzSafeRel: %v", repo.fuzzTargets)
	}
}

func TestMaintLintCatchesUnknownFuzzTarget(t *testing.T) {
	const name = "esc-fuzz"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run the `FuzzNothing` target.")), 1, "FuzzNothing")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run the `FuzzSafeRel` target.")), 0, "")
}

func TestMaintWriteCommand(t *testing.T) {
	for _, c := range []struct {
		code, want string
	}{
		{"git push origin x", "git push"},
		{"git -C <dir>/repo push origin x", "git push"},
		{"git -c user.name=x commit -m y", "git commit"},
		{"git --git-dir=.git tag -a v1.2.3 -m v1.2.3", "git tag"},
		{"git tag --list 'v*' --sort=-v:refname", ""},
		{"git tag -n", ""},
		{"git tag --sort=-v:refname", ""},
		{"git tag -a v1.2.3 -m v1.2.3 abc", "git tag"},
		{"gh release view v1.2.3", ""},
		{"gh release edit v1.2.3", "*"},
		{"gh api repos/o/r", ""},
		{"gh api -X PATCH repos/o/r", "*"},
		{"gh api repos/o/r -f a=b", "*"},
		{"gh run rerun 1 --failed", "*"},
		{"gh run watch 1", ""},
		// L1: a gh verb is a write unless it is on the read list, and gh
		// global options before the group are skipped.
		{"gh pr review 1 --approve", "*"},
		{"gh secret set NAME", "*"},
		{"gh --hostname x pr merge 1", "*"},
		{"gh label create x", "*"},
		{"gh pr view 1", ""},
		{"gh run list --limit 5", ""},
		{"gh release download v1.2.3", ""},
		{"gh pr checks 1", ""},
		{"gh pr diff 1", ""},
		{"gh pr status", ""},
		{"gh search prs x", ""},
		{"gh --hostname x pr view 1", ""},
		// L2: --sort is a read only with no tag name, or with --list.
		{"git tag --sort=-v:refname v9.9.9", "git tag"},
		{"git tag --list --sort=-v:refname 'v*'", ""},
		{"git tag -l --sort=-v:refname 'v*'", ""},
	} {
		t.Run(c.code, func(t *testing.T) {
			got := writeCommand(c.code)
			if c.want == "*" {
				if got == "" {
					t.Errorf("writeCommand(%q) = \"\", want a write command", c.code)
				}
				return
			}
			if got != c.want {
				t.Errorf("writeCommand(%q) = %q, want %q", c.code, got, c.want)
			}
		})
	}
}

func TestMaintScratchGit(t *testing.T) {
	for code, want := range map[string]bool{
		"git init <dir>/repo":                true,
		"git -C <dir>/repo add -- CLAUDE.md": true,
		"git -C <dir>/repo -c user.name=a -c user.email=a@invalid commit -m init": true,
		"git -C <dir>/repo push origin main":                                      false,
		"git -C . commit -m x":                                                    false,
		"git commit -m x":                                                         false,
		"gh -R <dir> pr create":                                                   false,
	} {
		t.Run(code, func(t *testing.T) {
			if got := scratchGit(code); got != want {
				t.Errorf("scratchGit(%q) = %v, want %v", code, got, want)
			}
		})
	}
}

func TestMaintLintWriteNeedsYes(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "1. Run `git push origin main`.")), 1, "the human's yes")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\ngh pr create\n```")), 1, "gh pr create")
	wantMessages(t, lintMaint(t, name, maintWithCommands(t, name, "gh release edit <tag> --draft=false")), 1, "the human's yes")
	// L4: the scratch exemption is for esc-regen-docs only.
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "1. Run `git -C <dir>/repo commit -m x`.")), 1, "the human's yes")
	wantMessages(t, lintMaint(t, "esc-regen-docs", maintWithSteps(t, "esc-regen-docs", "1. Run `git -C <dir>/repo commit -m x`.")), 0, "")
	wantMessages(t, lintMaint(t, name, maintWithCommands(t, name, "git push \\\norigin main")), 1, "git push")
}

func TestMaintForbidden(t *testing.T) {
	for _, code := range []string{
		"git push --force origin main",
		"git push -f",
		"git -c a=b push --force",
		"git -C . tag -d v1.2.3",
		"git push origin :refs/tags/v1.2.3",
		"git push origin +main",
		"git push --tags",
		"git push --delete origin v1.2.3",
		"git tag -d v1.2.3",
		"git tag -f v1.2.3",
		"git fetch --force origin tag v1.2.3",
		"gh release delete v1.2.3",
		"gh api -X DELETE repos/o/r/git/refs/tags/v1.2.3",
		"git commit --no-verify",
		"gh release upload v1.2.3 x --clobber",
		"sha256sum --check --ignore-missing checksums.txt",
		"go -C tools run ./vulngate ..",
		"cosign verify-blob --certificate-identity-regexp x y",
		"cosign verify-blob --insecure-ignore-tlog --bundle b x",
		"cosign verify-blob --insecure-ignore-sct=true --bundle b x",
		"cosign verify-blob --insecure-skip-anything --bundle b x",
		"gh release download v1.2.3 --dir <dir> --skip-existing",
		"gh --repo=o/r release download v1.2.3 --skip-existing",
		"echo x >> govulncheck.allow",
		"tee -a govulncheck.allow",
		"GOSUMDB=off go mod tidy",
		"GONOSUMDB=* go get x@v1.2.3",
		"GOPRIVATE=example.com go get x@v1.2.3",
		"GOINSECURE=example.com go get x@v1.2.3",
		"GOFLAGS=-mod=mod go test ./...",
		"GOPROXY=direct go get x@v1.2.3",
		"GONOPROXY=example.com go get x@v1.2.3",
		"GOTOOLCHAIN=local go test ./...",
		"env GOFLAGS=-modcacherw go build ./...",
		"export GOSUMDB=off",
		"go env -w GOSUMDB=off",
		"go -C tools env -w GOFLAGS=-mod=mod",
		"go env -w CGO_ENABLED=0",
		"cd tools && GOFLAGS=-mod=mod go vet ./...",
		// L3: an alias can rename any command, so a ban could not see it.
		"git -c alias.st=status st",
		"git -c Alias.p=push p origin main",
		"git --config-env alias.p=ENV p",
		"git --config-env=alias.p=ENV p",
		"git -calias.p=push p",
	} {
		t.Run(code, func(t *testing.T) {
			if forbiddenCommand(code) == "" {
				t.Errorf("forbiddenCommand(%q) = \"\", want a reason", code)
			}
		})
	}
	for _, code := range []string{
		"git push origin refs/tags/v1.2.3",
		"git fetch origin tag v1.2.3",
		"cosign verify-blob --bundle b --certificate-github-workflow-sha <commit> x",
		"gh release download v1.2.3 --repo=o/r --dir <dir>",
		"curl --insecure-not-cosign x",
		"go env GOMODCACHE",
		"go list -m all",
		"go get golang.org/x/net@v0.40.0",
		"go env -w",
	} {
		t.Run(code, func(t *testing.T) {
			if r := forbiddenCommand(code); r != "" {
				t.Errorf("forbiddenCommand(%q) = %q, want \"\"", code, r)
			}
		})
	}
}

func TestMaintLintForbiddenInComment(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\n<!-- git tag -d v1.2.3 -->\n```")), 1, "forbidden")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\ngit push origin main \\\n--force\n```")), 1, "forbidden")
}

func TestMaintLintBansGoEnvBypass(t *testing.T) {
	const name = "esc-vuln-triage"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n1. Run `GONOSUMDB=* go get <module>@<version>`.")), 1, "forbidden")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\ngo env -w GOFLAGS=-mod=mod\n```")), 1, "forbidden")
	// Naming a setting to ban it is not setting it.
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n1. Never set `GOSUMDB` or `GOFLAGS`, and never run `go env -w`.")), 0, "")
}

func TestMaintLintCatchesMissingStopRule(t *testing.T) {
	good := string(goodMaintainerSkill("esc-release"))
	wantMessages(t, lintMaint(t, "esc-release", mustReplace(t, good, maintainerStopRules[2]+"\n", "")), 1, "lacks the required line")
	const name = "esc-vuln-triage"
	good = string(goodMaintainerSkill(name))
	wantMessages(t, lintMaint(t, name, mustReplace(t, good, maintainerSkillRules[name][0]+"\n", "")), 1, "lacks the required line")
}

func TestMaintLintRequiredCommand(t *testing.T) {
	good := string(goodMaintainerSkill("esc-release"))
	wantMessages(t, lintMaint(t, "esc-release", mustReplace(t, good, " --event push", "")), 1, "lacks the required command")
	good = string(goodMaintainerSkill("esc-verify-release"))
	wantMessages(t, lintMaint(t, "esc-verify-release", mustReplace(t, good, "release.yml@refs/tags/<tag>", "release.yml@refs/heads/main")), 1, "lacks the required command")
	good = string(goodMaintainerSkill("esc-vuln-triage"))
	wantMessages(t, lintMaint(t, "esc-vuln-triage", mustReplace(t, good, "go -C tools build -o <dir>/vulngate ./vulngate\n", "")), 1, "lacks the required command")
}

func TestMaintLintSectionOrder(t *testing.T) {
	const name = "esc-release"
	good := string(goodMaintainerSkill(name))
	notChecked := "\n" + notCheckedHeading + "\n\n- The fixture checks nothing outside the lint.\n"
	moved := mustReplace(t, good, notChecked, "")
	moved = mustReplace(t, moved, stepsHeading+"\n", strings.TrimPrefix(notChecked, "\n")+"\n"+stepsHeading+"\n")
	wantMessages(t, lintMaint(t, name, moved), 1, "order")
	wantMessages(t, lintMaint(t, name, mustReplace(t, good, notCheckedHeading+"\n", "")), 1, notCheckedHeading)
	wantMessages(t, lintMaint(t, name, mustReplace(t, good, "- The fixture checks nothing outside the lint.\n", "")), 1, "bullet")
}

func TestMaintLintCatchesPersonalPath(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Read /Users/someone/x now.")), 1, "personal")
}

func TestMaintLintCatchesOldRelease(t *testing.T) {
	const name = "esc-release"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Compare with v0.1.0 now.")), 1, "old release")
}

func TestMaintLintReusesPhase4Rules(t *testing.T) {
	const name = "esc-regen-docs"
	for extra, sub := range map[string]string{
		"2. Read a \u2014 b.":            "em dash",
		"2. NEVER do this.":              "emphasis in capitals",
		"2. Run `esc sync --forse` now.": "no flag --forse",
		"2. Run `esc sync --force` now.": "the human's yes",
	} {
		t.Run(sub, func(t *testing.T) {
			wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, extra)), 1, sub)
		})
	}
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "\n```sh\n<dir>/esc sync --force\n```")), 0, "")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Check the SLSA provenance.")), 0, "")
}

func TestMaintScratchForce(t *testing.T) {
	for _, c := range []struct {
		s    string
		want bool
	}{
		{"`<dir>/esc sync --force` changes only scratch files.", true},
		{"<dir>/esc sync --force", true},
		{"(cd <dir>/x && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc sync --force; echo \"exit $?\") 2>&1", true},
		{"Run `esc sync --force`.", false},
		{"Run `<dir>/esc diff`, then `esc sync --force`.", false},
		{"<dir>/esc diff; esc sync --force", false},
		{"Run `esc sync --force` in `<dir>/examples`.", false},
		{"Never pass `--force` here.", false},
		{"Run `<dir>/esc sync --force`, then `esc status`.", false},
		{"<dir>/esc diff && esc sync --force", false},
	} {
		if got := scratchForce(c.s); got != c.want {
			t.Errorf("scratchForce(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

func TestMaintLintScratchForceInProse(t *testing.T) {
	const name = "esc-regen-docs"
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run `<dir>/esc sync --force` now.")), 0, "")
	wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, "2. Run `<dir>/esc diff`, then `esc sync --force`.")), 1, "the human's yes")
	// L4: another skill gets no scratch exemption.
	wantMessages(t, lintMaint(t, "esc-fuzz", maintWithSteps(t, "esc-fuzz", "2. Run `<dir>/esc sync --force` now.")), 1, "the human's yes")
}

// maintRoot is the repo root as seen from this package.
const maintRoot = "../.."

func TestMaintainerSkillsPassLint(t *testing.T) {
	cli, repo := probeCLI(t), loadRepoFacts(t)
	for _, name := range maintainerSkills {
		t.Run(name, func(t *testing.T) {
			if maintainerDrafts[name] {
				t.Skipf("%s is a draft", name)
			}
			body, err := os.ReadFile(filepath.Join(maintRoot, ".claude", "skills", name, "SKILL.md"))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range lintMaintainerSkill(name, body, cli, repo) {
				t.Error(m)
			}
		})
	}
}

// TestAgentsListsMaintainerSkills holds the AGENTS.md "Maintainer skills"
// list to the skills on disk: the five maintainer skills plus sweep-sources,
// each with a .claude copy.
func TestAgentsListsMaintainerSkills(t *testing.T) {
	if len(maintainerDrafts) != 0 {
		t.Errorf("maintainerDrafts = %v, want none", maintainerDrafts)
	}
	b, err := os.ReadFile(filepath.Join(maintRoot, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	in, found := false, false
	got := map[string]bool{}
	bullet := regexp.MustCompile("^- `([^`]+)`")
	for _, l := range lines {
		if strings.HasPrefix(l, "## ") {
			in = l == "## Maintainer skills"
			found = found || in
			continue
		}
		if m := bullet.FindStringSubmatch(l); in && m != nil {
			got[m[1]] = true
		}
	}
	if !found {
		t.Fatal("AGENTS.md has no ## Maintainer skills heading")
	}
	want := map[string]bool{"sweep-sources": true}
	for _, n := range maintainerSkills {
		want[n] = true
	}
	for n := range want {
		if !got[n] {
			t.Errorf("AGENTS.md Maintainer skills does not list %q", n)
		}
	}
	for n := range got {
		if !want[n] {
			t.Errorf("AGENTS.md Maintainer skills lists unknown %q", n)
		}
		if _, err := os.Stat(filepath.Join(maintRoot, ".claude", "skills", n, "SKILL.md")); err != nil {
			t.Errorf("listed skill %q: %v", n, err)
		}
	}
}

func TestMaintainerDraftsAreKnown(t *testing.T) {
	known := map[string]bool{}
	for _, n := range maintainerSkills {
		known[n] = true
	}
	for n := range maintainerDrafts {
		if !known[n] {
			t.Errorf("draft %q is not in maintainerSkills", n)
		}
	}
}

// TestMaintainerSkillMirror holds .agents/skills/<name>/SKILL.md to a
// byte-identical regular copy of .claude/skills/<name>/SKILL.md. A symlink
// fails: esc refuses links in skill directories, and Windows checkouts break
// them.
func TestMaintainerSkillMirror(t *testing.T) {
	for _, p := range mirrorProblems(maintRoot) {
		t.Error(p)
	}
}

// mirrorProblems checks the two skill roots under root against
// maintainerSkills and maintainerDrafts.
func mirrorProblems(root string) []string {
	var probs []string
	fail := func(format string, args ...any) { probs = append(probs, fmt.Sprintf(format, args...)) }
	claudeRoot := filepath.Join(root, ".claude", "skills")
	agentsRoot := filepath.Join(root, ".agents", "skills")
	allDrafts := true
	for _, name := range maintainerSkills {
		if !maintainerDrafts[name] {
			allDrafts = false
		}
	}
	// A linked .agents or .agents/skills would make every copy below it a
	// link in effect, so refuse the link itself.
	for _, p := range []string{filepath.Join(root, ".agents"), agentsRoot} {
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			fail("%s is a symlink; it must be a regular directory", p)
		}
	}
	entries, err := os.ReadDir(agentsRoot)
	switch {
	case os.IsNotExist(err):
		if !allDrafts {
			fail("%s does not exist, but some maintainer skills are not drafts", agentsRoot)
		}
	case err != nil:
		fail("%v", err)
	default:
		known := map[string]bool{}
		for _, n := range maintainerSkills {
			known[n] = true
		}
		for _, e := range entries {
			if !known[e.Name()] {
				fail("%s holds %q, which is not a maintainer skill", agentsRoot, e.Name())
			}
		}
	}
	for _, name := range maintainerSkills {
		var bodies [][]byte
		for _, sroot := range []string{claudeRoot, agentsRoot} {
			dir := filepath.Join(sroot, name)
			file := filepath.Join(dir, "SKILL.md")
			for _, p := range []string{dir, file} {
				fi, err := os.Lstat(p)
				if err == nil && fi.Mode()&os.ModeSymlink != 0 {
					fail("%s is a symlink; it must be a regular copy", p)
				}
			}
			fi, err := os.Lstat(file)
			if maintainerDrafts[name] {
				if err == nil {
					fail("%s exists, but %s is a draft", file, name)
				}
				continue
			}
			if err != nil {
				fail("%s: %v", file, err)
				continue
			}
			if !fi.Mode().IsRegular() {
				fail("%s is not a regular file", file)
				continue
			}
			b, err := os.ReadFile(file)
			if err != nil {
				fail("%v", err)
				continue
			}
			bodies = append(bodies, b)
		}
		if len(bodies) == 2 && !bytes.Equal(bodies[0], bodies[1]) {
			fail("the two copies of %s/SKILL.md differ; copy .claude/skills to .agents/skills", name)
		}
	}
	return probs
}

// TestMaintLintFixRound1 holds the bypasses a review found: bundled and
// abbreviated flags, quotes, -R in the middle of a gh command, a yes that
// only a comment gives, and gh tokens that are not paths.
func TestMaintLintFixRound1(t *testing.T) {
	const name = "esc-release"
	for _, c := range []struct {
		label, extra string
		n            int
		sub          string
	}{
		// I1 to I3: one normalizer before every ban lookup.
		{"push -uf", "2. Run `git push -uf origin main` after the human's yes.", 1, "forbidden"},
		{"tag -fa", "2. Run `git tag -fa v1.2.3 -m x` after the human's yes.", 1, "forbidden"},
		{"push --del", "2. Run `git push --del origin x` after the human's yes.", 1, "forbidden"},
		{"tag --del", "2. Run `git tag --del v1` after the human's yes.", 1, "forbidden"},
		{"push quoted :ref", "2. Run `git push origin ':refs/tags/x'` after the human's yes.", 1, "forbidden"},
		{"push quoted +ref", "2. Run `git push origin \"+main\"` after the human's yes.", 1, "forbidden"},
		// I4: hooks.
		{"commit -n", "2. Run `git commit -n -m x` after the human's yes.", 1, "forbidden"},
		{"commit -nm", "2. Run `git commit -nm x` after the human's yes.", 1, "forbidden"},
		{"hooksPath", "2. Run `git -c core.hooksPath=/dev/null commit -m x` after the human's yes.", 1, "forbidden"},
		{"attached -c hooksPath", "2. Run `git -ccore.hooksPath=x commit -m x` after the human's yes.", 1, "forbidden"},
		{"--config-env= hooksPath", "2. Run `git --config-env=core.hooksPath=X commit -m x` after the human's yes.", 1, "forbidden"},
		{"--config-env hooksPath", "2. Run `git --config-env core.hooksPath=X commit -m x` after the human's yes.", 1, "forbidden"},
		// I5: a yes in a comment, or inside the code, is no yes.
		{"comment-only yes", "2. Run `git push origin main`. <!-- the human's yes -->", 1, "the human's yes"},
		{"yes inside code", "2. Run `git push origin main # the human's yes`.", 1, "the human's yes"},
		// I6: -R anywhere in a gh command.
		{"gh release -R edit", "2. Run `gh release -R o/r edit <tag>`.", 1, "the human's yes"},
		{"gh pr --repo merge", "2. Run `gh pr --repo o/r merge 1`.", 1, "the human's yes"},
		{"gh pr -R placeholder merge", "2. Run `gh pr -R <o>/<r> merge 1`.", 1, "the human's yes"},
		{"gh -R run list", "2. Run `gh -R tensorgroup/openescapement run list`.", 0, ""},
		{"gh --repo= view", "2. Run `gh release view <tag> --repo=tensorgroup/openescapement`.", 0, ""},
		{"gh --repo view", "2. Run `gh release view <tag> --repo tensorgroup/openescapement`.", 0, ""},
		{"gh -R run download", "2. Run `gh -R o/r run download 1 -n nope`.", 1, "nope"},
		{"cp -R missing", "2. Run `cp -R tools/nothere <dir>/x`.", 1, "does not exist"},
		// M1: git options that take a value.
		{"--namespace push", "2. Run `git --namespace x push origin main`.", 1, "the human's yes"},
		{"--attr-source push", "2. Run `git --attr-source HEAD push origin main`.", 1, "the human's yes"},
		{"--namespace --force", "2. Run `git --namespace x push --force` after the human's yes.", 1, "forbidden"},
		// M2: every way to write govulncheck.allow.
		{"quoted redirect", "2. Run `echo x >> \"govulncheck.allow\"`.", 1, "forbidden"},
		{"quoted tee", "2. Run `echo x | tee -a 'govulncheck.allow'`.", 1, "forbidden"},
		{"sed -i", "2. Run `sed -i.bak -e '$a x' govulncheck.allow`.", 1, "forbidden"},
		{"cp over", "2. Run `cp <dir>/allow govulncheck.allow`.", 1, "forbidden"},
		{"mv over", "2. Run `mv <dir>/allow govulncheck.allow`.", 1, "forbidden"},
		// M3: a quoted command name.
		{"quoted git", "2. Run `\"git\" push origin main`.", 1, "the human's yes"},
		{"quoted gh", "2. Run `'gh' release edit <tag>`.", 1, "the human's yes"},
		// M4: a tag move through the API, even with a yes.
		{"api PATCH tag", "2. Run `gh api -X PATCH repos/{owner}/{repo}/git/refs/tags/x -F force=true` after the human's yes.", 1, "forbidden"},
		{"api POST tag", "2. Run `gh api --method POST repos/{owner}/{repo}/git/refs/tags/x` after the human's yes.", 1, "forbidden"},
		// M5: gh placeholders and a ; after a path.
		{"api placeholder", "2. Run `gh api repos/{owner}/{repo}/releases/latest`.", 0, ""},
		{"trailing semicolon", "2. Run `bash tools/reproduce.sh; echo ok`.", 0, ""},
		// Beyond the list: a tag move through update-ref, and a concrete
		// gh api endpoint, which is not a repo path.
		{"update-ref tag", "2. Run `git update-ref -d refs/tags/v1.2.3` after the human's yes.", 1, "forbidden"},
		{"api endpoint", "2. Run `gh api repos/tensorgroup/openescapement/releases/latest`.", 0, ""},
		// M6: one message per banned line.
		{"banned ref not a path", "2. Run `git push origin :refs/tags/x` after the human's yes.", 1, "forbidden"},
	} {
		t.Run(c.label, func(t *testing.T) {
			wantMessages(t, lintMaint(t, name, maintWithSteps(t, name, c.extra)), c.n, c.sub)
		})
	}
}

// TestMaintainerSkillMirrorRefusesLinkedRoot is M7: .agents or
// .agents/skills as a symlink fails the mirror check.
func TestMaintainerSkillMirrorRefusesLinkedRoot(t *testing.T) {
	for _, linked := range []string{".agents", ".agents/skills"} {
		t.Run(linked, func(t *testing.T) {
			root := t.TempDir()
			target := t.TempDir()
			parent := filepath.Join(root, filepath.Dir(linked))
			if err := os.MkdirAll(parent, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(root, linked)); err != nil {
				t.Fatal(err)
			}
			if errs := mirrorProblems(root); len(errs) == 0 {
				t.Errorf("a symlinked %s passed the mirror check", linked)
			}
		})
	}
}

// TestMaintainerDocsFinalReview keeps three doc lines a final review fixed.
func TestMaintainerDocsFinalReview(t *testing.T) {
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(maintRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	agents := read("AGENTS.md")
	for _, want := range []string{
		// D2: the skill fixes a finding with a module bump or a Go bump.
		"- `esc-vuln-triage`: find whether a `govulncheck` finding is reachable, bump the module or Go, and draft the commit.",
		// D3: go run hides exit 2, so a maintainer builds the gate.
		"`go -C tools build -o <dir>/vulngate ./vulngate`",
	} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	// D1: the fuzz clause is in the bullet that adds the weekly fuzz job,
	// one time.
	log := read("CHANGELOG.md")
	const clause = "the fuzz targets (`tools/fuzz.sh`). It prints only target names and uploads no input,"
	if n := strings.Count(log, "uploads no input"); n != 1 || !strings.Contains(log, clause) {
		t.Errorf("CHANGELOG.md: want the fuzz clause once, in the supply chain bullet (found \"uploads no input\" %d times)", n)
	}
}

func TestMaintLintStepMustAndCommitOrder(t *testing.T) {
	const name = "esc-fuzz"
	good := string(goodMaintainerSkill(name))
	wantMessages(t, lintMaint(t, name, mustReplace(t, good, "   - "+maintainerStepMust[name][0]+"\n", "")), 1, "lacks the required text")
	swapped := mustReplace(t, good, "git add -- <files>\ngit diff --cached\n", "git diff --cached\ngit add -- <files>\n")
	wantMessages(t, lintMaint(t, name, swapped), 1, "in the order")
}
