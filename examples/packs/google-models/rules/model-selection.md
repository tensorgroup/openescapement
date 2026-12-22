## Choosing a Google Gemini model

Gemini 4 Neon is the model for judgment: plans, plan checks, reviews, and complex agentic coding. Gemini 4 Carbon takes the hardest problems. Gemini Helium does the day-to-day coding and can lead a session, and Flash-Lite carries the volume. Run them all at thinking level `medium`.

| Model | ID | $/1M tokens (in/out), 2026-12-22 | Use for |
|---|---|---|---|
| Gemini 4 Neon | `gemini-4-neon` | $3 / $15; Batch and Flex half | Planning, plan-check, review, complex agentic coding. The default frontier pick. |
| Gemini 4 Carbon | `gemini-4-carbon` | $4 / $20; Batch and Flex half | The hardest problems: architecture, multi-file debugging, security audits, or a task where Neon gets stuck. |
| Gemini Helium | `gemini-helium` | $1.50 / $7.50; Batch and Flex half | Day-to-day coding, leading a coding session, computer use, parallel worker agents, lower-stakes review. |
| Gemini 4 Hydrogen | `gemini-4-hydrogen` | $1.50 / $7.50; Batch and Flex half | Only workloads already tuned to it. Helium succeeds it at the same price. |
| Gemini 3.8 Flash | `gemini-3.8-flash` | $0.75 / $3.75 through 2026-12-31, then $1.50 / $7.50 | Coding where cost binds, until its introductory price ends. |
| Gemini 3.5 Flash-Lite | `gemini-3.5-flash-lite` | $0.30 / $2.50 | Bulk and mechanical work at scale. |
| Gemini 4 Argon | `gemini-4-argon` | banned | Deprecated 2026-12-15; Google serves its requests with Carbon. Migrate to Neon. |
| Gemini 3.1 Pro Preview | `gemini-3.1-pro-preview` | $2 / $12 for prompts up to 200K tokens, $4 / $18 above | Only workloads that need explicit context caching. |

Rules of thumb:

- Run daily agent work through the Antigravity CLI (`agy`) on a Google AI Pro or Ultra plan. A plan is cheaper than per-token billing once a person codes with an agent most days. agy also serves Claude Opus 5.5 and Sonnet 5.5 on the same plan; it does not list the 5.6 models yet (agy 1.6.0).
- Select a model in agy by its effort-suffixed id, such as `gemini-helium-medium` or `gemini-4-neon-medium`. agy encodes the effort level in the model id. The API id for Helium has no version number.
- Set the thinking level to `medium` explicitly in API calls. Neon, Helium, and Hydrogen default to `high`; Carbon defaults to `medium` and stops at `high`. The level changes both quality and spend.
- When a `medium` answer leaves doubt, ask a stronger model or another vendor before you raise the level.
- Newer is not deeper: Google says that Neon reasons more deeply than Helium. Keep plans and high-stakes reviews on Neon, also when Helium leads.
- Carbon is on Google AI Ultra and Enterprise only in agy. On Google AI Pro, Neon is the strongest Gemini model available.
- Send reviews that can wait to the Batch tier at half price. From 2027-01-12, cache writes on all Gemini 4 models cost 1.25x the base input price.
- No Gemini 4 model supports explicit context caching. Remove explicit caching calls when moving a workload to Gemini 4.
- Model lineup and pricing change. This guidance is versioned and updated centrally; changes arrive through the pack, not by editing this block.
