package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/internal/render"
)

// containedPath resolves rel under root and guarantees the result cannot
// escape root — the last line of defense against pack-controlled path
// components, regardless of what upstream validation missed.
func containedPath(root, rel string) (string, error) {
	abs := filepath.Join(root, filepath.FromSlash(rel))
	check, err := filepath.Rel(root, abs)
	if err != nil || check == ".." || strings.HasPrefix(check, ".."+string(filepath.Separator)) {
		return "", esc.Containmentf("artifact path %q escapes the repository root", rel)
	}
	return abs, nil
}

// refuseSymlinks fails closed if any existing path component of rel under root
// is a symlink, immediately before a write. It never follows a symlinked
// parent or target file (§2.1). A residual race between this check and the
// rename remains on shared checkouts and is accepted, documented as the same
// class as any local tooling.
//
// The refusal is a plain error (exit 4), deliberately, and matches the
// containment refusals in mergeDir below. Exit 1 is the drift-and-constraint
// class, which a CI gate reads as routine and self-healing: run sync and the
// repo converges. A symlink standing where escapement is about to write is a
// containment failure, possibly a hostile one, and no amount of syncing
// resolves it. Exit 3 would be worse than exit 1 here rather than better: it
// is the pack-integrity class (a moved tag, a tampered fetch, a bad
// signature), documented in README.md and SECURITY.md as a statement that the
// pack you pinned cannot be trusted. A symlink is a property of the local
// checkout, not of the fetched pack, so exit 3 would report the wrong
// incident.
func refuseSymlinks(root, rel string) error {
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil // this and deeper components do not exist yet
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return symlinkRefusal(rel, cur)
		}
	}
	return nil
}

// symlinkRefusal is refuseSymlinks's refusal for the symlink at cur on the
// way to rel.
func symlinkRefusal(rel, cur string) error {
	return esc.Containmentf("%s: refusing to read or write through a symlink at %s; replace the symlink with a regular file or directory, or drop the target", rel, cur)
}

// dirEntryTarget resolves one manifest entry f (a pack-relative path from a
// lockfile dir artifact) against the skill directory dir, and refuses it if
// it escapes dir, resolves to dir itself, or is reached through a symlink.
// artPath only names the artifact in the error text.
//
// A lockfile is a committed, PR-reachable artifact, so its Files entries are
// not trusted input. Both rejections return a plain error (exit 4), not
// esc.ErrConstraint: see the exit-class note on refuseSymlinks. An escaping
// or self-targeting entry aborts the whole sync rather than being silently
// skipped, because the caller needs to know its lockfile is carrying a
// hostile entry.
//
// Callers must run this over every entry BEFORE reading any of them, and
// again immediately before each filesystem call. The second pass is not
// redundant: a check is only as good as its distance from the operation it
// guards, and the first pass exists because reads (hashing) happen before
// the removal loop is reached at all.
func dirEntryTarget(dir, artPath, f string) (string, error) {
	// containedPath is lexical (it touches nothing on disk), so an entry
	// that escapes keeps its "escapes the repository root" text.
	target, err := containedPath(dir, f)
	if err != nil {
		return "", fmt.Errorf("lockfile entry %q for %s: %w", f, artPath, err)
	}
	// A noncanonical entry ("./a", "a//b", "sub/../a", "/a") is refused
	// before refuseSymlinks or any use, so validation and use always see
	// the same path: refuseSymlinks walks the raw components, while the
	// filesystem resolves the cleaned path.
	if !canonicalEntry(f) {
		return "", esc.Containmentf("lockfile entry %q for %s is not a canonical relative path; refusing it", f, artPath)
	}
	if target == dir {
		return "", esc.Containmentf("lockfile entry %q for %s resolves to the skill directory itself; refusing to remove it", f, artPath)
	}
	if err := refuseSymlinks(dir, f); err != nil {
		return "", err
	}
	return target, nil
}

