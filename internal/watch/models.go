package watch

import (
	"io"
	"time"
)

const (
	pollEvery     = 500 * time.Millisecond
	maxLineBytes  = 4 << 20
	readBufBytes  = 64 << 10
	textLineBytes = 400
)

type FollowRequest struct {
	Path string
	Out  io.Writer
}

type FollowError struct {
	Path string
	Err  error
}
