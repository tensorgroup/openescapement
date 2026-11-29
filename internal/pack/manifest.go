package pack

import (
	"fmt"
	"os"

	"github.com/tensorgroup/openescapement/internal/esc"
	"github.com/tensorgroup/openescapement/internal/strictjson"
)

// ManifestFile is the pack manifest's file name at the pack root.
const ManifestFile = "pack.json"

// OldManifestFile is the retired YAML manifest. Load stops on it; the portal
// lists a clone that still holds it, with a Problem.
const OldManifestFile = "pack.yaml"

// Schema is the manifest schema version this build reads and writes.
const Schema = 2

// DecodeManifest strictly decodes pack.json bytes: unknown keys, case
// variants, duplicate keys, and trailing data are refused. Errors wrap
// esc.ErrManifest. It checks no directory contents.
func DecodeManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := strictjson.Decode(data, &m, strictjson.Options{}); err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %w", esc.ErrManifest, ManifestFile, err)
	}
	return &m, nil
}

// EncodeManifest renders m in esc's canonical JSON form.
func EncodeManifest(m *Manifest) ([]byte, error) {
	return strictjson.Encode(m)
}

// UpdateManifestFile reads the manifest at path, applies edit, and writes it
// back atomically in canonical form. A manifest that does not decode, or an
// edit that fails, leaves the file unchanged. The caller owns containment of
// path's parent directories. The pack root needs no symlink check here: the
// file name is the only part a pack repo controls, and WriteFileAtomic
// refuses a symlinked pack.json.
func UpdateManifestFile(path string, edit func(*Manifest) error) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	m, err := DecodeManifest(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := edit(m); err != nil {
		return err
	}
	out, err := EncodeManifest(m)
	if err != nil {
		return err
	}
	return esc.WriteFileAtomic(path, out, 0o644)
}
