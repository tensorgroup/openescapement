# Anthropic

Anthropic's current lineup in this registry is four models across three tiers: Claude Fable 5.2 and Claude Opus 5.6 at the frontier, Claude Sonnet 5.6 in the middle, and Claude Haiku 5.5 for fast, high-volume work. These match Anthropic's models overview. Opus 5.5, Sonnet 5.5, Haiku 4.5, and the older models are still served but superseded. They fit an agentic SDLC cleanly: plan and review on Opus 5.6, ask Fable 5.2 when an answer leaves doubt, implement day-to-day on Sonnet, and run bulk or mechanical work on Haiku, all at effort `medium`. Refreshed 2026-12-22: Opus 5.6 and Sonnet 5.6 (released 2026-12-21, at the 5.5 prices) and Haiku 5.5 (2026-10-07) added; effort `medium` recommended for everything, with Fable 5.2 as the second opinion before any effort is raised. The 2026-11-11 refresh added Fable 5.2 and made it a reserved escalation, on cost.

## Models

### Claude Fable 5.2 (claude-fable-5-2) - frontier

Anthropic's model for demanding reasoning and long-horizon agentic work, released 2026-11-09 as the successor to Claude Fable 5.1 at a lower price. Thinking is always on; default effort is `high`, but run it at `medium` and set that explicitly, and keep it there unless a stated need raises it; 1M-token context, 128K max output; $8 / $40 per million input/output tokens, twice Opus 5.6. Forced `tool_choice` (`any` or `tool`) returns a 400, and `temperature`, `top_p`, and `top_k` must be omitted. Requires 30-day data retention, and its safety classifiers may decline security-adjacent work, so configure Opus 5.6 as its fallback. Anthropic recommends it for demanding reasoning and long-horizon agentic work. Recommended role: the second opinion. Ask it when a person asks for it, when the task is very hard or very high-stakes, when the work is stuck, or when a `medium` answer from another model leaves doubt.

### Claude Opus 5.6 (claude-opus-5-6) - frontier

The default model for most work, and the model Anthropic recommends as the starting point for most workloads, released 2026-12-21. 1M-token context, 128K max output; $4 / $20 per million tokens (cache reads $0.20), the same as Opus 5.5. Thinking is on for every request; the default effort is `medium`, and the levels are not the same amount of thinking as on 5.5. Forced `tool_choice` (`any` or `tool`) returns a 400, as on 5.5. What can break when you move a pin from Opus 5.5: it requires 30-day data retention unless the organization is eligible for zero data retention; edits to earlier turns, the system prompt, or the tools before a thinking block return a 400 by default; structured output can end with `schema_enforcement_failed`; most nonstandard schema keywords return a 400; and the 300K batch output header has no effect. Its safety classifiers decline some biology, cryptography, and LLM-development requests that 5.5 answers. Recommended roles: planning, plan-check, review, debugging, and coding for the agentic runs that need Opus-level judgment.

### Claude Opus 5.5 (claude-opus-5-5) - legacy

Superseded by Opus 5.6 at the same price on 2026-12-21. Still served. Keep it where 30-day data retention is not possible, or as the fallback for a request that 5.6's classifiers decline. Migrate other pins.

### Claude Opus 5 (claude-opus-5) - legacy

Superseded by Opus 5.5 and then 5.6 at a lower price. $5 / $25 per million tokens. The maintainers' logged agentic use (2026-09) found it weaker than Opus 4.8 at the same price. Migrate pins to Opus 5.6 with the same changes listed under Opus 4.8, and never use it as a fallback for a capped Fable 5.2 slot.

### Claude Fable 5.1 (claude-fable-5-1) - legacy

Superseded by Fable 5.2 on 2026-11-09 at a lower price ($8 / $40 against $10 / $50). Still served; migrate existing pins to Fable 5.2 rather than starting new work on it.

### Claude Fable 5 (claude-fable-5) - legacy

Superseded by Fable 5.1 and then Fable 5.2. Still served; migrate existing pins to Fable 5.2, which costs less.

### Claude Opus 4.8 (claude-opus-4-8) - legacy

The Opus-tier choice in this registry until Opus 5.5 shipped; Anthropic now lists it among legacy models. $5 / $25 per million tokens. Migrate pins to Opus 5.6, which costs less. When migrating, set effort explicitly (5.6 defaults to `medium`), drop any disabled-thinking setting, and replace forced `tool_choice` with `auto` and `strict: true` tools.

### Claude Sonnet 5 (claude-sonnet-5) - legacy

The Sonnet-tier choice in this registry until Sonnet 5.5 shipped; Anthropic no longer lists it among current models. $2 / $10 per million tokens, the same as Sonnet 5.6. Migrate pins to Sonnet 5.6 with the changes listed under it.

