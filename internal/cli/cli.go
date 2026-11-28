// Package cli implements the esc command-line interface.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/engine"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/internal/publisher"
	"github.com/tensorgroup/openescapement/internal/render"
	"github.com/tensorgroup/openescapement/internal/updatecheck"
)

// devVersion is Version when -ldflags did not stamp it.
const devVersion = "0.1.0-dev"

// Version, Commit, and Date are stamped at release time via -ldflags
// (see .goreleaser.yaml). Defaults identify from-source dev builds.
var (
	Version = devVersion
	Commit  = "unknown"
	Date    = "unknown"
)

func init() {
	engine.EscVersion = resolveVersion(Version, debug.ReadBuildInfo)
}

// resolveVersion is the esc version recorded with the built-in skills. A
// stamped Version wins. Otherwise the build info's module version is used
// without the leading v: a `go install ...@v0.3.0` build gives 0.3.0, and a
// build from a git checkout usually gives a Go pseudo-version. An empty or
// "(devel)" module version, or no build info at all, gives "(devel)". A
// pseudo-version and "(devel)" are both dev builds under Decision 3.
func resolveVersion(stamped string, readBuildInfo func() (*debug.BuildInfo, bool)) string {
	if stamped != devVersion {
		return stamped
	}
	info, ok := readBuildInfo()
	if !ok || info == nil {
		return "(devel)"
	}
	v := strings.TrimPrefix(info.Main.Version, "v")
	if v == "" || v == "(devel)" {
		return "(devel)"
	}
	return v
}

const usage = `esc — deterministic governance for your AI usage

Usage:
  esc init [--yes] [--with-skills] [--marker above|end] [--json]
                                 Scaffold .escapement/config.json
                                 --yes accepts the recommended (no-write)
                                 answer to every prompt
                                 --with-skills adds the esc skills (builtin:esc) without asking
                                 --marker writes the block marker into the files it found (needs git)
  esc sync [--force]             Fetch, verify, render, and write policy artifacts
                                 --force overwrites hand-edited managed regions
  esc status [--check]           Report drift; --check exits non-zero on findings
  esc diff [--against REF [--source SRC]]
                                 Show drift diffs, or policy changes vs another ref
  esc update [--source SRC] --ref REF
                                 Bump a pack pin in config + lock (run sync after)
  esc render --stdout            Print rendered targets without writing
  esc serve [--demo] [--addr ADDR] [--data-dir DIR] [--token TOKEN]
                                 Launch the admin portal server
                                 --token sets the auth token (default: random)
  esc pack add-skill URL[#subdir] [--ref REF] [--only a,b]
  esc pack update-skill [name...] [--all] [--ref REF] [--force]
  esc pack outdated [--check]
                                 Author commands (run in the pack repo):
                                 vendor and maintain external skills
  esc version                    Print version

Exit codes: 0 ok · 1 drift/constraint findings · 2 usage · 3 integrity/signature · 4 error
`

// getwd is os.Getwd, a seam so a test can make it fail.
var getwd = os.Getwd

// Main is the process entry: it finds the working directory and runs esc
// there. A getwd failure is exit 4, as the error object when args ask for
// --json and as the "esc: " line otherwise.
func Main(args []string, stdout, stderr io.Writer) int {
	root, err := getwd()
	if err != nil {
		o := newCmdOut(stdout, stderr)
		o.json = wantsJSON(args)
		return o.fail(err)
	}
	return Run(root, args, stdout, stderr)
}

