package main

import (
	"errors"
	"testing"
)

func TestBoardListensOnLoopbackOnly(t *testing.T) {
	for address, allowed := range map[string]bool{
		"127.0.0.1:7777": true, "localhost:7777": true, "[::1]:7777": true, "127.0.0.2:7777": true,
		"0.0.0.0:7777": false, "[::]:7777": false, "192.168.1.5:7777": false, "example.com:7777": false, "7777": false,
	} {
		if err := checkLoopback(address); (err == nil) != allowed {
			t.Errorf("%s: allowed %v, err %v", address, allowed, err)
		}
	}
	err := run(t.Context(), []string{"board", "--listen", "0.0.0.0:7777"}, nil)
	if _, usage := errors.AsType[*UsageError](err); !usage {
		t.Fatalf("a public address is a usage error: %v", err)
	}
}
