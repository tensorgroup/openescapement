package render

import (
	"testing"

	"github.com/tensorgroup/openescapement/internal/pack"
)

// The catalog owner field marks which tool wrote an entry. It never reaches
// rendered output.
func TestOwnerNotRendered(t *testing.T) {
	mk := func(owner string) *pack.Pack {
		return &pack.Pack{Manifest: pack.Manifest{Name: "p", Catalog: []pack.CatalogEntry{
			{Name: "Tool", Category: "c", Status: "preferred", Notes: "n", Owner: owner},
			{Name: "Other", Category: "c", Status: "banned", Owner: owner},
		}}}
	}
	for _, target := range []string{"claude", "agents", "gemini"} {
		with := Compose([]*pack.Pack{mk("balancewheel")}, target)
		without := Compose([]*pack.Pack{mk("")}, target)
		if with != without {
			t.Errorf("%s: owner changed the rendered output:\n%s\nvs\n%s", target, with, without)
		}
	}
}
