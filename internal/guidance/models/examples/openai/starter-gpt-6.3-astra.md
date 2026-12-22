---
targets: [agents]
---
# GPT-6.3 Astra governance (gpt-6.3-astra)

- Use `gpt-6.3-astra` for planning, plan-checking, and reviewing multi-file changes, and for decisions where a missed finding is expensive. OpenAI calls it its flagship model for complex coding, visual design, and research.
- Run it at reasoning effort `medium` and set that explicitly. When a `medium` answer leaves doubt, ask a model from another vendor before you raise effort.
- Reserve it for judgment rather than volume; send day-to-day coding to `gpt-6.2-sol` and bulk work to `gpt-6-luna`. Its API price doubles input and raises output by half over 272K input tokens; the OpenAI guidance page has the figures.
- If Codex under a ChatGPT sign-in does not offer it, use `gpt-6.2-astra` until it reaches the account.
- Know which route a session is on: Codex CLI under a ChatGPT sign-in bills to the plan, the API bills per token.
- Treat a persistent-reasoning run (up to 24 hours on one turn) as high autonomy. Give it a budget before it starts.
- Require a human review gate before merging any change Astra produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).

See the OpenAI model guidance page for sources and full governance notes.