### Claude Sonnet 5.6 (claude-sonnet-5-6) - mid

Anthropic's best combination of speed and intelligence, released 2026-12-21 as the successor to Claude Sonnet 5.5 at the same price: 1M-token context, 128K max output, $2 / $10 per million tokens. The default effort drops from `high` to `medium`. Two changes can break code that runs on Sonnet 5.5: thinking cannot be turned off (`between_tools` and `disabled` both return a 400; lower effort to `low` instead), and edits to earlier turns return a 400 by default. Forced `tool_choice` returns a 400, as on 5.5. Recommended roles: coding and review. This is the default day-to-day coding model, the executor behind a written plan with tests, and the reviewer on lower-stakes diffs where a full frontier pass is not warranted.

### Claude Sonnet 5.5 (claude-sonnet-5-5) - legacy

Superseded by Sonnet 5.6 at the same price. Still served. Keep it only for a workload that needs `thinking: {type: "between_tools"}`, which 5.6 rejects. Migrate other pins.

### Claude Haiku 5.5 (claude-haiku-5-5) - fast

Anthropic's fastest model, released 2026-10-07 for high-volume, latency-sensitive work: classification, routing, extraction, mechanical edits, and simple agentic subtasks run thousands of times over. 1M-token context, 128K max output, adaptive thinking with default effort `medium`. $0.10 / $0.50 per million tokens for prompts up to 100,000 tokens, and $0.50 / $2.50 above that, so keep bulk prompts short. Its tokenizer counts about 30 percent more tokens than Haiku 4.5 for the same text, and requests must omit `temperature`, `top_p`, and `top_k`. Recommended role: bulk.

### Claude Haiku 4.5 (claude-haiku-4-5) - legacy

Superseded by Haiku 5.5 at a tenth of its price for prompts up to 100,000 tokens ($1 / $5 against $0.10 / $0.50). 200K-token context, no adaptive thinking. Migrate pins.

## Governance

- Require a human review gate before merging any change a frontier model produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs). Frontier-tier judgment is strong but not infallible, and the blast radius of an autonomous frontier session is larger than a supervised one.
- Route plan, plan-check, review, and debugging to Claude Opus 5.6. Run every Claude model at effort `medium`, and set it explicitly.
- Ask Claude Fable 5.2, at `medium`, when a `medium` answer leaves doubt, and do that before you raise effort. Ask it also when a person names it, when the task is very hard or very high-stakes, or when the work is stuck after a failed first fix. It costs twice as much as Opus 5.6, so keep it out of the default path. This is the maintainers' practice, not a vendor rule: Anthropic suggests testing several effort levels on your own tasks. Reverse it when logged outcomes show that a higher effort settles doubt more cheaply.
- Treat Claude Opus 5.5, Opus 5, and Opus 4.8 as legacy; Opus 5.6 supersedes them at the same price or lower. Keep Opus 5.5 only where 30-day data retention is not possible or a classifier declines the work. Pin the `opus` alias to `claude-opus-5-6` in harness settings (Claude Code: `ANTHROPIC_DEFAULT_OPUS_MODEL`).
- Treat Claude Sonnet 5.5 and Sonnet 5 as legacy: Sonnet 5.6 supersedes them at the same price. Migrate pins, and pin the `sonnet` alias to `claude-sonnet-5-6` in harness settings (Claude Code: `ANTHROPIC_DEFAULT_SONNET_MODEL`).
- Route bulk, mechanical, and high-volume work to Haiku 5.5 to hold spend down. For prompts up to 100,000 tokens it is 20x cheaper than Sonnet 5.6 on output tokens; above that, 4x.
- Use a subagent for parallel independent work, a search across many files when only its conclusion matters, or a fresh review that is not anchored on the main session's work. Do small, sequential, or same-file work in the main session. A subagent costs tokens and time and gives no smarter answer, and a large set of custom agents makes the choice of which one to call less reliable.
- Keep each always-loaded instruction file under 200 lines, as an index that points to deeper docs. Put a procedure in a skill, a rule for part of the tree in `.claude/rules/` with a `paths:` list, and a rule that must always hold in a hook or managed settings. Claude Code loads `CLAUDE.md` in every session, and a longer file is followed less well; an instruction is context, not enforcement.
- When you build an agent on the Claude Platform, start with one agent loop that loads skills and tools when it needs them. Add a subagent only for context bloat you can measure, parallel work that needs fresh context, verification, or isolation of permissions. In Anthropic's comparisons, one agent with skills usually gave better quality at lower cost and latency than a set of specialist subagents, because each handoff loses detail.
- Routing policy: plan, plan-check, and review on Opus 5.6 (Fable 5.2 when in doubt); code day-to-day on Sonnet 5.6; run bulk and mechanical edits on Haiku 5.5; all at effort `medium`.

