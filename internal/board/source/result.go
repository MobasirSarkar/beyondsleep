package source

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

type Result[T any] struct {
	Rows       []T
	Unreadable []Unreadable
	Notes      []Note
}

type Unreadable struct {
	Path   string
	Reason string
}

type Note struct {
	Path  string
	Field string
	Value string
}

//sumtype:decl
type Date interface{ isDate() }

type KnownDate struct{ Day time.Time }

type UnknownDate struct{}

func (KnownDate) isDate()   {}
func (UnknownDate) isDate() {}

type file struct {
	path     string
	text     string
	size     int64
	modified time.Time
}

type walk struct {
	files      []file
	unreadable []Unreadable
}

func readDir(dir string, keep func(string) bool, limit int64) (walk, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return walk{}, err
	}
	defer func() { _ = root.Close() }()
	return readTree(root, keep, limit)
}

func readTree(root *os.Root, keep func(string) bool, limit int64) (walk, error) {
	var found walk
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			found.unreadable = append(found.unreadable, Unreadable{Path: name, Reason: err.Error()})
			return nil
		}
		if entry.IsDir() {
			if name != "." && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !keep(name) {
			return nil
		}
		read, err := readOne(root, name, limit)
		if err != nil {
			found.unreadable = append(found.unreadable, Unreadable{Path: name, Reason: err.Error()})
			return nil
		}
		found.files = append(found.files, read)
		return nil
	})
	return found, err
}

func readOne(root *os.Root, name string, limit int64) (file, error) {
	info, err := root.Stat(name)
	if err != nil {
		return file{}, err
	}
	if info.Size() > limit {
		return file{}, errors.New("larger than the read limit")
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return file{}, err
	}
	if !utf8.Valid(raw) {
		return file{}, errors.New("not valid UTF-8")
	}
	return file{path: name, text: string(raw), size: info.Size(), modified: info.ModTime()}, nil
}

func hasExtension(name string, extensions ...string) bool {
	extension := strings.ToLower(path.Ext(name))
	for _, want := range extensions {
		if extension == want {
			return true
		}
	}
	return false
}

func leadingDate(name string) Date {
	base := path.Base(name)
	if len(base) < len("2006-01-02") {
		return UnknownDate{}
	}
	day, err := time.Parse(time.DateOnly, base[:len("2006-01-02")])
	if err != nil {
		return UnknownDate{}
	}
	return KnownDate{Day: day}
}

func ReadText(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	found, err := readOne(root, name, docFileLimit)
	if err != nil {
		return "", err
	}
	return found.text, nil
}
