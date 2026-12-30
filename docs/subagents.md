# Subagents

An agent can delegate work to **another profile** with the `sub_agent` tool (a part of the `agent` tool server, see [tools.md](tools.md)). This is useful when the task fits another profile's capabilities better — a different model, a different toolset — or simply to keep the current context clean for long, multi-step work.


## How a delegation works

| Step | Behaviour |
|------|-----------|
| Call | The calling agent invokes `sub_agent` with a request text and either a target `profile_id` or an existing `session_id` |
| Fresh session | With `profile_id`, the system starts a **fresh session** for the target profile. The target is stateless: it sees only the request, not the caller's conversation |
| Existing session | With `session_id`, the request continues an already existing subagent session |
| TODOs | The caller can pass a list of mandatory sequential todos the subagent must follow |
| Result | The target works with its own tools and returns its final answer, which the caller receives as the tool result |
| Timeout | Each call has a generous 10-minute deadline |

Delegated runs do not produce activity journal entries — they are private between the caller and the target.


## Exhaustive requests

There is no depth limit on delegation chains, but the same principle applies at every level: the request should be **exhaustive** — include the task, the relevant context and the expected result, because the target cannot ask follow-up questions about your conversation. If the target asks for clarification, resend the full request with the clarification added.

If the target profile does not exist, the call fails with an error the calling agent sees and can handle.


## When to delegate

| Situation | Why delegate |
|-----------|--------------|
| The task needs capabilities of another profile | Its model, its tool servers |
| The task would take many tool calls | Delegating to a fresh instance keeps the parent conversation lean |
| The task is a natural sub-job | Clear input and output |
