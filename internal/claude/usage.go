package claude

import (
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

const (
	usageLimitError   = "usage_limit_reached"
	transcriptTailCap = 256 << 10
	// A limit with no reset time is retried after this long.
	unknownResetWait = time.Hour
)

//sumtype:decl
type Usage interface{ isUsage() }

type UsageLeft struct{}

// UsageLimitReached means the session's last reply was the account's usage
// limit, which lifts at Until.
type UsageLimitReached struct{ Until time.Time }

func (UsageLeft) isUsage()         {}
func (UsageLimitReached) isUsage() {}

type transcriptLine struct {
	Type           string             `json:"type"`
	Timestamp      time.Time          `json:"timestamp"`
	APIError       string             `json:"apiError"`
	APIErrorParams transcriptLimitRef `json:"apiErrorParams"`
}

type transcriptLimitRef struct {
	RateLimitInfo transcriptResets `json:"rate_limit_info"`
}

type transcriptResets struct {
	ResetsAt int64 `json:"resetsAt"`
}

// TranscriptPath is where Claude Code keeps a session's transcript: under its
// config home, in a folder named for the working folder.
func TranscriptPath(home, dir string, session id.Session) string {
	folder := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
	return filepath.Join(home, "projects", folder, session.String()+".jsonl")
}

// ReadUsage tells whether the session stopped on a usage limit after since.
// A missing transcript means the session never replied, so it hit no limit.
func ReadUsage(path string, since time.Time) (Usage, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return UsageLeft{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(filepath.Base(path))
	if errors.Is(err, fs.ErrNotExist) {
		return UsageLeft{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	offset := max(info.Size()-transcriptTailCap, 0)
	tail, err := io.ReadAll(io.NewSectionReader(file, offset, info.Size()-offset))
	if err != nil {
		return nil, err
	}
	return UsageOf(tail, since), nil
}

// UsageOf reads the last assistant line of a transcript tail. Lines it cannot
// parse, such as a first line cut by the tail, are skipped.
func UsageOf(tail []byte, since time.Time) Usage {
	lines := strings.Split(string(tail), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		var line transcriptLine
		if json.Unmarshal([]byte(lines[index]), &line) != nil || line.Type != "assistant" {
			continue
		}
		if line.APIError != usageLimitError || line.Timestamp.Before(since) {
			return UsageLeft{}
		}
		if resets := line.APIErrorParams.RateLimitInfo.ResetsAt; resets > 0 {
			return UsageLimitReached{Until: time.Unix(resets, 0).UTC()}
		}
		return UsageLimitReached{Until: line.Timestamp.Add(unknownResetWait).UTC()}
	}
	return UsageLeft{}
}
