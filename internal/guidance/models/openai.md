# OpenAI

OpenAI's current lineup: GPT-6.3 Astra at the frontier (released 2026-12-11; Codex calls it "our most capable and intuitive model") and GPT-6.2 Sol for everyday coding ("fast, go-to model for coding and everyday work"), with GPT-6 Luna for high-volume work and GPT-6.1 Terra for visual understanding and computer use. GPT-6.2 Astra, GPT-6 Astra, and GPT-6.1 Sol are previous-generation models and the fallbacks while the newer models reach accounts. Codex's model list labels GPT-6 Sol and the GPT-5.6 family (Sol, Terra, Luna) legacy; GPT-5.5 and GPT-5.2 are held over in this registry as legacy ids. They fit an agentic SDLC cleanly: plan and review on GPT-6.3 Astra, implement day-to-day on GPT-6.2 Sol, and run bulk work on GPT-6 Luna. Effort `medium` recommended for every model on 2026-12-22. Refreshed 2026-12-14 from Codex's model list, OpenAI's GPT-6.3 Astra model page and API changelog, and a live probe under a ChatGPT Pro sign-in, where GPT-6.3 Astra answered (the 6.2 models answered on 2026-11-27). Prices, context sizes, and release dates for GPT-6.2 Astra, GPT-6.2 Sol, and GPT-6.1 Terra are not recorded here yet; see OpenAI's pricing page.

## Models

### GPT-6.3 Astra (gpt-6.3-astra) - frontier

OpenAI's model page calls it "our flagship model for your hardest projects": "a reasoning model for complex coding, visual design, and research" that "can follow your project's conventions, check its work, and try a different approach when a check fails". Codex's model list calls it "our most capable and intuitive model" and makes it the default (Codex CLI 0.177.3). Released 2026-12-11 in the Responses API and Chat Completions; knowledge cutoff 2026-05-18. It replaces GPT-6.2 Astra as the judgment model. Reasoning effort `low` through `max`; Codex adds `ultra` and `persistent`. Persistent reasoning (beta, Responses API only) gives it up to 24 hours per turn: set `reasoning.experimental.persistent.deadline` to `"24h"`, add the hosted `clock` tool, and leave effort unset; it can raise token use and cost. 1.05M-token context (922K max input) in the API, 272K by default in Codex; 128K max output. $8 / $40 per million input/output tokens standard, cached input $0.40, cache writes $10 (30 minutes) or $20 (12 hours). Over 272K input tokens the whole request costs $16 / $60 (cached $0.80, cache writes $20 or $40). Batch is half price, fast mode double; no Ultrafast. On ChatGPT plans, Plus and Pro both offer it, and Pro has more effort options. Answered a probe in Codex CLI under a ChatGPT Pro sign-in on 2026-12-14, billed to the plan rather than per token. Recommended roles: planning, plan-check, and review.

### GPT-6.2 Astra (gpt-6.2-astra) - frontier

Previous generation; Codex's model list now calls it the "previous generation model for complex coding and professional work", and GPT-6.3 Astra takes its role. Use it as the fallback for planning, plan-check, and review where GPT-6.3 Astra has not reached the account. Until 2026-12-14, when this registry moved the role to GPT-6.3 Astra, OpenAI called it "our most capable model for complex coding and professional work"; it replaced GPT-6 Astra on 2026-11-27. For prices, see OpenAI's pricing page. Answered a probe in Codex CLI under a ChatGPT Pro sign-in on 2026-11-27. Recommended roles: planning, plan-check, and review, as the fallback.

### GPT-6.2 Sol (gpt-6.2-sol) - mid

OpenAI describes it as the "fast, go-to model for coding and everyday work". Codex listed it first from 2026-11-27 until GPT-6.3 Astra took the top place on 2026-12-14. It replaces GPT-6.1 Sol as the default day-to-day coding model and covers review on lower-stakes diffs where a full Astra pass is not warranted. For prices, see OpenAI's pricing page. Answered a probe in Codex CLI under a ChatGPT Pro sign-in on 2026-11-27. Recommended roles: coding and review.

### GPT-6.1 Terra (gpt-6.1-terra) - mid

OpenAI describes it as an "efficient model that excels at visual understanding and computer use". Use it for work that reads screenshots or drives a user interface. For prices, see OpenAI's pricing page. Recommended role: coding, for visual and computer-use tasks.

