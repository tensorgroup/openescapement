// Package source resolves and fetches pack sources. Remote sources are
// fetched with the system git binary so the user's existing auth (SSH keys,
// credential helpers) applies to private pack repos.
package source

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tensorgroup/openescapement/internal/config"
	"github.com/tensorgroup/openescapement/internal/esc"
)

// Parsed is a decomposed source string.
type Parsed struct {
	Builtin bool   // the built-in source builtin:esc: content inside the esc binary
	Local   bool   // plain directory on disk, no git involved
	URL     string // git URL for remote sources; original path for local
	Subdir  string // pack subdirectory inside the repo ("" = repo root)
}

// FetchResult is a pack checkout on disk.
type FetchResult struct {
	Dir     string // pack directory (subdir applied)
	RepoDir string // git checkout root ("" for plain local dirs)
	Commit  string // resolved commit SHA ("" for plain local dirs)
}

// ParseSource decomposes a config source string.
//
//	github.com/org/repo//subdir   -> https clone URL + subdir
//	git@host:path//subdir         -> scp-style URL + subdir
//	https://... | file://...      -> used as-is
//	./x ../x /abs/x               -> local plain directory
//	builtin:esc                   -> the pack built into esc (never fetched)
func ParseSource(s string) (*Parsed, error) {
	if s == "" {
		return nil, fmt.Errorf("empty pack source")
	}
	if s == config.BuiltinSource {
		return &Parsed{Builtin: true, URL: s}, nil
	}
	if strings.HasPrefix(strings.ToLower(s), "builtin:") {
		return nil, fmt.Errorf("unknown built-in source %q (the only built-in source is %s)", s, config.BuiltinSource)
	}
	if strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "/") {
		return &Parsed{Local: true, URL: s}, nil
	}
	// Split off //subdir, ignoring the scheme's own "//".
	rest := s
	scheme := ""
	if idx := strings.Index(s, "://"); idx >= 0 {
		scheme = s[:idx+3]
		rest = s[idx+3:]
	}
	url, subdir := rest, ""
	if idx := strings.Index(rest, "//"); idx >= 0 {
		url, subdir = rest[:idx], rest[idx+2:]
		if err := ValidSubdir(subdir); err != nil {
			return nil, fmt.Errorf("source %s: %w", s, err)
		}
	}
	full := scheme + url
	if scheme == "" && !strings.Contains(url, "@") {
		full = "https://" + url
	}
	return &Parsed{URL: full, Subdir: subdir}, nil
}

