## Lead rotation

A **profile** is a project's ordered leads, the seats for each checkpoint, the required seats, and the minimum seat count. The first eligible lead in that order runs the project, and the others stand by for when its plan runs out. In a profile whose leads share equally, the lead whose turn it is runs the project instead. Rotation moves the lead between plans the user already pays for, and the evidence for which lead is best comes from the record, not from the leads.

- Name the leads per profile, in order of preference. A profile with one lead does not rotate.
- To lean equally on several leads, let them take turns at a session's start, the one that led longest ago first, instead of starting the first one each time. An even share spreads the load over the plans and gives each lead a record of the same size. Keep the other leads as the fallback. No sharing lead is the preferred one: after a cap resets, that lead gets the next turn it is due, and nothing moves back to it early.
- Run a lead only under containment verified both ways by attack. A write inside the project's worktree must succeed, and a write outside it must fail with an OS error. A lead writes, so an unverified lead can damage anything the user can.
- Re-run that attack whenever the lead's runtime version or containment configuration changes. A runtime that has not passed on its current version is not eligible.
- Switch away from a lead when its plan cap is observed. The capped session cannot continue, so switching loses nothing.
- In a profile with an order of preference, return to the preferred lead at the next task boundary after its recorded reset time. Never switch mid-turn, because a half-finished turn cannot be handed off cleanly.
- Hand off from facts the next lead can check: the branch, `git status`, the commits since the session started, and the last checkpoint the outgoing lead wrote. Keep handoffs outside the repo.
- Never run two writable leads in one worktree. Hold a lock on the worktree for as long as any lead runs there.
- Tell every lead where to work. A quick, small fix goes on the branch that is checked out. Any other change goes in its own git worktree on a new branch, and a lead never creates or switches branches in the checkout it was started in. A lead whose containment keeps `.git` read-only cannot add a worktree, so the harness makes one for it or the lead asks the user.
- Give every runtime that can lead the same user instructions. Each runtime reads only its own user-level file (for example `~/.claude/CLAUDE.md`, `~/.codex/AGENTS.md`, `~/.gemini/GEMINI.md`), so a rule kept in one of them does not reach a lead on another. Keep one source and copy it into the others, and check the copies for drift.
- Log every switch with from, to, and reason, each lead named by resolved model id. A switch the user cannot reconstruct afterwards is an incident.
- Score leads from git, from confirmed review findings on their commits, and from the user's rating. Never score a lead from its own report of its work.
- Keep a lead's scores per dimension (throughput, cost, defects caught in review, escapes, human load). Do not combine them into one lead score, because a composite hides which trade-off moved.
