package pack

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
)

func (e *Error) Error() string {
	return fmt.Sprintf("pack %s: %v", e.Pack, e.Err)
}

func (e *Error) Unwrap() error {
	return e.Err
}

func (l Loader) Load() (claude.Packs, error) {
	base, err := os.OpenRoot(l.Base)
	if err != nil {
		return claude.Packs{}, err
	}
	defer func() { _ = base.Close() }()
	packs := claude.Packs{Guidance: claude.NoGuidance{}}
	parts := []string{}
	for _, dir := range l.Dirs {
		info, err := base.Stat(dir.String())
		if err != nil {
			return claude.Packs{}, &Error{Pack: dir.String(), Err: err}
		}
		if !info.IsDir() {
			return claude.Packs{}, &Error{Pack: dir.String(), Err: errors.New("is not a folder")}
		}
		if err := refuseBosses(base, filepath.Join(dir.String(), bossesPath)); err != nil {
			return claude.Packs{}, &Error{Pack: dir.String(), Err: err}
		}
		packs.PluginDirs = append(packs.PluginDirs, filepath.Join(l.Base, dir.String()))
		text, err := readGuidance(base, filepath.Join(dir.String(), guidancePath))
		if err != nil {
			return claude.Packs{}, &Error{Pack: dir.String(), Err: err}
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return packs, nil
	}
	path, err := writeGuidance(l.State, strings.Join(parts, "\n\n"))
	if err != nil {
		return claude.Packs{}, err
	}
	packs.Guidance = claude.GuidanceFile{Path: path}
	return packs, nil
}

func refuseBosses(base *os.Root, path string) error {
	_, err := base.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return ErrBossesNotBuilt
}

func readGuidance(base *os.Root, path string) (string, error) {
	file, err := base.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, maxGuidance+1))
	if err != nil {
		return "", err
	}
	if len(raw) > maxGuidance {
		return "", fmt.Errorf("%s is over %d KiB", guidancePath, maxGuidance>>10)
	}
	return strings.TrimSpace(string(raw)), nil
}

func writeGuidance(state, text string) (string, error) {
	root, err := os.OpenRoot(state)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	name := guidanceName + "." + rand.Text()
	temp, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, guidanceMode)
	if err != nil {
		return "", err
	}
	_, writeErr := temp.WriteString(text + "\n")
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return "", errors.Join(err, root.Remove(name))
	}
	if err := root.Rename(name, guidanceName); err != nil {
		return "", errors.Join(err, root.Remove(name))
	}
	return filepath.Join(state, guidanceName), nil
}
