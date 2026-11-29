---
name: esc-vuln-triage
description: Use when govulncheck fails in CI, when the weekly vulnerability issue opens, or when asked to triage vulnerabilities. Runs the gate, finds whether the code is reachable, bumps the module or Go, runs the tests, and drafts the commit. It proposes a govulncheck.allow line but never adds one.
---

# esc-vuln-triage

This skill triages the reachable vulnerabilities that the govulncheck gate finds in the product module. It runs the gate, reads the call path of each finding, and fixes each finding with a Go bump or a module bump. Then it runs the tests and drafts one commit. It commits only after the human's yes, and it never pushes. When a finding has no fix, the skill proposes a `govulncheck.allow` line. Only the human adds that line.

In the commands, `<dir>` is a new, empty directory from `mktemp -d`. `<module>` and `<version>` are the module and the fixed version from step 2. `<number>` is the number of the open weekly issue. `<file>` is a file in a new `mktemp -d` directory that holds the issue comment. `<files>` are the files that this run changed: the files that `git diff` shows, less the files in the `git status --porcelain` output of step 1. `<message>` is the commit message from step 5.

## Commands

```sh
git status --porcelain
go -C tools build -o <dir>/vulngate ./vulngate
(cd tools && <dir>/vulngate ..)
go -C tools tool govulncheck -C .. -show traces ./...
go list -m all
go get <module>@<version>
go mod tidy
go vet ./...
go test ./...
go -C tools vet ./...
go -C tools test ./...
go test ./internal/releasecheck/
gh issue list --repo=tensorgroup/openescapement --search "Weekly govulncheck failed" --state open --json number,title,url
gh issue comment <number> --repo=tensorgroup/openescapement --body-file <file>
git diff
git diff --cached --name-only
git add -- <files>
git diff --cached
git commit -m <message>
```

## Steps

1. **Gate.** First run `git status --porcelain` and record the output. A change that is in it is the human's, and this skill never commits it.
   - Run `go -C tools build -o <dir>/vulngate ./vulngate`. A build error: stop.
   - In the root of this repo, run `(cd tools && <dir>/vulngate ..)`. The parentheses keep the shell in the root of the repo. Run the built binary, never `go run`. `go run` turns every exit of the program into exit 1, so a tool error looks like a finding.
   - Exit 0: the gate prints `vulngate: no reachable findings`. Report clean, then go to step 7. An open weekly issue still needs a comment.
   - Exit 2: a usage, parse, or tool error. A network error to the vulnerability database is a tool error too. Show the human the error and stop. Never retry with a changed flag or setting.
   - Exit 1: the gate prints one line for each blocked ID, with its summary. Record each ID and go on.
2. **Traces.** In the root of this repo, run `go -C tools tool govulncheck -C .. -show traces ./...`.
   - Exit 3 means govulncheck found a vulnerability. That is expected after exit 1 in step 1. Any other non-zero exit: stop.
   - Exit 0 here, after exit 1 in step 1: stop. The two scans do not agree. Show the human both outputs.
   - For each blocked ID, record the module, the found version, the fixed version, and the call path from this repo's code.
   - Read the advisory at `https://pkg.go.dev/vuln/<ID>`. Record what the advisory says an attacker needs.
   - Run `go list -m all` to see the module versions in the build.
3. **Classify.** Put each blocked ID in one class:
   - Module `stdlib` or `toolchain`: a Go bump (step 4).
   - Another module with a fixed version: a module bump (step 4).
   - No fixed version: an allow-line proposal (step 6). Steps 4 and 5 do not fix these IDs. When every ID is in this class, go to step 6.
