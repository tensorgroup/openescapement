// internal/cli/initoffer.go
package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/render"
	"github.com/tensorgroup/openescapement/internal/tty"
)

// placement is where `esc init` offers to put the managed-block placeholder
// in the files it detected without one already.
//
// The offer is one gate ("place the marker now?", default no) and, only if
// that gate is accepted, one position question whose answer applies to every
// eligible file. It is deliberately not asked per file. The recommended
// answer is to write nothing, and declining, an empty answer, EOF,
// unrecognized input, a non-interactive run and --yes all converge on that
// same outcome; asking that same question once per detected file meant a
// repo with four instruction files got four consecutive prompts that each
// recommended doing nothing, immediately after the explanation had already
// said how to place the marker by hand. A team that wants policy to be
// literally first in the file wants that in every one of its instruction
// files, so one position answer for all of them loses nothing real.
//
// The former third option ("keep the default", which wrote nothing) is gone
// because declining the gate IS keeping the default.
type placement string

const (
	// placeDefault keeps the shipped behavior: the block lands at the top,
	// after any frontmatter and title, at first sync. It writes nothing, and
	// it is what every path other than an explicit yes-plus-position
	// produces.
	placeDefault placement = ""
	// placeAbove writes the placeholder above the title (but below any YAML
	// frontmatter, see applyPlacement) for a team that wants policy to be
	// the first thing in the file a reader or an agent meets.
	placeAbove placement = "a"
	// placeEnd writes the placeholder at the end of the file.
	placeEnd placement = "e"
)

// maxOfferAnswerBytes bounds how much of one prompt answer initOffer reads
// before giving up and treating the input as unrecognized. tty.IsInteractive
// cannot distinguish a real terminal from something like /dev/zero, which
// stats as a character device and never produces a newline; without a
// bound, reading byte-by-byte looking for '\n' would run forever against
// such a stream (`esc init < /dev/zero`). The real answer is always a
// single character, so this cap is generous but finite.
const maxOfferAnswerBytes = 64

// initInput is the interactive seam for the whole placement offer:
// production prompts on the real stdin and asks the real TTY whether it is
// one; tests inject a deterministic reader and force the flag, so no test
// blocks on real stdin and the prompt's own parsing (the gate, the position
// question, the read bound, and the reader reuse between the two questions)
// is exercised as written rather than stubbed past. Same seam pattern as
// maybeUpdates.
var initInput = func() (io.Reader, bool) { return os.Stdin, tty.IsInteractive(os.Stdin) }

// askPlacement runs the offer: one gate, then one position question asked
// only if the gate was accepted, with the answer applying to every file in
// targets. Both reads come from the same *bufio.Reader (see offerPlacement)
// so the second question cannot lose input the first one buffered past.
//
// noGitUndo makes the gate say so when root is not a git repository git will
// vouch for. Everywhere else init refuses to write what git cannot undo (a
// file with uncommitted changes is skipped for exactly that reason), but in
// a plain directory there is no undo at all to lean on, and silently
// treating that as the safest case of all would be backwards. The write is
// still offered, since a directory with no version control is a legitimate
// place to run init, but the user opts in knowing.
func askPlacement(w io.Writer, br *bufio.Reader, targets []Detected, noGitUndo bool) placement {
	fmt.Fprintf(w, "\nOptional: write %s into %s now, to choose where the block lands.\n",
		render.Placeholder, describeTargets(targets))
	for _, d := range targets {
		fmt.Fprintf(w, "  %s\n", d.Path)
	}
	if noGitUndo {
		fmt.Fprintln(w, "Note: git cannot check this directory (no repository, or git refuses it), so there is no undo for that write.")
	}
	fmt.Fprint(w, "Place the marker now? [y/N] ")
	switch strings.ToLower(strings.TrimSpace(readBoundedLine(br, maxOfferAnswerBytes))) {
	case "y", "yes":
	default:
		// No, empty, EOF/Ctrl-D, the read bound, and anything unrecognized
		// all land here: the recommended answer, and the one that writes
		// nothing. Never guess, never block, never grow without limit.
		return placeDefault
	}
	fmt.Fprintf(w, "Where should it go in %s?\n", describeTargets(targets))
	fmt.Fprintln(w, "  [a] above the title, the first thing in the file (below any frontmatter)")
	fmt.Fprintln(w, "  [e] end of the file")
	fmt.Fprint(w, "> ")
	switch strings.ToLower(strings.TrimSpace(readBoundedLine(br, maxOfferAnswerBytes))) {
	case string(placeAbove):
		return placeAbove
	case string(placeEnd):
		return placeEnd
	default:
		// Never guess; but after an explicit yes, silence reads as success.
		// Say what happened and what was (not) done.
		fmt.Fprintln(w, "  That was not one of the options; leaving the files unchanged.")
		return placeDefault
	}
}

