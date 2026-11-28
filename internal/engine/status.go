package engine

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"time"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/lockfile"
	"github.com/tensorgroup/openescapement/internal/pack"
	"github.com/tensorgroup/openescapement/internal/render"
	"github.com/tensorgroup/openescapement/internal/updatecheck"
)

// State classifies one artifact's condition relative to the plan.
type State string

const (
	InSync             State = "in-sync"
	Altered            State = "altered"
	Missing            State = "missing"
	Stale              State = "stale"
	ConstraintViolated State = "constraint-violated"
	PackStale          State = "pack-stale"
	CheckOverdue       State = "check-overdue"
	Orphan             State = "orphan"
	Occupied           State = "occupied"
	// VersionBehind: the running esc is older than the esc whose built-in
	// skills are on disk (Decision 4). Not clean: sync refuses it.
	VersionBehind State = "version-behind"
)

// Non-artifact finding kinds. Status reports on things that are not on-disk
// artifacts at all — a pack pin, the update-check subsystem, or a
// constraint violation — and Kind is a total discriminator (see Finding's
// doc comment): every Finding, artifact or not, carries one of these or one
// of the Kind* artifact constants in engine.go. Defined here rather than
// alongside KindBlock etc. because these have no corresponding
// Artifact — they exist only as Finding.Kind values.
const (
	KindPack        = "pack"         // a pack pin, not a file on disk (Subject is the pack source)
	KindUpdateCheck = "update-check" // the update-check subsystem itself (Subject is the literal "update-check")
	KindConstraint  = "constraint"   // a constraint violation (Subject is the violated path, which may or may not be a tracked artifact)
	// KindBuiltinVersion: the running esc is older than the esc whose
	// built-in skills are on disk (Subject is the literal "builtin:esc").
	KindBuiltinVersion = "builtin-version"
)

// Finding is one classified artifact, pack pin, or subsystem-level signal in
// a status report.
//
// Kind is a total discriminator: every Finding carries one of the Kind*
// artifact constants (block/file/dir/json-keys) when Subject names a real
// on-disk artifact, or one of the non-artifact kinds above (KindPack etc.)
// when it does not. Splitting artifact and non-artifact findings into two
// separate arrays was considered and rejected: a consumer's core question
// ("is this repo compliant?") would then require merging two arrays
// forever, and the boundary is arbitrary anyway — a constraint-violated
// finding can point at a real artifact file. One array, always kinded, is
// the simpler contract.
//
// Managed and local are orthogonal axes: State/Detail/Alteration describe
// content escapement owns, Local/Amendment describe content sharing the
// artifact that it does not own. A team can both append its own rules and
// carry an inadvertent edit inside a managed block at the same time, and one
// enum would force dropping one of those facts.
type Finding struct {
	// Subject is what this finding is about; interpretation is determined
	// by Kind. For an artifact Kind (block/file/dir/json-keys) it is the
	// artifact's repo-relative path. For KindPack it is the pack source
	// URL. For KindUpdateCheck it is the literal string "update-check" —
	// there is no on-disk file to name, the finding is about the
	// subsystem itself. For KindConstraint it is the violated path, which
	// may or may not coincide with a tracked artifact.
	Subject    string          `json:"subject"`
	Kind       string          `json:"kind"`
	State      State           `json:"managed"`
	Local      LocalState      `json:"local"`
	Detail     string          `json:"detail,omitempty"`
	Amendment  *Amendment      `json:"amendment,omitempty"`
	Alteration *Alteration     `json:"alteration,omitempty"`
	Duplicate  *SkillDuplicate `json:"duplicate,omitempty"`
}

// SkillDuplicate reports that a managed project skill's on-disk name also
// exists under the user-level skills directory (~/.claude/skills). Sync runs
// per machine, so this only ever describes the home directory of whoever ran
// it — information, not drift: it never affects any exit code (the same
// stance as the local axis). Name and Same are deliberately the entire
// payload — both metrics-grade — and the redaction walk test enforces that
// no content-shaped field ever grows here.
type SkillDuplicate struct {
	Name string `json:"name"`
	Same bool   `json:"same"`
}