// ValidSubdir is the lexical rule for a pack subdirectory inside a git
// checkout: canonical (path.Clean leaves it unchanged), relative, not empty,
// no ".." element, no backslash, and no element named .git in any case. The
// subdir selects which bytes of the signed checkout become the pack, so a
// subdir that leaves the checkout or reaches into git's own metadata must
// stop here, before anything reads the disk. Every refusal is a containment
// refusal (esc.Containmentf), so it keeps kind containment inside the
// ErrFetch or ErrManifest wrapper of its caller.
func ValidSubdir(s string) error {
	switch {
	case s == "":
		return esc.Containmentf("refusing pack subdirectory: it is empty after //")
	case strings.Contains(s, `\`):
		return esc.Containmentf("refusing pack subdirectory %q: it contains a backslash", s)
	case path.IsAbs(s):
		return esc.Containmentf("refusing pack subdirectory %q: it is absolute", s)
	case path.Clean(s) != s || s == ".":
		return esc.Containmentf("refusing pack subdirectory %q: it is not canonical", s)
	}
	for _, el := range strings.Split(s, "/") {
		if el == ".." {
			return esc.Containmentf("refusing pack subdirectory %q: it leaves the checkout", s)
		}
		if strings.EqualFold(el, ".git") {
			return esc.Containmentf("refusing pack subdirectory %q: it reaches into .git", s)
		}
	}
	return nil
}

// refuseSymlinkedSubdir refuses a symlink on any element of subdir under
// checkout: a symlink there would make the pack bytes come from outside the
// signed checkout.
func refuseSymlinkedSubdir(checkout, subdir string) error {
	cur := checkout
	for _, el := range strings.Split(subdir, "/") {
		cur = filepath.Join(cur, el)
		info, err := os.Lstat(cur)
		if err != nil {
			return nil // the not-found check that follows reports it
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return esc.Containmentf("refusing to read pack subdirectory %s: %s is a symlink", subdir, cur)
		}
	}
	return nil
}

var unsafeChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// validRef constrains git refs to a conservative charset. The leading
// character excludes "-" so a ref can never be parsed as a git option.
var validRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]*$`)

func cacheKey(url string) string {
	sum := sha256.Sum256([]byte(url))
	base := unsafeChars.ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "git@"), "-")
	if len(base) > 60 {
		base = base[len(base)-60:]
	}
	return base + "-" + hex.EncodeToString(sum[:6])
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// Fetch materializes a pack source on disk at its pinned ref. Local plain
// directories resolve relative to repoRoot and return Commit="".
func Fetch(ctx context.Context, ref config.PackRef, cacheDir, repoRoot string) (*FetchResult, error) {
	parsed, err := ParseSource(ref.Source)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", esc.ErrFetch, err)
	}
	if parsed.Builtin {
		return nil, fmt.Errorf("%s is built into esc; it is never fetched", ref.Source)
	}
	if parsed.Local {
		dir := parsed.URL
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(repoRoot, dir)
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return nil, esc.WithCause(fmt.Errorf("%w: local pack %s: not a directory", esc.ErrFetch, ref.Source), err)
		}
		return &FetchResult{Dir: dir}, nil
	}
	if ref.Ref == "" {
		return nil, fmt.Errorf("%w: source %s: ref is required for git sources", esc.ErrFetch, ref.Source)
	}
	// Reject option-shaped values before anything reaches git's argv.
	if !validRef.MatchString(ref.Ref) {
		return nil, fmt.Errorf("%w: source %s: ref %q contains disallowed characters", esc.ErrFetch, ref.Source, ref.Ref)
	}
	if strings.HasPrefix(parsed.URL, "-") {
		return nil, fmt.Errorf("%w: source %q looks like a command-line option", esc.ErrFetch, ref.Source)
	}
	checkout := filepath.Join(cacheDir, cacheKey(parsed.URL))
	if _, statErr := os.Stat(filepath.Join(checkout, ".git")); statErr != nil {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return nil, fmt.Errorf("%w: %w", esc.ErrFetch, err)
		}
		if _, err := git(ctx, "", "clone", "--quiet", "--", parsed.URL, checkout); err != nil {
			// A probe failure other than "absent" (an ENOTDIR when the cached
			// checkout path is a regular file, say) is the real cause of the
			// clone failure: keep it in the chain, with git's text unchanged.
			var cause error
			if !os.IsNotExist(statErr) {
				cause = statErr
			}
			return nil, esc.WithCause(fmt.Errorf("%w: cloning %s: %w", esc.ErrFetch, parsed.URL, err), cause)
		}
	} else {
		if _, err := git(ctx, checkout, "fetch", "--quiet", "--tags", "--force", "origin"); err != nil {
			return nil, fmt.Errorf("%w: fetching %s: %w", esc.ErrFetch, parsed.URL, err)
		}
	}
	if _, err := git(ctx, checkout, "checkout", "--quiet", "--detach", ref.Ref); err != nil {
		return nil, fmt.Errorf("%w: source %s: ref %q not found: %w", esc.ErrFetch, ref.Source, ref.Ref, err)
	}
	commit, err := git(ctx, checkout, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", esc.ErrFetch, err)
	}
	dir := checkout
	if parsed.Subdir != "" {
		if err := refuseSymlinkedSubdir(checkout, parsed.Subdir); err != nil {
			return nil, err
		}
		dir = filepath.Join(checkout, filepath.FromSlash(parsed.Subdir))
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, esc.WithCause(fmt.Errorf("%w: source %s: subdir %q not found at %s", esc.ErrFetch, ref.Source, parsed.Subdir, ref.Ref), err)
	}
	return &FetchResult{Dir: dir, RepoDir: checkout, Commit: commit}, nil
}

// DefaultCacheDir returns the per-user pack cache directory.
func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "escapement"), nil
}

// LsRemoteTags returns tag name -> commit hash for all tags at url, without
// fetching any content. It reuses the same arg-injection hygiene as Fetch.
func LsRemoteTags(ctx context.Context, url string) (map[string]string, error) {
	if strings.HasPrefix(url, "-") {
		return nil, fmt.Errorf("%w: source %q looks like a command-line option", esc.ErrFetch, url)
	}
	out, err := git(ctx, "", "ls-remote", "--tags", "--", url)
	if err != nil {
		return nil, fmt.Errorf("%w: ls-remote %s: %w", esc.ErrFetch, url, err)
	}
	tags := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		hash, ref := fields[0], fields[1]
		name := strings.TrimPrefix(ref, "refs/tags/")
		if name == ref {
			continue // not a tag ref
		}
		// Annotated tags emit both refs/tags/X (tag object) and
		// refs/tags/X^{} (the commit). Prefer the dereferenced commit.
		deref := strings.HasSuffix(name, "^{}")
		name = strings.TrimSuffix(name, "^{}")
		if _, seen := tags[name]; !seen || deref {
			tags[name] = hash
		}
	}
	return tags, nil
}

// LsRemoteHash returns the commit hash url resolves ref to, or "" if absent.
// Annotated tags are peeled to their commit so the result agrees with
// LsRemoteTags.
func LsRemoteHash(ctx context.Context, url, ref string) (string, error) {
	if strings.HasPrefix(url, "-") {
		return "", fmt.Errorf("%w: source %q looks like a command-line option", esc.ErrFetch, url)
	}
	if !validRef.MatchString(ref) {
		return "", fmt.Errorf("%w: ref %q contains disallowed characters", esc.ErrFetch, ref)
	}
	// A name-pattern query does not emit the ^{} peeled line, so ask for
	// both patterns explicitly. The ^{} suffix is appended to the
	// already-validated ref, so the injection guard above still holds.
	out, err := git(ctx, "", "ls-remote", "--", url, ref, ref+"^{}")
	if err != nil {
		return "", fmt.Errorf("%w: ls-remote %s %s: %w", esc.ErrFetch, url, ref, err)
	}
	hash := ""
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if strings.HasSuffix(fields[1], "^{}") {
			return fields[0], nil // peeled commit of an annotated tag wins
		}
		if hash == "" {
			hash = fields[0]
		}
	}
	return hash, nil
}
