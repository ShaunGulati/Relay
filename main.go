// relay routes prompts to local AI CLIs and hands tasks to cloud agents. Stdlib only.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed AGENTS.md
var rules string

var model = env("RELAY_MODEL", "claude")

// Default async hooks; override with RELAY_<AGENT>_SEND / RELAY_<AGENT>_CHECK.
const inbox = `cd "${RELAY_INBOX:-$HOME/agent-inbox}" && `
const inboxSend = inbox + `mkdir -p tasks && cat > tasks/$RELAY_ID.md && git add tasks && git commit -qm "relay: $RELAY_ID" && git push -q`
const inboxCheck = inbox + `git pull -q --ff-only && cat results/$RELAY_ID.md 2>/dev/null`

var hooks = map[string]string{
	"DUET_SEND":     inboxSend,
	"DUET_CHECK":    inboxCheck,
	"MUSE_SEND":     inboxSend,
	"MUSE_CHECK":    inboxCheck,
	"GROKBOT_SEND":  `curl -sf -H 'Content-Type: application/json' -d "$RELAY_JSON" "${RELAY_GROKBOT_URL:?set RELAY_GROKBOT_URL}"`,
	"GROKBOT_CHECK": inboxCheck,
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 || !isTTY() {
		line := strings.Join(os.Args[1:], " ")
		if line == "" {
			b, _ := io.ReadAll(os.Stdin)
			line = string(b)
		}
		if err := run(strings.TrimSpace(line)); err != nil {
			fmt.Fprintln(os.Stderr, "relay:", err)
			os.Exit(1)
		}
		return
	}
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(nil, 1<<20)
	for fmt.Print("relay> "); s.Scan(); fmt.Print("relay> ") {
		line := strings.TrimSpace(s.Text())
		if line == "/exit" {
			return
		}
		if err := run(line); line != "" && err != nil {
			fmt.Fprintln(os.Stderr, "relay:", err)
		}
	}
	fmt.Println()
}

func isTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func run(line string) error {
	cmd, p := model, line
	if strings.HasPrefix(line, "/") {
		cmd, p, _ = strings.Cut(line[1:], " ")
		p = strings.TrimSpace(p)
	}
	switch {
	case cmd == "model":
		if p != "" {
			model = p
		}
		fmt.Println(model)
		return nil
	case cmd == "status":
		return status(p)
	case p == "":
		return errors.New("empty prompt")
	case cmd == "claude":
		return cli(env("RELAY_CLAUDE_CMD", "claude -p"), "--append-system-prompt", rules, p)
	case cmd == "grok":
		args := []string{rules + "\n\n" + p}
		if m := os.Getenv("RELAY_GROK_MODEL"); m != "" {
			args = append([]string{"-m", m}, args...)
		}
		return cli(env("RELAY_GROK_CMD", "grok-build -p --output-format text"), args...)
	case cmd == "local" || strings.HasPrefix(cmd, "local:"):
		return local(strings.TrimPrefix(cmd[5:], ":"), p)
	case cmd == "duet" || cmd == "grokbot" || cmd == "muse":
		return dispatch(cmd, p)
	}
	return fmt.Errorf("unknown command /%s (try /claude /grok /local[:model] /model /duet /grokbot /muse /status)", cmd)
}

// cli runs a command line (split on spaces) with args appended, streaming its output.
func cli(cmdline string, args ...string) error {
	f := strings.Fields(cmdline)
	c := exec.Command(f[0], append(f[1:], args...)...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

func local(m, p string) error {
	if m == "" {
		m = env("RELAY_LOCAL_MODEL", "llama3.2")
	}
	host := env("OLLAMA_HOST", "http://localhost:11434")
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	body, _ := json.Marshal(map[string]any{"model": m, "prompt": p, "system": rules, "stream": false})
	resp, err := http.Post(host+"/api/generate", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r struct{ Response, Error string }
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return err
	}
	if r.Error != "" {
		return errors.New(r.Error)
	}
	fmt.Println(r.Response)
	return nil
}

func hook(agent, kind string) (string, error) {
	k := strings.ToUpper(agent) + "_" + kind
	if s := env("RELAY_"+k, hooks[k]); s != "" {
		return s, nil
	}
	return "", fmt.Errorf("set RELAY_%s", k)
}

func shell(script, stdin string, vars ...string) ([]byte, error) {
	c := exec.Command("sh", "-c", script)
	c.Env = append(os.Environ(), vars...)
	c.Stdin, c.Stderr = strings.NewReader(stdin), os.Stderr
	return c.Output()
}

func ledger() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".relay", "tasks.tsv")
}

func dispatch(agent, task string) error {
	script, err := hook(agent, "SEND")
	if err != nil {
		return err
	}
	id := agent + "-" + time.Now().Format("20060102-150405")
	brief := fmt.Sprintf("# Task %s\n\n%s\n\n---\n%s", id, task, rules)
	j, _ := json.Marshal(map[string]string{"id": id, "text": brief})
	if _, err := shell(script, brief, "RELAY_ID="+id, "RELAY_TASK="+task, "RELAY_JSON="+string(j)); err != nil {
		return fmt.Errorf("%s send failed: %w", agent, err)
	}
	os.MkdirAll(filepath.Dir(ledger()), 0o755)
	f, err := os.OpenFile(ledger(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t%s\t%.60s\n", id, agent, time.Now().Format(time.RFC3339), strings.Join(strings.Fields(task), " "))
	fmt.Println(id)
	return nil
}

// status lists all tasks, or prints one task's result. A task is done when its CHECK hook prints anything.
func status(id string) error {
	b, err := os.ReadFile(ledger())
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.SplitN(l, "\t", 4)
		if len(f) < 4 || id != "" && f[0] != id {
			continue
		}
		out, state := "", "pending"
		if script, err := hook(f[1], "CHECK"); err == nil {
			o, _ := shell(script, "", "RELAY_ID="+f[0])
			if out = strings.TrimSpace(string(o)); out != "" {
				state = "done"
			}
		}
		if id != "" {
			if out == "" {
				out = state
			}
			fmt.Println(out)
			return nil
		}
		t, _ := time.Parse(time.RFC3339, f[2])
		fmt.Printf("%s  %-7s  %8s  %-7s  %s\n", f[0], f[1], time.Since(t).Round(time.Second), state, f[3])
	}
	if id != "" {
		return fmt.Errorf("no task %s", id)
	}
	return nil
}
