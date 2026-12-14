---
targets: [agents]
---
# GPT-6.2 Astra governance (gpt-6.2-astra)

- `gpt-6.3-astra` is the judgment model now; use `gpt-6.2-astra` (previous generation) for planning, plan-checking, and review only where GPT-6.3 Astra has not reached the account.
- Reserve it for judgment rather than volume; send day-to-day coding to `gpt-6.2-sol` and bulk work to `gpt-6-luna`. Check its price on OpenAI's pricing page before running it at scale.
- Know which route a session is on: Codex CLI under a ChatGPT sign-in bills to the plan, the API bills per token.
- Require a human review gate before merging any change Astra produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).

See the OpenAI model guidance page for sources and full governance notes.
