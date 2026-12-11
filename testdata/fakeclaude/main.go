package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

func main() {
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
