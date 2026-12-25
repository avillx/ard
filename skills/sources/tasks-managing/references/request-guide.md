## Request

A request is an exhaustive prompt that gives the agent full context to
successfully complete the task while working autonomously.

Guides:
- Agents receive this request with a clean context. You should describe
  all details exhaustively.
- Use English in the prompt. If the agent should use another language,
  mention it explicitly, e.g. `use Spanish in docs`. Do not specify a
  language if the agent only performs a silent automatic process and
  shouldn't contact the user or work with documents in a non-English
  language.
- When it fits, tell the recipient to use a skill (e.g.
  `use [code](.../SKILL.md)`).
- Agents in these invocations work autonomously and, without special
  tools and skills, cannot contact anyone else. Do not require the agent
  to contact the user before you're sure it can do so.
- Do not demand something from the agent if you're not sure the agent can
  reach that goal.
- If the task is repetitive and too complex (5+ tool calls), consider
  creating a separate skill, and make the request a thin hint to use that
  skill, with only the necessary details in the request.
- Think about the recipient's capabilities. It runs on the same system as
  you and has access to `mcp`, `memory`, `logs`, `models`, `secrets`, and
  `tasks`. Feel free to instruct it to use its full capabilities.

Struct:
- `task` - what the agent should do.
- `details` - details the agent should know about the task.
- `failure mode` - how the agent should report if it has issues: to the
  user, or by creating a report file.
- `verification` - how the agent can verify the task is completed or has
  failed.
- `steps` *optional* - if the task is complex, create a multi-step
  workflow.
- `guard rails` *optional* - agents sometimes try to find a hacky way to
  do something, or do things nobody asked for. If the task domain implies
  the agent might attempt more than required, caution the agent to do
  only what it should.
- `skill` *optional* - you can mention several skills to quickly give the
  agent context.


## User-contact

If a skill implies contacting the user, make sure this is actually
possible for the agent. Being in a session with the user right now
doesn't mean an agent woken up autonomously (e.g. by the scheduler) has
the same capability. The only way to contact the user is through MCP
servers with that capability, or special tools/skills that let the agent
create a communication channel with the user by itself.
If you not sure, call agent as sub agent and ask it directly.
