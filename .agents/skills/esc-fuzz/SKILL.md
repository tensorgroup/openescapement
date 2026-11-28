---
name: esc-fuzz
description: Use when the weekly fuzz run fails, or when asked to fuzz esc. Runs the fuzz targets for a set time, reproduces a failure, keeps the minimized input as a regression seed, and finds the cause before any fix.
---

# esc-fuzz

This skill runs the fuzz targets of esc and works on one failure. It gets the failing input from the weekly run or from a local run. It reproduces the failure and keeps the input as a regression seed. It stops for the human when the failure is in a security target. For other targets, it finds the root cause, writes the smallest fix, and drafts one commit. It commits only after the human's yes, and it never pushes.

In the commands, `<package>` is a package path such as `./internal/pack`. `<target>` is a fuzz target name, such as `FuzzSafeRel`. `<file>` is the name of a failing input file, a hash such as `933d369cb1fa03dc`. `<run-id>` is the `databaseId` of a workflow run. `<dir>` is a new, empty directory from `mktemp -d`. `<path>` is the path of the failing input in `<dir>`. `<files>` are the files that `git status --porcelain` shows. `<message>` is the commit message from step 6.

## Commands

```sh
go test -list '^Fuzz' ./...
FUZZTIME=60s tools/fuzz.sh
go test <package> -run '^$' -fuzz '^<target>$' -fuzztime 60s
go test <package> -run '^<target>/<file>$' -v
gh run list --repo=tensorgroup/openescapement --workflow ci.yml --event schedule --limit 5 --json databaseId,conclusion,createdAt
gh run download <run-id> --repo=tensorgroup/openescapement --name fuzz-inputs --dir <dir>
gh issue list --repo=tensorgroup/openescapement --search "Weekly fuzz run failed" --state open --json number,title,url
mkdir -p <package>/testdata/fuzz/<target>
cp <dir>/<path> <package>/testdata/fuzz/<target>/<file>
git status --porcelain
git diff
go test ./...
git add -- <files>
git commit -m <message>
```

## Steps

1. **Source.** Get one failing input. Work in the root of this repo.
   - A failed weekly run: run `gh run list --repo=tensorgroup/openescapement --workflow ci.yml --event schedule --limit 5 --json databaseId,conclusion,createdAt`. Use the newest run with `conclusion` `failure`. No failed run in the list: stop and ask the human for the run.
   - Run `gh run download <run-id> --repo=tensorgroup/openescapement --name fuzz-inputs --dir <dir>`. The artifact keeps the repo paths, so the input is under `<dir>` at the same path as in the repo. It can also hold seeds that are already in git. The failing input is the file that is not in git.
   - No `fuzz-inputs` artifact, or a download error: stop. A `fuzz` job that failed before a target ran writes no input. Show the human the run log.
   - Copy the input: run `mkdir -p <package>/testdata/fuzz/<target>`, then `cp <dir>/<path> <package>/testdata/fuzz/<target>/<file>`.
   - Asked to fuzz: run `go test -list '^Fuzz' ./...`. Each target name is under its package. `tools/fuzz.sh` expects 11 targets, the number in `EXPECTED_TARGETS`.
   - Run `FUZZTIME=60s tools/fuzz.sh` for every target, or `go test <package> -run '^$' -fuzz '^<target>$' -fuzztime 60s` for one target. Run each target one time. The human can ask for a longer time.
   - Exit 0 from every target: report clean, with the targets and the time. The skill ends here.
   - More than one failing target: work on one target at a time, and tell the human the others.
   - A message `fuzz.sh: found N Fuzz targets`: stop. A target was dropped or a package does not compile.
2. **Issue.** Do this step only for a failed weekly run. The `fuzz-issue` job opens a public issue for every failed weekly run. The issue holds only the link to the run, not the input.
   - Run `gh issue list --repo=tensorgroup/openescapement --search "Weekly fuzz run failed" --state open --json number,title,url`. Give the human each issue number.
   - Open no second issue. Write no comment on the issue. Only the human writes there.
   - The repo is public. The run log and the `fuzz-inputs` artifact can show the input to any reader of the repo. Tell the human this.
3. **Reproduce.** Go minimizes a failing input and writes it to `<package>/testdata/fuzz/<target>/<file>`. Go prints `Failing input written to` with the path.
   - The file starts with the line `go test fuzz v1`. Each line after it is one argument, such as `string("a/00")`.
   - Run `go test <package> -run '^<target>/<file>$' -v`. It must fail with the same message as the fuzz run.
   - A pass, or a different failure: stop. The failure can depend on the OS, the Go version, or the run time. Report it to the human.
   - A failure with no new input file is in a seed that is already in git, or in the target code. Stop and show the human the output.
4. **Classify.** These are the security targets: `FuzzSafeRel`, `FuzzContainedPath`, `FuzzValidateCustom`, `FuzzParseSource`, `FuzzValidRef`, `FuzzLockfileLoad`, `FuzzDecode`, `FuzzDecodeAllowUnknown`, `FuzzSpliceExtract`, and `FuzzReadRuleMeta`.
   - A failure in a security target: stop. It can let a path escape the repo, an option reach `git`, a reader accept a key that it must refuse, or a managed block change the lines of a user.
   - Tell the human that the weekly issue is public, so the human decides what to say there. Follow `SECURITY.md`. Go on to step 5 only after the human's yes.
   - A failure in `FuzzMergeMCP`: go on.
   - A target in neither list: stop and ask the human to classify it.
5. **Cause.** Find the root cause before you change code. Use a systematic debugging skill when one is available.
   - Read the target and the code that it calls. Find the first line where the input makes the code do the wrong thing.
   - Keep the input file. It is the regression seed, and `go test ./...` runs it on every push.
   - Never change the fuzz target or the seed to make the failure go away.
6. **Fix.** Write the smallest fix for the root cause.
   - Run `go test <package> -run '^<target>/<file>$' -v`. It must pass. When it still fails, go back to step 5 one time. When it fails after that return, stop and ask the human.
   - Run `go test ./...`. A failure: stop and show the human the output.
   - When the fix adds a new `Fuzz` target, raise `EXPECTED_TARGETS` in `tools/fuzz.sh` by one for each new target.
   - Run `git status --porcelain` and `git diff`, and show the human the output. The new seed file shows as not in git.
   - Show the human a commit message that names the target and the cause, such as `fix(render): keep a non-owned server in MergeMCP`.
   - After the human's yes, run `git add -- <files>` with only the fix and the seed, and then `git commit -m <message>`.
   - This skill never pushes. For a security target, the human decides when the fix and the seed are public.

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
- A failure in a security target that the Steps name: stop. It can be a vulnerability. Follow `SECURITY.md` and open no public issue.
- An error from any command that the Steps do not name: stop.
- Never delete the seed file of a fuzz target to get a pass. A failing seed is a finding.

## Not checked here

- The weekly `fuzz` job runs on Linux for its own time. A local run on another OS, or for a shorter time, can miss what it finds.
- A clean run proves only that no failure was found in that time.
- Whether a failure can be exploited through the real inputs of esc. A fuzz failure proves a bad result for one input, not an attack.
