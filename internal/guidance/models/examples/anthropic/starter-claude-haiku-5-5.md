---
targets: [claude, agents]
---
# Claude Haiku 5.5 governance (claude-haiku-5-5)

- Route bulk, mechanical, and high-volume work to `claude-haiku-5-5`: classification, routing, extraction, mechanical edits, and simple agentic subtasks run at scale.
- Keep each prompt at 100,000 tokens or fewer. Above that, the price per token is five times higher.
- Send day-to-day coding to `claude-sonnet-5-6` and planning or review to `claude-opus-5-6`.
- Moving a pin from `claude-haiku-4-5`: the same text counts as about 30 percent more tokens, and `temperature`, `top_p`, and `top_k` must be omitted.

See the Anthropic model guidance page for sources and full governance notes.
