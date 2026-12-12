package watch

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func (e *FollowError) Error() string {
	return fmt.Sprintf("watch %s: %v", e.Path, e.Err)
}

func (e *FollowError) Unwrap() error {
	return e.Err
}

func Follow(ctx context.Context, request FollowRequest) error {
	file, err := os.Open(request.Path)
	if err != nil {
		return &FollowError{Path: request.Path, Err: err}
	}
	defer func() { _ = file.Close() }()
	reader := bufio.NewReaderSize(file, readBufBytes)
	var line []byte
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(line)+len(chunk) <= maxLineBytes {
			line = append(line, chunk...)
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if wait(ctx) != nil {
				return nil
			}
			continue
		case err != nil:
			return &FollowError{Path: request.Path, Err: err}
		}
		if ended := show(request.Out, line); ended {
			return nil
		}
		line = line[:0]
	}
}

func wait(ctx context.Context) error {
	timer := time.NewTimer(pollEvery)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func show(out io.Writer, line []byte) bool {
	events, err := claude.ParseEvents(line)
	if err != nil {
		return false
	}
	for _, event := range events {
		switch e := event.(type) {
		case claude.SaidText:
			for _, part := range strings.Split(e.Text, "\n") {
				_, _ = fmt.Fprintln(out, "  "+safetext.Clip(part, textLineBytes))
			}
		case claude.UsedTool:
			_, _ = fmt.Fprintf(out, "▸ %s  %s\n", e.Name, e.Detail)
		case claude.Ended:
			_, _ = fmt.Fprintln(out, "■ "+ending(e.Result))
			return true
		case claude.OtherEvent:
		}
	}
	return false
}

func ending(result claude.Result) string {
	cost := "cost unknown"
	switch c := result.Cost.(type) {
	case claude.KnownCost:
		cost = "$" + c.Total.String()
	case claude.UnknownCost:
	}
	switch e := result.Exit.(type) {
	case claude.Finished:
		return "finished · " + cost
	case claude.BudgetSpent:
		return "budget spent · " + cost
	case claude.Stopped, claude.TabClosed:
		return "stopped · " + cost
	case claude.Crashed:
		return "crashed: " + safetext.Clip(safetext.Printable(e.Detail), textLineBytes) + " · " + cost
	}
	return cost
}
