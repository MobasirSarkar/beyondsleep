package orca

import "regexp"

const outputLimit = 1 << 20

var (
	safeWord   = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)
	safeHandle = regexp.MustCompile(`^term_[A-Za-z0-9-]+$`)
	safeRepoID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

type Viewer struct {
	cli    string
	beyond string
	env    []string
}

type OpenRequest struct {
	Clone    string
	Worktree string
	Title    string
	Log      string
}

type Terminal struct{ handle string }

type ViewError struct {
	Step string
	Err  error
}

type reply struct {
	OK     bool        `json:"ok"`
	Result replyResult `json:"result"`
	Error  replyError  `json:"error"`
}

type replyError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type replyResult struct {
	Repo     replyRepo     `json:"repo"`
	Terminal replyTerminal `json:"terminal"`
}

type replyRepo struct {
	ID string `json:"id"`
}

type replyTerminal struct {
	Handle string `json:"handle"`
}
