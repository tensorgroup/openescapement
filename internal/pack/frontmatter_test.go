package pack

import (
	"reflect"
	"strings"
	"testing"
)

// ruleMetaCase is one row of the reader table. FuzzReadRuleMeta seeds from
// the same rows: an accepted row must keep succeeding, a refused row must
// keep failing.
type ruleMetaCase struct {
	name    string
	in      string
	ok      bool
	targets []string
	paths   []string
	body    string // checked only when set
	errHas  string // checked only for refused rows
}

const (
	hintTargets = "targets: [a, b]"
	hintPaths   = "paths:"
)

func fm(lines string) string { return "---\n" + lines + "---\nbody\n" }

var ruleMetaCases = []ruleMetaCase{
	// Accepted.
	{name: "one target", in: fm("targets: [claude]\n"), ok: true, targets: []string{"claude"}, body: "body\n"},
	{name: "two targets", in: fm("targets: [claude, agents]\n"), ok: true, targets: []string{"claude", "agents"}},
	{name: "no spaces", in: fm("targets: [a,b]\n"), ok: true, targets: []string{"a", "b"}},
	{name: "other keys around", in: fm("title: x\ntargets: [claude]\ndescription: y\n"), ok: true, targets: []string{"claude"}},
	{name: "comment line", in: fm("# a comment about targets: [x]\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "paths block indent 0", in: fm("targets: [rules]\npaths:\n- src/api/**\n- \"cmd/*.go\"\n"), ok: true, targets: []string{"rules"}, paths: []string{"src/api/**", "cmd/*.go"}},
	{name: "paths block indent 2", in: fm("paths:\n  - \"src/api/**\"\n  - docs/**\ntargets: [rules]\n"), ok: true, targets: []string{"rules"}, paths: []string{"src/api/**", "docs/**"}},
	{name: "paths block comment between items", in: fm("targets: [rules]\npaths:\n  - a/**\n  # note\n  - b/**\n"), ok: true, targets: []string{"rules"}, paths: []string{"a/**", "b/**"}},
	{name: "paths block blank between items", in: fm("targets: [rules]\npaths:\n  - a/**\n\n  - b/**\n"), ok: true, targets: []string{"rules"}, paths: []string{"a/**", "b/**"}},
	{name: "paths flow list", in: fm("targets: [rules]\npaths: [\"src/**\", 'a''b', src/api/**]\n"), ok: true, targets: []string{"rules"}, paths: []string{"src/**", "a'b", "src/api/**"}},
	{name: "quoted value is not a key", in: fm("description: \"Rules for paths: x\"\n"), ok: true},
	{name: "no frontmatter", in: "just a body\n", ok: true, body: "just a body\n"},
	{name: "empty frontmatter", in: "---\n---\nbody", ok: true, body: "body"},
	{name: "bom", in: "\xEF\xBB\xBF---\ntargets: [claude]\n---\nb", ok: true, targets: []string{"claude"}, body: "b"},
	{name: "not a fence", in: "---x\nb", ok: true, body: "---x\nb"},
	{name: "all crlf", in: "---\r\ntargets: [claude]\r\npaths:\r\n  - a/**\r\n---\r\nb\r\n", ok: true, targets: []string{"claude"}, paths: []string{"a/**"}, body: "b\n"},
	{name: "fence at eof", in: "---\ntargets: [claude]\n---", ok: true, targets: []string{"claude"}, body: ""},
	{name: "one-line flow mapping", in: fm("metadata: {a: 1, b: [x, y]}\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "brackets in a plain scalar", in: fm("description: see arr[0] and {x\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "brackets in a quoted scalar", in: fm("title: \"a [b {c\"\nnote: 'x ['\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "bracket after a comment", in: fm("title: x # see [\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "paths item extra spaces", in: fm("paths:\n  -  src/**\n  -   \"cmd/*.go\"\n"), ok: true, paths: []string{"src/**", "cmd/*.go"}},
	{name: "anchor on the first key", in: fm("&a title: x\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "anchor with a dash in its name", in: fm("&a-b x: 1\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "paths not a number", in: fm("paths:\n- 0Xg\n- 0X\n"), ok: true, paths: []string{"0Xg", "0X"}},
	{name: "escaped quotes in path", in: fm("paths:\n  - \"a\\\"q\"\n  - \"b\\\\s\"\n"), ok: true, paths: []string{`a"q`, `b\s`}},

	// Refused: targets forms.
	{name: "empty targets", in: fm("targets: []\n"), errHas: hintTargets},
	{name: "block targets", in: fm("targets:\n  - claude\n"), errHas: hintTargets},
	{name: "scalar targets", in: fm("targets: claude\n"), errHas: hintTargets},
	{name: "double-quoted key", in: fm("\"targets\": [claude]\n"), errHas: hintTargets},
	{name: "single-quoted key", in: fm("'targets': [claude]\n"), errHas: hintTargets},
	{name: "indented", in: fm("  targets: [claude]\n"), errHas: hintTargets},
	{name: "tab indented", in: fm("\ttargets: [claude]\n"), errHas: hintTargets},
	{name: "space before colon", in: fm("targets : [claude]\n"), errHas: hintTargets},
	{name: "flow mapping", in: fm("meta: {targets: [claude]}\n"), errHas: hintTargets},
	{name: "flow mapping second key", in: fm("meta: {a: 1, targets: [claude]}\n"), errHas: hintTargets},
	{name: "flow mapping anchor", in: fm("{&k targets: [x]}\n"), errHas: hintTargets},
	{name: "anchor on value", in: fm("targets: &x [claude]\n"), errHas: hintTargets},
	{name: "alias value", in: fm("targets: *x\n"), errHas: hintTargets},
	{name: "tag then anchor", in: fm("!!str &k targets: [x]\n"), errHas: hintTargets},
	{name: "anchor then tag", in: fm("&k !!str targets: [x]\n"), errHas: hintTargets},
	{name: "two anchors", in: fm("&a &b targets: [x]\n"), errHas: hintTargets},
	{name: "verbatim tag", in: fm("!<tag:yaml.org,2002:str> targets: [x]\n"), errHas: hintTargets},
	{name: "sequence item", in: fm("- targets: [claude]\n"), errHas: hintTargets},
	{name: "explicit key", in: fm("? targets\n: [claude]\n")},
	{name: "alias key", in: fm("x: &k targets\n*k : [claude]\n")},
	{name: "escaped key", in: fm("\"t\\x61rgets\": [claude]\n")},
	{name: "merge key", in: fm("d: &d\n  x: 1\n<<: *d\n")},
	{name: "second targets", in: fm("targets: [claude]\ntargets: [agents]\n"), errHas: "targets"},
	{name: "capital target", in: fm("targets: [Claude]\n"), errHas: hintTargets},
	{name: "space in target", in: fm("targets: [a b]\n"), errHas: hintTargets},
	{name: "trailing comment", in: fm("targets: [claude] # c\n"), errHas: hintTargets},
	{name: "case variant key", in: fm("Targets: [claude]\n"), errHas: hintTargets},
	{name: "quoted target name", in: fm("targets: [\"claude\"]\n"), errHas: hintTargets},
	{name: "bare token in value", in: fm("description: about targets here\n")},
	{name: "multi-line flow continuation", in: fm("{a: \"foo\n\", targets: [c], z: \"\n\"}\n")},

	// Refused: paths twins.
	{name: "paths double-quoted key", in: fm("\"paths\": [x]\n"), errHas: hintPaths},
	{name: "paths single-quoted key", in: fm("'paths': [x]\n"), errHas: hintPaths},
	{name: "paths indented", in: fm("  paths: [x]\n"), errHas: hintPaths},
	{name: "paths tab indented", in: fm("\tpaths: [x]\n"), errHas: hintPaths},
	{name: "paths space before colon", in: fm("paths : [x]\n"), errHas: hintPaths},
	{name: "paths flow mapping", in: fm("meta: {paths: [x]}\n"), errHas: hintPaths},
	{name: "paths flow mapping second key", in: fm("meta: {a: 1, paths: [x]}\n"), errHas: hintPaths},
	{name: "paths flow mapping anchor", in: fm("{&k paths: [x]}\n"), errHas: hintPaths},
	{name: "paths anchor on value", in: fm("paths: &x [a]\n"), errHas: hintPaths},
	{name: "paths alias value", in: fm("paths: *x\n"), errHas: hintPaths},
	{name: "paths tag then anchor", in: fm("!!str &k paths: [x]\n"), errHas: hintPaths},
	{name: "paths anchor then tag", in: fm("&k !!str paths: [x]\n"), errHas: hintPaths},
	{name: "paths two anchors", in: fm("&a &b paths: [x]\n"), errHas: hintPaths},
	{name: "paths sequence item", in: fm("- paths: [x]\n"), errHas: hintPaths},
	{name: "paths explicit key", in: fm("? paths\n: [x]\n")},
	{name: "paths escaped key", in: fm("\"p\\x61ths\": [x]\n")},
	{name: "second paths", in: fm("paths: [a]\npaths: [b]\n"), errHas: "paths"},
	{name: "paths trailing comment", in: fm("paths: [a] # c\n"), errHas: hintPaths},
	{name: "paths case variant key", in: fm("PATHS: [a]\n"), errHas: hintPaths},

	// Refused: paths values.
	{name: "paths no items", in: fm("paths:\n"), errHas: hintPaths},
	{name: "paths no items then key", in: fm("paths:\ntitle: x\n"), errHas: hintPaths},
	{name: "paths tilde", in: fm("paths: ~\n"), errHas: hintPaths},
	{name: "paths null", in: fm("paths: null\n"), errHas: hintPaths},
	{name: "paths empty flow", in: fm("paths: []\n"), errHas: hintPaths},
	{name: "paths scalar", in: fm("paths: foo\n"), errHas: hintPaths},
	{name: "paths mapping", in: fm("paths:\n  a: b\n"), errHas: hintPaths},
	{name: "paths int", in: fm("paths:\n  - 123\n"), errHas: hintPaths},
	{name: "paths float", in: fm("paths:\n  - 1.5\n"), errHas: hintPaths},
	{name: "paths upper hex", in: fm("paths:\n- 0XA\n"), errHas: hintPaths},
	{name: "paths upper octal", in: fm("paths:\n- 0O7\n"), errHas: hintPaths},
	{name: "paths upper binary", in: fm("paths: [-0B1]\n"), errHas: hintPaths},
	{name: "paths signed upper hex", in: fm("paths:\n- +0XA\n"), errHas: hintPaths},
	{name: "paths bool", in: fm("paths:\n  - true\n"), errHas: hintPaths},
	{name: "paths yes", in: fm("paths:\n  - Yes\n"), errHas: hintPaths},
	{name: "paths null entry", in: fm("paths:\n  - null\n"), errHas: hintPaths},
	{name: "paths empty quoted", in: fm("paths:\n  - \"\"\n"), errHas: hintPaths},
	{name: "paths escaped newline", in: fm("paths:\n  - \"a\\nb\"\n"), errHas: hintPaths},
	{name: "paths alias entry", in: fm("paths:\n  - *.ts\n"), errHas: hintPaths},
	{name: "paths brace plain", in: fm("paths:\n  - {a,b}/**\n"), errHas: hintPaths},
	{name: "paths control byte", in: fm("paths:\n  - \"a\x01b\"\n")},
	{name: "paths invalid utf8", in: fm("paths:\n  - \"a\xffb\"\n")},
	{name: "paths tab in entry", in: fm("paths:\n  - \"a\tb\"\n"), errHas: hintPaths},
	{name: "paths non-item at item indent", in: fm("paths:\n  - a\n  b: c\n"), errHas: hintPaths},
	{name: "paths deeper line", in: fm("paths:\n  - a\n    b\n"), errHas: hintPaths},
	{name: "paths indent 0 then key", in: fm("paths:\n- a\ntargets: [rules]\n"), errHas: hintPaths},
	{name: "paths bad escape", in: fm("paths:\n  - \"a\\tb\"\n"), errHas: hintPaths},
	{name: "paths unterminated quote", in: fm("paths:\n  - \"a\n"), errHas: hintPaths},
	{name: "paths plain comment", in: fm("paths:\n  - a/** # c\n"), errHas: hintPaths},
	{name: "paths plain mapping", in: fm("paths:\n  - a: b\n"), errHas: hintPaths},
	{name: "paths flow trailing comma", in: fm("paths: [a, ]\n"), errHas: hintPaths},
	{name: "paths flow nested", in: fm("paths: [[a]]\n"), errHas: hintPaths},
	{name: "paths dash alone", in: fm("paths:\n  -\n"), errHas: hintPaths},
	{name: "paths dash and spaces only", in: fm("paths:\n  -   \n"), errHas: hintPaths},
	{name: "paths tab after dash space", in: fm("paths:\n  - \tsrc/**\n"), errHas: hintPaths},
	{name: "paths tab after dash", in: fm("paths:\n  -\tsrc/**\n"), errHas: hintPaths},
	{name: "paths spaces then tab", in: fm("paths:\n  -  \t\"a\"\n"), errHas: hintPaths},
	{name: "paths aliased list", in: fm("defaults: &d\n  - \"src/api/**\"\ntargets: [rules]\npaths: *d\n"), errHas: hintPaths},
	{name: "merged paths", in: fm("targets: [rules]\ndefaults: &d\n  paths: [\"src/api/**\"]\n<<: *d\n")},

	// Refused: review round 1 bypasses. yaml.v3 reads a key from each.
	{name: "flow explicit double-quoted key", in: fm("{? \"targets\"\n  : [c]}\n")},
	{name: "flow explicit single-quoted key", in: fm("{? 'targets'\n  : [c]}\n")},
	{name: "flow explicit escaped key", in: fm("{? \"t\\x61rgets\"\n  : [c]}\n")},
	{name: "flow explicit indicator alone", in: fm("{?\n  \"targets\"\n  : [c]}\n")},
	{name: "flow explicit after a pair", in: fm("{a: 1, ? \"targets\"\n  : [c]}\n")},
	{name: "flow explicit paths key", in: fm("{? \"paths\"\n  : [\"src/**\"]}\n")},
	{name: "binary targets key", in: fm("!!binary dGFyZ2V0cw==: [c]\n")},
	{name: "binary paths key", in: fm("!!binary cGF0aHM=: [\"src/**\"]\n")},
	{name: "verbatim binary key", in: fm("!<tag:yaml.org,2002:binary> dGFyZ2V0cw==: [c]\n")},
	{name: "binary key in flow mapping", in: fm("{!!binary dGFyZ2V0cw==: [c]}\n")},
	{name: "anchor then binary key", in: fm("&a !!binary dGFyZ2V0cw==: [c]\n")},
	{name: "value indicator line", in: fm("? x\n: [c]\n")},
	{name: "value indicator line alone", in: fm("a: 1\n:\n")},
	{name: "flow key with no value", in: fm("{\"targets\"}\n")},
	{name: "plain flow key with no value", in: fm("{targets}\n")},
	{name: "flow paths key with no value", in: fm("{a: 1, 'paths'}\n")},
	{name: "multi-line flow key with no value", in: fm("{\n\"targets\"\n}\n")},
	{name: "flow sequence pair key", in: fm("[\"paths\" , x]\n")},
	{name: "escaped flow key with no value", in: fm("{\"t\\x61rgets\"}\n")},
	// Refused: final review. A `?` in a flow collection is the key indicator
	// whatever follows it.
	{name: "flow explicit key no space escaped", in: fm("{?\"t\\x61rgets\": [claude]}\n")},
	{name: "flow explicit key no space double", in: fm("{?\"targets\": [claude]}\n")},
	{name: "flow explicit key no space single", in: fm("{?'targets': [claude]}\n")},
	{name: "flow explicit key no space plain", in: fm("{?targets: [claude]}\n")},
	{name: "flow explicit key no space bracket", in: fm("{?[a]: [claude]}\n")},
	{name: "flow explicit key no space brace", in: fm("{?{a: 1}: [claude]}\n")},
	{name: "flow explicit key after pair no space", in: fm("{a: 1,?\"t\\x61rgets\": [claude]}\n")},
	{name: "flow explicit key in sequence no space", in: fm("x: [?\"t\\x61rgets\": [claude]]\n")},
	{name: "flow explicit key after anchor no space", in: fm("{&a ?\"t\\x61rgets\": [claude]}\n")},
	// Refused: a flow collection that continues onto a later line. yaml.v3
	// reads the inner key as nested, so a column-0 targets or paths line
	// there must not be read as top-level.
	{name: "multi-line flow mapping hides targets", in: fm("metadata: {\ntargets: [claude]\n}\n"), errHas: "one line"},
	{name: "multi-line flow mapping hides paths", in: fm("metadata: {\npaths: [\"src/**\"]\n}\n"), errHas: "one line"},
	{name: "multi-line flow sequence hides targets", in: fm("x: [\ntargets: [claude]\n]\n"), errHas: "one line"},
	{name: "multi-line flow after anchor", in: fm("x: &a {\ntargets: [claude]\n}\n"), errHas: "one line"},
	{name: "multi-line flow in a sequence item", in: fm("- {a: 1,\n  b: 2}\n"), errHas: "one line"},
	{name: "multi-line nested flow", in: fm("x: {a: [1,\n  2]}\n"), errHas: "one line"},
	{name: "multi-line flow open quote", in: fm("x: {a: \"b\n  c\"}\n"), errHas: "one line"},
	{name: "multi-line flow at line start", in: fm("{\n}\n"), errHas: "one line"},
	{name: "block scalar line opens a flow", in: fm("description: |\n  [see below\ntargets: [claude]\n"), errHas: "one line"},
	{name: "block scalar line with closed brackets", in: fm("description: |\n  [x] and {y}\ntargets: [claude]\n"), ok: true, targets: []string{"claude"}},
	{name: "multi-line flow behind a plain colon", in: fm("x: {a:\"[\" }\ntargets: [claude]\n"), errHas: "one line"},
	// Refused: an indented first line. yaml.v3 reads a top-level mapping at
	// that indent and drops a later column-0 line without an error.
	{name: "indented first key", in: fm(" 0:\ntargets: [a]\n"), errHas: "column 0"},
	{name: "indented first mapping", in: fm("  x: 1\n  y: 2\ntargets: [a]\n"), errHas: "column 0"},
	{name: "indented first after comment", in: fm("# c\n\n  x: 1\npaths: [\"a\"]\n"), errHas: "column 0"},
	{name: "tab-indented first key", in: fm("\tx: 1\ntargets: [a]\n"), errHas: "column 0"},
	// Refused: a root node that yaml.v3 reads alone. After a root flow
	// collection, or a first line of bare node properties, it drops the
	// later lines with no error.
	{name: "root flow mapping", in: fm("{a: 1}\ntargets: [claude]\n"), errHas: "first line"},
	{name: "root flow mapping plain colon", in: fm("{a:\"x\" }\ntargets: [claude]\n"), errHas: "first line"},
	{name: "root flow sequence", in: fm("[a]\ntargets: [claude]\n"), errHas: "first line"},
	{name: "root flow after anchor", in: fm("&a {a: 1}\ntargets: [claude]\n"), errHas: "first line"},
	{name: "properties alone on the first line", in: fm("&a &b\npaths: [x]\n"), errHas: "first line"},
	{name: "tag alone on the first line", in: fm("!!map\ntargets: [claude]\n")},
	{name: "anchor then closing bracket", in: fm("&a]\ntargets: [claude]\n"), errHas: "first line"},
	{name: "anchor then closing brace", in: fm("&a}\ntargets: [claude]\n"), errHas: "first line"},
	{name: "anchor then comma", in: fm("&0, x: 1\ntargets: [claude]\n"), errHas: "first line"},
	{name: "anchor alone then comment", in: fm("&a # c\ntargets: [claude]\n"), errHas: "first line"},
	{name: "fence with trailing space", in: "--- \ntargets: [c]\n---\nb\n"},
	{name: "fence with trailing tab", in: "---\t\ntargets: [c]\n---\nb\n"},
	{name: "blank line before fence", in: "\n---\ntargets: [c]\n---\nb\n"},
	{name: "double bom", in: "\xEF\xBB\xBF\xEF\xBB\xBF---\ntargets: [c]\n---\nb\n"},
	{name: "fence then comment", in: "--- # c\ntargets: [c]\n---\nb\n"},
	{name: "fence then tab and key", in: "---\ttargets: [c]\n---\nb\n"},
	{name: "fence then space and key", in: "--- targets: [c]\n---\nb\n"},
	{name: "bom fence then comment", in: "\xEF\xBB\xBF--- # c\ntargets: [c]\n---\nb\n"},
	{name: "indented fence", in: "  ---\ntargets: [c]\n---\nb\n"},

	// Refused: splitter and characters.
	{name: "unterminated", in: "---\ntargets: [claude]"},
	{name: "dashes alone", in: "---"},
	{name: "crlf open lf close", in: "---\r\nt: 1\n---\nb"},
	{name: "inner document marker", in: "---\na: 1\n---\r\ntargets: [x]\n---\n"},
	{name: "nel", in: fm("title: a\u0085targets: [x]\n")},
	{name: "line separator", in: fm("title: a\u2028b\n")},
	{name: "paragraph separator", in: fm("title: a\u2029b\n")},
	{name: "nul", in: fm("title: a\x00b\n")},
	{name: "lone cr", in: fm("title: a\rtargets: [claude]\n")},

	// Task 0 step 3: a quoted value left open at the end of its line. yaml.v3
	// reads the next lines into the scalar, so a targets line there is text.
	{name: "open double-quoted value", in: "---\nnote: \"a\ntargets: [claude]\n---\nb\n", errHas: "unterminated quoted value"},
	{name: "open single-quoted value", in: "---\nnote: 'a\ntargets: [claude]\n---\nb\n", errHas: "unterminated quoted value"},
	{name: "open quoted value after an anchor", in: "---\nnote: &a \"hello\ntargets: [claude]\n---\nb\n", errHas: "unterminated quoted value"},
	{name: "open quoted value after a tag", in: "---\nnote: !!str 'x\ntargets: [claude]\n---\nb\n", errHas: "unterminated quoted value"},
	{name: "text after a closed quoted value", in: "---\nnote: \"a\" \"b\ntargets: [claude]\n---\nb\n", errHas: "after a closed quoted value"},
	{name: "text right after an empty quoted value", in: "---\nnote: \"\"a\ntargets: [claude]\n---\nb\n", errHas: "after a closed quoted value"},
	{name: "single-quoted text after a closed value", in: "---\nnote: 'a' x\ntargets: [claude]\n---\nb\n", errHas: "after a closed quoted value"},
	{name: "comment after a closed quoted value", in: "---\nnote: \"a\" # it's \"fine\ntargets: [claude]\n---\nb\n", ok: true, targets: []string{"claude"}, body: "b\n"},
	{name: "open quote after a flow key hides paths", in: "---\nfoo: 1\n[a]: 'hello\npaths:\n  - \"src/**\"\n# '\n---\nbody\n", errHas: "unterminated quoted value"},
	{name: "open quote after a flow map key hides targets", in: "---\nfoo: 1\n{a: 1}: \"hello\ntargets: [claude]\n# \"\n---\nbody\n", errHas: "unterminated quoted value"},
	{name: "text after a closed quote after a flow key", in: fm("foo: 1\n[a]: \"b\" garbage\n"), errHas: "after a closed quoted value"},
	{name: "root literal block scalar", in: fm("|\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line, not a flow collection, node properties alone, a block scalar, a scalar with no key, or a sequence"},
	{name: "root folded block scalar", in: fm(">\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root block scalar with chomping", in: fm("|-\npaths:\n  - \"src/**\"\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root block scalar with indent", in: fm(">2\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root block scalar with a comment", in: fm("| # c\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root block scalar after an anchor", in: fm("&a |\npaths:\n  - \"src/**\"\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root double-quoted scalar", in: fm("\"x\"\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root single-quoted scalar", in: fm("'x'\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root plain scalar with a comment", in: fm("0 #\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root sequence", in: fm("- x\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "root block scalar after a comment line", in: fm("# note\n|\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	// yaml.v3 refuses a sequence entry after node properties on the first
	// line ("block sequence entries are not allowed in this context"), so
	// esc refuses the line too and never reads a later key.
	{name: "root sequence after an anchor", in: fm("&a - x: 1\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line, not a flow collection, node properties alone, a block scalar, a scalar with no key, or a sequence"},
	{name: "root sequence after an anchor and a tab", in: fm("&a\t- x: 1\ntargets: [a]\n"), errHas: "the first line must be a `key: value` line"},
	{name: "first key starts with a dash", in: fm("-foo: 1\ntargets: [a]\n"), ok: true, targets: []string{"a"}},
	{name: "quote inside a plain scalar opens nothing", in: "---\nnote: it's fine\ntargets: [claude]\n---\nb\n", ok: true, targets: []string{"claude"}, body: "b\n"},
}

func TestReadRuleMeta(t *testing.T) {
	for _, tc := range ruleMetaCases {
		t.Run(tc.name, func(t *testing.T) {
			meta, body, err := ReadRuleMeta([]byte(tc.in))
			if !tc.ok {
				if err == nil {
					t.Fatalf("ReadRuleMeta(%q) accepted: %+v", tc.in, meta)
				}
				if tc.errHas != "" && !strings.Contains(err.Error(), tc.errHas) {
					t.Errorf("error %q does not show %q", err, tc.errHas)
				}
				return
			}
			if err != nil {
				t.Fatalf("ReadRuleMeta(%q): %v", tc.in, err)
			}
			if !reflect.DeepEqual(meta.Targets, tc.targets) || meta.HasTargets != (tc.targets != nil) {
				t.Errorf("targets = %#v (has %v), want %#v", meta.Targets, meta.HasTargets, tc.targets)
			}
			if !reflect.DeepEqual(meta.Paths, tc.paths) || meta.HasPaths != (tc.paths != nil) {
				t.Errorf("paths = %#v (has %v), want %#v", meta.Paths, meta.HasPaths, tc.paths)
			}
			if tc.body != "" || tc.name == "fence at eof" {
				if body != tc.body {
					t.Errorf("body = %q, want %q", body, tc.body)
				}
			}
		})
	}
}

func TestSplitFrontmatter(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		state FenceState
		body  int
	}{
		{"none", "# x\n", FenceNone, 0},
		{"lf", "---\na\n---\nb", FenceClosed, len("---\na\n---\n")},
		{"crlf", "---\r\na\r\n---\r\nb", FenceClosed, len("---\r\na\r\n---\r\n")},
		{"eof", "---\na\n---", FenceClosed, len("---\na\n---")},
		{"empty", "---\n---\nbody", FenceClosed, len("---\n---\n")},
		{"bom", "\xEF\xBB\xBF---\na\n---\nb", FenceClosed, len("\xEF\xBB\xBF---\na\n---\n")},
		{"second fence", "---\na\n---x\n---\n", FenceClosed, len("---\na\n---x\n---\n")},
		{"unterminated", "---\na\n", FenceUnterminated, 0},
		{"dashes alone", "---", FenceUnterminated, 0},
		{"mixed", "---\r\na\n---\nb", FenceUnterminated, 0},
		{"not fence", "---x\n", FenceNone, 0},
		{"trailing space", "--- \na\n---\n", FenceMalformed, 0},
		{"blank line first", "\n\n---\na\n---\n", FenceMalformed, 0},
		{"double bom", "\xEF\xBB\xBF\xEF\xBB\xBF---\na\n---\n", FenceMalformed, 0},
		{"lone cr after fence", "---\ra\n", FenceMalformed, 0},
		{"blank lines then text", "\n\n# x\n", FenceNone, 0},
		{"fence then comment", "--- # c\na\n---\n", FenceMalformed, 0},
		{"fence then tab text", "---\tt: [c]\n---\n", FenceMalformed, 0},
		{"dashes then text", "---x\n", FenceNone, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := SplitFrontmatter([]byte(tc.in))
			if f.State != tc.state {
				t.Fatalf("state = %v, want %v", f.State, tc.state)
			}
			if f.State == FenceClosed && f.BodyStart != tc.body {
				t.Errorf("BodyStart = %d, want %d", f.BodyStart, tc.body)
			}
		})
	}
}

func TestPathsFrontmatterRoundTrip(t *testing.T) {
	for _, p := range []string{"src/api/**", "*.md", "src/{a,b}/**", `a"quote`, `a\backslash`} {
		in := "---\ntargets: [rules]\n" + strings.TrimPrefix(PathsFrontmatter([]string{p}), "---\n") + "b\n"
		meta, _, err := ReadRuleMeta([]byte(in))
		if err != nil {
			t.Fatalf("%q: %v\n%s", p, err, in)
		}
		if len(meta.Paths) != 1 || meta.Paths[0] != p {
			t.Errorf("%q round-tripped to %#v", p, meta.Paths)
		}
	}
}

func TestPathsFrontmatterForm(t *testing.T) {
	if got := PathsFrontmatter(nil); got != "" {
		t.Errorf("no paths: %q", got)
	}
	want := "---\npaths:\n  - \"src/api/**\"\n  - \"a\\\"b\\\\c\"\n---\n"
	if got := PathsFrontmatter([]string{"src/api/**", `a"b\c`}); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A paths list with no items is reported on the paths: line itself.
func TestPathsNoItemsNamesPathsLine(t *testing.T) {
	_, _, err := ReadRuleMeta([]byte(fm("title: x\npaths:\ntargets: [c]\n")))
	if err == nil || !strings.Contains(err.Error(), "frontmatter line 2:") {
		t.Fatalf("err = %v, want it to name frontmatter line 2 (the paths: line)", err)
	}
}

// A paths-list error names the line that fails, not the paths: line.
func TestPathsListErrorNamesFailingLine(t *testing.T) {
	_, _, err := ReadRuleMeta([]byte(fm("title: x\npaths:\n  - a\n  b: c\n")))
	if err == nil || !strings.Contains(err.Error(), "frontmatter line 4:") {
		t.Fatalf("err = %v, want it to name frontmatter line 4", err)
	}
}
