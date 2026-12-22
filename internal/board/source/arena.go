package source

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"

	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

var (
	hostPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,252}$`)
	dirPattern  = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]{0,254}$`)
)

func (e *ArenaError) Error() string {
	return fmt.Sprintf("arena %s: %v", e.Step, e.Err)
}

func (e *ArenaError) Unwrap() error {
	return e.Err
}

func (FromTheStart) isCursor() {}
func (AfterEventID) isCursor() {}

func NewArena(host, dir string) (Arena, error) {
	if !hostPattern.MatchString(host) {
		return Arena{}, fmt.Errorf("arena host %q: use an ssh host name or alias", host)
	}
	if !dirPattern.MatchString(dir) {
		return Arena{}, fmt.Errorf("arena dir %q: use a folder path relative to the Arena home", dir)
	}
	return Arena{host: host, dir: dir}, nil
}

func (a Arena) Host() string {
	return a.host
}

func (a Arena) Sync(ctx context.Context, cursor Cursor) (status.Snapshot, error) {
	var merged status.Snapshot
	for range maxPages {
		page, err := a.fetch(ctx, cursor)
		if err != nil {
			return status.Snapshot{}, err
		}
		events := append(merged.Events, page.Events...)
		corrupt := append(merged.Corrupt, page.Corrupt...)
		merged, merged.Events, merged.Corrupt = page, events, corrupt
		if page.Page.State != "partial" {
			return merged, nil
		}
		next, err := id.Parse[id.Event](page.Page.Next)
		if err != nil {
			return status.Snapshot{}, &ArenaError{Step: "page", Err: err}
		}
		cursor = AfterEventID{Event: next}
	}
	return merged, nil
}

func (a Arena) fetch(ctx context.Context, cursor Cursor) (status.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, arenaTimeout)
	defer cancel()
	remote := "cd -- '" + a.dir + "' && beyond status --json"
	if after, isAfter := cursor.(AfterEventID); isAfter {
		remote += " --since " + after.Event.String()
	}
	out, err := proc.Output(ctx, a.ssh(remote, snapshotLimit))
	if _, tooLarge := errors.AsType[*proc.TooLargeError](err); tooLarge {
		return status.Snapshot{}, &ArenaError{Step: "read", Err: err}
	}
	if err != nil {
		return status.Snapshot{}, &ArenaError{Step: "ssh", Err: err}
	}
	var snapshot status.Snapshot
	if err := json.Unmarshal(out, &snapshot, json.RejectUnknownMembers(true)); err != nil {
		return status.Snapshot{}, &ArenaError{Step: "decode", Err: err}
	}
	if snapshot.Version != status.Version {
		return status.Snapshot{}, &ArenaError{Step: "version", Err: fmt.Errorf("arena sends version %d, board reads %d: install the same beyond build on both", snapshot.Version, status.Version)}
	}
	return snapshot, nil
}

// Follow calls handle for each line of the Arena's event stream until ctx ends,
// handle fails or the stream ends.
func (a Arena) Follow(ctx context.Context, handle func(stream.Event) error) error {
	err := proc.Lines(ctx, a.ssh("beyond events", stream.MaxLineBytes), func(line []byte) error {
		event, err := stream.Parse(line)
		if err != nil {
			return &ArenaError{Step: "events", Err: err}
		}
		return handle(event)
	})
	if err == nil {
		err = errors.New("the event stream ended")
	}
	if _, named := errors.AsType[*ArenaError](err); named {
		return err
	}
	return &ArenaError{Step: "events", Err: err}
}

func (a Arena) ssh(remote string, limit int) proc.Request {
	return proc.Request{Binary: "ssh", Args: []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "--", a.host, remote}, Limit: limit}
}
