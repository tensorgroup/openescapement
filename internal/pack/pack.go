// Package pack loads and validates rule-pack sources: pack.json manifest,
// markdown rule fragments, skills, catalog, and constraints.
package pack

import (
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/targets"
)

// Manifest is the parsed pack.json.
type Manifest struct {
	Schema      int            `json:"schema"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description,omitempty"`
	Notes       string         `json:"notes,omitempty"` // free text; esc never interprets it
	Rules       []string       `json:"rules,omitempty"`
	Skills      []SkillEntry   `json:"skills,omitempty"`
	MCP         MCPSpec        `json:"mcp,omitzero"`
	Catalog     []CatalogEntry `json:"catalog,omitempty"`
	Constraints Constraints    `json:"constraints,omitzero"`
	UpdateCheck *UpdateCheck   `json:"update_check,omitempty"`
	Reporting   *Reporting     `json:"reporting,omitempty"`

	CustomTargets []CustomTarget `json:"custom_targets,omitempty"`
}

// Reporting declares what a repo consuming this pack may send upstream.
// Absent means nothing is sent, ever: the unconnected path stays silent by
// construction, the same stance UpdateCheck takes.
type Reporting struct {
	Amendments string `json:"amendments"` // "metrics" | "content"
	Endpoint   string `json:"endpoint,omitempty"`
}

// MCPSpec declares MCP server entries a pack injects into .mcp.json. The
// entries decode with json.Number, so an integer above 2^53 keeps its exact
// digits through a round trip.
type MCPSpec struct {
	Servers map[string]map[string]any `json:"servers"`
}

// CatalogEntry is one tool/service in the allow-deny catalog. Owner marks
// which tool wrote the entry; esc keeps it on every write and never renders
// it.
type CatalogEntry struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Status   string `json:"status"`
	Notes    string `json:"notes,omitempty"`
	Owner    string `json:"owner,omitempty"`
}

// Constraints bound what may land on disk after merging (validated against
// final file contents, including team-owned portions).
type Constraints struct {
	MaxFileBytes      int      `json:"max_file_bytes,omitempty"`
	ForbiddenPatterns []string `json:"forbidden_patterns,omitempty"`
}

// CustomTarget is a pack-defined managed-block markdown target (§1.2). Full
// name/file validation lives in internal/targets.ValidateCustom and runs in
// the engine after verifyTrust; the manifest only checks presence here.
type CustomTarget struct {
	Name        string `json:"name"`
	File        string `json:"file"`
	Doc         string `json:"doc,omitempty"`
	Description string `json:"description,omitempty"`
}

// UpdateCheck declares how often clients should probe this pack's source for
// newer versions. Endpoint is parsed for forward-compatibility (a future
// control-plane check surface) but is NEVER contacted in v0.1 — the client
// always uses `git ls-remote` against the pack's git source.
type UpdateCheck struct {
	Every    string `json:"every"`
	Endpoint string `json:"endpoint,omitempty"`
}

// Pack is a fully loaded, validated rule pack.
type Pack struct {
	Dir       string
	Manifest  Manifest
	Fragments []Fragment
	Warnings  []string // non-fatal authoring lint (populated by Load; printed only by esc pack commands)

	// FS is the file system an fs.FS pack was read from; nil for a disk pack.
	// Dir is then only a label.
	FS fs.FS
	// Builtin marks the pack that ships inside the binary. The engine sets it.
	Builtin bool
}

var validCatalogStatus = map[string]bool{
	"preferred": true, "reserved": true, "allowed": true, "review-required": true, "banned": true,
}

// ValidName constrains pack and skill names, which become filesystem path
// components: it forbids "/" and any leading "." (so a value like
// "../../victim" is rejected outright, never merely by luck of what
// downstream code later does with it). Exported so every consumer that
// turns an untrusted name into a path — pack.json skill entries here,
// sources.json provenance entries (LoadSources), and the CLI commands that
// author both — validates against the exact same pattern.
var ValidName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// safeRel rejects manifest path entries that could escape the pack dir:
// absolute paths and any path containing a ".." segment. It also rejects a
// path with an element named .git in any case: the pack hash walk
// (collectFiles) skips every such entry, so content under it would reach an
// agent without the verified hash covering it.
func safeRel(entry string) error {
	clean := filepath.Clean(filepath.FromSlash(entry))
	if filepath.IsAbs(clean) {
		return fmt.Errorf("absolute path %q not allowed", entry)
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q escapes the pack directory", entry)
	}
	for _, part := range strings.Split(filepath.ToSlash(clean), "/") {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("path %q has a .git element, and the pack hash does not cover what is under .git; move the file", entry)
		}
	}
	return nil
}

