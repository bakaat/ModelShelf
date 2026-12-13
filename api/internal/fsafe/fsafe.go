// Package fsafe confines filesystem access to library roots. It is the
// security boundary for serving files from read-only mounts: no ".." escape,
// no absolute paths, and symlinks are never followed.
package fsafe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ErrOutside means the requested path escapes the root or crosses a symlink.
var ErrOutside = errors.New("path outside root")

// DirEntry is a subdirectory; RelPath is relative to the listed base, slash-separated.
type DirEntry struct{ Name, RelPath string }

// clean validates rel and returns its cleaned, slash-separated segments.
func clean(rel string) ([]string, error) {
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return nil, ErrOutside
	}
	c := filepath.ToSlash(filepath.Clean(rel))
	if c == "." {
		return nil, nil
	}
	if c == ".." || strings.HasPrefix(c, "../") {
		return nil, ErrOutside
	}
	return strings.Split(c, "/"), nil
}

// Resolve joins root and rel and returns the path. The root itself is trusted
// (it may be a symlinked mount); every component below it is Lstat-checked and
// must exist and not be a symlink. A missing component wraps fs.ErrNotExist.
func Resolve(root, rel string) (string, error) {
	segs, err := clean(rel)
	if err != nil {
		return "", err
	}
	p := filepath.Clean(root)
	for _, s := range segs {
		p = filepath.Join(p, s)
		fi, err := os.Lstat(p)
		if err != nil {
			return "", fmt.Errorf("resolve %q: %w", rel, err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", ErrOutside
		}
	}
	return p, nil
}

func ignored(name string) bool {
	switch name {
	case ".DS_Store", "Thumbs.db", "@eaDir", "#recycle":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// ListDirs returns the plain subdirectories of base/rel, sorted by name.
// Files, symlinks and ignored names are excluded. rel "" means base itself.
func ListDirs(base, rel string) ([]DirEntry, error) {
	dir, err := Resolve(base, rel)
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	segs, _ := clean(rel) // already validated by Resolve
	prefix := strings.Join(segs, "/")
	out := []DirEntry{}
	for _, e := range ents {
		if !e.IsDir() || e.Type()&os.ModeSymlink != 0 || ignored(e.Name()) {
			continue
		}
		rp := e.Name()
		if prefix != "" {
			rp = prefix + "/" + rp
		}
		out = append(out, DirEntry{Name: e.Name(), RelPath: rp})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Overlaps reports whether a and b are equal or one is an ancestor of the
// other, comparing cleaned paths by whole segments.
func Overlaps(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || isUnder(a, b) || isUnder(b, a)
}

func isUnder(parent, child string) bool {
	if parent == string(filepath.Separator) {
		return strings.HasPrefix(child, parent)
	}
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}
