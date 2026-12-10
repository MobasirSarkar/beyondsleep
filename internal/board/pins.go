package board

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
)

type PinChange interface{ isPinChange() }

type Pin struct{ Path string }

type Unpin struct{ Path string }

func (Pin) isPinChange()   {}
func (Unpin) isPinChange() {}

func (c Config) ChangePin(change PinChange) error {
	file, err := c.place("pins", c.Pins)
	if err != nil {
		return err
	}
	pins, err := source.ReadPins(file)
	if errors.Is(err, fs.ErrNotExist) {
		pins, err = source.Pins{}, nil
	}
	if err != nil {
		return err
	}
	paths := pins.Paths()
	switch change := change.(type) {
	case Pin:
		clean, err := source.WorkspacePath(change.Path)
		if err != nil {
			return &Invalid{Problems: map[string]string{"path": err.Error()}}
		}
		if err := c.pinnable(clean); err != nil {
			return &Invalid{Problems: map[string]string{"path": err.Error()}}
		}
		if slices.Contains(paths, clean) {
			return &Invalid{Problems: map[string]string{"path": clean + " is already pinned"}}
		}
		paths = append(paths, clean)
	case Unpin:
		index := slices.Index(paths, change.Path)
		if index < 0 {
			return &Invalid{Problems: map[string]string{"path": change.Path + " is not pinned"}}
		}
		paths = slices.Delete(paths, index, index+1)
	}
	return c.writePins(file, paths)
}

func (c Config) pinnable(clean string) error {
	root, err := os.OpenRoot(c.Workspace)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Stat(clean)
	if err != nil {
		return fmt.Errorf("%s is not in the workspace", clean)
	}
	if !info.IsDir() && !strings.HasSuffix(clean, ".md") && !strings.HasSuffix(clean, ".html") {
		return fmt.Errorf("only folders and .md or .html files can be pinned")
	}
	return nil
}

func (c Config) writePins(file string, paths []string) error {
	root, err := os.OpenRoot(c.Workspace)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var body strings.Builder
	body.WriteString("pins:\n")
	for _, pin := range paths {
		if info, err := root.Stat(pin); err == nil && info.IsDir() {
			pin += "/"
		}
		body.WriteString("  - " + pin + "\n")
	}
	dir, name := filepath.Split(file)
	folder, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = folder.Close() }()
	temp := "." + name + ".new"
	_ = folder.Remove(temp)
	out, err := folder.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return err
	}
	if _, err := out.WriteString(body.String()); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return folder.Rename(temp, path.Base(name))
}
