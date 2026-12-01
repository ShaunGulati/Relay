# Rules

- Write the least amount of code possible.
- Prefer deleting code and making it leaner over adding code.
- Never create new files unless strictly necessary.
- No new dependencies or abstractions unless strictly necessary.

# Relay tasks

Tasks from relay arrive as `tasks/<id>.md` in the `ShaunGulati/agent-inbox` repo, as a webhook payload `{"id","text"}`, or by email with subject `[relay <id>]`.
Write your final answer to `results/<id>.md` in agent-inbox and push. For email, reply and keep the subject.