### GPT-6 Astra (gpt-6-astra) - frontier

Previous generation; Codex's model list calls it the "previous generation model for complex coding and professional work". This registry moved its role to GPT-6.2 Astra on 2026-11-27, then to GPT-6.3 Astra on 2026-12-14. Use it as the second fallback for planning, plan-check, and review, only where neither newer Astra model has reached the account. It was OpenAI's flagship from 2026-09-03, built for the hardest end-to-end work, with reasoning effort from `low` up to `max` (no `none`; Codex adds an `ultra` mode that delegates to subagents). 1.05M-token context window, 128K max output, priced at $10 / $50 per million input/output tokens on the standard tier; batch and flex at $5 / $25, fast mode at $20 / $100, and requests over 272K input tokens at $20 / $75. Also available in Codex CLI under a ChatGPT sign-in, where a Pro plan is what heavy use needs and billing is to the plan rather than per token. Recommended roles: planning, plan-check, and review, as the second fallback.

### GPT-6.1 Sol (gpt-6.1-sol) - mid

Previous generation; Codex's model list now calls it the "previous generation model for coding and everyday work", and GPT-6.2 Sol takes its role. Use it as the coding fallback where GPT-6.2 Sol has not reached the account. An upgrade to GPT-6 Sol, released 2026-09-29, that OpenAI describes as near-Astra performance for complex coding, computer use, and professional work at a lower cost. Codex recommends it for complex coding and agentic workflows where it is available. Reasoning effort `low` through `max`, default `medium`; unlike GPT-6 Sol it does not accept `none` or `minimal`. 1.05M-token context (922K max input), 128K max output, $2 / $10 per million tokens standard, the same as GPT-6 Sol, with cached input at $0.10 (half GPT-6 Sol's) and cache writes at $2.50. Prompts over 272K input tokens cost 2x input and 1.5x output; batch and flex run at half price, fast mode at double, and Ultrafast at 6x. Tool calling needs the Responses API; Chat Completions works without tools. Recommended roles: coding and review, as the fallback on accounts that do not yet have GPT-6.2 Sol.

### GPT-6 Sol (gpt-6-sol) - legacy

Codex's model list labels it "legacy model for coding and everyday work". Built for complex coding and agentic workflows; OpenAI describes it as more factually reliable and clearer than GPT-5.6 Sol. GPT-6.1 Sol and then GPT-6.2 Sol replaced it. Reasoning effort `none` through `max`, default `medium`. 1.05M-token context, 128K max output, $2 / $10 per million tokens standard (cached input $0.20; over 272K input tokens at 2x input and 1.5x output; batch and flex at half, fast mode at double). It undercuts GPT-5.6 Terra on output and GPT-5.6 Sol on both sides. Do not route new work to it; keep it only where no newer Sol model has reached the account.

### GPT-6 Luna (gpt-6-luna) - fast

Codex's model list describes it as a "fast and affordable model for easier tasks". It is OpenAI's most efficient model for focused, high-volume tasks: summarization, extraction, classification, transformation, and focused coding. Reasoning effort `none` through `max` (no `ultra`); Codex suggests starting at `high`. 1.05M-token context, 128K max output, $0.10 / $0.50 per million tokens standard, half GPT-5.6 Luna's input price and under half its output price. Recommended role: bulk. Enterprise and Edu workspaces need an administrator to enable it first. GPT-5.6 Luna (legacy) is the fallback.

### GPT-5.6 Sol (gpt-5.6-sol) - legacy

Codex removed it from the model picker for most users on 2026-12-02; from 2026-12-23, Codex switches an affected thread to GPT-6.2 Sol on its next message. The API still lists it. A former frontier model, still a capable reviewer. 1.05M-token context, 128K max output, list $5 / $30 per million tokens (the promotional price ended 2026-11-21). Keep it only for review behind an API key where it already performs well; move new work to GPT-6.3 Astra and GPT-6.2 Sol.

### GPT-5.6 Terra (gpt-5.6-terra) - legacy

Codex removed it from the model picker for most users on 2026-12-02; from 2026-12-23, Codex switches an affected thread to GPT-6.1 Terra on its next message. OpenAI's balanced GPT-5.6 model. 1.05M-token context, 128K max output, $2 / $12 per million tokens. GPT-6.2 Sol takes over its coding role. Keep it only behind an API key where no GPT-6 Sol model has reached the account.

### GPT-5.6 Luna (gpt-5.6-luna) - legacy