// StatusResult is the full drift report for a governed repo.
type StatusResult struct {
	Findings []Finding
	Plan     *PlanResult
	// LatestBySource carries the newest successful update-check's per-pack
	// latest-version string, keyed by pack source. Populated only when some
	// pack declares update_check (the same gate that produces PackStale
	// findings below); nil otherwise. NewReport reads this to fill
	// ReportPack.Latest without a second disk read or any network probe.
	LatestBySource map[string]string
}

// Clean reports whether every artifact is in sync and no constraint is
// violated. It consults f.State only: f.Local is a separate axis, and a
// local amendment alone is expected behavior, not drift. A team that
// appended its own rules must not flip this to unclean or change any exit
// code.
func (s *StatusResult) Clean() bool {
	for _, f := range s.Findings {
		if f.State != InSync {
			return false
		}
	}
	return true
}

// Status runs the plan pipeline read-only and classifies every artifact.
func Status(ctx context.Context, root string) (*StatusResult, error) {
	plan, err := Plan(ctx, root)
	if err != nil {
		return nil, err
	}
	return StatusFromPlan(ctx, root, plan)
}

// StatusFromPlan is Status over a plan the caller already has, so a command
// that planned before its update check does not fetch every pack twice.
func StatusFromPlan(ctx context.Context, root string, plan *PlanResult) (*StatusResult, error) {
	lock, err := lockfile.Load(root)
	if err != nil {
		return nil, err
	}
	// Every containment condition sync refuses stops status first, before
	// classify or an orphan pass reads through it (exit 4, kind
	// containment): a symlinked or escaping artifact path, a symlinked or
	// escaping retired entry, and a hostile Files entry of any skill
	// directory, active or retired, present or gone.
	if err := checkPaths(root, plan, lock); err != nil {
		return nil, err
	}
	res := &StatusResult{Plan: plan}

	// Config pin present but pack absent from lock → never synced at this pin.
	for _, lp := range plan.Packs {
		if lock.Pack(lp.Source, lp.Ref) == nil {
			detail := fmt.Sprintf("pack pin %s not in lockfile — run `esc sync`", lp.Ref)
			if lp.Source == config.BuiltinSource {
				detail = "the esc skills are not in the lockfile; run `esc sync`"
			}
			res.Findings = append(res.Findings, Finding{
				Subject: lp.Source, Kind: KindPack, State: Stale, Local: LocalNone,
				Detail: detail,
			})
		}
	}

	// An older esc on newer built-in skills: one finding, and the built-in
	// artifacts are not classified against skills this binary does not have
	// (Decision 4). Sync refuses the same condition.
	lockedVersion, behind := planBehind(plan, lock)
	for _, a := range plan.Artifacts {
		if behind && a.Builtin {
			continue
		}
		res.Findings = append(res.Findings, classify(root, a, lock))
	}
	if behind {
		res.Findings = append(res.Findings, Finding{
			Subject: config.BuiltinSource, Kind: KindBuiltinVersion, State: VersionBehind, Local: LocalNone,
			Detail: behindDetail(lockedVersion),
		})
	}

	// Cross-level duplicates (spec §5): informational only. Attached to the
	// existing dir finding rather than emitted as a new finding row because a
	// new row with any non-InSync state would flip Clean() and change exit
	// codes, which this signal must never do.
	if home, herr := os.UserHomeDir(); herr == nil {
		hashByPath := map[string]string{}
		for _, a := range plan.Artifacts {
			// Duplicate detection only compares against ~/.claude/skills, so
			// an .agents/skills copy must never report a duplicate. Scope by
			// parent.
			if a.Kind == KindDir && path.Dir(a.Path) == ".claude/skills" {
				hashByPath[a.Path] = a.Hash
			}
		}
		for i := range res.Findings {
			f := &res.Findings[i]
			wantHash, ok := hashByPath[f.Subject]
			if !ok {
				continue
			}
			name := path.Base(f.Subject)
			userDir := filepath.Join(home, ".claude", "skills", name)
			info, serr := os.Lstat(userDir) // never follow a symlinked user dir
			if serr != nil {
				continue
			}
			d := &SkillDuplicate{Name: name}
			if info.IsDir() {
				// Same means the user copy is byte-identical to the
				// pack-provided content: DirHash covers the whole user tree,
				// DirHashOf(a.Files) is the pack tree, and an identical vendor
				// copy hashes equal by construction. Any error (a symlink
				// inside the user dir, unreadable file) reports differs — the
				// cautious answer, and no error text leaves the machine.
				if hh, herr2 := pack.DirHash(userDir); herr2 == nil {
					d.Same = hh == wantHash
				}
			}
			f.Duplicate = d
		}
	}

	// Orphan managed blocks: files that carry an esc block for a target no
	// longer in the effective set (pack dropped it, repo un-acknowledged it, or
	// a filter excludes it). Reported here and removed by the next sync.
	desiredBlocks := map[string]bool{}
	for _, a := range plan.Artifacts {
		if a.Kind == KindBlock {
			desiredBlocks[a.Path] = true
		}
	}
	if lock != nil {
		for _, la := range lock.Artifacts {
			if la.Kind != KindBlock || desiredBlocks[la.Path] {
				continue
			}
			// A lockfile path escaping the repo, or reaching out of it
			// through a symlink, stops status (exit 4), as it stops Apply on
			// the same entry. It is never followed to build a report, and
			// never skipped: a skip would show a clean repo that sync then
			// refuses. checkPaths already ran this; it stays beside the read.
			abs, err := containedPath(root, la.Path)
			if err != nil {
				return nil, err
			}
			if err := refuseSymlinks(root, la.Path); err != nil {
				return nil, err
			}
			content, err := os.ReadFile(abs)
			if err != nil {
				continue // already gone
			}
			if block, err := render.Extract(content); err == nil && block != nil {
				// la.Kind is guaranteed KindBlock by the filter above:
				// orphan detection only ever walks block-kind lock entries.
				f := Finding{
					Subject: la.Path, Kind: la.Kind, State: Orphan, Local: LocalNone,
					Detail: "carries an esc block for a target no longer in the effective set — run `esc sync` to remove it",
				}
				// Orphans get both axes, like every other finding. Local was
				// hard-coded to LocalNone here, which made status claim a
				// file had no local content in the one report a user reads
				// before letting sync delete part of it.
				if surround, serr := render.BlockSurround(content); serr == nil {
					if am := newAmendment(surround, nil); am != nil {
						f.Local, f.Amendment = LocalAmended, am
					}
				}
				// A hand-edit inside an orphaned block is what Apply's skip
				// gate declines to delete, so status has to say so first:
				// otherwise the user's only signal is a directory-style
				// "run sync to remove it" for something sync will then
				// refuse to remove.
				if actual := render.BodyHash(block.Body); actual != la.Hash {
					f.Alteration = &Alteration{ExpectedHash: la.Hash, ActualHash: actual}
					f.Detail = "carries a hand-edited esc block for a target no longer in the effective set; `esc sync` leaves it in place, `esc sync --force` removes it"
				}
				res.Findings = append(res.Findings, f)
			}
		}
	}

	// Orphan skill directories: an escapement-owned dir the lockfile records
	// that the effective set no longer contains. Same shape and vocabulary as
	// the orphan-block pass above, and for the same reason spelled out there:
	// Apply's orphan-dir pass can DECLINE to retire one of these (it still
	// holds files the team added, or a pack-provided file in it was
	// hand-edited), and status has to say so first. Until this existed, dir
	// entries were filtered out of orphan detection entirely, so no orphan-dir
	// finding was produced in any state — a repo parked in a declined
	// retirement showed nothing on `esc status` and passed `esc status
	// --check` at exit 0 forever, which is precisely where AGENTS.md puts
	// compliance gating.
	desiredDirs := map[string]bool{}
	for _, a := range plan.Artifacts {
		if a.Kind == KindDir {
			desiredDirs[a.Path] = true
		}
	}
	if lock != nil {
		for _, la := range lock.Artifacts {
			if la.Kind != KindDir || desiredDirs[la.Path] {
				continue
			}
			// Ownership mirrors Apply's rule (apply.go, ownedSkillPath):
			// decided on the repo-relative path, never the absolute path. An
			// unowned entry stops status (exit 4, kind containment), as it
			// stops Apply, whether or not the directory still exists.
			// checkPaths already ran this; it stays beside the reads.
			if !ownedSkillPath(la.Path) {
				return nil, unownedDirError(la.Path)
			}
			// The entry's own path and its whole Files list are contained
			// before anything reads them, and before the gone-directory
			// check: a hostile entry stops status (exit 4) whether or not the
			// directory still exists, as it stops Apply. It is never a
			// finding: a finding is published, and the entry is
			// attacker-controlled text. checkPaths already ran this; it stays
			// beside the reads.
			abs, err := containedPath(root, la.Path)
			if err != nil {
				return nil, err
			}
			if err := refuseSymlinks(root, la.Path); err != nil {
				return nil, err
			}
			if err := validateDirEntries(abs, la.Path, la.Files); err != nil {
				return nil, err
			}
			if info, serr := os.Lstat(abs); serr != nil || !info.IsDir() {
				continue // already gone
			}
			f := Finding{
				Subject: la.Path, Kind: la.Kind, State: Orphan, Local: LocalNone,
				Detail: "an esc skill directory for a target no longer in the effective set — run `esc sync` to remove it",
			}
			if unmanaged, uerr := unmanagedDirFiles(abs, la.Files); uerr == nil {
				if am := newAmendment("", unmanaged); am != nil {
					f.Local, f.Amendment = LocalAmended, am
					f.Detail = "an esc skill directory for a target no longer in the effective set; `esc sync` removes the pack-provided files and keeps the directory for the files you added"
				}
			}
			// la.Files was contained above, for the same reason as in Apply's
			// orphan-dir pass: DirHashOf reads every entry, and an
			// unvalidated entry would be read through a symlink or out of the
			// root to produce a hash this report then publishes.
			if len(la.Files) > 0 {
				if actual, herr := pack.DirHashOf(abs, la.Files); herr != nil || actual != la.Hash {
					f.Alteration = &Alteration{ExpectedHash: la.Hash, ActualHash: actual}
					f.Detail = "an esc skill directory for a target no longer in the effective set, holding a pack-provided file that was hand-edited or is no longer readable; `esc sync` leaves it in place, `esc sync --force` removes it"
				}
			}
			res.Findings = append(res.Findings, f)
		}
	}

	// Orphan whole files: a KindFile the lockfile records that the effective set
	// no longer contains. A containment/symlink failure propagates (exit 4) to
	// match sync's orphan-file pass; only os.IsNotExist reads as already gone.
	desiredFilesStatus := map[string]bool{}
	for _, a := range plan.Artifacts {
		if a.Kind == KindFile {
			desiredFilesStatus[a.Path] = true
		}
	}
	if lock != nil {
		for _, la := range lock.Artifacts {
			if la.Kind != KindFile || desiredFilesStatus[la.Path] {
				continue
			}
			_, actual, gone, err := inspectOrphanFile(root, la)
			if err != nil {
				// An unowned lockfile path is a containment refusal, not
				// routine drift: it propagates like any other error from
				// inspectOrphanFile (symlink, containment), matching Apply's
				// refusal on the same entry. See AGENTS.md on why containment
				// refusals are exit 4 rather than a finding a CI gate could
				// read as self-healing.
				return nil, err
			}
			if gone {
				continue // already gone
			}
			f := Finding{
				Subject: la.Path, Kind: la.Kind, State: Orphan, Local: LocalNone,
				Detail: "a file escapement rendered for a target no longer in the effective set — run `esc sync` to remove it",
			}
			if actual != la.Hash {
				f.Alteration = &Alteration{ExpectedHash: la.Hash, ActualHash: actual}
				f.Detail = "a hand-edited file escapement rendered for a target no longer in the effective set; `esc sync` leaves it in place, `esc sync --force` removes it"
			}
			res.Findings = append(res.Findings, f)
		}
	}

	for _, v := range plan.Violations {
		res.Findings = append(res.Findings, Finding{Subject: v.Path, Kind: KindConstraint, State: ConstraintViolated, Local: LocalNone, Detail: v.Rule})
	}

	// Update-freshness findings (inert unless a pack declares update_check).
	if cadence, _ := updatecheck.Cadence(plan.PackObjs); cadence > 0 {
		entries, _ := updatecheck.LoadLog(root)
		ls := updatecheck.LastSuccess(entries)
		if ls != nil {
			res.LatestBySource = make(map[string]string, len(ls.Packs))
			for _, ps := range ls.Packs {
				res.LatestBySource[ps.Source] = ps.Latest
				if ps.Updates {
					res.Findings = append(res.Findings, Finding{
						Subject: ps.Source,
						Kind:    KindPack,
						State:   PackStale,
						Local:   LocalNone,
						Detail: fmt.Sprintf("update available: %s -> %s (run `esc update` then `esc sync`)",
							ps.Pinned, ps.Latest),
					})
				}
			}
		}
		last := updatecheck.LastEntry(entries)
		overdue := ls == nil || time.Since(ls.Time) > cadence
		attemptFailed := last != nil && last.Outcome == updatecheck.OutcomeError
		if overdue && attemptFailed {
			res.Findings = append(res.Findings, Finding{
				Subject: "update-check",
				Kind:    KindUpdateCheck,
				State:   CheckOverdue,
				Local:   LocalNone,
				Detail:  "no successful update check within cadence and the latest attempt failed",
			})
		}
	}
	return res, nil
}