// Load reads and validates the pack rooted at dir. An old pack.yaml stops it
// first (ErrManifest + ErrOldFormat), even beside a pack.json.
func Load(dir string) (*Pack, error) {
	if err := esc.CheckOldFile(esc.ErrManifest, dir, OldManifestFile, ManifestFile); err != nil {
		return nil, err
	}
	return load(diskReader{dir}, dir)
}

// LoadFS reads and validates the pack rooted at the top of fsys. label becomes
// Pack.Dir and names the location in error text. It does not look for an old
// pack.yaml: an fs.FS pack is built into the binary, never a user's checkout.
func LoadFS(fsys fs.FS, label string) (*Pack, error) {
	p, err := load(fsReader{fsys}, label)
	if err != nil {
		return nil, err
	}
	p.FS = fsys
	return p, nil
}

func load(r packReader, dir string) (*Pack, error) {
	raw, err := r.readFile(ManifestFile)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s in %s: %w", esc.ErrManifest, ManifestFile, dir, err)
	}
	m, err := DecodeManifest(raw)
	if err != nil {
		return nil, err
	}
	if err := m.validate(r); err != nil {
		return nil, err
	}
	p := &Pack{Dir: dir, Manifest: *m}
	p.Warnings = LintMCP(m.MCP)
	customNames := map[string]bool{}
	for _, ct := range m.CustomTargets {
		customNames[ct.Name] = true
	}
	for _, rel := range m.Rules {
		frag, err := loadFragmentFrom(r, m.Name, rel, customNames)
		if err != nil {
			return nil, err
		}
		p.Fragments = append(p.Fragments, *frag)
	}
	seenRule := map[string]string{} // lowercased esc-<pack>-<stem>.md -> rel
	for _, f := range p.Fragments {
		if !namesRulesTarget(f) {
			continue
		}
		key := strings.ToLower("esc-" + m.Name + "-" + strings.TrimSuffix(filepath.Base(f.Path), ".md") + ".md")
		if prev, ok := seenRule[key]; ok {
			return nil, fmt.Errorf("%w: rules %q and %q both resolve to rule file %q", esc.ErrManifest, prev, f.Path, key)
		}
		seenRule[key] = f.Path
	}
	return p, nil
}

// namesRulesTarget reports whether f's targets include the built-in rules
// target, which is what makes its stem become part of an on-disk filename
// under .claude/rules/ and therefore subject to in-pack collision checking.
func namesRulesTarget(f Fragment) bool {
	for _, t := range f.Targets {
		if t == targets.NameRules {
			return true
		}
	}
	return false
}

// validVersion is the manifest version charset: one semver-shaped token.
var validVersion = regexp.MustCompile(`^[0-9A-Za-z.+-]+$`)

