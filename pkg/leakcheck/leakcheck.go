package leakcheck

import (
	"bytes"
	"fmt"
	"os"
	"runtime/pprof"
	"testing"
)

func Main(m *testing.M) int {
	code := m.Run()
	if code != 0 {
		return code
	}
	leaks, err := report()
	if err != nil {
		fmt.Fprintln(os.Stderr, "leakcheck:", err)
		return 1
	}
	if leaks != "" {
		fmt.Fprintln(os.Stderr, "leakcheck: leaked goroutines:\n"+leaks)
		return 1
	}
	return 0
}

func report() (string, error) {
	profile := pprof.Lookup("goroutineleak")
	var out bytes.Buffer
	if err := profile.WriteTo(&out, 1); err != nil {
		return "", err
	}
	if profile.Count() == 0 {
		return "", nil
	}
	return out.String(), nil
}
