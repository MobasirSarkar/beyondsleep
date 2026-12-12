package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

func main() {
	if settings, inTab := flagValue("--settings"); inTab {
		playInTab(settings)
		return
	}
	prompt, _ := io.ReadAll(os.Stdin)
	if record := os.Getenv("FAKECLAUDE_RECORD"); record != "" {
		_ = os.WriteFile(record, []byte(strings.Join(os.Args[1:], "\n")+"\n--stdin--\n"+string(prompt)+"\n--env--\n"+strings.Join(os.Environ(), "\n")), 0o600)
	}
	fmt.Println(`{"type":"system","subtype":"init","session_id":"x"}`)
	switch mode := os.Getenv("FAKECLAUDE_MODE"); {
	case mode == "success":
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":1.255,"result":"done"}`)
	case mode == "chatty":
		fmt.Println(`{"type":"assistant","message":{"content":[{"type":"text","text":"Reading the plan"},{"type":"tool_use","name":"Bash","input":{"command":"mix test\nsecond line"}}]}}`)
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":1.255}`)
	case mode == "type-last":
		fmt.Println(`{"duration_api_ms":3957,"stop_reason":"end_turn","is_error":false,"total_cost_usd":1.255,"subtype":"success","nested":{"type":"result"},"type":"result"}`)
	case mode == "budget":
		fmt.Println(`{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":20.01}`)
	case mode == "crash":
		fmt.Fprintln(os.Stderr, "boom")
		os.Exit(3)
	case mode == "exit-after-success":
		fmt.Println(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.5}`)
		os.Exit(2)
	case strings.HasPrefix(mode, "structured:"):
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1,"structured_output":%s}`+"\n", strings.TrimPrefix(mode, "structured:"))
	case mode == "noisy":
		fmt.Printf(`{"type":"assistant","message":{"content":"%s"}}`+"\n", strings.Repeat("x", 10<<20))
		fmt.Println("warning: not json")
		fmt.Print(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":1.255}`)
	case mode == "huge-result":
		fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"total_cost_usd":1,"result":"%s"}`+"\n", strings.Repeat("x", 5<<20))
	case mode == "stderr-flood":
		fmt.Fprint(os.Stderr, strings.Repeat("noise ", 20000)+"boom at the end")
		os.Exit(3)
	case mode == "hang":
		child := exec.Command("setsid", "sh", "-c", `cut -d" " -f4 /proc/self/stat > "$0"; exec sleep 300`, os.Getenv("FAKECLAUDE_CHILD_PID"))
		_ = child.Start()
		time.Sleep(300 * time.Second)
	}
}

// playInTab acts like interactive Claude Code: it runs its status line with a
// cost, and for a resumed session also its Stop hook, the way Claude runs
// them, then waits until the tab closes.
func playInTab(raw string) {
	var settings struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
		Hooks struct {
			Stop []struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"Stop"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		os.Exit(4)
	}
	closing := make(chan os.Signal, 1)
	signal.Notify(closing, syscall.SIGTERM)
	hook(settings.StatusLine.Command, `{"session_id":"x","cost":{"total_cost_usd":0.75}}`)
	if _, resumed := flagValue("--resume"); resumed {
		hook(settings.Hooks.Stop[0].Hooks[0].Command, `{"hook_event_name":"Stop"}`)
	}
	<-closing
}

func hook(command, input string) {
	run := exec.Command("sh", "-c", command)
	run.Stdin = strings.NewReader(input)
	run.Stdout = os.Stdout
	run.Stderr = os.Stderr
	_ = run.Run()
}

func flagValue(name string) (string, bool) {
	at := slices.Index(os.Args, name)
	if at < 0 || at+1 >= len(os.Args) {
		return "", false
	}
	return os.Args[at+1], true
}
