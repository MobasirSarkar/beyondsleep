package serve

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

type Request struct {
	Kind    string `json:"kind"`
	Slug    string `json:"slug,omitzero"`
	File    string `json:"file,omitzero"`
	Token   string `json:"token,omitzero"`
	Problem string `json:"problem,omitzero"`
}

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type RemoteError struct{ Message string }

func (e *RemoteError) Error() string {
	return "beyond serve: " + e.Message
}

const (
	KindStart = "start"
	KindBug   = "bug"
	StatusOK  = "ok"
	StatusErr = "error"

	MaxMessageBytes = 256 << 10
	Deadline        = 10 * time.Second
)

func Send(ctx context.Context, socketPath string, request Request) (Response, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return Response{}, fmt.Errorf("connect to beyond serve at %s: %w", socketPath, err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(Deadline)); err != nil {
		return Response{}, err
	}
	if err := json.MarshalWrite(conn, request); err != nil {
		return Response{}, err
	}
	if unix, isUnix := conn.(*net.UnixConn); isUnix {
		if err := unix.CloseWrite(); err != nil {
			return Response{}, err
		}
	}
	var response Response
	if err := Read(conn, &response); err != nil {
		return Response{}, err
	}
	if response.Status != StatusOK {
		return response, &RemoteError{Message: response.Message}
	}
	return response, nil
}

func Read(source io.Reader, into any) error {
	decoder := jsontext.NewDecoder(io.LimitReader(source, MaxMessageBytes))
	if err := json.UnmarshalDecode(decoder, into, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if _, err := decoder.ReadValue(); !errors.Is(err, io.EOF) {
		return errors.New("wire: send exactly one JSON value")
	}
	return nil
}