// Run executes esc in the repo rooted at root. Returns the process exit code.
func Run(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	// Bound all git/network work so a hostile or dead remote can't hang CI.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	var err error
	switch args[0] {
	case "init":
		return cmdInit(ctx, root, args[1:], stdout, stderr)
	case "sync":
		return cmdSync(ctx, root, args[1:], stdout, stderr)
	case "status":
		return cmdStatus(ctx, root, args[1:], stdout, stderr)
	case "diff":
		return cmdDiff(ctx, root, args[1:], stdout, stderr)
	case "update":
		return cmdUpdate(ctx, root, args[1:], stdout, stderr)
	case "render":
		err = cmdRender(ctx, root, args[1:], stdout, stderr)
	case "serve":
		// No ctx: serve runs until SIGINT/SIGTERM, well past the 10-minute
		// timeout above, and builds its own signal-bound context.
		return cmdServe(root, args[1:], stdout, stderr)
	case "pack":
		return cmdPack(ctx, root, args[1:], stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "esc %s (commit %s, built %s)\n", Version, Commit, Date)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		if wantsJSON(args) {
			if err := writeErrorObject(stdout, usageObject(2, fmt.Sprintf("unknown command %q", args[0]))); err == nil {
				return 2
			}
		}
		fmt.Fprintf(stderr, "esc: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	return exitCode(err, stderr)
}

func exitCode(err error, stderr io.Writer) int {
	if err == nil {
		return 0
	}
	fmt.Fprintf(stderr, "esc: %v\n", err)
	return exitFor(err)
}

// configTemplate builds the scaffolded config. targets, when non-empty,
// pre-fills the targets list from what esc init detected already in the repo
// (see detectExisting) so a first sync does not conjure a target file the
// repo never had. An empty targets list is omitted entirely: empty (or
// absent) means "all targets" (config.Config.Targets), the correct default
// for a greenfield repo.
func configTemplate(targets []string, skills bool) *config.Config {
	c := &config.Config{
		Schema:             config.Schema,
		Packs:              []config.PackRef{},
		AllowedSignersFile: ".escapement/allowed_signers",
	}
	if skills {
		c.Packs = append(c.Packs, config.PackRef{Source: config.BuiltinSource})
	}
	if len(targets) > 0 {
		c.Notes = "targets lists what esc init found in this repo. Remove an entry to stop managing that target."
		if skills {
			c.Notes = "targets lists what esc init found in this repo, plus what it added."
		}
		c.Targets = targets
	}
	return c
}

const signersTemplate = `# SSH allowed signers for pack verification (see ssh-keygen -Y).
# Format: <principal> <key-type> <public-key>
# policy-team@acme.example ssh-ed25519 AAAA...
`

// initResult is the success object of `esc init --json`. targets is the
// list init wrote into config.json ([] means all targets); detected is the
// instruction files init found, in the order init reports them. Both
// arrays are always present.
type initResult struct {
	Schema   int            `json:"schema"`
	Command  string         `json:"command"`
	Config   string         `json:"config"`
	Targets  []string       `json:"targets"`
	Detected []initDetected `json:"detected"`
	Skills   bool           `json:"skills"`
	Marked   []string       `json:"marked"`
}

type initDetected struct {
	Target string `json:"target"`
	Path   string `json:"path"`
}

// cmdInit parses init's own flags and returns the process exit code
// directly, matching cmdSync/cmdStatus/cmdDiff: a flag-parse failure (e.g.
// `esc init -h`) is a usage error (exit 2), not routed through exitCode's
// generic default (exit 4). With --json it never prompts and never writes
// to a detected file: it behaves as a non-interactive run.
func cmdInit(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	o := newCmdOut(stdout, stderr)
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(flagOutput(args, stderr))
	yes := fs.Bool("yes", false, "take the recommended answer for every question no flag answers (the recommended answers add nothing and modify no detected file)")
	withSkills := fs.Bool("with-skills", false, "add the esc skills (builtin:esc) to the config without asking")
	marker := fs.String("marker", "", "write the managed-block marker into each eligible detected file: above (below any frontmatter) or end; needs a git repository")
	asJSON := fs.Bool("json", false, "print a machine-readable JSON result instead of human-readable output (never prompts)")
	perr := fs.Parse(args)
	o.setJSON(perr == nil, *asJSON, args)
	if perr != nil {
		return o.usage(2, flagDetail(o, perr))
	}
	// init takes no positional arguments, and silently ignoring one is not a
	// harmless nicety: `esc init /some/other/repo` looks like it targeted
	// that path and instead scaffolds .escapement/ into the current
	// directory. That exact mistake happened while this command was being
	// built. Refuse it as a usage error rather than write somewhere the
	// caller plainly did not mean.
	if fs.NArg() > 0 {
		// The flag package stops at the first positional argument, so a
		// --json after it was never parsed. wantsJSON scans the whole
		// argument list. --marker is the one flag with a value; only a
		// value spelled like --json could be misread, and that run is a
		// usage error either way.
		o.json = wantsJSON(args)
		return o.usage(2, fmt.Sprintf("esc init takes no arguments (got %q); run it from the repository root, or use `cd`\n", fs.Arg(0)))
	}
	// An old config.yaml stops init before it writes anything: scaffolding
	// config.json beside it would leave two configs that disagree. CheckOld
	// runs CheckDir first, so a symlinked or non-directory .escapement is a
	// containment refusal, not "already exists", before config.json is
	// looked up through it.
	if err := config.CheckOld(root); err != nil {
		return o.fail(err)
	}
	// Detection is read-only and runs before anything is written: a
	// detection error must abort before the repo is touched.
	detected, err := detectExisting(root)
	if err != nil {
		return o.fail(err)
	}
	// Lstat, not Stat: a symlink at config.json, dangling or not, is a
	// containment refusal, the same one status and sync give. Any other
	// existing entry is the usage error a skill must not "fix" by deleting
	// the config.
	cfgPath := config.Path(root)
	if fi, err := os.Lstat(cfgPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return o.fail(esc.Containmentf("refusing to write %s: it is a symlink", cfgPath))
		}
		return o.fail(asUsage(fmt.Errorf("%s already exists", cfgPath)))
	}
	// --marker is checked in full before any write: the value, then whether
	// git can undo what the flag writes.
	markerSet := false
	fs.Visit(func(f *flag.Flag) { markerSet = markerSet || f.Name == "marker" })
	markerPos, err := parseMarker(*marker, markerSet)
	if err != nil {
		return o.fail(err)
	}
	if markerPos != placeDefault {
		if err := markerNeedsGit(ctx, root); err != nil {
			return o.fail(err)
		}
	}
	// One reader for every question init asks, made here, before the
	// greenfield return below, so the skills question is asked in a
	// greenfield repo too. A fresh reader per question would lose whatever
	// the first read buffered past its newline. JSON mode never prompts,
	// and no reader is made when flags already answer every question.
	var br *bufio.Reader
	if !o.json && (!*withSkills || markerPos == placeDefault) {
		if in, interactive := initInteractive(*yes); interactive {
			br = bufio.NewReader(in)
		}
	}
	// The skills question comes before the first write, so a Ctrl-C here
	// leaves nothing behind.
	addSkills := *withSkills
	if !addSkills && br != nil {
		var ended bool
		if addSkills, ended = askSkills(o.stdout, br); ended {
			// Ctrl-D ends the TTY session: no placement question follows.
			br = nil
		}
	}
	// EnsureDir refuses a symlinked .escapement before the first write.
	if err := config.EnsureDir(root); err != nil {
		return o.fail(err)
	}
	targets := detectedTargets(detected)
	if addSkills {
		targets = withSkillsTarget(targets)
	}
	if err := configTemplate(targets, addSkills).Save(root); err != nil {
		return o.fail(err)
	}
	// Scaffold only what is absent. Lstat sees a symlink (even a dangling
	// one) as present, and CreateNew's O_EXCL never writes through a link.
	for _, f := range []struct{ name, body string }{
		{"allowed_signers", signersTemplate},
		{".gitignore", updatecheck.GitignoreBody()},
	} {
		p := filepath.Join(root, config.Dir, f.name)
		fi, err := os.Lstat(p)
		switch {
		case os.IsNotExist(err):
			if err := esc.CreateNew(p, []byte(f.body), 0o644); err != nil {
				return o.fail(err)
			}
		case err == nil && fi.Mode()&os.ModeSymlink != 0 && !o.json:
			// --json keeps stderr empty on success; the notice is human
			// output only.
			fmt.Fprintf(stderr, "esc: notice: %s is a symlink; left as is, nothing written through it\n", filepath.Join(config.Dir, f.name))
		}
	}
	if o.json {
		// The skip lines are human output; JSON reports what was marked.
		marked, err := applyMarker(ctx, root, io.Discard, detected, markerPos)
		if err != nil {
			return o.fail(err)
		}
		return o.fail(writeInitResult(o.stdout, targets, detected, addSkills, marked))
	}
	fmt.Fprintf(o.stdout, "Initialized %s\n", cfgPath)
	if addSkills {
		fmt.Fprintf(o.stdout, "Added the esc skills (%s). `esc sync` writes them to .claude/skills.\n", config.BuiltinSource)
	}
	if len(detected) == 0 {
		if addSkills {
			fmt.Fprintln(o.stdout, "Run `esc sync` to write them. Add pack sources to the config for policy.")
		} else {
			fmt.Fprintln(o.stdout, "Add pack sources to the config, then run `esc sync`.")
		}
		return 0
	}
	fmt.Fprintln(o.stdout)
	explainDetection(o.stdout, detected)
	// The marker comes last: everything above it is config scaffolding that
	// a user who declines every offer still ends up with, working. A write
	// failure here (as opposed to a routine skip, which is only printed)
	// still leaves that scaffolding in place, but must not exit 0: a script
	// relying on the exit code needs to be able to tell a write failed.
	if markerPos != placeDefault {
		_, err := applyMarker(ctx, root, o.stdout, detected, markerPos)
		return o.fail(err)
	}
	_, err = offerPlacement(ctx, root, o.stdout, detected, br)
	return o.fail(err)
}

// withSkillsTarget adds the skills target to an explicit targets list that
// lacks it, in targetOrder order. An empty list means all targets, which
// already include skills, so it stays empty.
func withSkillsTarget(targets []string) []string {
	if len(targets) == 0 || slices.Contains(targets, render.TargetSkills) {
		return targets
	}
	present := map[string]bool{render.TargetSkills: true}
	for _, t := range targets {
		present[t] = true
	}
	out := []string{}
	for _, t := range targetOrder {
		if present[t] {
			out = append(out, t)
		}
	}
	return out
}

// writeInitResult writes the init success object. targets is exactly what
// init wrote into config.json; nil encodes as [].
func writeInitResult(w io.Writer, targets []string, detected []Detected, skills bool, marked []string) error {
	res := initResult{
		Schema:   1,
		Command:  "init",
		Config:   filepath.ToSlash(filepath.Join(config.Dir, "config.json")),
		Targets:  append([]string{}, targets...),
		Detected: []initDetected{},
		Skills:   skills,
		Marked:   append([]string{}, marked...),
	}
	for _, d := range orderDetected(detected) {
		res.Detected = append(res.Detected, initDetected{Target: d.Target, Path: d.Path})
	}
	return writeJSONValue(w, res)
}

// maybeUpdates is the update-check seam: production wires the real TTY-backed
// throttle; tests inject updatecheck.MaybeIO with a deterministic interactivity
// flag and prompt reader so no test can ever block on real stdin.
var maybeUpdates = func(ctx context.Context, root string, stderr io.Writer, vet updatecheck.Vet) *updatecheck.Decision {
	return updatecheck.Maybe(ctx, root, os.Stdin, stderr, vet)
}

// checkForUpdates runs the overdue throttle before a command's main logic. On
// an interactive accept it first plans the config with each stale tag pack
// moved to its latest tag (read-only); a candidate that does not plan (an
// old-format tag, say) logs nothing, saves nothing, and prints one line. Then
// it re-pins and syncs (a bare sync would keep the old pin for tag-pinned
// packs). If that sync fails, the original config is restored so an
// automatic prompt can never strand a pin that was never verified. It never
// fails the invoking command.
// changed reports that config.json now holds a different pin, so a plan made
// before the check is stale and the caller must plan again.
func checkForUpdates(ctx context.Context, root string, stderr io.Writer) (changed bool) {
	vet := func(statuses []updatecheck.PackStatus) error {
		cfg, moved, err := bumpedConfig(root, statuses)
		if err != nil || !moved {
			return err
		}
		_, err = engine.PlanConfig(ctx, root, cfg)
		return err
	}
	d := maybeUpdates(ctx, root, stderr, vet)
	if d == nil || !d.Accepted {
		return false
	}
	cfgPath := config.Path(root)
	orig, err := os.ReadFile(cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "esc: applying updates failed: %v\n", err)
		return false
	}
	changed, err = bumpPins(root, d.Packs)
	if err != nil {
		fmt.Fprintf(stderr, "esc: applying updates failed: %v\n", err)
		return false
	}
	if err := syncOnce(ctx, root, false, stderr, stderr); err != nil {
		if !changed {
			// bumpPins never touched config.json, so there is nothing to
			// restore — reporting a restore would be spurious.
			fmt.Fprintf(stderr, "esc: update sync failed: %v\n", err)
			return false
		}
		if rerr := restoreConfig(root, orig); rerr != nil {
			fmt.Fprintf(stderr, "esc: update sync failed: %v (config restore also failed: %v)\n", err, rerr)
			return true
		}
		fmt.Fprintf(stderr, "esc: update aborted, config restored: %v\n", err)
		return false
	}
	return changed
}

