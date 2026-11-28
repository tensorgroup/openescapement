---
name: esc-regen-docs
description: Use after a change to a command, a flag, an output, or the usage map inputs. Regenerates docs/usage-map/data.generated.js, reruns every command the README and docs/start/index.html show, and updates each output block from the real run.
---

# esc-regen-docs

This skill keeps the docs equal to what esc really prints. It regenerates the usage map. It builds esc into a scratch directory and runs the commands that `README.md` and `docs/start/index.html` show, in a scratch copy of `examples/`. Then it compares each output block in the docs with the real output, and it edits only the blocks that differ. It does not decide what is right. A changed output is a change that the human approves. The skill commits only after the human's yes, and it never pushes.

In the commands, `<dir>` is a new, empty directory from `mktemp -d`. Write its real path where the commands show `<dir>`. `<files>` are the files that step 7 names. `<message>` is the commit message from step 7.

Each esc run uses `<dir>/esc` in a subshell, with `HOME=<dir>` and `ESC_CACHE_DIR=<dir>/cache`. The subshell keeps the shell in the root of this repo. The two settings keep each run away from the real home directory and the real pack cache. So the sync line with the force flag changes only scratch files.

## Commands

```sh
go run ./docs/usage-map/gen
git diff --stat -- docs/usage-map/data.generated.js
git diff -- docs/usage-map/data.generated.js
git restore docs/usage-map/data.generated.js
go build -o <dir>/ ./cmd/esc
cp -R examples <dir>/
(cd <dir>/examples/governed-service && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc sync; echo "exit $?") 2>&1
(cd <dir>/examples/governed-service && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc status --check; echo "exit $?") 2>&1
(cd <dir>/examples/governed-service && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc diff; echo "exit $?") 2>&1
(cd <dir>/examples/governed-service && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc sync --force; echo "exit $?") 2>&1
git init <dir>/repo
printf '# Example service\n\nRun the tests before you push.\n' > <dir>/repo/CLAUDE.md
git -C <dir>/repo add -- CLAUDE.md
git -C <dir>/repo -c user.name=esc-regen-docs -c user.email=esc-regen-docs@invalid commit -m init
(cd <dir>/repo && HOME=<dir> ESC_CACHE_DIR=<dir>/cache <dir>/esc init </dev/null; echo "exit $?") 2>&1
git status --porcelain
git diff -- README.md docs/start/index.html
git add -- <files>
git commit -m <message>
```

## Steps

1. **Usage map.** In the root of this repo, run `go run ./docs/usage-map/gen`. An error: stop.
   - Run `git diff --stat -- docs/usage-map/data.generated.js`, then `git diff -- docs/usage-map/data.generated.js`.
   - Only the lines `generatedAt` and `commit` changed: run `git restore docs/usage-map/data.generated.js`. Tell the human that the usage map has no change.
   - Another line changed: keep the file. It goes in the commit of step 7.
   - A command, a flag, or a journey changed: read `docs/usage-map/infra.js`. That file is hand-written, and the generator does not change it. Propose its edit to the human. Edit it only after the human's yes.
2. **Build.** Run `mktemp -d` and use its path as `<dir>`. Run `go build -o <dir>/ ./cmd/esc`. It writes `<dir>/esc`. A build error: stop.
   - Run `cp -R examples <dir>/`. The copy keeps `examples/governed-service` in this repo unchanged, and its local pack path `../packs/acme-org` still resolves.
   - From here on, run esc only in the form that the Commands block shows. Never run esc in this repo.
3. **Try it.** Do the README "Try it in 2 minutes" steps 2 to 6 in `<dir>/examples/governed-service`, in that order. Record the output and the exit code of each run.
   - README step 2: run the `<dir>/esc sync` line.
   - README step 3: run the `<dir>/esc status --check` line.
   - README step 4: in `<dir>/examples/governed-service/AGENTS.md`, add the line `Always use port 8080.` just above `<!-- escapement:end -->`, as the README says. Run the `<dir>/esc status --check` line again.
   - README step 5: run the `<dir>/esc sync` line again. Its warning goes to stderr, and `2>&1` keeps it after the summary.
   - README step 6: run the `<dir>/esc diff` line, the sync line with the force flag, and the `<dir>/esc status --check` line.
   - These runs also give the stepper outputs in `docs/start/index.html`: `SYNC_OK`, `SYNC_SKIP`, `OTHERS`, `statusLines`, and `diffLines(1)`.
