---
targets: [claude, agents]
---
# Claude Sonnet 5.6 governance (claude-sonnet-5-6)

- Route day-to-day coding to `claude-sonnet-5-6`: near-frontier coding quality at half the price of Opus 5.6 (1M-token context), and the executor behind a written plan with tests.
- Also use it for review on lower-stakes diffs where a full frontier pass is not warranted; send risky or multi-file diffs to `claude-opus-5-6`.
- Run it at effort `medium`, its vendor default (Sonnet 5.5 defaulted to `high`).
- Moving a pin from `claude-sonnet-5-5` is not a drop-in swap. `thinking: {type: "between_tools"}` now returns a 400, as `disabled` did before; lower effort to `low` to think less. Edits to earlier turns return a 400 by default.
- Keep planning and plan-checking on the frontier tier, not on Sonnet 5.6.
- Apply the org's standard review policy to Sonnet 5.6 diffs; reserve the mandatory human review gate for high-autonomy frontier-model changes.

See the Anthropic model guidance page for sources and full governance notes.
