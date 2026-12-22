---
targets: [claude, agents]
---
# Claude Opus 5.6 governance (claude-opus-5-6)

- Use `claude-opus-5-6` as the default model for all work: planning, plan-checking, review, debugging, and long agentic runs (1M-token context).
- Run it at effort `medium` and set that explicitly. When a `medium` answer leaves doubt, ask `claude-fable-5-2` at `medium` for a second opinion before you raise effort.
- Check data retention first. It requires 30-day retention unless your organization is eligible for zero data retention; without it, a Claude API request returns a 400. Keep `claude-opus-5-5` where you can neither accept 30-day retention nor get that exception.
- Do not edit earlier turns, the system prompt, or the tool list in a conversation that sends thinking blocks back. The API returns a 400 by default; `claude-opus-5-5` can accept the same request.
- Thinking cannot be disabled and forced `tool_choice` (`any` or `tool`) returns a 400. Lower effort instead, and use `auto` with `strict: true` tools. Check for the `schema_enforcement_failed` stop reason before you run a strict tool call.
- Keep day-to-day coding on `claude-sonnet-5-6` and bulk work on `claude-haiku-5-5`.
- Require a human review gate before merging any change Opus 5.6 produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).

See the Anthropic model guidance page for sources and full governance notes.
