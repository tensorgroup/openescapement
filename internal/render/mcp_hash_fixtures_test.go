package render

type mcpHashFixture struct {
	name  string
	doc   string
	owned []string
}

// mcpHashFixtures are the .mcp.json shapes whose owned hash must never change.
// A changed owned hash marks every synced repo as drifted.
func mcpHashFixtures(governedService []byte) []mcpHashFixture {
	return []mcpHashFixture{
		{"governed-service", string(governedService), []string{"acme-paved-path"}},
		{"empty", "", []string{"x"}},
		{"owned-missing", `{"mcpServers":{"theirs":{"command":"b"}}}`, []string{"ours"}},
		{"numbers", `{"mcpServers":{"ours":{"command":"x","env":{"PORT":8080},"timeout":1.5,"big":1e21,"neg":-0,"exp":2E3,"frac":0.10,"n":9007199254740993,"tiny":1e-7}}}`, []string{"ours"}},
		{"strings", `{"mcpServers":{"ours":{"command":"a<b>& é","args":["--x","y z"],"on":true,"off":null}}}`, []string{"ours"}},
		{"two-owned-and-unowned", `{"mcpServers":{"b":{"command":"2"},"a":{"command":"1","args":[1,2,3]},"team":{"command":"t","n":7}}}`, []string{"a", "b"}},
	}
}
