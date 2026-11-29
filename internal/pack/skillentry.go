package pack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"

	"github.com/tensorgroup/openescapement/internal/strictjson"
)

// SkillEntry is one skills entry in pack.json — a union type. A plain
// string entry ("skills/vault-usage") keeps today's on-disk naming exactly,
// prefix included, so existing packs and lockfiles see no change. An object
// entry ({"path": "skills/brainstorming", "name": "brainstorming"}) sets the
// on-disk directory name explicitly, which is how a vendored suite whose
// skills reference each other by canonical name survives syncing (spec §3).
type SkillEntry struct {
	Path string // pack-relative skill directory (slash-separated)
	Name string // explicit on-disk name; "" = legacy esc-<pack>-<base> prefix
}

// DirName resolves the on-disk directory name under .claude/skills/.
func (s SkillEntry) DirName(packName string) string {
	if s.Name != "" {
		return s.Name
	}
	return "esc-" + packName + "-" + path.Base(s.Path)
}

type skillObject struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// StrictJSON marks SkillEntry for strictjson: its UnmarshalJSON checks the
// object form's keys itself.
func (*SkillEntry) StrictJSON() {}

// UnmarshalJSON accepts the union: a string (legacy) or a {path, name}
// object. The object goes through strictjson.Decode, so an unknown key, a
// case variant, and a duplicate key are all refused.
func (s *SkillEntry) UnmarshalJSON(data []byte) error {
	var first byte
	for _, b := range data {
		if b != ' ' && b != '\t' && b != '\n' && b != '\r' {
			first = b
			break
		}
	}
	switch first {
	case '"':
		var p string
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		*s = SkillEntry{Path: p}
		return nil
	case '{':
		var o skillObject
		if err := strictjson.Decode(data, &o, strictjson.Options{}); err != nil {
			return fmt.Errorf("skill entry: %w", err)
		}
		if o.Path == "" {
			return errors.New("skill entry: path is required")
		}
		*s = SkillEntry{Path: o.Path, Name: o.Name}
		return nil
	default:
		return errors.New("skill entry: must be a string or a {path, name} object")
	}
}

// MarshalJSON emits the narrowest form that round-trips: a plain string for
// legacy entries, an object when a name override is present. It never
// HTML-escapes, so a path with &, <, or > is written as it is, like every
// other string in pack.json.
func (s SkillEntry) MarshalJSON() ([]byte, error) {
	var v any = s.Path
	if s.Name != "" {
		v = skillObject{Path: s.Path, Name: s.Name}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