Legacy in Codex's model list; the cheapest GPT-5.6 model, built for cost-sensitive, high-volume workloads. 1.05M-token context, 128K max output, $0.20 / $1.20 per million tokens. Keep it only for bulk work where GPT-6 Luna has not reached the account.

### GPT-5.5 (gpt-5.5) - legacy

The flagship before the GPT-5.6 family. It retired from ChatGPT, ChatGPT Work, and Codex on all plans on 2026-10-14; the API keeps serving it, so a stale pin behind a direct API key keeps working. It stays in this registry so usage that still reports it is attributed; do not route new work to it.

### GPT-5.2 (gpt-5.2) - legacy

Previously OpenAI's flagship, superseded by GPT-5.3-Codex, GPT-5.4, GPT-5.5, the GPT-5.6 family, the GPT-6 family, the GPT-6.2 generation, and now GPT-6.3 Astra. Codex sessions signed in through ChatGPT already reject it; only Codex and the API authenticated with a direct API key still serve it, which is why a stale pin does not fail loudly. It stays in this registry because seeded usage telemetry references it; do not route new work to it.

## Governance

- Require a human review gate before merging any change an Astra model (GPT-6.3, GPT-6.2, or GPT-6) produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs); its reasoning depth is strong but not infallible, and the blast radius of an autonomous frontier session is larger than a supervised one.
- Know which route a session is on before running something long: Codex CLI under a ChatGPT sign-in bills to the plan, the same models through the API bill per token.
- Run every OpenAI model at reasoning effort `medium`, and set it explicitly. When a `medium` answer leaves doubt, ask a model from another vendor before you raise effort. This is the maintainers' practice since 2026-12-22, not a vendor rule; Codex suggests `high` for Luna.
- Route bulk, mechanical, and high-volume work to GPT-6 Luna to hold spend down; it is 20x cheaper than GPT-6.1 Sol and 100x cheaper than GPT-6 Astra on output tokens.
- Codex removed GPT-5.6 Sol and GPT-5.6 Terra from the model picker for most users on 2026-12-02. From 2026-12-23 it switches an affected thread on its next message: GPT-5.6 Sol to GPT-6.2 Sol, GPT-5.6 Terra to GPT-6.1 Terra. Move saved Codex settings and scheduled tasks now, so a switch does not change a model under a running job.
- GPT-5.5 retired from ChatGPT, ChatGPT Work, and Codex on all plans on 2026-10-14 (the API keeps it). Migrate workspace defaults, saved settings, custom agents, scheduled tasks, and scripts to GPT-6.2 Sol (paid plans) or GPT-6 Luna (Free and Go), as Codex's migration note directs. GPT-5.4 and GPT-5.4-mini already left Codex under ChatGPT sign-in on 2026-08-31.
- Treat GPT-5.2 as retired for new work: migrate saved configurations, custom agents, and scheduled tasks to GPT-6.2 Sol, or to GPT-6 Luna for the cheapest tier.
- Persistent reasoning lets GPT-6.3 Astra run up to 24 hours on one turn without a person in the loop. Treat a persistent run as high autonomy: give it a budget, and review its result before it merges.
- Routing policy: plan, plan-check, and review on GPT-6.3 Astra; code day-to-day on GPT-6.2 Sol; run bulk and mechanical edits on GPT-6 Luna; send visual-understanding and computer-use tasks to GPT-6.1 Terra. Where a newer model has not reached an account, fall back to the previous generation (GPT-6.2 Astra, then GPT-6 Astra, for judgment; GPT-6.1 Sol for coding). Move new work off the legacy models (GPT-6 Sol and the GPT-5.6 family); GPT-5.6 Sol stays on review only where it already reviews well.

## Access routes

Prices as of 2026-10-24, for the models listed in the table, plus GPT-6.3 Astra as of 2026-12-14. The table does not yet cover GPT-6.2 Astra, GPT-6.2 Sol, or GPT-6.1 Terra; for their prices and plan limits, see OpenAI's pricing page.