// canonicalEntry reports whether f is a canonical, slash-separated relative
// path with no ".." element and no volume or root: canonicalRel, plus the
// ".." and absolute-path refusals that canonicalRel leaves to its callers.
func canonicalEntry(f string) bool {
	if !canonicalRel(f) || filepath.IsAbs(filepath.FromSlash(f)) || filepath.VolumeName(filepath.FromSlash(f)) != "" {
		return false
	}
	for _, part := range strings.Split(f, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// validateDirEntries runs dirEntryTarget over every entry and discards the
// resolved paths. This is the "before anything reads them" pass.
func validateDirEntries(dir, artPath string, files []string) error {
	for _, f := range files {
		if _, err := dirEntryTarget(dir, artPath, f); err != nil {
			return err
		}
	}
	return nil
}

// Skipped is one artifact Apply declined to write or remove because local
// work stands in the way: a human hand-edited its managed region, or a
// retiring skill directory still holds files the team added. Sync leaves it
// exactly as found, converges everything else, and reports it here rather
// than silently overwriting or deleting local work.
//
// Subject names the artifact, matching Finding.Subject: the two describe the
// same concept in one JSON document (a status report's findings[] and a sync
// report's skipped[]), so they must not disagree on what to call it.
//
// Cause is the machine-readable discriminator. Reason is prose written for a
// human reading stderr; nothing can branch on it, and Kind cannot tell the
// declines apart either (two different block declines and two different dir
// declines share a Kind). Surfaces need the distinction because the advice
// differs: `esc diff` only ever covers a hand-edited managed region, since
// PopulateDiffs populates diffs for Altered findings only, so pointing every
// decline at it sends most of them to a dead end.
type Skipped struct {
	Subject      string    `json:"subject"`
	Kind         string    `json:"kind"`
	Cause        SkipCause `json:"cause"`
	Reason       string    `json:"reason"`
	ExpectedHash string    `json:"expected_hash"`
	ActualHash   string    `json:"actual_hash"`
}

// SkipCause names why Apply declined. One value per decline site.
type SkipCause string

const (
	// SkipHandEdited: the artifact is in the effective set and its managed
	// region was hand-edited. The only cause `esc diff` can show.
	SkipHandEdited SkipCause = "hand-edited"
	// SkipOrphanDirUnmanaged: the pack retired a skill directory whose
	// pack-provided files were removed, but team-added files remain, so the
	// directory itself stays.
	SkipOrphanDirUnmanaged SkipCause = "orphan-dir-unmanaged"
	// SkipOrphanDirEdited: the pack retired a skill directory in which a
	// pack-provided file was edited or removed. Nothing was removed.
	SkipOrphanDirEdited SkipCause = "orphan-dir-edited"
	// SkipOrphanBlockEdited: the target left the effective set and its
	// managed block was hand-edited, so the block was not removed.
	SkipOrphanBlockEdited SkipCause = "orphan-block-edited"
	// SkipUnmanagedDirAtTarget: a directory (or file) escapement never wrote
	// already occupies a KindDir artifact's target path — there is no prior
	// lock entry for it. Writing into it would be silent adoption of, and
	// destruction inside, something the team owns, so sync declines. force
	// does NOT override this cause: force is consent to overwrite
	// escapement's own content, and this content never was.
	//
	// One narrow exception is not a skip at all: identicalDirContent's
	// byte-for-byte match, adopted below instead of reaching this cause.
	// There is nothing this cause protects when there is nothing to destroy.
	SkipUnmanagedDirAtTarget SkipCause = "unmanaged-dir-at-target"
	// SkipUnmanagedFileAtTarget: a file escapement never wrote already occupies
	// a KindFile artifact's target path, with no prior lock entry. Like the dir
	// case, sync declines and force does NOT override; the one exception is a
	// byte-identical (endings-normalized) file, adopted instead of skipped.
	SkipUnmanagedFileAtTarget SkipCause = "unmanaged-file-at-target"
	// SkipOrphanFileEdited: a KindFile the effective set no longer contains was
	// hand-edited since the last sync, so it was left in place, not removed.
	SkipOrphanFileEdited SkipCause = "orphan-file-edited"
	// SkipTeamFileAtPackPath: a pack upgrade puts a new file in a skill
	// directory at a path where the team already added one (it is not in
	// the prior lock entry's Files). The directory is left as found and the
	// prior lock entry is carried forward. force does NOT override this
	// cause: the file was never escapement's content.
	SkipTeamFileAtPackPath SkipCause = "team-file-at-pack-path"
	// SkipOrphanMCPEdited: the effective set no longer contains .mcp.json
	// (no pack declares a server, or the mcp target was dropped), and an
	// owned server entry was hand-edited or removed since the last sync. The
	// file was left as found and the lock entry carried forward. force
	// removes the owned entries.
	SkipOrphanMCPEdited SkipCause = "orphan-mcp-edited"
)

// SyncResult reports what a sync wrote and what it declined to write.
type SyncResult struct {
	Applied []string `json:"applied"`
	// Adopted lists the repo-relative paths of KindDir or KindFile artifacts
	// where a pre-existing, unmanaged target (directory or whole file) turned
	// out to be byte-for-byte identical to what the pack would have written
	// (identicalDirContent, identicalFileContent). Apply records the lock
	// entry and writes nothing to disk. Kept separate from Applied (nothing
	// was actually written) and from Skipped (nothing was declined — the
	// sync succeeded): a consumer asking "did this artifact converge" needs
	// adoption to read as success, not as a decline that happens to carry no
	// warning.
	Adopted []string  `json:"adopted,omitempty"`
	Skipped []Skipped `json:"skipped,omitempty"`
}

// identicalDirContent reports whether the pre-existing directory at abs is
// byte-for-byte identical to the KindDir artifact a would have written: the
// same set of pack-relative file paths as a.Files, and the same content hash
// as a.Hash (pack.DirHashOf, the same function that produced a.Hash at plan
// time — see engine.go's TargetSkills branch). This is the ONLY condition
// under which the occupied gate below adopts rather than skips: adoption is
// safe precisely and only when there is nothing to destroy. It is what lets
// a sync interrupted between this loop's dir write (further down, in the
// ordinary per-Kind switch) and the final lock.Save at the bottom of Apply
// converge cleanly on the next run, instead of dead-ending forever on
// "occupied" with force deliberately excluded from resolving it.
//
// pack.DirFiles performs its own symlink refusal while walking abs (it fails
// closed the instant it meets one), so a hostile or merely unusual nested
// symlink can never be read through here to produce a spoofed match. Any
// error from DirFiles or DirHashOf — a symlink, a permission failure, a file
// that vanished mid-walk — is treated as "not identical", not as grounds to
// fail the whole sync: abs is a directory escapement does not yet own, so an
// unreadable entry inside it is evidence this particular adoption isn't
// safe, not the kind of repo-containment failure refuseSymlinks (already run
// unconditionally on a.Path, above this call site) exists to catch.
func identicalDirContent(abs string, wantFiles []string, wantHash string) ([]string, bool) {
	got, err := pack.DirFiles(abs)
	if err != nil {
		return nil, false
	}
	want := append([]string(nil), wantFiles...)
	sort.Strings(want)
	if len(want) != len(got) {
		return nil, false
	}
	for i := range want {
		if want[i] != got[i] {
			return nil, false
		}
	}
	actual, err := pack.DirHashOf(abs, got)
	if err != nil || actual != wantHash {
		return nil, false
	}
	return got, true
}

// alterationActual returns the on-disk hash recorded on an Altered finding,
// or "" when the finding carries no Alteration (e.g. an unreadable dir).
func alterationActual(f Finding) string {
	if f.Alteration != nil {
		return f.Alteration.ActualHash
	}
	return ""
}

// handEdited reports whether f describes a genuine human hand-edit of
// content escapement previously wrote — the only condition under which
// Apply declines to write an artifact. Three independent concerns, each an
// early return so a future change to one can't silently paper over another:
func handEdited(f Finding, prev *lockfile.LockArtifact) bool {
	// 1. Only Altered is ever skip-worthy. Stale (pack moved on, no human
	// touched anything) must keep converging silently — that's the tool's
	// entire point — and every other state (Missing, InSync, ...) has
	// nothing to decline.
	if f.State != Altered {
		return false
	}
	// 2. Alteration is set only on classify's hash-mismatch branches, never
	// on its error branches (corrupt block markers, an unreadable dir via
	// e.g. a hijacked symlink, unparsable JSON). Treating an error branch as
	// a decline would invert fail-closed into skip-and-exit-0 for exactly
	// the hostile cases that must not be silently accepted.
	if f.Alteration == nil {
		return false
	}
	// 3. A prior lock entry is required: a target that pre-exists with
	// unrelated content before its first-ever sync (e.g. onboarding
	// escapement against an existing .mcp.json) has no managed region yet
	// to have deviated from, so it must converge normally rather than being
	// mistaken for a decline.
	if prev == nil {
		return false
	}
	return true
}

// Apply writes the planned artifacts and the lockfile. It refuses to write
// anything when the plan has constraint violations.
//
// Unless force is set, an artifact whose managed region a human hand-edited
// (classify reports Altered) is left exactly as found: sync converges every
// other artifact, records the skip in the returned SyncResult, and still
// succeeds. A repo that declines part of a policy update must not fail its
// own rollout — that is enablement over enforcement, the product's whole
// framing. force overwrites the managed region but never touches content
// outside it (mergeDir, render.Splice, and render.MergeMCP already preserve
// local amendments regardless of force; force only bypasses the classify
// skip gate above them).
// ownedSkillPath reports whether a lockfile dir entry's repo-relative path is
// one escapement could have written: exactly one path element below
// .claude/skills or .agents/skills (the opt-in agents-skills target renders
// pack skill directories a second time under the second root). This replaces
// the old "esc-" name-prefix marker, which the skill name override
// (pack.SkillEntry.Name) made unsound: a named skill has no prefix, so
// retirement would refuse forever. Decided on the relative path, never the
// absolute one, for the reason documented at the removal pass.
//
// What actually confines a hostile lockfile here is this check plus
// manifest-only deletion — removal only ever deletes the paths prev.Files
// lists — with containment and symlink refusal already run before any of
// this reads the disk. The DirHashOf gate below (SkipOrphanDirEdited) is
// not part of that containment chain: the lockfile is attacker-controlled
// and DirHashOf is deterministic, so a hostile entry can simply carry the
// correct hash for whatever it names and pass the gate. Its real job is
// different — catching the case where a *team member* edited a
// pack-provided file after escapement last wrote it, so that edit isn't
// silently deleted out from under them on retirement.
func ownedSkillPath(rel string) bool {
	if !canonicalRel(rel) {
		return false
	}
	d := path.Dir(path.Clean(rel))
	return d == ".claude/skills" || d == ".agents/skills"
}

// canonicalRel reports whether rel is a plain, canonical, slash-separated
// repo-relative path safe to compare against desired artifact paths and to
// feed to the filesystem: no backslash, no leading slash, and path.Clean is a
// no-op (no ".", "..", "//", or trailing slash). A lockfile is
// attacker-controlled input, so a non-canonical entry is refused before it is
// ever compared or read, not silently normalized into an owned path.
func canonicalRel(rel string) bool {
	if rel == "" || strings.ContainsRune(rel, '\\') || strings.HasPrefix(rel, "/") {
		return false
	}
	return path.Clean(rel) == rel
}

// ownedFilePath reports whether a lockfile KindFile entry is one escapement
// could have written: the built-in GOVERNANCE.md path exactly, or a rule file
// under .claude/rules with the reserved esc- prefix. Non-canonical paths are
// refused outright. Decided on the repo-relative path, never the absolute one,
// and confines what a hostile lockfile can delete — the same ruling AGENTS.md
// records for skill directories. The prefix is a reserved namespace, not proof
// escapement created the file.
func ownedFilePath(rel string) bool {
	if !canonicalRel(rel) {
		return false
	}
	return rel == render.TargetFile[render.TargetGovernance] || ownedRulePath(rel)
}

// ownedRulePath reports whether rel is exactly one canonical element below
// .claude/rules carrying the reserved esc- prefix.
func ownedRulePath(rel string) bool {
	if !canonicalRel(rel) {
		return false
	}
	base := path.Base(rel)
	// Longer than the bare prefix: "esc-" alone names nothing after the
	// reserved marker, so it is not a namespaced file escapement could have
	// written.
	return path.Dir(rel) == ".claude/rules" && strings.HasPrefix(base, "esc-") && len(base) > len("esc-")
}

// identicalFileContent reports whether the file at abs, endings-normalized,
// hashes to wantHash — the ONLY condition under which the KindFile occupied
// gate adopts rather than skips (nothing to destroy). It Lstats first and
// refuses a symlink itself: classify's occupied branch does not run
// refuseSymlinks, so a symlink whose target hashes equal must never read as an
// adoptable match.
func identicalFileContent(abs, wantHash string) bool {
	fi, err := os.Lstat(abs)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	got, err := os.ReadFile(abs)
	if err != nil {
		return false
	}
	return esc.HashBytes(render.NormalizeEndings(got)) == wantHash
}

// inspectOrphanFile resolves and inspects one lockfile KindFile entry the
// effective set no longer contains — the read-only work shared by Apply's
// orphan-file removal pass and Status's orphan-file finding pass. It refuses
// a non-canonical or unowned path (checked before any read), resolves
// containment, refuses a symlink anywhere along the path, and reads the
// file's current endings-normalized hash.
//
// gone reports the file having already been removed (os.IsNotExist): abs and
// actualHash are unset and err is nil, matching what both passes previously
// did with their own "continue // already gone" line. Any other error
// (unowned path, containment, symlink, or an unreadable file) is returned
// as-is: both callers propagate it as a hard error (exit 4) rather than
// downgrade it to a finding, per the containment-refusal ruling in
// AGENTS.md — an unowned or hostile lockfile path is not routine, self-
// healing drift.
func inspectOrphanFile(root string, prev lockfile.LockArtifact) (abs, actualHash string, gone bool, err error) {
	abs, err = orphanFilePath(root, prev.Path)
	if err != nil {
		return "", "", false, err
	}
	content, err := os.ReadFile(abs)
	if os.IsNotExist(err) {
		return "", "", true, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return abs, esc.HashBytes(render.NormalizeEndings(content)), false, nil
}

// orphanFilePath is the read-free half of inspectOrphanFile: it refuses a
// non-canonical or unowned lockfile KindFile path, resolves containment, and
// refuses a symlink anywhere along the path.
func orphanFilePath(root, rel string) (string, error) {
	// ownedFilePath already rejects any non-canonical path before it is
	// compared or read.
	if !ownedFilePath(rel) {
		return "", esc.Containmentf("not an escapement-owned file: %q", rel)
	}
	abs, err := containedPath(root, rel)
	if err != nil {
		return "", err
	}
	if err := refuseSymlinks(root, rel); err != nil {
		return "", err
	}
	return abs, nil
}

// ownedMCPPath reports whether a lockfile json-keys entry is one escapement
// could have written: .mcp.json at the repo root, exactly. Decided on the
// repo-relative path, as ownedFilePath is.
func ownedMCPPath(rel string) bool {
	return rel == ".mcp.json"
}

// orphanMCPPath is orphanFilePath for a retired json-keys entry: it refuses
// a path escapement could not have written, resolves containment, and
// refuses a symlink anywhere along the path.
func orphanMCPPath(root, rel string) (string, error) {
	if !ownedMCPPath(rel) {
		return "", esc.Containmentf("not an escapement-owned file: %q", rel)
	}
	abs, err := containedPath(root, rel)
	if err != nil {
		return "", err
	}
	if err := refuseSymlinks(root, rel); err != nil {
		return "", err
	}
	return abs, nil
}

// orphanMCP is the read-only state of one retired json-keys lock entry,
// shared by Apply's orphan-MCP pass, Status's orphan finding, and diff.
type orphanMCP struct {
	abs     string
	content []byte
	// present is the sorted owned keys (prev.Keys) still in the file.
	present []string
	// actual is the owned-subset hash over prev.Keys, compared with
	// prev.Hash to see a hand edit.
	actual string
}

// inspectOrphanMCP resolves and reads the retired json-keys entry prev. It
// returns nil when there is nothing left to remove: the file is gone, or no
// owned key is in it. A parse error of the file is returned as is: Apply's
// MergeMCP would stop on it too.
func inspectOrphanMCP(root string, prev lockfile.LockArtifact) (*orphanMCP, error) {
	abs, err := orphanMCPPath(root, prev.Path)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(abs)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := render.UnownedMCPServers(content, nil)
	if err != nil {
		return nil, err
	}
	owned := make(map[string]bool, len(prev.Keys))
	for _, k := range prev.Keys {
		owned[k] = true
	}
	o := &orphanMCP{abs: abs, content: content}
	for _, name := range all {
		if owned[name] {
			o.present = append(o.present, name)
		}
	}
	if len(o.present) == 0 {
		return nil, nil
	}
	if o.actual, err = render.OwnedMCPHash(content, prev.Keys); err != nil {
		return nil, err
	}
	return o, nil
}

// checkPaths runs, before anything is read or written, every containment
// check that Apply would otherwise reach only part way through its writes:
//
//   - containedPath and refuseSymlinks on every planned artifact's own path;
//   - the same on the own path of every lockfile entry the plan no longer
//     contains (block, dir, and file; a file entry's ownership too);
//   - validateDirEntries over the Files list of every lockfile dir entry,
//     active or retired, whether or not the directory still exists;
//   - a lockfile entry at a planned path with another kind is refused;
//   - every lockfile entry path is canonical (canonicalEntry).
//
// Status runs it too, so it refuses every containment condition sync
// refuses before it reads through one, and a skill that runs
// `esc status --json` first never sees a clean repo that sync then stops on.
// A retired dir entry escapement does not own (ownedSkillPath false) is a
// refusal in both commands.
func checkPaths(root string, p *PlanResult, lock *lockfile.Lock) error {
	desired := map[[2]string]bool{}
	plannedKind := map[string]string{}
	for _, a := range p.Artifacts {
		if _, err := containedPath(root, a.Path); err != nil {
			return err
		}
		if err := refuseSymlinks(root, a.Path); err != nil {
			return err
		}
		if a.Kind == KindFile && lock.Artifact(a.Path) != nil {
			// A directory where escapement wrote a whole file, under its
			// lock entry: the occupied gate (no lock entry) does not cover
			// it, and the write would fail after the blocks were written.
			// Refuse before any write. It is not containment: no path
			// leaves the repo, and no link is followed.
			if fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(a.Path))); err == nil && fi.IsDir() {
				return fmt.Errorf("%s is a directory, but escapement wrote a file there; move the directory aside, then run esc sync", a.Path)
			}
		}
		if a.Kind == KindDir {
			if err := checkPlannedFiles(root, a, lock); err != nil {
				return err
			}
		}
		desired[[2]string{a.Kind, a.Path}] = true
		plannedKind[a.Path] = a.Kind
	}
	if lock == nil {
		return nil
	}
	for _, la := range lock.Artifacts {
		// A lock entry at a planned path, of another kind than the plan's,
		// records content escapement did not write there: a manifest of a
		// block or a json-keys entry at a skill directory, say. Its fields
		// would be read as the wrong thing, so it is refused before the
		// retired-entry checks below read it as a retired artifact.
		if k, ok := plannedKind[la.Path]; ok && k != la.Kind {
			return esc.Containmentf("lockfile entry %q has kind %s, but escapement writes that path as kind %s; restore the lockfile from git", la.Path, la.Kind, k)
		}
		retired := !desired[[2]string{la.Kind, la.Path}]
		switch {
		case la.Kind == KindFile && retired:
			if _, err := orphanFilePath(root, la.Path); err != nil {
				return err
			}
		case la.Kind == KindJSONKeys && retired:
			if _, err := orphanMCPPath(root, la.Path); err != nil {
				return err
			}
		case la.Kind == KindBlock && retired:
			if _, err := containedPath(root, la.Path); err != nil {
				return err
			}
			if err := refuseSymlinks(root, la.Path); err != nil {
				return err
			}
		case la.Kind == KindDir:
			if retired && !ownedSkillPath(la.Path) {
				return unownedDirError(la.Path)
			}
			abs, err := containedPath(root, la.Path)
			if err != nil {
				return err
			}
			if err := refuseSymlinks(root, la.Path); err != nil {
				return err
			}
			if err := validateDirEntries(abs, la.Path, la.Files); err != nil {
				return err
			}
		}
		// Every lock entry path, of any kind, active or retired, is
		// canonical: slash form, no "." or ".." element, no "//", no leading
		// slash. A planned path is canonical by construction, so a
		// non-canonical entry never names a planned artifact, and a path that
		// path.Join or filepath.Join would clean ("x/../CLAUDE.md") would
		// make two names one file. Checked after the kind checks above, so
		// their more specific refusals keep their text.
		if !canonicalEntry(la.Path) {
			return esc.Containmentf("lockfile entry %q is not a canonical relative path; refusing it", la.Path)
		}
	}
	return nil
}

// checkPlannedFiles checks every file a planned skill directory a will write,
// not only the files the prior lock entry recorded: a new pack file whose
// path on disk is a symlink, or sits under one, would otherwise be read by
// status and written through by sync. A regular file at an intermediate
// element (a pack upgrade that turns file guide into guide/index.md) is
// allowed only when the prior lock entry of the same kind and path records
// it: then it is pack-owned and mergeDir removes it before the write. Any
// other file there is the team's, and the write would destroy it. A
// directory at the planned file's own path is refused too.
func checkPlannedFiles(root string, a Artifact, lock *lockfile.Lock) error {
	owned := map[string]bool{}
	prev := lock.Artifact(a.Path)
	if prev != nil && prev.Kind == a.Kind {
		for _, f := range prev.Files {
			owned[f] = true
		}
	} else if fi, err := os.Lstat(filepath.Join(root, filepath.FromSlash(a.Path))); err == nil && (prev == nil || !fi.IsDir()) {
		// Team content at a new skill directory's own path (E8): no file
		// under it is ever read or written here. A file there, whatever
		// the lock says, is skipped by the occupied gate, or refused by
		// checkPaths for a lock entry of another kind. A directory with
		// no lock entry at all is adopted only when identicalDirContent
		// finds it equal to the pack, and otherwise skipped, so what it
		// holds (a symlink, a file where the pack has a directory) is that
		// gate's evidence, not a containment failure. A directory under a
		// lock entry of another kind is still walked below. A symlink at
		// a.Path itself was already refused (refuseSymlinks on a.Path).
		return nil
	}
	for _, f := range a.Files {
		rel := path.Join(a.Path, f)
		if _, err := containedPath(root, rel); err != nil {
			return err
		}
		parts := strings.Split(f, "/")
		for i := 1; i <= len(parts); i++ {
			sub := strings.Join(parts[:i], "/")
			cur := filepath.Join(root, filepath.FromSlash(path.Join(a.Path, sub)))
			fi, err := os.Lstat(cur)
			if err != nil {
				if os.IsNotExist(err) {
					break
				}
				return err
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return symlinkRefusal(rel, cur)
			}
			if i == len(parts) {
				// The planned file itself: a regular file is overwritten,
				// but a directory there is never escapement's (Files holds
				// files only), and the write would fail part way through.
				// The one exception mirrors the file-to-dir rule below: a
				// pack directory that became a file, when every file under
				// it is in the prior lock entry's Files. mergeDir removes
				// them and the emptied directories before the write.
				if fi.IsDir() && !ownedTree(cur, sub, owned) {
					if !owned[sub] {
						// A new pack path where the team has a directory
						// (E8): the directory form of team-file-at-pack-path.
						// classify reports it occupied and sync skips the
						// artifact, so nothing reads or writes under it.
						continue
					}
					return esc.Containmentf("refusing to write %s: it is a directory escapement does not own", rel)
				}
				continue
			}
			if fi.IsDir() {
				continue
			}
			if !owned[sub] {
				return esc.Containmentf("refusing to write %s: %s is a file escapement does not own", rel, path.Join(a.Path, sub))
			}
			break // mergeDir removes the owned file; nothing below it exists
		}
	}
	return nil
}

// ownedTree reports whether every entry under the directory dir (whose path
// inside the skill directory is sub) is a regular file in owned or a
// directory: a pack directory with nothing the team added. A symlink, any
// other entry, a file not in owned, or a walk error reports false. A
// directory with no files at all is owned: there is nothing in it to keep.
func ownedTree(dir, sub string, owned map[string]bool) bool {
	ok := true
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		if !d.Type().IsRegular() || !owned[path.Join(sub, filepath.ToSlash(rel))] {
			ok = false
			return fs.SkipAll
		}
		return nil
	})
	return err == nil && ok
}

