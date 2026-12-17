package source

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/pkg/yamlnode"
)

func ReadPins(file string) (Pins, error) {
	raw, err := readSmallFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return Pins{}, nil
	}
	if err != nil {
		return Pins{}, err
	}
	if len(raw) > pinsFileLimit {
		return Pins{}, fmt.Errorf("%s: larger than %d bytes", file, pinsFileLimit)
	}
	fields, err := yamlnode.ParseDocument(string(raw), []string{"pins"})
	if err != nil {
		return Pins{}, fmt.Errorf("%s: %w", file, err)
	}
	present, isPresent := fields.Field("pins").(yamlnode.Present)
	if !isPresent {
		return Pins{}, nil
	}
	items, err := present.Node.List()
	if err != nil {
		return Pins{}, fmt.Errorf("%s: %w", file, err)
	}
	var pins Pins
	for _, item := range items {
		text, err := item.Text()
		if err != nil {
			return Pins{}, fmt.Errorf("%s: %w", file, err)
		}
		clean, err := WorkspacePath(text)
		if err != nil {
			return Pins{}, fmt.Errorf("%s: %s: %w", file, item.Path(), err)
		}
		pins.paths = append(pins.paths, clean)
	}
	return pins, nil
}

func readSmallFile(file string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.Base(file))
}

func (p Pins) Paths() []string {
	return append([]string(nil), p.paths...)
}

// ResearchFolder is read without a pin: new research shows in the Library as soon as it is written.
const ResearchFolder = "research"

func ReadLibrary(workspace string, pins Pins) (Result[Doc], error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return Result[Doc]{}, err
	}
	defer func() { _ = root.Close() }()
	var result Result[Doc]
	seen := map[string]struct{}{}
	always := !slices.Contains(pins.paths, ResearchFolder)
	folders := pins.paths
	if always {
		folders = append(slices.Clone(folders), ResearchFolder)
	}
	for _, pin := range folders {
		info, err := root.Stat(pin)
		if err != nil && always && pin == ResearchFolder && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			result.Unreadable = append(result.Unreadable, Unreadable{Path: pin, Reason: err.Error()})
			continue
		}
		files := []file{}
		if info.IsDir() {
			tree, err := readPinnedDir(root, pin)
			if err != nil {
				result.Unreadable = append(result.Unreadable, Unreadable{Path: pin, Reason: err.Error()})
				continue
			}
			for _, unreadable := range tree.unreadable {
				result.Unreadable = append(result.Unreadable, Unreadable{Path: path.Join(pin, unreadable.Path), Reason: unreadable.Reason})
			}
			for _, inside := range tree.files {
				inside.path = path.Join(pin, inside.path)
				files = append(files, inside)
			}
		} else {
			if !isDoc(pin) {
				result.Unreadable = append(result.Unreadable, Unreadable{Path: pin, Reason: "only .md and .html files can be pinned"})
				continue
			}
			single, err := readOne(root, pin, docFileLimit)
			if err != nil {
				result.Unreadable = append(result.Unreadable, Unreadable{Path: pin, Reason: err.Error()})
				continue
			}
			files = append(files, single)
		}
		for _, found := range files {
			if _, duplicate := seen[found.path]; duplicate {
				continue
			}
			seen[found.path] = struct{}{}
			doc := docOf(found, pin)
			doc.Always = always && pin == ResearchFolder
			result.Rows = append(result.Rows, doc)
		}
	}
	return result, nil
}

func readPinnedDir(root *os.Root, pin string) (walk, error) {
	inner, err := root.OpenRoot(pin)
	if err != nil {
		return walk{}, err
	}
	defer func() { _ = inner.Close() }()
	return readTree(inner, isDoc, docFileLimit)
}

func docOf(found file, pin string) Doc {
	format := formatOf(found.path)
	outlined := outlineOf(format, found.text)
	title := outlined.title
	if title == "" {
		title = fallbackTitle(found.path)
	}
	return Doc{
		Path: found.path, Pin: pin, Title: title, Headings: outlined.headings, Format: format,
		Date: docDate(found.path, found.modified), Size: found.size, Modified: found.modified,
	}
}

func isUnsafePathRune(char rune) bool {
	return char == '\\' || char < ' ' || char == 0x7f
}

func WorkspacePath(raw string) (string, error) {
	trimmed := strings.TrimSuffix(strings.TrimSpace(raw), "/")
	clean := path.Clean(trimmed)
	if trimmed == "" || path.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsFunc(raw, isUnsafePathRune) {
		return "", fmt.Errorf("%q must be a path inside the workspace", raw)
	}
	return clean, nil
}