## Access routes

Plan prices as of 2026-10-24; API and OpenRouter prices as of 2026-12-22.

| Route | What you pay | Tool | Limits, per the vendor |
|---|---|---|---|
| Plan + vendor CLI | Pro $20/month ($17/month billed annually); Max 5x $100/month; Max 20x $200/month | Claude Code (`claude`), included on Pro and both Max tiers | A rolling five-hour session window plus weekly limits; Claude Code draws from the same pool as the apps. Max gives 5x or 20x Pro's usage per five hours. No fixed message count is published. Past a limit, paid plans can switch on usage credits at API rates. |
| Plan + another vendor's CLI | Google AI Pro (paid, not trial) or Ultra | Antigravity CLI (`agy`) | agy offers Claude Opus 5.5 and Sonnet 5.5 (thinking) on Google's plan, on a fixed limit separate from the Gemini pool. agy 1.6.0 does not list Opus 5.6 or Sonnet 5.6 yet (2026-12-22). See the Google note. |
| Direct API | Fable 5.2 $8 / $40; Opus 5.6 $4 / $20; Sonnet 5.6 $2 / $10; Haiku 5.5 from $0.10 / $0.50 per million input/output tokens | Any harness with an API key | Metered per token. |
| OpenRouter | `anthropic/claude-fable-5.2` $8 / $40; `anthropic/claude-opus-5.6` $4 / $20; `anthropic/claude-sonnet-5.6` $2 / $10; `anthropic/claude-haiku-5.5` from $0.10 / $0.50 | Any OpenAI-compatible harness | Provider prices can change without notice. |

- When a plan pays for itself, counting output tokens only: Pro at $20 matches 2M Sonnet 5.6 output tokens a month ($20 / $10 per M). Max 5x at $100 matches 5M Opus 5.6 output tokens ($100 / $20 per M). Max 20x at $200 matches 5M Fable 5.2 output tokens ($200 / $40 per M). An agent session also reads far more input than it writes, so the real break-even comes sooner.
- Run repo-aware agent work through Claude Code on a plan for daily use; it is usually the cheaper route once a team member codes with an agent most days.
- Use a metered key (direct or OpenRouter) for fast, small, occasional calls and for unattended jobs that must not draw down a person's plan.

## Sources

- https://platform.claude.com/docs/en/about-claude/models/overview
- https://platform.claude.com/docs/en/about-claude/models/choosing-a-model
- https://platform.claude.com/docs/en/models/fable-5-2/overview (retrieved 2026-11-11)
- https://platform.claude.com/docs/en/models/overview (retrieved 2026-12-22)
- https://platform.claude.com/docs/en/models/opus-5-6/overview and /whats-new-opus-5-6 (retrieved 2026-12-22)
- https://platform.claude.com/docs/en/models/sonnet-5-6/migration-guide (retrieved 2026-12-22)
- https://platform.claude.com/docs/en/models/haiku-5-5/overview (retrieved 2026-12-22)
- https://www.anthropic.com/news/claude-sonnet-5 (the August 2026 edit making $2 / $10 permanent)
- https://claude.com/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models
- https://code.claude.com/docs/en/best-practices (retrieved 2026-11-29)
- https://claude.com/resources/articles/subagents-in-claude-code (retrieved 2026-11-29)
- https://code.claude.com/docs/en/memory (retrieved 2026-12-05)
- https://claude.com/resources/articles/steering-claude-code-skills-hooks-rules-subagents-and-more (2026-06-18; retrieved 2026-12-05)
- https://claude.com/resources/articles/building-agents-when-to-fold-subagents-into-your-main-agent-loop (2026-10-22; retrieved 2026-12-05)
- https://code.claude.com/docs/en/best-practices
- docs/roadmap/vendor-guidance-tracking.md (this repo, 2026-07-28 log entry on the Claude 5 context-engineering rules; 2026-09-16, 2026-09-22, and 2026-09-29 entries on these refreshes; 2026-12-05 entry on instruction placement and single-loop agents)
- https://claude.com/pricing (plans, limits FAQ; retrieved 2026-10-24)
- https://support.claude.com/en/articles/11049741-what-is-the-max-plan (Max 5x and 20x prices; retrieved 2026-10-24)
- https://antigravity.google/docs/models (Claude models on the Google plan; retrieved 2026-10-24)
- https://openrouter.ai/api/v1/models (OpenRouter prices; retrieved 2026-10-24, Fable 5.2 on 2026-11-11, Opus 5.6, Sonnet 5.6, and Haiku 5.5 on 2026-12-22)