// classify compares one artifact's desired state against disk, using the
// lockfile to distinguish "pack moved on, file matches old sync" (stale)
// from "human edited the managed content" (altered). It also reports the
// orthogonal local axis for kinds where escapement shares the artifact with
// content it does not own (KindBlock, KindJSONKeys, KindDir); KindFile never
// carries a local amendment here since it has no notion of a shared
// container.
func classify(root string, a Artifact, lock *lockfile.Lock) Finding {
	abs := filepath.Join(root, filepath.FromSlash(a.Path))
	locked := lock.Artifact(a.Path)
	staleOrAltered := func(actualHash, detail string) (State, string) {
		if locked != nil && locked.Hash == actualHash {
			return Stale, "rendered from an older pack state — run `esc sync`"
		}
		return Altered, detail
	}

	switch a.Kind {
	case KindBlock:
		content, err := os.ReadFile(abs)
		if err != nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Missing, Local: LocalNone, Detail: "file does not exist — run `esc sync`"}
		}
		block, err := render.Extract(content)
		if err != nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Altered, Local: LocalNone, Detail: err.Error()}
		}
		if block == nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Missing, Local: LocalNone, Detail: "no managed block — run `esc sync`"}
		}
		f := Finding{Subject: a.Path, Kind: a.Kind, Local: LocalNone}
		if surround, serr := render.BlockSurround(content); serr == nil {
			if am := newAmendment(surround, nil); am != nil {
				f.Local, f.Amendment = LocalAmended, am
			}
		}
		actual := render.BodyHash(block.Body)
		if actual == a.Hash {
			f.State = InSync
			return f
		}
		f.State, f.Detail = staleOrAltered(actual, "managed block was hand-edited (hash mismatch)")
		if f.State == Altered {
			f.Alteration = &Alteration{ExpectedHash: a.Hash, ActualHash: actual}
		}
		return f
	case KindFile:
		if locked == nil {
			// Mirror of Apply's KindFile occupied gate: no prior lock entry plus
			// something on disk is a file escapement never wrote. A byte-for-byte
			// (endings-normalized) match adopts on the next sync, so report the
			// in-sync verdict it will converge to, not Occupied.
			if _, lerr := os.Lstat(abs); lerr == nil {
				if identicalFileContent(abs, a.Hash) {
					return Finding{Subject: a.Path, Kind: a.Kind, State: InSync, Local: LocalNone}
				}
				return Finding{Subject: a.Path, Kind: a.Kind, State: Occupied, Local: LocalNone,
					Detail: "an unmanaged file or directory occupies this path; escapement will not adopt or overwrite it — move it aside, then run `esc sync` (`--force` does not override this)"}
			}
		}
		content, err := os.ReadFile(abs)
		if err != nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Missing, Local: LocalNone, Detail: "file does not exist — run `esc sync`"}
		}
		f := Finding{Subject: a.Path, Kind: a.Kind, Local: LocalNone}
		// Same ruling as render.BodyHash: line endings are git's
		// presentation, not policy content, so whole-file targets
		// (GOVERNANCE.md) join the endings-normalized managed axis too.
		actual := esc.HashBytes(render.NormalizeEndings(content))
		if actual == a.Hash {
			f.State = InSync
			return f
		}
		f.State, f.Detail = staleOrAltered(actual, "file was hand-edited (hash mismatch)")
		if f.State == Altered {
			f.Alteration = &Alteration{ExpectedHash: a.Hash, ActualHash: actual}
		}
		return f
	case KindDir:
		if locked == nil {
			// Mirror of Apply's SkipUnmanagedDirAtTarget gate, and it must
			// stay a mirror: status must never promise a sync that Apply then
			// declines. No prior lock entry + something on disk = a directory
			// escapement never wrote occupying the target.
			if _, lerr := os.Lstat(abs); lerr == nil {
				// Mirrors Apply's identicalDirContent exception too: a
				// byte-for-byte match has nothing to destroy, so the next
				// sync adopts it rather than skipping, and status must
				// report the same in-sync verdict it will converge to,
				// not "occupied" for a directory that is already correct.
				if _, identical := identicalDirContent(abs, a.Files, a.Hash); identical {
					return Finding{Subject: a.Path, Kind: a.Kind, State: InSync, Local: LocalNone}
				}
				return Finding{Subject: a.Path, Kind: a.Kind, State: Occupied, Local: LocalNone,
					Detail: "an unmanaged file or directory occupies this path; escapement will not adopt or overwrite it — move it aside, then run `esc sync` (`--force` does not override this)"}
			}
		}
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Missing, Local: LocalNone, Detail: "skill directory missing — run `esc sync`"}
		}
		f := Finding{Subject: a.Path, Kind: a.Kind, Local: LocalNone}
		prior := priorDirEntry(abs, a, locked)
		// What escapement owns on disk is what it last wrote (the prior
		// entry's Files) when there is one: a file the team added where the
		// pack now puts one is still the team's, and a file the pack
		// dropped is still escapement's until the next sync removes it.
		owned := a.Files
		if prior != nil {
			owned = prior.Files
		}
		unmanaged, err := unmanagedDirFiles(abs, owned)
		if err != nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Altered, Local: LocalNone, Detail: err.Error()}
		}
		if am := newAmendment("", unmanaged); am != nil {
			f.Local, f.Amendment = LocalAmended, am
		}
		if prior != nil && !droppedFilePresent(abs, a.Files, prior.Files) {
			// The directory already matches the plan, and no file the pack
			// dropped is still on disk (sync would delete it, and it may
			// hold an edit). This is the state an upgrade interrupted after
			// its writes and before the lock save leaves behind: the new
			// pack files are escapement's, not the team's, so the next sync
			// converges instead of skipping forever.
			if actual, herr := pack.DirHashOf(abs, a.Files); herr == nil && actual == a.Hash {
				f.State = InSync
				f.Local, f.Amendment = LocalNone, nil
				if team, uerr := unmanagedDirFiles(abs, a.Files); uerr == nil {
					if am := newAmendment("", team); am != nil {
						f.Local, f.Amendment = LocalAmended, am
					}
				}
				return f
			}
		}
		if prior != nil {
			// First, on its own and whatever the hashes say: a new pack path
			// where the team already put a file. A directory there is not a
			// team file: checkPlannedFiles allows one only when every file
			// under it is pack-owned (a pack directory that became a file).
			if team := teamFileAtPackPath(abs, a.Files, prior.Files); team != "" {
				f.State = Occupied
				f.Detail = fmt.Sprintf("a file the team added (%s) is where the pack now puts one; move it aside, then run `esc sync` (`--force` does not override this)", team)
				return f
			}
		}
		// The managed hash covers only a.Files (the pack-provided paths), not
		// the whole tree: a file the team added under this directory must
		// report as an amendment above, not flip the entire directory to
		// altered.
		actual, err := pack.DirHashOf(abs, a.Files)
		if prior == nil && err == nil && actual == a.Hash {
			f.State = InSync
			return f
		}
		if prior != nil {
			// Hand-edit detection on an upgrade compares against what
			// escapement last wrote, not the incoming file list: a file the
			// pack adds is not on disk yet, so hashing a.Files errors and an
			// edited SKILL.md would be overwritten. A read error of a prior
			// file keeps today's handling below (the files are restored).
			if priorActual, perr := pack.DirHashOf(abs, prior.Files); perr == nil {
				if priorActual != prior.Hash {
					f.State, f.Detail = Altered, "skill directory was modified"
					f.Alteration = &Alteration{ExpectedHash: prior.Hash, ActualHash: priorActual}
					return f
				}
				f.State, f.Detail = Stale, "rendered from an older pack state — run `esc sync`"
				return f
			} else if droppedFilePresent(abs, a.Files, prior.Files) {
				// Fail closed: sync would delete a file the pack dropped,
				// and the check that would show whether it holds an edit
				// cannot run. So it is altered (sync skips it, exit 0, and
				// keeps the lock entry); --force resolves it.
				f.State = Altered
				f.Detail = fmt.Sprintf("a file the pack no longer provides is still here, and the edit check cannot run (%v); `esc sync` leaves the directory as it is, `esc sync --force` overwrites it", perr)
				f.Alteration = &Alteration{ExpectedHash: prior.Hash}
				return f
			}
		}
		if err != nil {
			f.State, f.Detail = Altered, err.Error()
			return f
		}
		if actual == a.Hash {
			f.State = InSync
			return f
		}
		f.State, f.Detail = staleOrAltered(actual, "skill directory was modified")
		if f.State == Altered {
			f.Alteration = &Alteration{ExpectedHash: a.Hash, ActualHash: actual}
		}
		return f
	case KindJSONKeys:
		content, err := os.ReadFile(abs)
		if err != nil {
			return Finding{Subject: a.Path, Kind: a.Kind, State: Missing, Local: LocalNone, Detail: "file does not exist — run `esc sync`"}
		}
		f := Finding{Subject: a.Path, Kind: a.Kind, Local: LocalNone}
		// A server the pack no longer declares is still escapement's own
		// content until the next sync removes it (that gap shows up as
		// Stale, below, not Altered). Union the plan's desired keys with the
		// lockfile's last-synced keys so a dropped-but-not-yet-reconciled
		// server is never misattributed to the team as a local amendment.
		owned := a.Keys
		if locked != nil && len(locked.Keys) > 0 {
			seen := make(map[string]bool, len(a.Keys)+len(locked.Keys))
			owned = make([]string, 0, len(a.Keys)+len(locked.Keys))
			for _, k := range a.Keys {
				if !seen[k] {
					seen[k] = true
					owned = append(owned, k)
				}
			}
			for _, k := range locked.Keys {
				if !seen[k] {
					seen[k] = true
					owned = append(owned, k)
				}
			}
		}
		if names, nerr := render.UnownedMCPServers(content, owned); nerr == nil {
			if am := newAmendment("", names); am != nil {
				f.Local, f.Amendment = LocalAmended, am
			}
		}
		actual, err := render.OwnedMCPHash(content, a.Keys)
		if err != nil {
			f.State, f.Detail = Altered, err.Error()
			return f
		}
		if actual == a.Hash {
			f.State = InSync
			return f
		}
		f.State, f.Detail = staleOrAltered(actual, "managed mcp server entries were modified")
		if f.State == Altered {
			f.Alteration = &Alteration{ExpectedHash: a.Hash, ActualHash: actual}
		}
		return f
	}
	return Finding{Subject: a.Path, Kind: a.Kind, State: Altered, Local: LocalNone, Detail: "unknown artifact kind " + a.Kind}
}

