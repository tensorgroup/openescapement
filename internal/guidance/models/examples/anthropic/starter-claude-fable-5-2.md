---
targets: [claude, agents]
---
# Claude Fable 5.2 governance (claude-fable-5-2)

- Hold `claude-fable-5-2` in reserve. It costs twice as much as `claude-opus-5-6` per token, and its default effort is `high`.
- Run `claude-fable-5-2` at effort `medium` and set it explicitly, because the vendor default is `high`. Raise effort only for a stated need that a `medium` second opinion did not settle. Record the reason.
- Escalate to it only when a person asks for it, when the task is very hard or very high-stakes, when the work is stuck after a failed first fix, or when a `medium` answer from another model leaves doubt. Ask it one clear question, and do that before you raise effort.
- Configure `claude-opus-5-6` as its fallback for work its safety classifiers decline. Both models require 30-day data retention unless the organization is eligible for zero data retention.
- Return to `claude-opus-5-6` when the escalated task is done.
- Require a human review gate before merging any change Fable 5.2 produced with high autonomy (broad file access, destructive commands, or unsupervised multi-step runs).

See the Anthropic model guidance page for sources and full governance notes.
