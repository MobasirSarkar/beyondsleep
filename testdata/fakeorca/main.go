package main

import (
	"fmt"
	"os"
	"strconv"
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
	case strings.HasPrefix(args, "worktree list"):
		if listed() {
			fmt.Printf(`{"ok":true,"result":{"worktrees":[{"path":"/state/other"},{"path":%q}]}}`+"\n", os.Getenv("FAKEORCA_WORKTREE"))
			return
		}
		fmt.Println(`{"ok":true,"result":{"worktrees":[{"path":"/state/other"}]}}`)
	case strings.HasPrefix(args, "terminal send") && mode == "refuse":
		fmt.Println(`{"ok":false,"error":{"code":"terminal_not_found","message":"terminal_not_found"}}`)
		os.Exit(1)
	case strings.HasPrefix(args, "worktree set") && mode == "refuse":
		fmt.Println(`{"ok":false,"error":{"code":"selector_not_found","message":"selector_not_found"}}`)
		os.Exit(1)
	case strings.HasPrefix(args, "account list --agent claude"):
		active := `"41e5dad1-af99-4f5e-b97a-4a8d77e70307"`
		if mode == "system-selected" {
			active = "null"
		}
		fmt.Printf(`{"ok":true,"result":{"accounts":[`+
			`{"id":"0b3e6c1a-2f4d-4a7b-9c8e-1d2f3a4b5c6d","email":"b@x","home":"/home/u/.config/orca/claude-profiles/0b3e6c1a/home"},`+
			`{"id":"41e5dad1-af99-4f5e-b97a-4a8d77e70307","email":"a@x","home":"/home/u/.config/orca/claude-profiles/41e5dad1/home"},`+
			`{"id":"bad id","home":"/x"}],`+
			`"activeAccountId":%s,"systemDefaultHome":"/home/u/.claude"}}`+"\n", active)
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

// Like Orca after a plain git worktree add, the worktree shows up only from
// the FAKEORCA_LIST_AFTER-th list on; "never" keeps it hidden.
func listed() bool {
	after, err := strconv.Atoi(os.Getenv("FAKEORCA_LIST_AFTER"))
	if os.Getenv("FAKEORCA_LIST_AFTER") == "never" {
		return false
	}
	if err != nil {
		after = 1
	}
	raw, err := os.ReadFile(os.Getenv("FAKEORCA_RECORD"))
	return err == nil && strings.Count(string(raw), "worktree list") >= after
}