// describeTargets names the files the one position answer will apply to:
// the single file by name, or a count, since listing four paths inline in
// two separate sentences reads worse than the list printed above the gate.
func describeTargets(targets []Detected) string {
	if len(targets) == 1 {
		return targets[0].Path
	}
	return fmt.Sprintf("all %d files", len(targets))
}

// readBoundedLine reads up to max bytes from br looking for '\n' and returns
// whatever it collected either way (a short read on error, or a truncated
// answer at the bound, both just fail to match a recognized answer below).
func readBoundedLine(br *bufio.Reader, max int) string {
	line, _ := readAnswer(br, max)
	return line
}

// readAnswer is readBoundedLine that also reports whether the input ended
// (EOF, Ctrl-D on a terminal) before a newline.
func readAnswer(br *bufio.Reader, max int) (line string, ended bool) {
	buf := make([]byte, 0, max)
	for len(buf) < max {
		b, err := br.ReadByte()
		if err != nil {
			return string(buf), true
		}
		if b == '\n' {
			break
		}
		buf = append(buf, b)
	}
	return string(buf), false
}

// applyPlacement writes render.Placeholder into the detected file at the
// chosen position, preserving every original byte. placeDefault writes
// nothing: sync's own top placement (render.Splice) already produces the
// outcome the offer promised for that choice, so there is nothing to write.
//
// placeAbove is "above the title", not "at byte 0". Writing at byte 0
// preserves every byte of a file that opens with YAML frontmatter and still
// destroys it: frontmatter is only frontmatter when it starts the file, so a
// marker above it demotes `---\ntitle: x\n---` to a setext heading plus a
// horizontal rule. The offset comes from render.FrontmatterEnd, the same
// parser render.Splice's own top placement uses, so there is exactly one
// answer in the codebase to "where does the frontmatter end".
func applyPlacement(root string, d Detected, p placement) error {
	if p == placeDefault {
		return nil
	}
	path := filepath.Join(root, d.Path)
	existing, err := esc.ReadFileNoFollow(path)
	if err != nil {
		return err
	}
	var at int
	switch p {
	case placeAbove:
		at = render.FrontmatterEnd(existing)
	case placeEnd:
		at = len(existing)
	default:
		return fmt.Errorf("applyPlacement: unknown placement %q", p)
	}
	// Mirrors render.Splice's own append-at-end guard (block.go's Splice,
	// the len(s)==at case), generalized to any insertion point: the marker
	// must start its own line. Without this, a file with no trailing newline
	// (or one whose frontmatter fence has none) would get the placeholder
	// glued onto the preceding byte — "rules" becoming
	// "rules<!-- escapement:block -->" — and when sync later substitutes the
	// block at that exact index, the begin marker lands mid-line.
	sep := ""
	if at > 0 && existing[at-1] != '\n' {
		sep = "\n"
	}
	out := make([]byte, 0, len(existing)+len(sep)+len(render.Placeholder)+1)
	out = append(out, existing[:at]...)
	out = append(out, sep...)
	out = append(out, render.Placeholder+"\n"...)
	out = append(out, existing[at:]...)
	// esc.WriteFileAtomic: temp file + rename in the destination directory,
	// keeping the original file's mode, so a crash mid-write never leaves a
	// half-written instruction file behind and a write never widens the
	// file's permissions. A symlink at path is refused (exit 4).
	return esc.WriteFileAtomic(path, out, 0o644)
}

// gitCommand builds one git invocation scoped to root (`-C root`), with
// LC_ALL=C forced so that anything about git's behavior or output that does
// depend on its own messages doesn't also depend on the caller's locale.
// The one shared constructor both isGitRepo and fileIsClean use, so the
// locale setting can't be forgotten on one call site and not the other.
func gitCommand(ctx context.Context, root string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd
}

