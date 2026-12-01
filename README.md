# relay

One Go binary (stdlib only) that sends prompts to your logged-in AI CLIs and hands long tasks to cloud agents. Rules in `AGENTS.md` are built in and sent with every call.

```
go build -o relay .
relay                      # interactive
relay "explain this diff"  # one-shot, default backend
relay /grok "hi"           # one-shot, specific backend
git diff | relay           # prompt from stdin
```

| Command | Does |
|---|---|
| `/claude`, `/grok`, `/local[:model] <prompt>` | ask now (`claude -p`, `grok-build -p`, Ollama) |
| `/model [claude\|grok\|local:NAME]` | set/show the backend for plain input |
| `/duet`, `/grokbot`, `/muse <task>` | hand off, prints a task id |
| `/status [id]` | list tasks, or print one task's result |

| Env var | Default |
|---|---|
| `RELAY_MODEL` | `claude` |
| `RELAY_CLAUDE_CMD` / `RELAY_GROK_CMD` | `claude -p` / `grok-build -p --output-format text` |
| `RELAY_GROK_MODEL` | unset (adds `-m`) |
| `RELAY_LOCAL_MODEL`, `OLLAMA_HOST` | `llama3.2`, `http://localhost:11434` |
| `RELAY_INBOX` | `~/agent-inbox` (clone of `ShaunGulati/agent-inbox`) |
| `RELAY_GROKBOT_URL` | a Grok Bot routine webhook URL |
| `RELAY_<AGENT>_SEND` / `_CHECK` | shell commands; override any agent |

Handoffs: `SEND` runs with the brief on stdin and `$RELAY_ID`, `$RELAY_TASK`, `$RELAY_JSON` set. `CHECK` runs with `$RELAY_ID`; any output means done, and that output is the result. Duet and Grok Bot get tasks via `agent-inbox` (`tasks/<id>.md` / webhook) and reply in `results/<id>.md`. Muse has no default: set `RELAY_MUSE_SEND` (e.g. a mail command sending to Muse's address) and `RELAY_MUSE_CHECK` (prints the reply body). Tasks are logged in `~/.relay/tasks.tsv`.

Setup: `git clone git@github.com:ShaunGulati/agent-inbox ~/agent-inbox`, set `RELAY_GROKBOT_URL`, and tell Duet and Grok Bot to watch `agent-inbox/tasks/` and write to `results/`.
