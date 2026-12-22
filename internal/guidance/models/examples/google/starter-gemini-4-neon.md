---
targets: [gemini, agents]
---
# Gemini 4 Neon governance (gemini-4-neon)

- Route planning, plan-checking, review, and complex agentic coding to `gemini-4-neon`. Google places it between Helium and Carbon: it reasons more deeply than Helium and finishes faster than Carbon.
- Set the thinking level explicitly. Neon accepts `low`, `medium`, `high` (the default), and `xhigh`. Run it at `medium`. When a `medium` answer leaves doubt, ask a stronger model or another vendor before you raise the level.
- In the Antigravity CLI (`agy`), select it by an effort-suffixed id, such as `gemini-4-neon-medium`.
- Send the hardest problems (system architecture, multi-file debugging, security audits, or a task where Neon gets stuck) to `gemini-4-carbon`. Send everyday coding to `gemini-helium`.
- It supersedes `gemini-3.1-pro-preview` and `gemini-4-argon`, which Google deprecated on 2026-12-15 (its requests go to Carbon). Migrate saved configurations to it.
- Require a human review gate before merging any change it produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).

See the Google model guidance page for sources and full governance notes.