// isGitRepo reports whether root is inside a git work tree that git is
// currently willing to operate on, via `git rev-parse --is-inside-work-tree`
// and its exit code alone — never by matching any of git's several possible
// fatal messages, which are both locale-dependent and not worth keeping in
// sync with git's own wording as it changes across versions.
//
// Every non-zero exit is treated the same: no .git present at all, and a
// "detected dubious ownership" refusal (routine in containers and CI with
// mounted volumes, git >= 2.35.2) both mean git cannot vouch for this path
// right now, and get the same answer, false with no error — the caller
// decides what tolerant behavior that implies. The one exception is the git
// binary itself being missing, which is a Go-level check
// (errors.Is(err, exec.ErrNotFound)), not a message match, so it's
// distinguished as its own error instead of silently folded into "false".
//
// Exit 0 alone is not a yes (C2): in a bare repository, or inside a .git
// directory, git exits 0 and prints false. So the answer is yes only when
// git prints exactly true. That is git's output value, not a message, and it
// does not depend on the locale.
func isGitRepo(ctx context.Context, root string) (bool, error) {
	out, err := gitCommand(ctx, root, "rev-parse", "--is-inside-work-tree").Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return false, fmt.Errorf("git not found in PATH: %w", err)
		}
		return false, nil
	}
	return strings.TrimSpace(string(out)) == "true", nil
}

// fileIsClean reports whether path (root-relative, forward-slash separated,
// as stored in Detected.Path) has no uncommitted changes, via `git status
// --porcelain -- <path>`. Any output — modified, staged, or untracked — means
// dirty.
//
// The status is scoped to path via a pathspec (`-- <path>`) rather than run
// bare: a bare `git status --porcelain` in root would also report the
// .escapement/ directory and config files esc init itself just wrote as
// untracked changes, which would make every detected file look dirty on the
// very first run in an existing git repo. Pathspec-scoping keeps the check
// about the one file being offered.
//
// root not being (or not currently being usable as) a git work tree at all
// — see isGitRepo — is treated as CLEAN rather than erroring: `esc init`
// must work in a repo before its first commit, and the same tolerance
// extends to a repo git currently refuses for any other reason (dubious
// ownership, say), since there is no way to ask it for a real answer
// either way. Failing closed here instead would be worse: `esc init &&
// esc sync` or `esc init || exit 1` would break in exactly the
// environments where init otherwise did everything correctly, over a
// question (is this one file dirty) that was never load-bearing enough to
// justify that.
func fileIsClean(ctx context.Context, root, path string) (bool, error) {
	inRepo, err := isGitRepo(ctx, root)
	if err != nil {
		return false, err
	}
	if !inRepo {
		return true, nil
	}
	return gitFileIsClean(ctx, root, path)
}

// gitFileIsClean is fileIsClean's second half, split out so offerPlacement
// can ask the repo-ness question once for the whole run instead of paying a
// `git rev-parse` subprocess per detected file.
func gitFileIsClean(ctx context.Context, root, path string) (bool, error) {
	cmd := gitCommand(ctx, root, "status", "--porcelain", "--", path)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("git status %s: %w: %s", path, err, strings.TrimSpace(errOut.String()))
	}
	return out.Len() == 0, nil
}

// initInteractive decides whether `esc init` should prompt at all, and with
// what reader. --yes forces this false even on a real TTY: it exists so a
// scripted run never stalls waiting for input, not so it can accept a file
// write — the recommended answer never writes one anyway. The early return
// on yes also guarantees the seam is not consulted at all, which is what
// makes it safe to pin with a unit test that doesn't control stdin.
func initInteractive(yes bool) (io.Reader, bool) {
	if yes {
		return nil, false
	}
	return initInput()
}

// askSkills asks whether to add the built-in esc skills (builtin:esc). The
// default is no: an empty answer, EOF, the read bound, and any answer other
// than y or yes all decline. It reads from the same reader as the placement
// questions that follow, so answers that arrive together are not lost.
//
// ended reports EOF (Ctrl-D) before a newline, even after a "y": the user
// ended the session, so the answer is no and init asks nothing more.
func askSkills(w io.Writer, br *bufio.Reader) (add, ended bool) {
	fmt.Fprintln(w, "esc can add three skills to this repo: esc-setup, esc-configure, and esc-maintain. They let a coding agent run esc for you, and esc sync keeps them current.")
	fmt.Fprint(w, "Add the esc skills to this repo? [y/N] ")
	line, ended := readAnswer(br, maxOfferAnswerBytes)
	if ended {
		// The prompt has no newline after it; end the line it left open.
		fmt.Fprintln(w)
		return false, true
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, false
	}
	return false, false
}

// parseMarker maps the --marker flag value to a placement. set reports
// whether the flag was given at all: only an absent flag means no marker.
// An explicit empty value (--marker=) is a usage error (C2), not an absent
// flag.
func parseMarker(v string, set bool) (placement, error) {
	switch v {
	case "":
		if !set {
			return placeDefault, nil
		}
	case "above":
		return placeAbove, nil
	case "end":
		return placeEnd, nil
	}
	return placeDefault, fmt.Errorf("%w: --marker takes above or end, got %q", esc.ErrUsage, v)
}

