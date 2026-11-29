package guidance

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tensorgroup/openescapement/internal/strictjson"
)

var update = flag.Bool("update", false, "rewrite internal/guidance/models/models.json in canonical form")

const goodModel = `{"id":"x","name":"X","tier":"mid","roles":["coding"],"status":"current","docs":[],"verified":"2026-08-02"}`

func registryJSON(vendors ...string) string {
	return `{"vendors":[` + strings.Join(vendors, ",") + `]}`
}

func vendorJSON(key string, models ...string) string {
	return `{"key":"` + key + `","name":"N","models":[` + strings.Join(models, ",") + `]}`
}

func TestEmbeddedRegistryParses(t *testing.T) {
	data, err := embeddedModels.ReadFile("models/models.json")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := ParseRegistry(data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(reg.Vendors) != len(VendorOrder) {
		t.Fatalf("vendors = %d, want %d", len(reg.Vendors), len(VendorOrder))
	}
	for i, key := range VendorOrder {
		if reg.Vendors[i].Key != key {
			t.Fatalf("order[%d] = %q, want %q", i, reg.Vendors[i].Key, key)
		}
		if len(reg.Vendors[i].Models) == 0 {
			t.Errorf("vendor %s has no models", key)
		}
	}
}

// TestEmbeddedModelsCanonical keeps the embedded registry in esc's canonical
// form: the file equals the canonical encoding of its own decode.
func TestEmbeddedModelsCanonical(t *testing.T) {
	path := filepath.Join("models", "models.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var reg Registry
	if err := strictjson.Decode(raw, &reg, strictjson.Options{}); err != nil {
		t.Fatal(err)
	}
	want, err := strictjson.Encode(&reg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(raw, want) {
		return
	}
	if *update {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("%s is not canonical (run go test ./internal/guidance -run TestEmbeddedModelsCanonical -update)", path)
}

func TestParseRegistryReordersAndRejects(t *testing.T) {
	valid := registryJSON(vendorJSON("google"), vendorJSON("anthropic"))
	reg, err := ParseRegistry([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if reg.Vendors[0].Key != "anthropic" || reg.Vendors[1].Key != "google" {
		t.Fatalf("not reordered: %v", reg.Vendors)
	}
	if reg.Vendors[0].Name != "Anthropic" {
		t.Fatalf("name not normalized: %q", reg.Vendors[0].Name)
	}
	model := func(patch func(string) string) string {
		return registryJSON(vendorJSON("anthropic", patch(goodModel)))
	}
	cases := map[string]string{
		"unknown vendor":                    registryJSON(vendorJSON("acme")),
		"unknown field":                     `{"vendors":[{"key":"anthropic","name":"A","bogus":1,"models":[]}]}`,
		"bad tier":                          model(func(m string) string { return strings.Replace(m, `"mid"`, `"huge"`, 1) }),
		"bad role":                          model(func(m string) string { return strings.Replace(m, `"coding"`, `"wizard"`, 1) }),
		"bad status":                        model(func(m string) string { return strings.Replace(m, `"current"`, `"retired"`, 1) }),
		"bad date":                          model(func(m string) string { return strings.Replace(m, `2026-08-02`, `yesterday`, 1) }),
		"duplicate model id one vendor":     registryJSON(vendorJSON("anthropic", goodModel, goodModel)),
		"duplicate model id across vendors": registryJSON(vendorJSON("anthropic", goodModel), vendorJSON("openai", goodModel)),
		"duplicate vendor":                  registryJSON(vendorJSON("anthropic"), vendorJSON("anthropic")),
		"empty roles list":                  model(func(m string) string { return strings.Replace(m, `["coding"]`, `[]`, 1) }),
		"not json":                          "vendors: []\n",
		"trailing data":                     registryJSON() + ` {}`,
	}
	for name, src := range cases {
		if _, err := ParseRegistry([]byte(src)); err == nil {
			t.Errorf("%s: expected error", name)
		} else if !strings.HasPrefix(err.Error(), "guidance: ") {
			t.Errorf("%s: error %q should start with %q", name, err, "guidance: ")
		}
	}
}

func TestParseRegistryRefusesCaseVariant(t *testing.T) {
	for name, src := range map[string]string{
		"top level": `{"Vendors":[]}`,
		"model":     registryJSON(vendorJSON("anthropic", strings.Replace(goodModel, `"id"`, `"ID"`, 1))),
		"vendor":    `{"vendors":[{"Key":"anthropic","name":"A","models":[]}]}`,
	} {
		if _, err := ParseRegistry([]byte(src)); err == nil {
			t.Errorf("%s: case variant must be refused", name)
		}
	}
}

func TestParseRegistryRefusesDuplicateKey(t *testing.T) {
	for name, src := range map[string]string{
		"top level": `{"vendors":[],"vendors":[]}`,
		"model":     registryJSON(vendorJSON("anthropic", strings.Replace(goodModel, `"name":"X"`, `"name":"X","name":"Y"`, 1))),
	} {
		if _, err := ParseRegistry([]byte(src)); err == nil {
			t.Errorf("%s: duplicate key must be refused", name)
		}
	}
}

func TestParseRegistryValidatesStarter(t *testing.T) {
	withStarter := func(s string) string {
		return registryJSON(vendorJSON("anthropic", strings.Replace(goodModel, `"verified"`, `"starter":"`+s+`","verified"`, 1)))
	}
	if _, err := ParseRegistry([]byte(withStarter("examples/anthropic/does-not-exist.md"))); err == nil {
		t.Fatal("starter naming a missing embedded file must be rejected")
	}
	if _, err := ParseRegistry([]byte(registryJSON(vendorJSON("anthropic", goodModel)))); err != nil {
		t.Fatalf("unset starter must be fine: %v", err)
	}
}

func TestStarterIsOmittedWhenEmpty(t *testing.T) {
	out, err := strictjson.Encode(&Registry{Vendors: []Vendor{{Key: "k", Models: []Model{{ID: "x"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("starter")) {
		t.Fatalf("empty starter must be omitted: %s", out)
	}
}