func (m *Manifest) validate(r packReader) error {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", esc.ErrManifest, fmt.Sprintf(format, a...))
	}
	if m.Schema != Schema {
		return fail("unsupported schema %d (want %d)", m.Schema, Schema)
	}
	if m.Name == "" {
		return fail("name is required")
	}
	if !ValidName.MatchString(m.Name) {
		return fail("name %q: must match %s (it becomes a filesystem path component)", m.Name, ValidName)
	}
	if m.Version == "" {
		return fail("version is required")
	}
	// The version is printed into managed blocks, reports, and the lockfile:
	// one token, so it can carry no markup, spaces, or line breaks.
	if !validVersion.MatchString(m.Version) {
		return fail("version %q: must match %s", m.Version, validVersion)
	}
	for _, rel := range m.Rules {
		if err := safeRel(rel); err != nil {
			return fail("rule %v", err)
		}
		if _, err := r.stat(rel); err != nil {
			return fail("rule file %s: %v", rel, err)
		}
	}
	seenSkillDir := map[string]string{}
	for _, e := range m.Skills {
		rel := e.Path
		if err := safeRel(rel); err != nil {
			return fail("skill %v", err)
		}
		info, err := r.stat(rel)
		if err != nil || !info.IsDir() {
			return fail("skill %s: not a directory", rel)
		}
		if !ValidName.MatchString(filepath.Base(rel)) {
			return fail("skill %s: directory name must match %s", rel, ValidName)
		}
		if e.Name != "" && !ValidName.MatchString(e.Name) {
			return fail("skill %s: name %q must match %s (it becomes a filesystem path component)", rel, e.Name, ValidName)
		}
		// Conflicts are first-class and fail closed (spec §3): two entries in
		// one pack resolving to the same on-disk directory is a manifest
		// authoring error, caught before anything is planned or written.
		dn := e.DirName(m.Name)
		if prev, ok := seenSkillDir[dn]; ok {
			return fail("skills %q and %q both resolve to directory %q", prev, rel, dn)
		}
		seenSkillDir[dn] = rel
	}
	for _, c := range m.Catalog {
		if c.Name == "" {
			return fail("catalog entry missing name")
		}
		if c.Owner != "" && !ValidName.MatchString(c.Owner) {
			return fail("catalog entry %q: owner %q must match %s", c.Name, c.Owner, ValidName)
		}
		if !validCatalogStatus[c.Status] {
			return fail("catalog entry %q: invalid status %q (want preferred|reserved|allowed|review-required|banned)", c.Name, c.Status)
		}
	}
	if m.UpdateCheck != nil {
		if _, err := ParseEvery(m.UpdateCheck.Every); err != nil {
			return fail("update_check.every: %v", err)
		}
		if e := m.UpdateCheck.Endpoint; e != "" && !strings.HasPrefix(e, "https://") {
			return fail("update_check.endpoint %q: must be an https:// URL", e)
		}
	}
	if m.Reporting != nil {
		if e := m.Reporting.Endpoint; e != "" && !strings.HasPrefix(e, "https://") {
			return fail("reporting.endpoint %q: must be an https:// URL", e)
		}
	}
	seenCustomName := map[string]string{}
	seenCustomFile := map[string]string{}
	for i, ct := range m.CustomTargets {
		if ct.Name == "" {
			return fail("custom_targets[%d]: name is required", i)
		}
		if ct.File == "" {
			return fail("custom target %q: file is required", ct.Name)
		}
		lname := strings.ToLower(ct.Name)
		if prev, ok := seenCustomName[lname]; ok {
			return fail("custom target name %q duplicates %q (case-insensitive) within this pack", ct.Name, prev)
		}
		seenCustomName[lname] = ct.Name
		lfile := strings.ToLower(ct.File)
		if prev, ok := seenCustomFile[lfile]; ok {
			return fail("custom target %q: file %q duplicates the file used by %q (case-insensitive) within this pack", ct.Name, ct.File, prev)
		}
		seenCustomFile[lfile] = ct.Name
	}
	return nil
}

// maxDaysDuration is the largest day count that can be multiplied by 24h
// without overflowing a time.Duration (int64 nanoseconds).
const maxDaysDuration = int64(math.MaxInt64) / int64(24*time.Hour)

// ParseEvery parses an update-check cadence. Go's time.ParseDuration has no
// day unit, so "<n>d" is handled explicitly; all other units delegate to the
// stdlib. The result must be strictly positive.
func ParseEvery(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("invalid day duration %q (use e.g. 7d)", s)
		}
		// n*24h is computed in int64 nanoseconds, which overflows (and can
		// wrap to an arbitrary, even positive, value) well before n reaches
		// the top of the int range. Bound n against the largest day count
		// that cannot overflow, rather than trusting the sign of the result.
		if int64(n) > maxDaysDuration {
			return 0, fmt.Errorf("invalid day duration %q: too large", s)
		}
		d := time.Duration(n) * 24 * time.Hour
		if d <= 0 {
			return 0, fmt.Errorf("invalid day duration %q (use e.g. 7d)", s)
		}
		return d, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q (use e.g. 7d, 24h, 90m)", s)
	}
	if d <= 0 {
		return 0, fmt.Errorf("duration must be positive: %q", s)
	}
	return d, nil
}