| Route | What you pay | Tool | Limits, per the vendor |
|---|---|---|---|
| Plan + vendor CLI | ChatGPT Plus $20/month; Pro $100, $200, or $500/month | Codex CLI (`codex`) under a ChatGPT sign-in | Plus, per five hours: roughly 5-45 local messages on GPT-6 Astra, 15-160 on GPT-6.1 Sol, 15-150 on GPT-6 Sol, 350-3,000 on GPT-6 Luna; weekly limits may also apply. Pro plans currently have no five-hour limit. OpenAI calls these estimates, not fixed limits. |
| Direct API | GPT-6.3 Astra $8 / $40; GPT-6 Astra $10 / $50; GPT-6.1 Sol $2 / $10; GPT-6 Sol $2 / $10; GPT-6 Luna $0.10 / $0.50 per million input/output tokens | Codex CLI with an API key, or any harness | Metered per token. |
| OpenRouter | `openai/gpt-6.3-astra` $8 / $40 (listed 2026-12-11); `openai/gpt-6-astra` $10 / $50; `openai/gpt-6.1-sol` $2 / $10; `openai/gpt-6-sol` $2 / $10; `openai/gpt-6-luna` $0.10 / $0.50 | Any OpenAI-compatible harness | Provider prices can change without notice. |

- When a plan pays for itself, counting output tokens only: Plus at $20 matches 2M GPT-6.1 Sol output tokens a month ($20 / $10 per M). Pro at $100 matches 2M GPT-6 Astra output tokens ($100 / $50 per M), Pro at $200 matches 4M, and Pro at $500 matches 10M. Input tokens push the real break-even earlier.
- Run repo-aware agent work through Codex CLI on a plan for daily use; Astra-heavy review is where the plan saves most, since Astra is OpenAI's highest-priced tier per token (GPT-6.3 Astra at $8 / $40).
- Use a metered key for fast, small, occasional calls, and for any job on an account the GPT-6 rollout has not reached (the API served GPT-6.1 Sol, GPT-6 Sol, and Luna to direct keys as of 2026-10-24).

## Sources

- https://platform.openai.com/docs/models
- https://developers.openai.com/api/docs/models/gpt-6.3-astra (description, context, effort, pricing; retrieved 2026-12-14)
- https://developers.openai.com/api/docs/guides/persistent-reasoning (retrieved 2026-12-14)
- https://platform.openai.com/docs/models/gpt-6-astra
- https://developers.openai.com/api/docs/models/gpt-6.1-sol (reasoning effort, context, pricing; retrieved 2026-10-24)
- https://platform.openai.com/docs/models/gpt-6-sol
- https://platform.openai.com/docs/models/gpt-6-luna
- https://platform.openai.com/docs/models/gpt-5.6-sol
- https://platform.openai.com/docs/models/gpt-5.6-terra
- https://platform.openai.com/docs/models/gpt-5.6-luna
- https://platform.openai.com/docs/models/gpt-5.5
- https://developers.openai.com/api/docs/changelog (2026-09-22 entry: GPT-6 Sol and Luna; 2026-09-29 entry: GPT-6.1 Sol; 2026-12-11 entries: GPT-6.3 Astra and persistent reasoning)
- https://learn.chatgpt.com/docs/changelog (the Codex changelog; `developers.openai.com/codex/changelog` redirects here; 2026-12-11 entry: Codex CLI 0.177.3 makes GPT-6.3 Astra the default)
- https://learn.chatgpt.com/docs/models (the Codex models page; `developers.openai.com/codex/models` redirects here; Plus and Pro access to GPT-6.3 Astra, and the GPT-5.6 Sol and Terra retirement, retrieved 2026-12-14)
- https://openrouter.ai/api/v1/models (`openai/gpt-6.3-astra` price and listing date; retrieved 2026-12-14)
- https://developers.openai.com/codex/models (now redirects to learn.chatgpt.com/docs/models; model list and one-line descriptions, including GPT-6.2 Astra, GPT-6.2 Sol, and GPT-6.1 Terra, re-read from the Codex model cache 2026-11-27, and GPT-6.3 Astra 2026-12-14; recommended models, GPT-5.5 retirement, rollout; GPT-6.1 Sol rollout re-read 2026-10-24)
- https://openrouter.ai/openai/gpt-6-astra (launch pricing and tiers as listed 2026-09)
- docs/roadmap/vendor-guidance-tracking.md (this repo, 2026-09-16, 2026-09-25, 2026-10-24, 2026-11-27, and 2026-12-14 entries on these refreshes)
- https://developers.openai.com/codex/pricing (plans, per-five-hour estimates; retrieved 2026-10-24)
- https://openrouter.ai/api/v1/models (OpenRouter prices; retrieved 2026-10-24)