// markerNeedsGit refuses --marker when git cannot vouch for root. The flag
// writes into user-owned files with no question asked, so git must be able
// to undo every write. A TTY run in the same directory differs on purpose:
// it still offers the write, says there is no undo, and needs an explicit
// yes (see askPlacement).
func markerNeedsGit(ctx context.Context, root string) error {
	inRepo, err := isGitRepo(ctx, root)
	if err != nil {
		// isGitRepo errs only when the git binary is missing.
		return fmt.Errorf("%w: --marker needs git to undo its writes, and git is not in PATH; install git, or run esc init without --marker", esc.ErrUsage)
	}
	if !inRepo {
		return fmt.Errorf("%w: --marker needs git to undo its writes, and git cannot use %s: it is not a git repository, or git refuses it (for example for dubious ownership); run esc init without --marker", esc.ErrUsage, root)
	}
	return nil
}

// The skip reasons markerEligible returns. Each is printed after the path
// on its own line.
const (
	reasonNotRegular = "not a regular file"
	reasonUntracked  = "not tracked by git"
	reasonDirty      = "uncommitted changes"
)

// markerCandidate reports whether d is the kind of detected file that can
// take a marker at all: a file target other than GOVERNANCE.md that has no
// block, no placeholder, and no unusable placeholder. A file that fails is
// left out with no message: detection already explains it.
func markerCandidate(d Detected) bool {
	return isFileTarget(d.Target) && d.Target != render.TargetGovernance && !d.HasBlock && !d.HasPlaceholder && !d.UnusablePlaceholder
}

// markerRegular is the Lstat check: init writes the marker only into a
// regular file, never through a symlink or into anything else.
func markerRegular(root string, d Detected) (ok bool, reason string, err error) {
	fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(d.Path)))
	if err != nil {
		return false, "", err
	}
	if !fi.Mode().IsRegular() {
		return false, reasonNotRegular, nil
	}
	return true, "", nil
}

// markerEligible applies the Decision 8 checks to one detected file, in
// this order: a marker candidate (no reason when not), a regular file by
// Lstat, tracked by git (`git ls-files --error-unmatch`), and no
// uncommitted changes. An untracked or ignored file has no git undo, and
// git status prints nothing for an ignored file, so the tracked check is
// what keeps it out. It assumes the caller already knows root is a git
// repository; err is a git check that could not run.
func markerEligible(ctx context.Context, root string, d Detected) (ok bool, reason string, err error) {
	if !markerCandidate(d) {
		return false, "", nil
	}
	if ok, reason, err := markerRegular(root, d); !ok {
		return false, reason, err
	}
	tracked, err := gitFileIsTracked(ctx, root, d.Path)
	if err != nil {
		return false, "", err
	}
	if !tracked {
		return false, reasonUntracked, nil
	}
	clean, err := gitFileIsClean(ctx, root, d.Path)
	if err != nil {
		return false, "", err
	}
	if !clean {
		return false, reasonDirty, nil
	}
	return true, "", nil
}

