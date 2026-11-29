package cli

import (
	"github.com/tensorgroup/openescapement/internal/pack"
)

// appendSkillEntries appends object-form entries to the skills list of the
// pack.json at path. The manifest is decoded strictly, edited as a struct,
// and written back in esc's canonical form through an atomic write, so
// notes, catalog owners, and every other field survive. A manifest that does
// not decode strictly is refused and the file is left as it was.
func appendSkillEntries(path string, entries []pack.SkillEntry) error {
	return pack.UpdateManifestFile(path, func(m *pack.Manifest) error {
		if len(entries) == 0 {
			return nil
		}
		m.Skills = append(m.Skills, entries...)
		return nil
	})
}
