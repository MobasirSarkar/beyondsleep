package serve

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/sandbox"
	"github.com/MobasirSarkar/beyondsleep/internal/wire"
)

const (
	helperClientEnv = "SERVE_TEST_CLIENT"
	helperServerEnv = "SERVE_TEST_SERVER"
	helperSocketEnv = "SERVE_TEST_SOCKET"
	helperFloodEnv  = "SERVE_TEST_FLOOD"
	helperFileLimit = 64
	floodSize       = 200
)

func runFloodHelper() int {
	var dialer net.Dialer
	var held []net.Conn
	for range floodSize {
		conn, err := dialer.DialContext(context.Background(), "unix", os.Getenv(helperSocketEnv))
		if err != nil {
			break
		}
		held = append(held, conn)
	}
	fmt.Println("holding", len(held))
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	for _, conn := range held {
		_ = conn.Close()
	}
	return 0
}

func runClientHelper() int {
	var request wire.Request
	if err := json.Unmarshal([]byte(os.Getenv(helperClientEnv)), &request); err != nil {
		return 3
	}
	fmt.Println("ready")
	if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
		return 3
	}
	response, err := wire.Send(context.Background(), os.Getenv(helperSocketEnv), request)
	if err != nil {
		fmt.Println("refused:", err)
		return 0
	}
	fmt.Println("ok:", response.Message)
	return 0
}

func runServerHelper() int {
	limit := syscall.Rlimit{Cur: helperFileLimit, Max: helperFileLimit}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return 3
	}
	server := New(Dependencies{SocketPath: os.Getenv(helperSocketEnv), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := server.ServeSocket(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type sandboxedClient struct {
	cmd       *exec.Cmd
	namespace sandbox.Namespace
	stdin     io.WriteCloser
	stdout    *bufio.Reader
}

func startSandboxedClient(t *testing.T, socketPath string, request wire.Request) sandboxedClient {
	t.Helper()
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), helperClientEnv + "=" + string(raw), helperSocketEnv + "=" + socketPath}
	cmd.SysProcAttr = sandbox.Attr()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	stdout := bufio.NewReader(stdoutPipe)
	if line, err := stdout.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("client helper: %q, %v", line, err)
	}
	namespace, err := sandbox.Of(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	return sandboxedClient{cmd: cmd, namespace: namespace, stdin: stdin, stdout: stdout}
}

func (c sandboxedClient) send(t *testing.T) string {
	t.Helper()
	if _, err := io.WriteString(c.stdin, "go\n"); err != nil {
		t.Fatal(err)
	}
	line, err := c.stdout.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(line)
}
