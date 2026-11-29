// Package config loads and saves the governed repo's .escapement/config.json.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/strictjson"
)

const Dir = ".escapement"
const fileName = "config.json"

// oldFileName is the retired YAML config.
const oldFileName = "config.yaml"

// Schema is the only config.json schema this esc reads.
const Schema = 2

// BuiltinSource is the one built-in pack source: content that ships inside the
// esc binary and follows its version. It has no ref, no trust, and no fetch.
const BuiltinSource = "builtin:esc"

// PackRef is one pack source pin in config.json.
type PackRef struct {
	Source string `json:"source"`
	Ref    string `json:"ref,omitempty"`
	Trust  string `json:"trust,omitempty"` // "" (signed, default) | "unsigned"
}

type Config struct {
	Schema                 int       `json:"schema"`
	Notes                  string    `json:"notes,omitempty"` // free text; esc never interprets it
	Packs                  []PackRef `json:"packs"`
	AllowedSignersFile     string    `json:"allowed_signers_file,omitempty"`
	Targets                []string  `json:"targets,omitempty"`                   // empty = all targets
	AllowCustomTargetFiles []string  `json:"allow_custom_target_files,omitempty"` // acknowledged custom-target files (§2.3)
	ReportAmendments       string    `json:"report_amendments,omitempty"`         // "metrics" | "off"; may only clamp down
}

func Path(root string) string { return filepath.Join(root, Dir, fileName) }

// CheckDir refuses a .escapement path that is a symlink or not a directory,
// with a containment error. An absent directory is fine. It writes nothing.
func CheckDir(root string) error {
	dir := filepath.Join(root, Dir)
	fi, err := os.Lstat(dir)
	switch {
	case err == nil:
		if fi.Mode()&os.ModeSymlink != 0 {
			return esc.Containmentf("refusing to read or write under %s: it is a symlink", dir)
		}
		if !fi.IsDir() {
			return esc.Containmentf("%s is not a directory", dir)
		}
		return nil
	case os.IsNotExist(err):
		return nil
	default:
		return err
	}
}

// EnsureDir creates the .escapement directory under root. A symlink at that
// path is refused with a containment error: the atomic writers check only the
// final path element, so the directory is checked here (CheckDir).
func EnsureDir(root string) error {
	if err := CheckDir(root); err != nil {
		return err
	}
	dir := filepath.Join(root, Dir)
	if _, err := os.Lstat(dir); err == nil {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

// CheckOld stops when .escapement/config.yaml exists, alone or beside
// config.json, with esc.ErrConfig + esc.ErrOldFormat (exit 2). It only
// reads, so every command can run it before it writes anything.
//
// It runs CheckDir first: a symlinked or non-directory .escapement is a
// containment refusal (exit 4) before anything is looked up through it, so
// every command that loads config refuses it, as sync does.
func CheckOld(root string) error {
	if err := CheckDir(root); err != nil {
		return err
	}
	return esc.CheckOldFile(esc.ErrConfig, filepath.Join(root, Dir), oldFileName, fileName)
}

// Load reads .escapement/config.json under root. An old config.yaml stops it
// first (CheckOld). A missing file is a plain error; a file that exists but
// fails to decode or validate wraps esc.ErrConfig. A config.json that is
// itself a symlink is a containment refusal (exit 4): it is never read
// through.
func Load(root string) (*Config, error) {
	if err := CheckOld(root); err != nil {
		return nil, err
	}
	raw, err := esc.ReadFileNoFollow(Path(root))
	if errors.Is(err, esc.ErrContainment) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w (run `esc init`?)", Path(root), err)
	}
	var c Config
	if err := strictjson.Decode(raw, &c, strictjson.Options{}); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", esc.ErrConfig, Path(root), err)
	}
	if c.Schema != Schema {
		return nil, fmt.Errorf("%w: %s: unsupported schema %d (want %d)", esc.ErrConfig, Path(root), c.Schema, Schema)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Validate checks the rules that do not need the disk or the network: the
// built-in source takes no ref and no trust, appears at most once, and no
// other "builtin:" value is accepted. Every refusal wraps esc.ErrConfig.
func (c *Config) Validate() error {
	seen := false
	for _, p := range c.Packs {
		if strings.HasPrefix(strings.ToLower(p.Source), "builtin:") && p.Source != BuiltinSource {
			return fmt.Errorf("%w: config.json: unknown built-in source %q (the only built-in source is %s)", esc.ErrConfig, p.Source, BuiltinSource)
		}
		if p.Source != BuiltinSource {
			continue
		}
		if p.Ref != "" {
			return fmt.Errorf("%w: config.json: builtin:esc takes no \"ref\"; it follows the esc binary version", esc.ErrConfig)
		}
		if p.Trust != "" {
			return fmt.Errorf("%w: config.json: builtin:esc takes no \"trust\"; its content comes from the esc binary, not from a signed tag", esc.ErrConfig)
		}
		if seen {
			return fmt.Errorf("%w: config.json: builtin:esc is listed more than once", esc.ErrConfig)
		}
		seen = true
	}
	return nil
}

// Encode renders the config in esc's canonical JSON form. A nil Packs is
// written as an empty list.
func (c *Config) Encode() ([]byte, error) {
	cp := *c
	if cp.Packs == nil {
		cp.Packs = []PackRef{}
	}
	return strictjson.Encode(&cp)
}

func (c *Config) Save(root string) error {
	out, err := c.Encode()
	if err != nil {
		return err
	}
	if err := EnsureDir(root); err != nil {
		return err
	}
	return esc.WriteFileAtomic(Path(root), out, 0o644)
}
