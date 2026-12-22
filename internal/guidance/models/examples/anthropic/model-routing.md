---
targets: [claude, agents]
---
# Model routing (Anthropic)

- Plan, plan-check, review, and debug on `claude-opus-5-6`, at effort `medium`. When a `medium` answer leaves doubt, ask `claude-fable-5-2` at `medium` before you raise effort.
- Hold `claude-fable-5-2` in reserve. It costs twice as much as Opus 5.6. Escalate to it only when a person asks, when the task is very hard or very high-stakes, when the work is stuck, or when an answer leaves doubt. Configure `claude-opus-5-6` as its fallback for requests its classifiers decline.
- Run `claude-fable-5-2` at effort `medium` and set it explicitly, because its vendor default is `high`. Raise effort only for a stated need that a `medium` second opinion did not settle.
- Route every `claude-fable-5-2` slot to `claude-opus-5-6` while a plan's Fable usage cap is spent, never to `claude-opus-5`. Pin the `opus` alias to `claude-opus-5-6` in harness settings, because an alias resolves to whatever the client maps it to.
- `claude-opus-5-6` and `claude-fable-5-2` require 30-day data retention, unless the organization is eligible for zero data retention. Where neither is possible, keep `claude-opus-5-5` and ask a model from another vendor when in doubt. `claude-opus-5` and `claude-opus-4-8` are legacy and review-required: Opus 5.6 supersedes both at a lower price, so migrate their pins to it. `claude-fable-5` and `claude-fable-5-1` are superseded; migrate pins to `claude-fable-5-2`.
- Code day-to-day on `claude-sonnet-5-6`. It also covers review on lower-stakes diffs where a full frontier pass is not warranted. `claude-sonnet-5-5` and `claude-sonnet-5` are superseded at the same price; migrate pins to 5.6 at effort `medium` (keep 5.5 only for a workload that needs `thinking: {type: "between_tools"}`, which 5.6 rejects), and pin the `sonnet` alias to `claude-sonnet-5-6` in harness settings.
- Run bulk and mechanical edits on `claude-haiku-5-5`. Keep its prompts at 100,000 tokens or fewer; above that the price is five times higher. Do not route planning or review to it.
- Require a human review gate before merging any change a frontier model produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).