// unownedDirError is the refusal for a retired lockfile dir entry whose path
// escapement could not have written.
func unownedDirError(rel string) error {
	return esc.Containmentf("refusing to remove %q: not an escapement-owned directory", rel)
}

// violationsError is the constraint error for a plan with violations, nil
// for a plan with none. Apply refuses such a plan whatever force says, and
// DriftChanges returns the same error, so esc diff never previews a write
// that sync refuses.
func violationsError(p *PlanResult) error {
	if len(p.Violations) == 0 {
		return nil
	}
	msgs := make([]string, len(p.Violations))
	for i, v := range p.Violations {
		msgs[i] = v.String()
	}
	return fmt.Errorf("%w:\n  %s", esc.ErrConstraint, strings.Join(msgs, "\n  "))
}

func Apply(root string, p *PlanResult, force bool) (*SyncResult, error) {
	if err := violationsError(p); err != nil {
		return nil, err
	}
	// The lock save at the end refuses a symlinked .escapement directory or
	// lockfile. Refuse both here too, before the first artifact is written,
	// so that refusal never comes after a write.
	if err := config.CheckDir(root); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(lockfile.Path(root)); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return nil, esc.Containmentf("refusing to write %s: it is a symlink", lockfile.Path(root))
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	prevLock, err := lockfile.Load(root)
	if err != nil {
		return nil, err
	}
	// Every containment check the loops below run part way through their
	// writes runs here first, so a refusal never comes after a write.
	if err := checkPaths(root, p, prevLock); err != nil {
		return nil, err
	}
	// An older esc refuses to sync different built-in skills (Decision 4).
	// Decided on the lock loaded here and the running binary, never on what
	// the plan recorded, and after containment: a repo with both gets the
	// containment refusal (exit 4).
	if lockedVersion, behind := planBehind(p, prevLock); behind && !force {
		return nil, &behindError{locked: lockedVersion}
	}
	if err := config.EnsureDir(root); err != nil {
		return nil, err
	}

	res := &SyncResult{}
	var arts []lockfile.LockArtifact
	// builtinSkipped records that a built-in skill directory was left as
	// found. The built-in lock pack then keeps its prior record (Decision
	// 4): it advances only when every built-in artifact was written, so a
	// skipped upgrade never makes an older teammate's next sync refuse.
	builtinSkipped := false
	desiredDirs := map[string]bool{}
	for _, a := range p.Artifacts {
		abs, err := containedPath(root, a.Path)
		if err != nil {
			return nil, err
		}
		if err := refuseSymlinks(root, a.Path); err != nil {
			return nil, err
		}
		if a.Kind == KindDir {
			// Set regardless of a skip below: a directory left untouched
			// because it's altered is still in the effective set and must
			// not be swept up by the orphaned-dir removal pass further down.
			desiredDirs[a.Path] = true

			if prevLock.Artifact(a.Path) == nil {
				// os.Lstat, not Stat: a symlink at the target was already
				// refused above (refuseSymlinks); this catches a plain dir or
				// file. Checked outside the force gate deliberately.
				if _, statErr := os.Lstat(abs); statErr == nil {
					if files, identical := identicalDirContent(abs, a.Files, a.Hash); identical {
						// Nothing to destroy: record the lock entry, write
						// nothing to disk. See identicalDirContent's doc
						// comment for why this is the one safe exception to
						// the occupied skip below.
						arts = append(arts, lockfile.LockArtifact{
							Path: a.Path, Kind: a.Kind, Hash: a.Hash, Files: files,
						})
						res.Adopted = append(res.Adopted, a.Path)
						continue
					}
					res.Skipped = append(res.Skipped, Skipped{
						Subject: a.Path, Kind: a.Kind, Cause: SkipUnmanagedDirAtTarget,
						Reason:       "an unmanaged file or directory already occupies this path",
						ExpectedHash: a.Hash,
					})
					builtinSkipped = builtinSkipped || a.Builtin
					continue // no lock entry appended: nothing was adopted
				}
			}
		}
		if a.Kind == KindFile {
			// Same never-adopt gate as KindDir, and the same one exception: a
			// pre-existing file with no lock entry is skipped (force does not
			// override), UNLESS its normalized bytes already equal what we would
			// write, in which case there is nothing to destroy and we adopt.
			if prevLock.Artifact(a.Path) == nil {
				if _, statErr := os.Lstat(abs); statErr == nil {
					if identicalFileContent(abs, a.Hash) {
						arts = append(arts, lockfile.LockArtifact{Path: a.Path, Kind: a.Kind, Hash: a.Hash})
						res.Adopted = append(res.Adopted, a.Path)
						continue
					}
					res.Skipped = append(res.Skipped, Skipped{
						Subject: a.Path, Kind: a.Kind, Cause: SkipUnmanagedFileAtTarget,
						Reason:       "an unmanaged file or directory already occupies this path",
						ExpectedHash: a.Hash,
					})
					continue
				}
			}
		}
		prev := prevLock.Artifact(a.Path)
		var classified *Finding
		if a.Kind == KindDir && prev != nil {
			// Outside the force gate: a file the team added where the pack
			// now puts one was never escapement's content, so force is no
			// consent to overwrite it (the same rule as the occupied gate
			// above). classify reports exactly that case as Occupied once a
			// prior entry exists.
			f := classify(root, a, prevLock)
			if f.State == Occupied {
				res.Skipped = append(res.Skipped, Skipped{
					Subject: a.Path, Kind: a.Kind, Cause: SkipTeamFileAtPackPath, Reason: f.Detail,
					ExpectedHash: a.Hash,
				})
				builtinSkipped = builtinSkipped || a.Builtin
				arts = append(arts, *prev)
				continue
			}
			classified = &f
		}
		if !force {
			f := classified
			if f == nil {
				fc := classify(root, a, prevLock)
				f = &fc
			}
			if handEdited(*f, prev) {
				builtinSkipped = builtinSkipped || a.Builtin
				res.Skipped = append(res.Skipped, Skipped{
					Subject: a.Path, Kind: a.Kind, Cause: SkipHandEdited, Reason: f.Detail,
					ExpectedHash: a.Hash, ActualHash: alterationActual(*f),
				})
				// Carry the previous lock entry forward unchanged. classify
				// distinguishes stale from altered by comparing against
				// locked.Hash, so an entry that advanced past what we last
				// actually wrote would make the alteration vanish from the
				// next status run.
				arts = append(arts, *prev)
				continue
			}
		}
		switch a.Kind {
		case KindBlock:
			existing, err := os.ReadFile(abs)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			out, err := render.Splice(existing, a.Body, render.BlockMeta{Packs: a.BlockPacks})
			if err != nil {
				return nil, fmt.Errorf("%s: %w", a.Path, err)
			}
			if err := atomicWrite(abs, out); err != nil {
				return nil, err
			}
		case KindFile:
			if err := atomicWrite(abs, []byte(a.Body)); err != nil {
				return nil, err
			}
		case KindDir:
			files, err := mergeDir(root, a.Path, a.SrcDir, a.SrcFS, abs, a.Files, priorDirFiles(a, prevLock.Artifact(a.Path)))
			if err != nil {
				return nil, err
			}
			a.Files = files
		case KindJSONKeys:
			existing, err := os.ReadFile(abs)
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			var prevOwned []string
			if prev := prevLock.Artifact(a.Path); prev != nil {
				prevOwned = prev.Keys
			}
			merged, owned, err := render.MergeMCP(existing, a.Servers, prevOwned)
			if err != nil {
				return nil, err
			}
			if err := atomicWrite(abs, merged); err != nil {
				return nil, err
			}
			a.Keys = owned
		}
		arts = append(arts, lockfile.LockArtifact{Path: a.Path, Kind: a.Kind, Hash: a.Hash, Keys: a.Keys, Files: a.Files})
		res.Applied = append(res.Applied, a.Path)
	}

	// Remove owned skill dirs that no longer exist in any pack — but only the
	// files escapement itself wrote there.
	//
	// This used to be a single os.RemoveAll over the whole tree, which is
	// precisely the data loss mergeDir exists to prevent: mergeDir carefully
	// never deletes an unmanaged file on an ordinary sync, and then a pack
	// dropping the skill deleted the team's work wholesale, silently, at exit
	// 0. The retirement of a directory is not consent to delete what the team
	// put in it. So: remove exactly the paths the previous manifest recorded,
	// and remove the directory itself only if that leaves it empty.
	//
	// Every removal carries the same two checks the sibling block-removal loop
	// below and mergeDir already use, for the same reasons documented there.
	if prevLock != nil {
		for _, prev := range prevLock.Artifacts {
			if prev.Kind != KindDir || desiredDirs[prev.Path] {
				continue
			}
			// Ownership is decided on the repo-relative artifact path, never
			// on the absolute one. An absolute-path test is vacuous: a repo
			// that merely happens to live under a directory named e.g.
			// ".claude/skills" satisfies it for every lockfile entry, so a
			// hostile lockfile could aim these removals at any in-repo path.
			// Skill dirs always sit exactly one path element below
			// .claude/skills or .agents/skills (engine.go's planSkillDirs,
			// via pack.SkillEntry.DirName) — checked by ownedSkillPath, so a
			// team-owned dir nested under an owned one
			// (".claude/skills/brainstorming/team-notes") can never match
			// either.
			if !ownedSkillPath(prev.Path) {
				return nil, unownedDirError(prev.Path)
			}
			abs, err := containedPath(root, prev.Path)
			if err != nil {
				return nil, err
			}
			// containedPath is purely lexical, so it alone cannot see a
			// symlinked parent (".claude -> /etc"): without refuseSymlinks
			// these removals reach outside the repo entirely.
			if err := refuseSymlinks(root, prev.Path); err != nil {
				return nil, err
			}
			// Containment runs over the whole manifest before anything reads
			// it, and before the gone-directory check below: a hostile entry
			// is a refusal whether or not the directory still exists.
			if err := validateDirEntries(abs, prev.Path, prev.Files); err != nil {
				return nil, err
			}
			// Enumerate before removing: what is left afterwards is the
			// team's, and this is the only place that can still name it.
			unmanaged, err := unmanagedDirFiles(abs, prev.Files)
			if err != nil {
				if os.IsNotExist(err) {
					continue // directory already gone
				}
				return nil, err
			}
			// The last hole in "we never destroy your work". The loop below
			// removes every pack-provided file, and one of them may have been
			// hand-edited: that edit would go at exit 0 with nothing having
			// warned first, which is the same defect the unmanaged-file case
			// below already fixed for team-added files. The lockfile's dir
			// hash covers exactly prev.Files, so a mismatch against it means
			// at least one pack-provided file changed since escapement wrote
			// it. Decline the whole retirement in that case: nothing is
			// removed, so the edit survives along with everything beside it.
			//
			// Gated on force for the same reason every other skip is: force
			// is consent to overwrite escapement's own content, and an edited
			// pack-provided file is escapement's content.
			//
			// Gated on len(prev.Files) too. A pre-manifest lockfile records no
			// manifest, so its hash covers a file list we don't have and a
			// comparison here would be meaningless; that path already removes
			// nothing and reports every on-disk file as unmanaged below, which
			// is the conservative answer it was designed to give.
			//
			// Every read error fails closed rather than removing anyway,
			// whatever its kind: a file the team deleted, a path that is now a
			// directory, a permission failure. The reason is the same in all
			// three, and it is not that deleting is itself work to preserve —
			// it is that an unreadable manifest entry makes every OTHER entry
			// unverifiable, so the hash cannot clear them. An unverifiable
			// directory is exactly what this pass must not guess about, and
			// hard-erroring instead would fail a rollout over a state --force
			// resolves.
			//
			// Containment ran over the whole manifest above, and that order
			// is load-bearing: DirHashOf READS every entry, so validating
			// only in the removal loop below would let a symlinked entry be
			// read through to out-of-repo content, hashed, and reported as a
			// routine exit-0 skip rather than the containment error
			// refuseSymlinks owes the caller.
			if !force && len(prev.Files) > 0 {
				actual, herr := pack.DirHashOf(abs, prev.Files)
				if herr != nil || actual != prev.Hash {
					reason := "pack no longer provides this skill directory, but a pack-provided file in it was edited since the last sync; left in place instead of being deleted"
					if herr != nil {
						// Name the offending file. The whole-manifest hash
						// cannot say which file was edited, but a read error
						// carries its own path, and that is the one sub-case
						// where the user can be told exactly what to look at.
						reason = fmt.Sprintf("pack no longer provides this skill directory, but a pack-provided file in it is unreadable, so the others cannot be verified either (%v); left in place instead of being deleted", herr)
					}
					res.Skipped = append(res.Skipped, Skipped{
						Subject: prev.Path, Kind: prev.Kind, Cause: SkipOrphanDirEdited,
						Reason:       reason,
						ExpectedHash: prev.Hash, ActualHash: actual,
					})
					// Carry the entry forward, unlike the unmanaged-file skip
					// below. There, the pack-provided files really were
					// removed and only the team's own remain, so the entry has
					// nothing left to describe. Here nothing was removed: the
					// files are still on disk and still escapement's, and
					// dropping the entry would lose both the manifest a later
					// --force needs and the condition itself, leaving an
					// undeleted owned directory that no run ever mentions
					// again. Carrying it forward re-reports every sync until
					// someone resolves it, and three things resolve it:
					// `esc sync --force`, reverting the edit, or deleting the
					// directory.
					arts = append(arts, prev)
					continue
				}
			}
			for _, f := range prev.Files {
				// Re-resolved immediately before the removal, not reused from
				// the validation pass above: the check has to sit as close to
				// the filesystem call as it can.
				target, err := dirEntryTarget(abs, prev.Path, f)
				if err != nil {
					return nil, err
				}
				if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
					return nil, err
				}
			}
			if len(unmanaged) > 0 {
				// Reported rather than merely left behind: a directory the
				// user expects to disappear is still there, and without this
				// the only way to find out why is to go looking. Skipped is
				// the existing channel for "declined because local work is in
				// the way" and already reaches both stderr and the JSON
				// report, so this needs no new surface and, like every other
				// skip, does not fail the rollout.
				res.Skipped = append(res.Skipped, Skipped{
					Subject: prev.Path, Kind: prev.Kind, Cause: SkipOrphanDirUnmanaged,
					Reason: fmt.Sprintf("pack no longer provides this skill directory; kept because it still holds %d unmanaged file(s): %s",
						len(unmanaged), strings.Join(unmanaged, ", ")),
				})
				continue
			}
			// Best effort: os.Remove succeeds only on an empty directory, so
			// this deletes the directory exactly when nothing is left in it.
			// A lingering empty subdirectory leaves it behind with ENOTEMPTY,
			// which is cosmetic; no user content was lost either way.
			_ = os.Remove(abs)
		}
	}

	// Remove stale managed blocks for targets that left the effective set.
	// Bytes outside the block are preserved; a file left byte-empty is deleted.
	// Each removal is a write and carries the same symlink protection.
	desiredBlocks := map[string]bool{}
	for _, a := range p.Artifacts {
		if a.Kind == KindBlock {
			desiredBlocks[a.Path] = true
		}
	}
	if prevLock != nil {
		for _, prev := range prevLock.Artifacts {
			if prev.Kind != KindBlock || desiredBlocks[prev.Path] {
				continue
			}
			abs, err := containedPath(root, prev.Path)
			if err != nil {
				return nil, err
			}
			if err := refuseSymlinks(root, prev.Path); err != nil {
				return nil, err
			}
			existing, err := os.ReadFile(abs)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			// The skip gate applies here too. The main path declines to
			// overwrite a hand-edited managed region; removing that same
			// region outright is strictly more destructive, so it cannot be
			// the one deletion that bypasses the gate. Compared against
			// prev.Hash (what escapement last actually wrote) for the same
			// reason classify does: an unedited orphan still matches it and
			// is removed silently, which is the self-healing behavior the
			// orphan pass exists for. Only Extract's success path is gated;
			// its error branches (corrupt markers) fall through to
			// RemoveBlock, which fails closed as before, rather than being
			// converted into a silent skip.
			if !force {
				if block, berr := render.Extract(existing); berr == nil && block != nil {
					if actual := render.BodyHash(block.Body); actual != prev.Hash {
						res.Skipped = append(res.Skipped, Skipped{
							Subject: prev.Path, Kind: prev.Kind, Cause: SkipOrphanBlockEdited,
							Reason:       "managed block was hand-edited and its target has left the effective set; left in place instead of being removed",
							ExpectedHash: prev.Hash, ActualHash: actual,
						})
						// Carry the entry forward. The block is still on disk
						// and still escapement's content; dropping the entry
						// would make status stop reporting the orphan
						// entirely, so the next run would show a clean repo
						// with an undeleted managed block sitting in it. The
						// orphaned-dir pass above drops its entry instead,
						// and correctly: there, the managed files really were
						// removed and only the team's own remain.
						arts = append(arts, prev)
						continue
					}
				}
			}
			out, removed, err := render.RemoveBlock(existing)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", prev.Path, err)
			}
			if !removed {
				continue
			}
			if len(out) == 0 {
				if err := os.Remove(abs); err != nil {
					return nil, err
				}
				continue
			}
			if err := atomicWrite(abs, out); err != nil {
				return nil, err
			}
		}
	}

	// Remove owned whole files (GOVERNANCE.md, rule files) the effective set no
	// longer contains — same carry-forward semantics as the block/dir passes.
	desiredFiles := map[string]bool{}
	for _, a := range p.Artifacts {
		if a.Kind == KindFile {
			desiredFiles[a.Path] = true
		}
	}
	if prevLock != nil {
		for _, prev := range prevLock.Artifacts {
			if prev.Kind != KindFile || desiredFiles[prev.Path] {
				continue
			}
			abs, actual, gone, err := inspectOrphanFile(root, prev)
			if err != nil {
				return nil, err
			}
			if gone {
				continue
			}
			if !force && actual != prev.Hash {
				res.Skipped = append(res.Skipped, Skipped{
					Subject: prev.Path, Kind: prev.Kind, Cause: SkipOrphanFileEdited,
					Reason:       "no longer provided by any pack but hand-edited since the last sync; left in place instead of being removed",
					ExpectedHash: prev.Hash, ActualHash: actual,
				})
				arts = append(arts, prev) // carry forward, like the orphan-block pass
				continue
			}
			if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			// Best-effort: drop a now-empty .claude/rules directory, as the
			// skill-dir pass drops an emptied skill directory. os.Remove only
			// succeeds on an empty dir, and GOVERNANCE.md's parent is the repo
			// root (never a rule path), so this is gated on ownedRulePath.
			if ownedRulePath(prev.Path) {
				_ = os.Remove(filepath.Join(root, ".claude", "rules"))
			}
		}
	}

	// Remove the owned .mcp.json server entries when the effective set no
	// longer contains .mcp.json at all: no pack declares a server, or the
	// mcp target was dropped. (A server dropped while others remain is
	// MergeMCP's prevOwned removal above.) Only the keys the lock entry
	// records are removed; a server escapement does not own is never
	// touched. The file stays, in MergeMCP's layout, even when no server is
	// left: escapement cannot tell whether it created the file. The same
	// carry-forward rule as the other orphan passes applies to a hand edit.
	desiredMCP := map[string]bool{}
	for _, a := range p.Artifacts {
		if a.Kind == KindJSONKeys {
			desiredMCP[a.Path] = true
		}
	}
	if prevLock != nil {
		for _, prev := range prevLock.Artifacts {
			if prev.Kind != KindJSONKeys || desiredMCP[prev.Path] {
				continue
			}
			o, err := inspectOrphanMCP(root, prev)
			if err != nil {
				return nil, err
			}
			if o == nil {
				continue // nothing owned is left: the entry has nothing to describe
			}
			if !force && o.actual != prev.Hash {
				res.Skipped = append(res.Skipped, Skipped{
					Subject: prev.Path, Kind: prev.Kind, Cause: SkipOrphanMCPEdited,
					Reason:       "no pack provides these MCP servers any more, but an owned server entry was hand-edited since the last sync; left in place instead of being removed",
					ExpectedHash: prev.Hash, ActualHash: o.actual,
				})
				arts = append(arts, prev) // carry forward, like the orphan-file pass
				continue
			}
			merged, _, err := render.MergeMCP(o.content, nil, prev.Keys)
			if err != nil {
				return nil, err
			}
			if err := atomicWrite(o.abs, merged); err != nil {
				return nil, err
			}
		}
	}

	// A plan with no built-in artifact (builtin:esc with no skills target)
	// wrote no esc skill, so it keeps the prior record too (E4): recording
	// this binary's version would make an older teammate's sync refuse over
	// skills that are not on disk.
	packs := p.Packs
	if builtinSkipped || !plansBuiltinArtifact(p) {
		packs = WithPriorBuiltin(p.Packs, prevLock)
	}
	lock := &lockfile.Lock{Schema: 1, Packs: packs, Artifacts: arts}
	if err := lock.Save(root); err != nil {
		return nil, err
	}
	return res, nil
}