// priorDirEntry returns the lock entry classify may compare a skill
// directory against: only one of kind dir at the artifact's own path with a
// manifest. Its Files list is attacker-controlled, so it is validated here,
// on that exact list, before anything hashes it. Status and Apply have
// already refused a hostile list through checkPaths (exit 4); an entry that
// fails here anyway is ignored, so classify never reads through it.
func priorDirEntry(abs string, a Artifact, locked *lockfile.LockArtifact) *lockfile.LockArtifact {
	if locked == nil || locked.Kind != KindDir || locked.Path != a.Path || len(locked.Files) == 0 {
		return nil
	}
	if validateDirEntries(abs, a.Path, locked.Files) != nil {
		return nil
	}
	return locked
}

// teamFileAtPackPath returns the first path in files (the pack's new list)
// that is not in prior (what escapement last wrote) and exists on disk as
// something other than a directory: a file the team added where the pack now
// puts one. "" when there is none.
func teamFileAtPackPath(abs string, files, prior []string) string {
	had := make(map[string]bool, len(prior))
	for _, p := range prior {
		had[p] = true
	}
	sorted := append([]string(nil), files...)
	sort.Strings(sorted)
	for _, f := range sorted {
		if had[f] {
			continue
		}
		if fi, err := os.Lstat(filepath.Join(abs, filepath.FromSlash(f))); err == nil && !fi.IsDir() {
			return f
		}
	}
	return ""
}

// droppedFilePresent reports whether a path in prior (what escapement last
// wrote) that is not in files (the pack's new list) still exists on disk.
// Sync removes such a file, so the directory cannot read as in sync while
// one is there: the prior-hash check must decide whether it was edited.
func droppedFilePresent(abs string, files, prior []string) bool {
	keep := make(map[string]bool, len(files))
	for _, f := range files {
		keep[f] = true
	}
	for _, p := range prior {
		if keep[p] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(abs, filepath.FromSlash(p))); err == nil {
			return true
		}
	}
	return false
}

// unmanagedDirFiles walks dir and returns the sorted, slash-separated paths
// relative to dir that are not in provided (the pack-provided file list for
// this artifact). These are files a team added under an escapement-owned
// skill directory: sync preserves them (Task 5's mergeDir), and this is what
// lets status report them as a local amendment instead of silently ignoring
// them or, worse, folding them into the managed hash and reporting the whole
// directory as altered.
func unmanagedDirFiles(dir string, provided []string) ([]string, error) {
	owned := make(map[string]bool, len(provided))
	for _, p := range provided {
		owned[p] = true
	}
	var unmanaged []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !owned[rel] {
			unmanaged = append(unmanaged, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(unmanaged)
	return unmanaged, nil
}