4. **Fix.** Make one change for all the IDs of one class.
   - Go bump: set the fixed patch release in these six places:
     - the `go` line of `go.mod`
     - the `go` line of `tools/go.mod`
     - `GOTOOLCHAIN` in `.github/workflows/ci.yml`
     - `GOTOOLCHAIN` in `.github/workflows/release.yml`
     - `GO_VERSION` in `tools/reproduce.sh`
     - the Go version line under "Build, test, lint" in `AGENTS.md`
   - Then run `go test ./internal/releasecheck/`. It fails until the first five places agree. No test reads `AGENTS.md`, so check that line by eye.
   - Neither `go.mod` has a `toolchain` line. `go test ./internal/releasecheck/` fails when one appears.
   - Module bump: run `go get <module>@<version>`, then `go mod tidy`. An error from either command: stop.
   - Run `git diff` after the module bump. A `go get` that changes the `go` line or adds a `toolchain` line is a Go bump that the human did not ask for: stop and ask the human.
   - The product depends only on `github.com/yuin/goldmark` (the dependency policy in `AGENTS.md`). A bump that adds a module to `go.mod`: stop and ask the human.
5. **Test.** Run `go vet ./...`, `go test ./...`, `go -C tools vet ./...`, and `go -C tools test ./...`. A failure: stop and show the human the output.
   - Run the gate of step 1 again, as `(cd tools && <dir>/vulngate ..)`. The gate must exit 0, or exit 1 with only the IDs that step 6 proposes an allow line for. Exit 2: stop.
   - Exit 1 with any other ID: go back to step 3 for that ID, one time. When the gate still lists such an ID after that return, stop and ask the human.
   - Run `git diff` and show the human the output.
   - Show the human a commit message that names each ID, such as `fix(deps): go1.27.5 for GO-2026-0000`.
   - A module bump or a Go bump changes no input of the usage map, so this skill does not run esc-regen-docs.
   - A file that this run changed is also in the `git status --porcelain` output of step 1: stop. The human's change and the fix are in one file.
   - Run `git diff --cached --name-only`. It must print nothing. Any output is a staged change of the human: stop.
   - Run `git add -- <files>`. Then run `git diff --cached` and show the human the output. That output is exactly what the commit holds.
   - After the human's yes to that output, run `git commit -m <message>`. Stay in the root of the repo for these commands.
   - This skill never pushes. The human pushes the commit or opens a pull request.
6. **Allow-line proposal.** For each ID from step 3 with no fix, show the human one line in the format of the `govulncheck.allow` header: `<ID>  <YYYY-MM-DD>  <reason>`.
   - The date is today. The reason says why the call path is not a risk now, or which fix it waits for.
   - The human adds the line, or not. This skill never writes to `govulncheck.allow`.
7. **Weekly issue.** Run `gh issue list --repo=tensorgroup/openescapement --search "Weekly govulncheck failed" --state open --json number,title,url`.
   - When the list finds no open issue, skip the rest of this step.
   - Run `mktemp -d` and write a comment to `<file>` in that directory. The comment says what this run found and what it did: the IDs, the fix of each, the commit, and each proposed allow line.
   - Show the human the comment. After the human's yes, run `gh issue comment <number> --repo=tensorgroup/openescapement --body-file <file>`.
   - Only the human closes the issue.

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
- Never add a line to `govulncheck.allow`. Propose the line to the human. Only a human accepts a finding.
- A bump that adds a module to `go.mod`: stop. The dependency policy in `AGENTS.md` needs a human's reason for each new module.
- An error from any command that the Steps do not name: stop.
- Never add a flag or setting, or run `go env -w`, to get past an error: `GOSUMDB`, `GONOSUMDB`, `GOPRIVATE`, `GOINSECURE`, `GOFLAGS` (such as `-mod=mod` or `-modcacherw`), `GOPROXY`, `GONOPROXY`, or `GOTOOLCHAIN`. Never edit `go.sum` by hand. A checksum error is a finding.

## Not checked here

- The weekly scheduled `vuln` job runs only on GitHub. The vulnerability database can list a new finding tomorrow.
- Whether a reachable finding can be exploited through the real inputs of esc. govulncheck proves a call path, not an exploit.
- The dependencies of the `tools` module. The gate scans the product module only.
