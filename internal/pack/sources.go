package pack

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/source"
	"github.com/tensorgroup/openescapement/internal/strictjson"
)

// SourcesFile is authoring metadata at the pack root: per vendored skill, the
// upstream source, requested ref, resolved commit, and the dir hash of the
// vendored copy. Consumers never read it — but it travels inside the pack
// repo, so the signed tag and LockPack.Hash cover it automatically (spec §2).
// It deliberately lives OUTSIDE the skill directories so the vendored copy
// stays byte-identical to upstream and no directory walk ever has to filter
// it.
const SourcesFile = "sources.json"

// oldSourcesFile is the retired YAML provenance file. LoadSources stops on it.
const oldSourcesFile = "sources.yaml"

type SourceSkill struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Subdir string `json:"subdir,omitempty"`
	Ref    string `json:"ref"`
	Commit string `json:"commit"`
	Hash   string `json:"hash"`
}

type Sources struct {
	Schema int           `json:"schema"`
	Skills []SourceSkill `json:"skills"`
}

// CheckOldAuthorFiles stops on an old pack.yaml or sources.yaml in the pack
// repo at dir (ErrManifest + ErrOldFormat). Author-side writes (the portal's
// Publish and AddFragment) run it before they write. Consumer sync, status,
// diff, and render never read sources.yaml, so they do not check it.
func CheckOldAuthorFiles(dir string) error {
	if err := esc.CheckOldFile(esc.ErrManifest, dir, OldManifestFile, ManifestFile); err != nil {
		return err
	}
	return esc.CheckOldFile(esc.ErrManifest, dir, oldSourcesFile, SourcesFile)
}

// LoadSources reads dir/sources.json. An old sources.yaml stops it first
// (ErrManifest + ErrOldFormat). Returns (nil, nil) when absent: a pack
// with no vendored skills simply has no provenance to record. A file that
// does not decode strictly wraps esc.ErrManifest.
func LoadSources(dir string) (*Sources, error) {
	if err := esc.CheckOldFile(esc.ErrManifest, dir, oldSourcesFile, SourcesFile); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, SourcesFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s Sources
	if err := strictjson.Decode(raw, &s, strictjson.Options{}); err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %w", esc.ErrManifest, SourcesFile, err)
	}
	if s.Schema != 1 {
		return nil, fmt.Errorf("%w: %s: unsupported schema %d (want 1)", esc.ErrManifest, SourcesFile, s.Schema)
	}
	// sources.json is committed and travels inside the pack repo — untrusted
	// input exactly like a lockfile's Files entries, and Name becomes a
	// filesystem path component in every consumer (vendoredDir's fallback,
	// update-skill's rename/delete). Reject an invalid name HERE, at load
	// time, so nothing downstream — including a --force path that skips the
	// divergence gate entirely — ever sees a name that could resolve outside
	// the pack directory. This is a containment refusal, not a manifest
	// content error: a plain error (exit 4), never esc.ErrConstraint.
	for _, sk := range s.Skills {
		if !ValidName.MatchString(sk.Name) {
			return nil, esc.Containmentf("%s: skill name %q must match %s (it becomes a filesystem path component)", SourcesFile, sk.Name, ValidName)
		}
		// The built-in source has no git commit to vendor from.
		if strings.HasPrefix(strings.ToLower(sk.Source), "builtin:") {
			return nil, fmt.Errorf("%w: %s: skill %q: %s is not a git source", esc.ErrManifest, SourcesFile, sk.Name, config.BuiltinSource)
		}
		// Subdir is joined under a checkout by update-skill: the same rule as
		// a config source's //subdir applies, and its refusal is containment.
		if sk.Subdir != "" {
			if err := source.ValidSubdir(sk.Subdir); err != nil {
				return nil, fmt.Errorf("%w: %s: skill %s: %w", esc.ErrManifest, SourcesFile, sk.Name, err)
			}
		}
	}
	return &s, nil
}

// Save writes sources.json deterministically (skills sorted by name) so
// repeated vendoring operations produce stable, reviewable diffs. The write
// is atomic, so a process killed mid-write never leaves a truncated file
// behind to poison the pack's signed hash.
func (s *Sources) Save(dir string) error {
	sort.Slice(s.Skills, func(i, j int) bool { return s.Skills[i].Name < s.Skills[j].Name })
	cp := *s
	if cp.Skills == nil {
		cp.Skills = []SourceSkill{}
	}
	out, err := strictjson.Encode(&cp)
	if err != nil {
		return err
	}
	return esc.WriteFileAtomic(filepath.Join(dir, SourcesFile), out, 0o644)
}

// Skill returns the entry named name, or nil.
func (s *Sources) Skill(name string) *SourceSkill {
	for i := range s.Skills {
		if s.Skills[i].Name == name {
			return &s.Skills[i]
		}
	}
	return nil
}

// Upsert replaces the entry with e.Name, or appends it.
func (s *Sources) Upsert(e SourceSkill) {
	if cur := s.Skill(e.Name); cur != nil {
		*cur = e
		return
	}
	s.Skills = append(s.Skills, e)
}