4. **Playground.** The drift playground in `docs/start/index.html` builds its outputs from the same lists. Record three more cases, one time each, in the same directory. Step 6 compares them.
   - The copy is in sync after README step 6. Run the `<dir>/esc diff` line. The playground shows no output and exit 0 for this case.
   - Add two lines `Always use port 8080.` just above `<!-- escapement:end -->` in `AGENTS.md`. Run the `<dir>/esc diff` line. This case is `diffLines(2)`.
   - Add the line `Deploy on Fridays only after noon.` at the end of `AGENTS.md`, after the block. Run the `<dir>/esc status --check` line. This case is `statusLines(1, true)`.
   - Run the sync line with the force flag, then the `<dir>/esc status --check` line. This case is `statusLines(1, false)`.
5. **Quick start.** For the README "Quick start in your repo", make a scratch git repository.
   - Run `git init <dir>/repo`. Then run the `printf` line. It writes a 3-line `CLAUDE.md`.
   - Run `git -C <dir>/repo add -- CLAUDE.md` and `git -C <dir>/repo -c user.name=esc-regen-docs -c user.email=esc-regen-docs@invalid commit -m init`. They write only in a scratch repository, so they need no yes.
   - Run the `<dir>/esc init` line. Its input is `/dev/null`, so it asks no question. Record the output and the exit code.
6. **Compare and edit.** First shorten the temp paths in the real output.
   - In the `esc init` output, `<dir>/repo` becomes `/path/to/your-repo`, as the README shows.
   - On macOS, a path can show as `/private` and then `<dir>`. It is the same temp path. Shorten it too.
   - Write no other part of a temp path into a doc.
   - Compare each output block with the real output, line by line. These are the blocks:
     - the README blocks under "Try it in 2 minutes" and "Quick start in your repo"
     - the "You see" column of the README "Everyday commands" table
     - the lists `SYNC_OK`, `SYNC_SKIP`, `OTHERS`, and `CHEAT` in `docs/start/index.html`
     - the lines that `statusLines` and `diffLines` build, for each case of steps 3 and 4
   - A README block that shows `...` shows only some lines. Compare the lines that it shows. A table cell shows only the first line of an output. Compare that line.
   - Each "You see (exit code N)" in the README and each `code:` value in `STEPS` must equal the recorded exit code.
   - The README runs `go run ../../cmd/esc`. Its output is the same as the output of the built binary.
   - Replace only the text that differs, and only inside an output block, a list, or a table cell. Change no prose. In `docs/start/index.html`, write a `'` in a string as `\'`.
   - Do the comparison one time. Edit each block one time. When an output does not fit a block without a change to the prose or the code around it, stop and show the human.
7. **Commit.** Run `git status --porcelain`. A change under `examples/`: stop. The runs must not touch this repo.
   - Run `git diff -- README.md docs/start/index.html` and show the human the output. Tell the human each block that changed and the run that printed it.
   - No change and no kept usage map: report that the docs match. The skill ends here.
   - Show the human a commit message, such as `docs: recapture the esc diff output`.
   - `<files>` are the docs that step 6 edited. Add `docs/usage-map/data.generated.js` when step 1 kept it. Add `docs/usage-map/infra.js` when the human approved its edit.
   - The change that caused the new output is not committed yet: add its files to `<files>` too. The message names that change.
   - After the human's yes, run `git add -- <files>` and then `git commit -m <message>`. Stay in the root of the repo for both commands.
   - This skill never pushes. The human pushes the commit or opens a pull request.

## Stop for the human

In each case, show the human what you found and ask before you go on.

- Never push, tag, commit, edit a release, or write through the GitHub API before the human's yes. First show the human exactly what the command will write.
- Never move or delete a tag, on the remote or here. Users and the release workflow trust that a tag never changes.
- Never skip a hook, a test, or a CI check to get past a failure. A red check is a finding.
- A check that you could not run is not a pass. Report it as not checked.
- Never write an output into a doc that a real run did not print. Shorten only temp paths.
- An error from any command that the Steps do not name: stop.
- A change under `examples/` in this repo after the runs: stop. Every esc run belongs in `<dir>`.

## Not checked here

- `docs/start/preview.png` and `docs/usage-map/preview.png`. A screenshot needs a browser.
- How GitHub Pages renders the two pages.
- An output that depends on a TTY, such as the `esc init` questions. This skill runs without one.
- The README block for `esc render --stdout`. Its output depends on the pack in the config of the human's repo, not on the example.
- The table rows for `esc diff --against v2.0.0`, `esc update --ref v2.0.0`, and `esc serve --demo`. They need a pack with tags or a running server.
- The `git clone` output in the first stepper step, and the install commands.
- The playground diff after the human adds a line outside the block. The page builds it as `diffLines` with no local line.
- The prose around each block. A change to what a block means needs a human to read it.
