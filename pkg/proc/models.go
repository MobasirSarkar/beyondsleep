package proc

import (
	"bytes"
	"time"
)

const (
	maxOutputBytes = 8 << 20
	maxStderrBytes = 8 << 10
	stopGrace      = 10 * time.Second
)

type Request struct {
	Binary string
	Args   []string
	Dir    string
	Env    []string
	Limit  int
}

type TooLargeError struct {
	Binary string
	Limit  int
}

type ExitError struct {
	Binary string
	Args   []string
	Stderr string
	// Stdout is kept for tools that report their errors there, such as Orca's --json.
	Stdout []byte
	Err    error
}

type limitedWriter struct {
	buffer *bytes.Buffer
	limit  int
}