// planThenCheckUpdates is the read-before-write order every policy command
// follows (Decision 11): stop on an old config.yaml, then plan (read-only),
// and only then run the update check, which can append to the update-check
// log and, on an accept, sync. A plan error returns before the check, so an
// old file or a broken config never writes a log entry. A check that moved
// a pin makes the first plan stale, so the command plans again.
func planThenCheckUpdates(ctx context.Context, root string, stderr io.Writer) (*engine.PlanResult, error) {
	if err := config.CheckOld(root); err != nil {
		return nil, err
	}
	plan, err := engine.Plan(ctx, root)
	if err != nil {
		return nil, err
	}
	if checkForUpdates(ctx, root, stderr) {
		return engine.Plan(ctx, root)
	}
	return plan, nil
}

// restoreConfig puts config.json's original bytes back after a failed
// update sync. It refuses a symlinked .escapement directory or config.json
// (a plain error) and fsyncs, through esc.WriteFileAtomic.
func restoreConfig(root string, orig []byte) error {
	if err := config.EnsureDir(root); err != nil {
		return err
	}
	return esc.WriteFileAtomic(config.Path(root), orig, 0o644)
}

// restoreFile atomically writes content back to path (temp file + rename in
// the destination directory, matching the repo's atomic-write invariant).
// The destination's existing permission bits are preserved rather than
// forced to 0o644: a caller's CLAUDE.md at 0o600, say, must not be silently
// widened to world-readable just because escapement rewrote it. A
// destination that doesn't exist yet falls back to 0o644.
func restoreFile(path string, content []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".esc-restore-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// bumpPins re-pins each stale tag pack in config.json to its latest tag.
// Branch pins are left unchanged — a plain sync picks up the new tip. The
// returned changed is true iff config.json was modified and saved, so callers
// can tell a genuine rewrite apart from a no-op (e.g. only branch pins were
// stale).
func bumpPins(root string, statuses []updatecheck.PackStatus) (changed bool, err error) {
	cfg, changed, err := bumpedConfig(root, statuses)
	if err != nil || !changed {
		return false, err
	}
	if err := cfg.Save(root); err != nil {
		return false, err
	}
	return true, nil
}

// bumpedConfig loads config.json and moves each stale tag pack to its latest
// tag in memory. Nothing is saved.
func bumpedConfig(root string, statuses []updatecheck.PackStatus) (cfg *config.Config, changed bool, err error) {
	cfg, err = config.Load(root)
	if err != nil {
		return nil, false, err
	}
	for _, s := range statuses {
		if !s.Updates || s.Kind != "tag" {
			continue
		}
		for i := range cfg.Packs {
			if cfg.Packs[i].Source == s.Source {
				cfg.Packs[i].Ref = s.Latest
				changed = true
			}
		}
	}
	return cfg, changed, nil
}

// cmdSync parses sync's own flags and returns the process exit code
// directly, matching cmdStatus/cmdDiff: a flag-parse failure is a usage
// error (exit 2), not routed through exitCode's default (exit 4).
//
// Every failure goes through o (cmdOut), so --json gets the error object;
// TestJSONCommandsFailThroughCmdOut enforces it.
func cmdSync(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	o := newCmdOut(stdout, stderr)
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(flagOutput(args, stderr))
	force := fs.Bool("force", false, "overwrite hand-edited managed regions instead of skipping them")
	asJSON := fs.Bool("json", false, "print a machine-readable JSON report instead of human-readable output")
	err := fs.Parse(args)
	o.setJSON(err == nil, *asJSON, args)
	if err != nil {
		return o.usage(2, flagDetail(o, err))
	}
	if err := config.CheckOld(root); err != nil {
		return o.fail(err)
	}
	if o.json {
		return o.fail(syncJSON(ctx, root, *force, o.stdout, stderr))
	}
	return o.fail(syncOnce(ctx, root, *force, o.stdout, stderr))
}

// flagDetail is the usage detail for a flag parse failure: empty in human
// mode, because the flag package already printed, and the flag error text
// in JSON mode.
func flagDetail(o *cmdOut, err error) string {
	if o.json {
		return err.Error()
	}
	return ""
}

// syncJSON runs the same fetch/verify/write pipeline as syncOnce but skips
// every human-readable progress line: --json's contract is a single JSON
// document on stdout, nothing on stderr. Findings are re-derived via
// engine.Status after Apply rather than hand-rolled from SyncResult, so the
// report reflects the actual post-write state on disk (including any
// artifact Apply declined to touch) instead of an assumption about what
// Apply did.
func syncJSON(ctx context.Context, root string, force bool, stdout, stderr io.Writer) error {
	plan, err := engine.Plan(ctx, root)
	if err != nil {
		return err
	}
	res, err := engine.Apply(root, plan, force)
	if err != nil {
		return err
	}
	updatecheck.RecordSync(ctx, root, plan.PackObjs)
	st, err := engine.Status(ctx, root)
	if err != nil {
		return err
	}
	rep, coll, err := writeJSONReport(ctx, root, stdout, st, res)
	if err != nil {
		return err
	}
	// Publish runs only after the lockfile write (engine.Apply, above),
	// updatecheck.RecordSync, and every byte of stdout output: nothing past
	// this point may change the exit code (see publisher.Publish's doc
	// comment for why it has no error return at all).
	publisher.Publish(ctx, root, rep, packsOf(st), coll, stderr, time.Now())
	return nil
}

// buildPublishReport assembles the same Report document writeJSONReport
// puts on the wire (NewReport, then PopulateDiffs for the diff-bearing
// finding kinds) so the JSON path and the two human-output paths that also
// publish (syncOnce, cmdStatus's text branch) share one assembly pipeline
// rather than growing a second, divergent one.
func buildPublishReport(ctx context.Context, root string, st *engine.StatusResult, coll engine.Collection, sync *engine.SyncResult) (*engine.Report, error) {
	rep := engine.NewReport(st, coll, sync)
	if err := engine.PopulateDiffs(ctx, root, st.Plan, rep); err != nil {
		return nil, err
	}
	return rep, nil
}

// packsOf returns the packs behind st's Plan, or nil if st carries no Plan
// (st.Plan is never nil after a successful engine.Status in production, but
// every caller here guards it anyway rather than assume a hand-built
// StatusResult always sets it, matching writeJSONReport's own guard).
func packsOf(st *engine.StatusResult) []*pack.Pack {
	if st.Plan == nil {
		return nil
	}
	return st.Plan.PackObjs
}

// writeJSONReport resolves the reporting Collection, assembles the Report
// document via buildPublishReport, and writes it to stdout as indented JSON
// for stable, diffable output. Shared by cmdStatus and cmdSync's --json
// paths; sync is nil for a status report. Returns the assembled Report and
// Collection so callers can hand them to publisher.Publish without
// rebuilding either.
func writeJSONReport(ctx context.Context, root string, stdout io.Writer, st *engine.StatusResult, sync *engine.SyncResult) (*engine.Report, engine.Collection, error) {
	// st.Plan is never nil after a successful engine.Status in production
	// (Status always sets it before returning a nil error), but NewReport
	// itself guards against a nil Plan, so this call site should too rather
	// than assume a caller never passes a hand-built StatusResult.
	var coll engine.Collection
	if st.Plan != nil {
		var err error
		coll, err = engine.ResolveReporting(st.Plan.PackObjs, st.Plan.Config)
		if err != nil {
			return nil, engine.Collection{}, err
		}
	}
	rep, err := buildPublishReport(ctx, root, st, coll, sync)
	if err != nil {
		return nil, engine.Collection{}, err
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, engine.Collection{}, err
	}
	if _, err := stdout.Write(data); err != nil {
		return nil, engine.Collection{}, err
	}
	if _, err := stdout.Write([]byte("\n")); err != nil {
		return nil, engine.Collection{}, err
	}
	return rep, coll, nil
}

// syncOnce runs one sync (fetch, verify, render, write) and reports the
// result. Shared by cmdSync (which owns --force and usage-error handling)
// and checkForUpdates' auto-sync after an accepted interactive update,
// which has no flags of its own and needs the underlying error for its own
// restore-on-failure message rather than a bare exit code.
func syncOnce(ctx context.Context, root string, force bool, stdout, stderr io.Writer) error {
	plan, err := engine.Plan(ctx, root)
	if err != nil {
		return err
	}
	res, err := engine.Apply(root, plan, force)
	if err != nil {
		return err
	}
	updatecheck.RecordSync(ctx, root, plan.PackObjs)
	skipped := make(map[string]bool, len(res.Skipped))
	for _, s := range res.Skipped {
		skipped[s.Subject] = true
	}
	adopted := make(map[string]bool, len(res.Adopted))
	for _, s := range res.Adopted {
		adopted[s] = true
	}
	// Applied and skipped counts both go on stdout: len(plan.Artifacts)
	// alone would report a declined artifact as "synced" to anyone reading
	// only stdout, when its content is stderr-only. Adopted artifacts are
	// folded into neither count — nothing was written (unlike Applied) and
	// nothing was declined (unlike Skipped) — so they get their own mark
	// below and their own stderr notice, not a count in this line.
	fmt.Fprintf(stdout, "Synced %d pack(s), %d artifact(s) applied, %d skipped:\n",
		len(plan.Packs), len(res.Applied), len(res.Skipped))
	for _, a := range plan.Artifacts {
		mark := ""
		switch {
		case skipped[a.Path]:
			mark = "  (skipped, see warning below)"
		case adopted[a.Path]:
			mark = "  (adopted, see notice below)"
		}
		fmt.Fprintf(stdout, "  %-10s %s%s\n", a.Kind, a.Path, mark)
	}
	// A declined artifact must not fail the rollout: sync still exits 0.
	// Exit-0 from sync no longer asserts the repo matches policy; compliance
	// gating belongs on `esc status --check`.
	for _, s := range res.Skipped {
		fmt.Fprintf(stderr, "  skipped %s: %s\n", s.Subject, s.Reason)
		fmt.Fprintf(stderr, "    %s\n", skipHint(s))
	}
	for _, s := range res.Adopted {
		fmt.Fprintf(stderr, "  adopted %s: existing content matches pack output exactly\n", s)
	}
	for _, n := range plan.Notices {
		fmt.Fprintf(stderr, "  notice: %s\n", n)
	}
	publishSyncResult(ctx, root, res, stderr)
	return nil
}

// publishSyncResult resolves fresh status and the reporting collection
// purely to feed publisher.Publish: syncOnce's own stdout/stderr output
// above is already complete, and the lockfile write and RecordSync already
// happened in syncOnce before this call, so everything from here on is the
// publish side channel. Any failure resolving status or the reporting
// level here is reported on stderr and swallowed rather than returned:
// nothing this deep in an already-successful sync may change its exit
// code, the same non-fatality Publish itself guarantees for the network
// half of this path.
func publishSyncResult(ctx context.Context, root string, sync *engine.SyncResult, stderr io.Writer) {
	st, err := engine.Status(ctx, root)
	if err != nil {
		fmt.Fprintf(stderr, "esc: resolving status for publish failed: %v\n", err)
		return
	}
	var coll engine.Collection
	if st.Plan != nil {
		coll, err = engine.ResolveReporting(st.Plan.PackObjs, st.Plan.Config)
		if err != nil {
			fmt.Fprintf(stderr, "esc: resolving reporting level for publish failed: %v\n", err)
			return
		}
	}
	rep, err := buildPublishReport(ctx, root, st, coll, sync)
	if err != nil {
		fmt.Fprintf(stderr, "esc: building publish report failed: %v\n", err)
		return
	}
	publisher.Publish(ctx, root, rep, packsOf(st), coll, stderr, time.Now())
}

// skipHint is the one-line remedy printed under a declined artifact.
//
// This used to be a single blanket line, `esc diff` to inspect · `esc sync
// --force` to overwrite, printed once after every skip. It is only true of a
// hand-edited artifact still in the effective set. engine.PopulateDiffs
// populates diffs for Altered findings only, so for either orphan decline
// `esc diff` prints nothing at all, and for the unmanaged-file decline
// --force is not the answer either: force is consent to overwrite
// escapement's own content, and those files are the team's. Each line names
// what is actually on disk and what would resolve it.
func skipHint(s engine.Skipped) string {
	switch s.Cause {
	case engine.SkipOrphanDirUnmanaged:
		return "the pack files are gone and the rest is yours · delete that directory to be rid of it"
	case engine.SkipOrphanDirEdited:
		// Not "revert the edit": the same cause fires when a pack-provided
		// file was deleted or became unreadable, and there is nothing to
		// revert then. The whole-manifest hash cannot name the file either,
		// so the remedy has to describe the end state rather than the action.
		return "nothing was removed · restore the pack files as synced, or `esc sync --force` to retire the directory"
	case engine.SkipOrphanBlockEdited:
		return "the block is still in that file · `esc sync --force` to remove it"
	case engine.SkipUnmanagedDirAtTarget:
		return "escapement never owned that directory · move it aside, then `esc sync` (`--force` does not override this)"
	case engine.SkipTeamFileAtPackPath:
		return "a file the team added is where the pack now puts one · move it aside, then `esc sync` (`--force` does not override this)"
	case engine.SkipUnmanagedFileAtTarget:
		return "escapement never owned that file · move it aside, then `esc sync` (`--force` does not override this)"
	case engine.SkipOrphanFileEdited:
		return "the file is still there · revert it to the synced content, or `esc sync --force` to remove it"
	default:
		return "`esc diff` to inspect · `esc sync --force` to overwrite"
	}
}

// cmdStatus fails through o (cmdOut) like cmdSync. Its one other non-zero
// exit is exitFindings, after the report is written.
func cmdStatus(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	o := newCmdOut(stdout, stderr)
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(flagOutput(args, stderr))
	check := fs.Bool("check", false, "exit non-zero when any artifact is not in sync")
	asJSON := fs.Bool("json", false, "print a machine-readable JSON report instead of human-readable output")
	perr := fs.Parse(args)
	o.setJSON(perr == nil, *asJSON, args)
	if perr != nil {
		return o.usage(2, flagDetail(o, perr))
	}
	// The interactive update-check prompt writes progress to stderr and can
	// read from stdin; --json's contract is a clean, non-interactive
	// machine-readable document, so it must never trigger that prompt.
	var st *engine.StatusResult
	var err error
	// A symlinked or non-directory .escapement is refused here (CheckOld runs
	// CheckDir first), as sync refuses it: otherwise status --check would pass
	// a repo that sync stops on.
	err = config.CheckOld(root)
	switch {
	case err != nil:
	case o.json:
		st, err = engine.Status(ctx, root)
	default:
		var plan *engine.PlanResult
		if plan, err = planThenCheckUpdates(ctx, root, stderr); err == nil {
			st, err = engine.StatusFromPlan(ctx, root, plan)
		}
	}
	if err != nil {
		return o.fail(err)
	}
	hasViolation := false
	for _, f := range st.Findings {
		if f.State == engine.ConstraintViolated {
			hasViolation = true
		}
	}
	if o.json {
		rep, coll, err := writeJSONReport(ctx, root, o.stdout, st, nil)
		if err != nil {
			return o.fail(err)
		}
		// After all stdout output: see syncJSON's identical placement note.
		publisher.Publish(ctx, root, rep, packsOf(st), coll, stderr, time.Now())
	} else {
		// st.Plan is never nil after a successful engine.Status in production,
		// but guard it anyway rather than assume every caller (or future test)
		// passes a fully-populated StatusResult (see writeJSONReport's identical
		// guard). Resolved here, not before the JSON branch above, because
		// only this human-output path consumes coll; writeJSONReport resolves
		// its own independently, and the JSON path must not pay for a second
		// resolution it never uses.
		var coll engine.Collection
		if st.Plan != nil {
			coll, err = engine.ResolveReporting(st.Plan.PackObjs, st.Plan.Config)
			if err != nil {
				return o.fail(err)
			}
		}
		for _, f := range st.Findings {
			suffix := ""
			if f.Amendment != nil {
				// Items and Content are mutually exclusive in every producer
				// today (newAmendment, internal/engine/amendment.go): block/file
				// findings set Content, dir/json-keys findings set Items, never
				// both. If a future amendment ever carried both, this switch
				// would silently drop the Lines count in favor of the Items
				// count; revisit this comment if that invariant ever changes.
				switch {
				case len(f.Amendment.Items) > 0:
					suffix = fmt.Sprintf("  ·  %d unmanaged %s preserved",
						len(f.Amendment.Items), plural(len(f.Amendment.Items), "file", "files"))
				default:
					suffix = fmt.Sprintf("  ·  +%d lines local", f.Amendment.Lines)
				}
			}
			if f.Duplicate != nil {
				if f.Duplicate.Same {
					suffix += "  ·  also installed at user level (same content)"
				} else {
					suffix += "  ·  also installed at user level (differs)"
				}
			}
			if f.State == engine.InSync {
				fmt.Fprintf(stdout, "  ✓ %-20s in sync%s\n", f.Subject, suffix)
				continue
			}
			fmt.Fprintf(stdout, "  ✗ %-20s %s: %s%s\n", f.Subject, f.State, f.Detail, suffix)
			if f.State == engine.Altered {
				fmt.Fprintf(stdout, "  %-22s `esc diff` to inspect · `esc sync --force` to overwrite\n", "")
			}
		}
		if st.Clean() {
			fmt.Fprintln(stdout, "All policy artifacts in sync.")
		} else {
			fmt.Fprintln(stdout, "Drift detected. Run `esc diff` to inspect, `esc sync` to reconcile.")
		}
		// Unconditional: a team must be able to discover that its own
		// additions are reported upstream without reading the pack
		// manifest. Never gated behind a verbose flag.
		//
		// Future tense, deliberately, even now that Publish exists (below):
		// whether THIS run actually transmits anything still depends on the
		// pack declaring reporting.endpoint and ESC_PORTAL_TOKEN being set,
		// neither of which this notice's condition (coll.Amendments,
		// anyAmendment) inspects. A present-tense claim here would overstate
		// what a repo with a resolved level but no endpoint/token configured
		// actually sends, which is nothing.
		if coll.Amendments != engine.ReportOff && anyAmendment(st.Findings) {
			what := "counts and hashes only"
			if coll.Amendments == engine.ReportContent {
				what = "including content"
			}
			fmt.Fprintf(stdout, "\nLocal amendments will be reported upstream once a publisher is configured, %s.\n", what)
			fmt.Fprintln(stdout, `(pack policy; set "report_amendments" to "metrics" or "off" in .escapement/config.json to withhold)`)
		}
		// After all stdout output above, exactly like the JSON branch:
		// build the same Report shape writeJSONReport would have (via the
		// shared buildPublishReport) purely to feed Publish. A failure here
		// is reported and swallowed, never returned, so it cannot change
		// this command's exit code any more than a publish failure itself
		// could.
		if rep, err := buildPublishReport(ctx, root, st, coll, nil); err != nil {
			fmt.Fprintf(stderr, "esc: building publish report failed: %v\n", err)
		} else {
			publisher.Publish(ctx, root, rep, packsOf(st), coll, stderr, time.Now())
		}
	}
	if st.Clean() {
		return 0
	}
	// Constraint violations (e.g. an unacknowledged custom target, §2.3) are
	// fail-closed: they block Apply outright, so status must surface them as a
	// non-zero exit even without --check, not just as ordinary drift. Orphaned
	// managed blocks (§3) are drift-family, not violations — the next sync
	// self-heals them, so they are reported but do not force a non-zero exit
	// without --check.
	if *check || hasViolation {
		return exitFindings
	}
	return 0
}

// plural returns one when n == 1, many otherwise.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// anyAmendment reports whether any finding carries a local amendment,
// gating the collection notice in cmdStatus.
func anyAmendment(fs []engine.Finding) bool {
	for _, f := range fs {
		if f.Amendment != nil {
			return true
		}
	}
	return false
}

// diffResult is the success object of `esc diff --json`.
type diffResult struct {
	Schema  int             `json:"schema"`
	Command string          `json:"command"`
	Changes []engine.Change `json:"changes"`
}

// cmdDiff fails through o (cmdOut). Its one other non-zero exit is
// exitFindings: the diff (or the JSON object) on stdout names the changes.
func cmdDiff(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	o := newCmdOut(stdout, stderr)
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(flagOutput(args, stderr))
	against := fs.String("against", "", "compare rendered policy against another pack ref")
	src := fs.String("source", "", "which configured pack source to re-pin (for --against)")
	asJSON := fs.Bool("json", false, "print every change that esc sync --force would make as one JSON object (skips the update check)")
	perr := fs.Parse(args)
	o.setJSON(perr == nil, *asJSON, args)
	if perr != nil {
		return o.usage(2, flagDetail(o, perr))
	}
	if o.json && *against != "" {
		return o.usage(2, "diff: --json cannot be used with --against")
	}
	if err := config.CheckOld(root); err != nil {
		return o.fail(err)
	}
	cur, next, err := diffPlans(ctx, root, *src, *against)
	if err != nil {
		return o.fail(err)
	}
	// The check can prompt on stdin and write to stderr: --json never runs it.
	if !o.json && checkForUpdates(ctx, root, stderr) {
		if cur, next, err = diffPlans(ctx, root, *src, *against); err != nil {
			return o.fail(err)
		}
	}
	if o.json {
		lock, err := lockfile.Load(root)
		if err != nil {
			return o.fail(err)
		}
		changes, err := engine.DriftChanges(ctx, root, cur, lock)
		if err != nil {
			return o.fail(err)
		}
		if err := writeJSONValue(o.stdout, diffResult{Schema: 1, Command: "diff", Changes: changes}); err != nil {
			return o.fail(err)
		}
		if len(changes) > 0 {
			return exitFindings
		}
		return 0
	}
	var out string
	if *against == "" {
		out, err = engine.DriftDiff(ctx, root, cur)
	} else {
		out, err = engine.PolicyDiff(ctx, cur, next)
	}
	if err != nil {
		return o.fail(err)
	}
	fmt.Fprint(o.stdout, out)
	if out != "" {
		return exitFindings
	}
	return 0
}

// diffPlans plans the repo and, when against is set, the repo with one pack
// re-pinned to against. Both plans are read-only and run before the update
// check (Decision 11), so a comparison ref that is old-format or does not
// resolve stops before the check can append to the update-check log.
func diffPlans(ctx context.Context, root, src, against string) (cur, next *engine.PlanResult, err error) {
	if cur, err = engine.Plan(ctx, root); err != nil {
		return nil, nil, err
	}
	if against != "" {
		if next, err = engine.PlanWithRef(ctx, root, src, against); err != nil {
			return nil, nil, err
		}
	}
	return cur, next, nil
}

// updateResult is the success object of `esc update --json`.
type updateResult struct {
	Schema  int    `json:"schema"`
	Command string `json:"command"`
	Source  string `json:"source"`
	From    string `json:"from"`
	To      string `json:"to"`
}

func cmdUpdate(ctx context.Context, root string, args []string, stdout, stderr io.Writer) int {
	o := newCmdOut(stdout, stderr)
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	// Human mode keeps the flag listing on stdout, as it always has.
	fs.SetOutput(flagOutput(args, stdout))
	src := fs.String("source", "", "which configured pack source to update")
	ref := fs.String("ref", "", "new ref to pin")
	asJSON := fs.Bool("json", false, "print a machine-readable JSON result instead of human-readable output (skips the update check)")
	perr := fs.Parse(args)
	o.setJSON(perr == nil, *asJSON, args)
	if perr != nil {
		// A flag error stays exit 4, as it always was.
		return o.fail(asUsage(perr))
	}
	if err := config.CheckOld(root); err != nil {
		return o.fail(err)
	}
	if *ref == "" {
		return o.fail(asUsage(errors.New("update: --ref is required")))
	}
	// Plan with the new pin before the update check and before any save
	// (Decision 11): a ref that does not resolve, or that carries an old
	// pack.yaml, stops here with config.json, the lockfile, and the
	// update-check log untouched. The current pin is not planned, so a
	// broken pin can still be moved.
	cfg, idx, old, plan, err := planNewPin(ctx, root, *src, *ref)
	if err != nil {
		return o.fail(err)
	}
	// The check can prompt on stdin and write to stderr: --json never runs it.
	if !o.json && checkForUpdates(ctx, root, stderr) {
		if cfg, idx, old, plan, err = planNewPin(ctx, root, *src, *ref); err != nil {
			return o.fail(err)
		}
	}
	prev, err := lockfile.Load(root)
	if err != nil {
		return o.fail(err)
	}
	if err := cfg.Save(root); err != nil {
		return o.fail(err)
	}
	// Refresh the lock's pack resolution; artifacts stay as last synced.
	// The built-in record keeps naming the skills on disk (or stays absent):
	// update writes no artifact.
	lock := &lockfile.Lock{Schema: 1, Packs: engine.WithPriorBuiltin(plan.Packs, prev)}
	if prev != nil {
		lock.Artifacts = prev.Artifacts
	}
	if err := lock.Save(root); err != nil {
		return o.fail(err)
	}
	if o.json {
		return o.fail(writeJSONValue(o.stdout, updateResult{Schema: 1, Command: "update", Source: cfg.Packs[idx].Source, From: old, To: *ref}))
	}
	fmt.Fprintf(o.stdout, "Updated %s: %s → %s\nReview with `esc diff` and apply with `esc sync`.\n", cfg.Packs[idx].Source, old, *ref)
	return 0
}

// planNewPin loads config.json, moves the selected pack's pin to ref in
// memory, and plans that config. Nothing is saved.
func planNewPin(ctx context.Context, root, src, ref string) (cfg *config.Config, idx int, old string, plan *engine.PlanResult, err error) {
	cfg, err = config.Load(root)
	if err != nil {
		return nil, 0, "", nil, err
	}
	idx, err = engine.SelectSource(cfg, src)
	if err != nil {
		return nil, 0, "", nil, asUsage(err)
	}
	old = cfg.Packs[idx].Ref
	cfg.Packs[idx].Ref = ref
	plan, err = engine.PlanConfig(ctx, root, cfg)
	if err != nil {
		// The pin is one the user asked for, not one already in config.json.
		return nil, 0, "", nil, fmt.Errorf("cannot update to %s: %w", ref, err)
	}
	return cfg, idx, old, plan, nil
}

func cmdRender(ctx context.Context, root string, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(stdout)
	toStdout := fs.Bool("stdout", false, "print rendered targets to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*toStdout {
		return errors.New("render: only --stdout is supported (sync writes files)")
	}
	plan, err := planThenCheckUpdates(ctx, root, stderr)
	if err != nil {
		return err
	}
	for _, a := range plan.Artifacts {
		if a.Kind != engine.KindBlock && a.Kind != engine.KindFile {
			continue
		}
		fmt.Fprintf(stdout, "===== %s =====\n%s\n", a.Path, a.Body)
	}
	return nil
}
