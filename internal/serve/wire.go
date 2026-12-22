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

func (e *RemoteError) Error() string {
	return "beyond serve: " + e.Message
}

func Send(ctx context.Context, socketPath string, request Request) (Response, error) {
	conn, err := dial(ctx, socketPath, request)
	if err != nil {
		return Response{}, err
	}
	defer func() { _ = conn.Close() }()
	var response Response
	if err := Read(conn, &response); err != nil {
		return Response{}, err
	}
	if response.Status != StatusOK {
		return response, &RemoteError{Message: response.Message}
	}
	return response, nil
}

func dial(ctx context.Context, socketPath string, request Request) (net.Conn, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("connect to beyond serve at %s: %w", socketPath, err)
	}
	if err := ask(conn, request); err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return conn, nil
}

func ask(conn net.Conn, request Request) error {
	if err := conn.SetDeadline(time.Now().Add(Deadline)); err != nil {
		return err
	}
	if err := json.MarshalWrite(conn, request); err != nil {
		return err
	}
	if unix, isUnix := conn.(*net.UnixConn); isUnix {
		return unix.CloseWrite()
	}
	return nil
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
