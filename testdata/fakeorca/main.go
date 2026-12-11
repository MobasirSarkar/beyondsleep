package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	args := strings.Join(os.Args[1:], " ")
	if record := os.Getenv("FAKEORCA_RECORD"); record != "" {
		file, err := os.OpenFile(record, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(file, args)
			_ = file.Close()
		}
	}
	mode := os.Getenv("FAKEORCA_MODE")
	switch {
	case strings.HasPrefix(args, "terminal create") && !listed():
		fmt.Println(`{"ok":false,"error":{"code":"selector_not_found","message":"selector_not_found"}}`)
		os.Exit(1)
	case strings.HasPrefix(args, "repo show"):
		if mode == "new" {
			fmt.Println(`{"ok":false,"error":{"code":"repo_not_found"}}`)
			os.Exit(1)
		}
		fmt.Println(`{"ok":true,"result":{"repo":{"id":"repo-1"}}}`)
	case strings.HasPrefix(args, "repo add"):
		fmt.Println(`{"ok":true,"result":{"repo":{"id":"repo-2"}}}`)
	case strings.HasPrefix(args, "terminal create"):
		switch mode {
		case "bad-handle":
			fmt.Println(`{"ok":true,"result":{"terminal":{"handle":"term_x; rm -rf ~"}}}`)
		case "refuse":
			fmt.Println(`{"ok":false}`)
		case "busy":
			fmt.Println(`{"ok":false,"error":{"code":"runtime_unavailable","message":"Orca is restarting"}}`)
			os.Exit(1)
		default:
			fmt.Println(`{"ok":true,"result":{"terminal":{"handle":"term_abc-1"}}}`)
		}
	default:
		fmt.Println(`{"ok":true,"result":{}}`)
	}
}

// Like Orca, a worktree is known only once the repo's worktrees were listed.
func listed() bool {
	raw, err := os.ReadFile(os.Getenv("FAKEORCA_RECORD"))
	return err == nil && strings.Contains(string(raw), "worktree list")
}
