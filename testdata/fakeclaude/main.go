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
	case mode == "hang":
		child := exec.Command("sleep", "300")
		_ = child.Start()
		if pidFile := os.Getenv("FAKECLAUDE_CHILD_PID"); pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(fmt.Sprint(child.Process.Pid)), 0o600)
		}
		time.Sleep(300 * time.Second)
	}
}
