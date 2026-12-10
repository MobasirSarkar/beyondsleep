package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/board/web"
)

const (
	commandBoard       = "board"
	defaultBoardConfig = "board.yaml"
	defaultListen      = "127.0.0.1:7777"
	shutdownGrace      = 5 * time.Second
)

func boardCommand(ctx context.Context, args []string, out io.Writer) error {
	var configPath, listen string
	if _, err := parseFlags(commandBoard, args, func(flags *flag.FlagSet) {
		flags.StringVar(&configPath, "config", defaultBoardConfig, "path to board.yaml")
		flags.StringVar(&listen, "listen", defaultListen, "loopback address to serve on")
	}); err != nil {
		return err
	}
	if err := checkLoopback(listen); err != nil {
		return &UsageError{Message: err.Error()}
	}
	raw, err := readLimited(configPath, maxConfigBytes)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	settings, err := board.ParseConfig(raw, home)
	if err != nil {
		return err
	}
	renderer, err := ui.NewRenderer()
	if err != nil {
		return err
	}
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", listen)
	if err != nil {
		return err
	}
	feed := board.NewFeed(settings.Arena, time.Now)
	group, groupCtx := errgroup.WithContext(ctx)
	server := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return groupCtx },
		Handler:           web.New(web.Options{Renderer: renderer, Clock: time.Now, Config: settings, Feed: feed}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	if _, err := fmt.Fprintf(out, "board on http://%s\n", listener.Addr()); err != nil {
		_ = listener.Close()
		return err
	}
	group.Go(func() error {
		feed.Run(groupCtx, settings.Refresh)
		return nil
	})
	group.Go(func() error {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	group.Go(func() error {
		<-groupCtx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(groupCtx), shutdownGrace)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	})
	return group.Wait()
}

func checkLoopback(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("board: --listen %q: %w", address, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("board: --listen %q: the board serves laptop files, so it listens on a loopback address only", address)
}
