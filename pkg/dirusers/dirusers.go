// Package dirusers finds processes that work inside a folder.
package dirusers

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func (Unused) isUse() {}
func (UsedBy) isUse() {}

func (e *ScanError) Error() string {
	return "dirusers: scan " + e.Dir + ": " + e.Err.Error()
}

func (e *ScanError) Unwrap() error {
	return e.Err
}

// Find skips shells: a terminal left open in the folder does no work there.
func (Proc) Find(dir string) (Use, error) {
	return find(procRoot, dir, os.Getpid())
}

func find(proc, dir string, self int) (use Use, err error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, &ScanError{Dir: dir, Err: err}
	}
	root, err := os.OpenRoot(proc)
	if err != nil {
		return nil, &ScanError{Dir: dir, Err: err}
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	listing, err := root.Open(".")
	if err != nil {
		return nil, &ScanError{Dir: dir, Err: err}
	}
	entries, err := listing.ReadDir(-1)
	if closeErr := listing.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, &ScanError{Dir: dir, Err: err}
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == self {
			continue
		}
		cwd, err := root.Readlink(entry.Name() + "/cwd")
		if err != nil || !inside(cwd, resolved) {
			continue
		}
		comm, err := root.ReadFile(entry.Name() + "/comm")
		if err != nil {
			continue
		}
		if _, shell := shells[strings.TrimSpace(string(comm))]; shell {
			continue
		}
		return UsedBy{PID: pid, Command: command(root, entry.Name(), comm)}, nil
	}
	return Unused{}, nil
}

func inside(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

func command(root *os.Root, pid string, comm []byte) string {
	raw, err := root.ReadFile(pid + "/cmdline")
	if err != nil || len(raw) == 0 {
		raw = comm
	}
	text := string(bytes.TrimRight(bytes.ReplaceAll(raw, []byte{0}, []byte{' '}), " \n"))
	return safetext.Clip(safetext.Printable(text), commandBytes)
}