// WithPriorBuiltin returns packs with the builtin:esc entry replaced by the
// prior lock's builtin:esc record, or removed when the prior lock has none.
// The skills on disk are then still the ones that record names. Apply uses
// it when it skipped a built-in skill directory, and esc update always,
// since update writes no artifact. packs is not modified.
func WithPriorBuiltin(packs []lockfile.LockPack, prev *lockfile.Lock) []lockfile.LockPack {
	prior := prev.Pack(config.BuiltinSource, "")
	out := make([]lockfile.LockPack, 0, len(packs))
	for _, lp := range packs {
		if lp.Source != config.BuiltinSource {
			out = append(out, lp)
			continue
		}
		if prior != nil {
			out = append(out, *prior)
		}
	}
	return out
}

// atomicWrite writes via a temp file + rename in the destination directory.
func atomicWrite(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".esc-tmp-*")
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
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// mergeDir reconciles dst (the repo-root-relative artifact path artPath,
// resolved under root) against the pack tree at src. Files the pack
// provides are written; files the previous manifest recorded but the pack no
// longer provides are removed; anything else on disk is left alone as a local
// amendment. Returns the pack-relative paths written, for the manifest.
//
// A pre-manifest lockfile has no prevFiles, so nothing unknown is removed on
// the first sync after upgrade. That direction can leave one pack-dropped
// file behind, reported as an amendment, rather than deleting a team's work.
//
// Atomicity tradeoff: stageDir used to swap the whole tree in one rename,
// which is exactly what destroyed unmanaged files — a directory-level
// rename has no way to skip files it didn't create. That guarantee is
// deliberately weakened here: the pack tree is staged and fully validated in
// a temp directory first, so a mid-copy pack failure can never touch dst,
// but once that staging succeeds each file is written into dst individually
// via atomicWrite (temp file + rename within dst). The result is "each file
// swaps atomically, and dst is never touched until the source is
// known-good" rather than "the whole tree swaps at once."
//
// Security: prevFiles comes from the lockfile, a committed, PR-reachable
// artifact — it is not trusted input. Every removal path is resolved with
// containedPath(dst, prev), i.e. contained against dst itself, not root:
// joining prev onto artPath first and only then containing the result
// against root would let ".." collapse before containment is ever checked,
// so an entry with enough ".." segments to land back inside the repo (but
// outside dst) would sail through — root still contains it, only dst
// doesn't. Checking straight against dst is what actually stops a lockfile
// entry like "../../../VICTIM.md" from reaching anything outside the skill
// directory, in-repo or not. An entry that normalizes to dst itself (".",
// "", or enough ".." to land exactly on dst) is rejected explicitly too,
// rather than relying on os.Remove's ENOTEMPTY to incidentally block it —
// an empty dst would otherwise be removed outright. An escaping or
// self-targeting entry aborts the whole sync (the error propagates) rather
// than being silently skipped: the caller needs to know its lockfile is
// carrying a hostile entry, the same fail-closed posture Apply already
// takes for prev.Path and for a moved tag (ErrLockMismatch). Both
// rejections deliberately return a plain error (exit 4), not
// esc.ErrConstraint: exit 1 is the drift-and-constraint class, which any CI
// gate reads as routine and expected, and a lockfile carrying a path
// traversal is neither. Every path under dst — both files staged for removal
// and files staged for writing — is also re-checked with refuseSymlinks
// immediately before the filesystem call: a symlink committed inside an
// escapement-owned dir (e.g. a nested "sub -> /etc") is not something the
// initial refuseSymlinks(root, a.Path) call in Apply can see, because that
// call only walks down to dst itself, not the files mergeDir discovers
// underneath it. The removal loop's refuseSymlinks call uses the same
// dst-relative base as its containedPath call, so the two checks agree on
// what the boundary is.
//
// srcFS, when set, is the file system src is read from (the built-in pack);
// src is then a slash path inside it and copyDirFS stages the files.
func mergeDir(root, artPath, src string, srcFS fs.FS, dst string, files, prevFiles []string) ([]string, error) {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	staged, err := os.MkdirTemp(parent, ".esc-stage-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(staged)
	tree := filepath.Join(staged, filepath.Base(dst))
	if srcFS != nil {
		err = copyDirFS(srcFS, src, tree, files)
	} else {
		err = copyDir(src, tree, files)
	}
	if err != nil {
		return nil, err
	}
	written := append([]string(nil), files...)
	sort.Strings(written)

	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	// Remove what the pack dropped, before writing what it provides — a file
	// that is both dropped and re-added under a different case or path would
	// otherwise race the write below.
	nowProvided := make(map[string]bool, len(written))
	for _, f := range written {
		nowProvided[f] = true
	}
	for _, prev := range prevFiles {
		if nowProvided[prev] {
			continue
		}
		target, err := dirEntryTarget(dst, artPath, prev)
		if err != nil {
			return nil, err
		}
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	for _, f := range written {
		rel := path.Join(artPath, f)
		if err := refuseSymlinks(root, rel); err != nil {
			return nil, err
		}
		// A pack directory that became a file: checkPaths allowed it only
		// when every file under it was pack-owned, and the loop above removed
		// those. Remove the directories left empty, deepest first. os.Remove
		// never removes a directory that still holds anything.
		if fi, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(f))); err == nil && fi.IsDir() {
			if err := removeEmptyDirs(filepath.Join(dst, filepath.FromSlash(f))); err != nil {
				return nil, err
			}
		}
		from := filepath.Join(tree, filepath.FromSlash(f))
		to := filepath.Join(dst, filepath.FromSlash(f))
		content, err := os.ReadFile(from)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(from)
		if err != nil {
			return nil, err
		}
		if err := atomicWrite(to, content); err != nil {
			return nil, err
		}
		if err := os.Chmod(to, info.Mode().Perm()); err != nil {
			return nil, err
		}
	}
	return written, nil
}

