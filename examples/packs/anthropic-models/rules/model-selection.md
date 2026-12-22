## Choosing a Claude model

Start every task on Claude Opus 5.6 at effort `medium`, and stay at `medium` for nearly everything. When an answer leaves doubt, ask Claude Fable 5.2 at `medium` before you raise effort. Fable costs twice as much, so treat each use as a decision with a reason.

| Model | ID | $/1M tokens (in/out) | Status | Use for |
|---|---|---|---|---|
| Claude Opus 5.6 | `claude-opus-5-6` | $4 / $20 | Preferred | The default for all work: planning, design, review, debugging, and coding, at effort `medium`. Requires 30-day data retention unless the organization is eligible for zero data retention. |
| Claude Fable 5.2 | `claude-fable-5-2` | $8 / $40 | Reserved | The second opinion when in doubt. See the rules below. The vendor default effort is `high`; run it at `medium` and set that explicitly. Requires 30-day data retention; its safety classifiers may refuse security-adjacent work. |
| Claude Sonnet 5.6 | `claude-sonnet-5-6` | $2 / $10 | Allowed | Routine coding, high-volume pipelines, subagents, and executors working from a written plan with tests. |
| Claude Haiku 5.5 | `claude-haiku-5-5` | $0.10 / $0.50 up to 100K prompt tokens, then $0.50 / $2.50 | Allowed | High-volume simple tasks: classification, routing, summarization, extraction. |
| Claude Opus 5.5 | `claude-opus-5-5` | $4 / $20 | Allowed | Previous generation. Keep it where 30-day data retention is not possible, or as the fallback for work that 5.6 declines. |
| Claude Sonnet 5.5 | `claude-sonnet-5-5` | $2 / $10 | Review required | Superseded by Sonnet 5.6 at the same price. Keep it only where thinking type `between_tools` is needed. |
| Claude Haiku 4.5 | `claude-haiku-4-5` | $1 / $5 | Review required | Superseded by Haiku 5.5 at a lower price. Migrate pins. |
| Claude Fable 5.1 | `claude-fable-5-1` | $10 / $50 | Review required | Legacy; superseded by Fable 5.2 at a lower price. Migrate pins. |
| Claude Opus 5 | `claude-opus-5` | $5 / $25 | Review required | Legacy; superseded by Opus 5.6 at a lower price. Migrate pins, do not start new work on it. |
| Claude Opus 4.8 | `claude-opus-4-8` | $5 / $25 | Review required | Legacy; superseded by Opus 5.6. Migrate pins. |
| Claude Fable 5 | `claude-fable-5` | $10 / $50 | Review required | Legacy; superseded by Fable 5.2. Migrate pins. |
| Claude Sonnet 5 | `claude-sonnet-5` | $2 / $10 | Review required | Legacy; superseded by Sonnet 5.6 at the same price. Migrate pins. |

When in doubt, ask Fable 5.2:

- Ask it when a `medium` answer leaves doubt: a call you are not sure of, or two seats that disagree. Give it one clear question. Do this before you raise effort, because a different, more capable model gives a second opinion, and the same model at a higher effort mostly gives the first one again.
- Run Fable 5.2 at effort `medium`. Set it explicitly, because the vendor default is `high`. Raise effort on any model only for a stated need that a `medium` second opinion did not settle, and record the reason.
- Use Fable 5.2 when a person asks for it by name.
- Use Fable 5.2 when the task is very hard or very high-stakes, and a wrong answer is expensive to undo.
- Use Fable 5.2 when the work is stuck: a first fix failed, the same bug came back, or review seats keep disagreeing after cross-examination.
- Record each escalation with its reason. Unrecorded escalations cannot show whether the reserved model earns its price.
- Where the organization cannot accept 30-day data retention and is not eligible for the zero-retention exception, do not use Fable 5.2 or Opus 5.6. Run Opus 5.5 at `medium`, and ask a model from another vendor when in doubt.
- Return to Opus 5.6 when the question is answered. An escalation covers one task, not the rest of the session.
- Keep a second model from another vendor as the check on Opus 5.6's work. Cross-vendor review catches more than a more expensive model from the same vendor.

Rules of thumb:

- Set effort `medium` explicitly on every Claude model. It is the vendor default for Opus 5.6, Sonnet 5.6, and Haiku 5.5, but not for Fable 5.2 or Sonnet 5.5, so a pin without an effort setting can change how much a model thinks when the model changes.
- Pin the `opus` alias to `claude-opus-5-6` in harness settings (Claude Code: `ANTHROPIC_DEFAULT_OPUS_MODEL`). An alias resolves to whatever the client maps it to, which can be a model you ruled out.
- Pin the `sonnet` alias to `claude-sonnet-5-6` in harness settings (Claude Code: `ANTHROPIC_DEFAULT_SONNET_MODEL`), for the same reason.
- Route a Fable 5.2 slot to Opus 5.6 while a plan's Fable usage cap is spent (to Opus 5.5 where the retention rule excludes 5.6).
- Moving a pin from Opus 5.5 to Opus 5.6 is not a drop-in swap. Check the data retention rule first. Edits to earlier turns, the system prompt, or the tools before a thinking block return a 400 by default, and structured output can stop with `schema_enforcement_failed`. From Opus 4.8 or Opus 5, also expect that thinking cannot be disabled and that forced `tool_choice` (`any` or `tool`) returns a 400; use `auto` with `strict: true` tools.
- Moving a pin from Sonnet 5.5 or Sonnet 5 to Sonnet 5.6 is not a drop-in swap. Thinking cannot be turned off: `disabled` and `between_tools` both return a 400, so lower effort to `low` to think less. Forced `tool_choice` returns a 400.
- Step down to Sonnet 5.6 or Haiku 5.5 when cost or latency matters more than peak capability: bulk jobs, mechanical edits, subagent fan-out, an executor behind a written plan and tests.
- Use the exact model IDs in the table. Never guess or construct IDs, and never append date suffixes to them.
- Model lineup and pricing change. This guidance is versioned and updated centrally; changes arrive through the pack, not by editing this block.