// gitFileIsTracked reports whether git tracks path. ls-files exits non-zero
// for a path it does not track; the exit code is the answer, never the
// message. A missing git binary is an error.
func gitFileIsTracked(ctx context.Context, root, path string) (bool, error) {
	if err := gitCommand(ctx, root, "ls-files", "--error-unmatch", "--", path).Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return false, fmt.Errorf("git not found in PATH: %w", err)
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// eligibleForMarker filters detected through the checks and prints one
// line per file skipped with a reason. inRepo false is the TTY path in a
// directory git cannot vouch for: the git checks cannot run, so only the
// candidate and Lstat checks apply, and the gate warns that there is no
// undo. The --marker path never gets here with inRepo false.
func eligibleForMarker(ctx context.Context, root string, stdout io.Writer, detected []Detected, inRepo bool, skipping string) []Detected {
	var eligible []Detected
	for _, d := range orderDetected(detected) {
		var ok bool
		var reason string
		var err error
		if inRepo {
			ok, reason, err = markerEligible(ctx, root, d)
		} else if markerCandidate(d) {
			ok, reason, err = markerRegular(root, d)
		}
		switch {
		case err != nil:
			fmt.Fprintf(stdout, "  %s: could not check git status, %s: %v\n", d.Path, skipping, err)
		case !ok && reason != "":
			suffix := " (git could not undo a write here)"
			if reason == reasonNotRegular {
				suffix = ""
			}
			fmt.Fprintf(stdout, "  %s: %s, %s%s\n", d.Path, reason, skipping, suffix)
		case ok:
			eligible = append(eligible, d)
		}
	}
	return eligible
}

// writeMarkers writes the placeholder into every eligible file at p and
// confirms each write on stdout. A failed write is collected and returned,
// so the caller exits non-zero; each file is still tried.
//
// Each file's eligibility is checked again right before its write (C1),
// with the same checks and inRepo as the first pass: the human can take any
// time to answer, and an edit or a checkout in that time can make a file
// dirty or replace it with a symlink. A file that is no longer eligible is
// skipped with its reason, the same way as in the first pass.
func writeMarkers(ctx context.Context, root string, stdout io.Writer, eligible []Detected, p placement, inRepo bool) ([]string, error) {
	marked := []string{}
	var errs []error
	for _, d := range eligible {
		if len(eligibleForMarker(ctx, root, stdout, []Detected{d}, inRepo, "it changed after the question, skipping the marker")) == 0 {
			continue
		}
		if err := applyPlacement(root, d, p); err != nil {
			errs = append(errs, fmt.Errorf("%s: could not write the placement marker: %w", d.Path, err))
			continue
		}
		// One answer just rewrote a user-owned file; a write with no
		// confirmation is indistinguishable from a decline in the output.
		fmt.Fprintf(stdout, "  %s: wrote %s\n", d.Path, render.Placeholder)
		marked = append(marked, d.Path)
	}
	return marked, errors.Join(errs...)
}

// applyMarker is the --marker path: it writes the placeholder at pos into
// every eligible detected file with no question. It returns nil, nil at
// once on placeDefault (the flag was not given), with no git call. The
// caller has already checked that git vouches for root (markerNeedsGit).
func applyMarker(ctx context.Context, root string, stdout io.Writer, detected []Detected, pos placement) (marked []string, err error) {
	if pos == placeDefault {
		return nil, nil
	}
	return writeMarkers(ctx, root, stdout, eligibleForMarker(ctx, root, stdout, detected, true, "skipping the marker"), pos, true)
}

// offerPlacement asks once whether to write the placeholder marker, once
// where it should go, and applies that one answer to every eligible detected
// file. Called only after detection and config scaffolding are already
// written (see cmdInit): the offer can only add a placeholder, never undoes
// anything, so a user who declines still ends up with a working config.
//
// br is the one reader cmdInit made for every init question; nil means the
// run is not interactive, and offerPlacement returns at once. Nothing below
// the gate can write a byte in that case, so doing the work anyway meant
// `esc init --yes` spending git subprocesses and printing per-file skip
// lines about a prompt that was never going to be shown.
//
// Eligibility is markerEligible, the same checks as --marker: a file that
// is not regular, not tracked, or has uncommitted changes is reported (on
// stdout: expected, not a failure) and left out, because git is the undo
// mechanism for anything init writes. Where git cannot vouch for root at
// all, the git checks cannot run; the gate says there is no undo instead
// (see askPlacement), and the write still needs an explicit yes.
//
// A placement write actually failing is collected and returned, so cmdInit
// exits non-zero. A git-check failure (git missing, or another unexpected
// git failure) is printed and skips that file or the whole offer, and never
// fails the command: init's config scaffolding already succeeded, and
// `esc init && esc sync` must not break because the git check could not run.
func offerPlacement(ctx context.Context, root string, stdout io.Writer, detected []Detected, br *bufio.Reader) ([]string, error) {
	if br == nil {
		return nil, nil
	}
	// The repo-ness question is asked once for the whole offer: it is the
	// same answer every time, it decides what the gate says about undo, and
	// a failure to answer it (git missing from PATH) is a property of the
	// environment, so it is reported once and skips the offer at exit 0.
	inRepo, err := isGitRepo(ctx, root)
	if err != nil {
		fmt.Fprintf(stdout, "  could not check git status, skipping the placement offer: %v\n", err)
		return nil, nil
	}
	eligible := eligibleForMarker(ctx, root, stdout, detected, inRepo, "skipping the placement offer")
	if len(eligible) == 0 {
		return nil, nil
	}
	p := askPlacement(stdout, br, eligible, !inRepo)
	if p == placeDefault {
		return nil, nil
	}
	return writeMarkers(ctx, root, stdout, eligible, p, inRepo)
}