// priorDirFiles is the manifest mergeDir may remove from: the Files of
// prev, the lock entry at a's path, only when prev is of kind dir at that
// exact path (the rule priorDirEntry applies for classify). The Files of an
// entry of another kind are never a manifest: mergeDir would remove every
// path they name. checkPaths already refuses such an entry; this keeps the
// write path safe on its own.
func priorDirFiles(a Artifact, prev *lockfile.LockArtifact) []string {
	if prev == nil || prev.Kind != KindDir || prev.Path != a.Path {
		return nil
	}
	return prev.Files
}

// removeEmptyDirs removes dir and every directory under it, deepest first,
// with os.Remove: a directory that still holds a file stays, and the write
// that follows then fails rather than destroying it. A symlink under dir is
// never followed (WalkDir does not follow one, and os.Remove on it would
// fail on the non-empty parent anyway).
func removeEmptyDirs(dir string) error {
	var dirs []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := os.Remove(dirs[i]); err != nil {
			return err
		}
	}
	return nil
}

// copyDir copies exactly files (slash-separated, relative to src) from src
// to dst, preserving file modes. It is the planned file list, the same one
// the hash and the constraint check use, so nothing outside it (a .git
// entry, say) is ever copied. Symlinks fail closed on every element of each
// path: packs must not reference anything outside themselves.
func copyDir(src, dst string, files []string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		cur := src
		for _, part := range strings.Split(f, "/") {
			cur = filepath.Join(cur, part)
			fi, err := os.Lstat(cur)
			if err != nil {
				return err
			}
			if fi.Mode()&fs.ModeSymlink != 0 {
				return esc.Containmentf("symlink %s: symlinks are not allowed in packs", cur)
			}
		}
		from := filepath.Join(src, filepath.FromSlash(f))
		info, err := os.Lstat(from)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return esc.Containmentf("refusing to copy pack file %s: it is not a regular file", from)
		}
		content, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

// copyDirFS is copyDir for a source in an fs.FS: it copies exactly files
// (slash-separated, relative to src) from fsys to the disk directory dst. A
// symlink on any element of a path is refused with copyDir's text, and so is
// anything that is not a regular file. Files are written 0o644 and
// directories 0o755: an fs.FS mode (embed.FS reports 0o444) is not carried to
// disk.
func copyDirFS(fsys fs.FS, src, dst string, files []string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		cur := src
		for _, part := range strings.Split(f, "/") {
			cur = path.Join(cur, part)
			fi, err := fs.Lstat(fsys, cur)
			if err != nil {
				return err
			}
			if fi.Mode()&fs.ModeSymlink != 0 {
				return esc.Containmentf("symlink %s: symlinks are not allowed in packs", cur)
			}
		}
		from := path.Join(src, f)
		info, err := fs.Lstat(fsys, from)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return esc.Containmentf("refusing to copy pack file %s: it is not a regular file", from)
		}
		content, err := fs.ReadFile(fsys, from)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
		// os.WriteFile applies the umask; mergeDir copies this mode to dst.
		if err := os.Chmod(target, 0o644); err != nil {
			return err
		}
	}
	return nil
}
