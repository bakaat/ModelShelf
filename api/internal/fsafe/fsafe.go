// Package fsafe confines filesystem access to library roots. It is the
// security boundary for serving files from read-only mounts: no ".." escape,
// no absolute paths, and symlinks are never followed.
package fsafe

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// ErrOutside means the requested path escapes the root or crosses a symlink.
var ErrOutside = errors.New("path outside root")

// DirEntry is a subdirectory; RelPath is relative to the listed base, slash-separated.
type DirEntry struct{ Name, RelPath string }

// clean validates rel and returns its cleaned, slash-separated segments.
func clean(rel string) ([]string, error) {
	if strings.ContainsRune(rel, 0) || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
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

// Resolve joins root and rel and returns the path. Use it for validation and
// display only: the returned string is racy, because a symlink can be swapped
// in after the check. Use Open to read files.
// The root itself is trusted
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

// Ignored reports whether a directory entry name is junk that scanning and
// listing must skip: dot-prefixed names, .DS_Store, Thumbs.db, @eaDir, #recycle.
func Ignored(name string) bool {
	switch name {
	case ".DS_Store", "Thumbs.db", "@eaDir", "#recycle":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// Dir is a kernel-confined handle to a validated directory below a root.
// Use OpenDir + Open to read files without TOCTOU races on intermediate
// directory components.
type Dir struct {
	root *os.Root
}

// Close releases the underlying directory handle.
func (d *Dir) Close() error { return d.root.Close() }

// OpenDir opens the subdirectory at root/rel without following symlinks and
// returns a Dir confined to it. rel "" or "." opens root itself.
func OpenDir(root, rel string) (*Dir, error) {
	segs, err := clean(rel)
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) {
			return nil, fmt.Errorf("open %q: %w", rel, fs.ErrNotExist)
		}
		return nil, err
	}
	if len(segs) == 0 {
		return &Dir{root: r}, nil
	}
	defer r.Close()
	p := ""
	for _, s := range segs {
		if p != "" {
			p += "/"
		}
		p += s
		fi, err := r.Lstat(p)
		if err != nil {
			if errors.Is(err, syscall.ENOTDIR) {
				err = fs.ErrNotExist
			}
			return nil, fmt.Errorf("open %q: %w", rel, err)
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, ErrOutside
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("open %q: not a directory: %w", rel, fs.ErrNotExist)
		}
	}
	sub, err := r.OpenRoot(p)
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) {
			err = fs.ErrNotExist
		}
		return nil, fmt.Errorf("open %q: %w", rel, err)
	}
	return &Dir{root: sub}, nil
}

// Open opens the regular file at d/rel without following symlinks. Anything
// that is not a regular file (directory, FIFO, socket, device) returns an
// error wrapping fs.ErrNotExist.
func (d *Dir) Open(rel string) (*os.File, fs.FileInfo, error) {
	f, err := openInRoot(d.root, rel)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("open %q: not a regular file: %w", rel, fs.ErrNotExist)
	}
	return f, fi, nil
}

// openIn opens rel below root through an os.Root, so the kernel-side lookup
// cannot escape root. Every component below root is Lstat-checked first and a
// symlink yields ErrOutside. The returned file stays valid after the Root is
// closed.
func openIn(root, rel string) (*os.File, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) {
			return nil, fmt.Errorf("open %q: %w", rel, fs.ErrNotExist)
		}
		return nil, err
	}
	defer r.Close()
	return openInRoot(r, rel)
}

func openInRoot(r *os.Root, rel string) (*os.File, error) {
	segs, err := clean(rel)
	if err != nil {
		return nil, err
	}
	p := ""
	for _, s := range segs {
		if p != "" {
			p += "/"
		}
		p += s
		fi, err := r.Lstat(p)
		if err != nil {
			if errors.Is(err, syscall.ENOTDIR) {
				err = fs.ErrNotExist
			}
			return nil, fmt.Errorf("open %q: %w", rel, err)
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return nil, ErrOutside
		}
		// Opening a FIFO would block, so refuse special files before open.
		if !fi.Mode().IsRegular() && !fi.IsDir() {
			return nil, fmt.Errorf("open %q: special file: %w", rel, fs.ErrNotExist)
		}
	}
	if p == "" {
		p = "."
	}
	f, err := r.Open(p)
	if err != nil {
		if errors.Is(err, syscall.ENOTDIR) {
			err = fs.ErrNotExist
		}
		return nil, fmt.Errorf("open %q: %w", rel, err)
	}
	return f, nil
}

// Open opens the regular file at root/rel without following symlinks. Anything
// that is not a regular file (directory, FIFO, socket, device) returns an
// error wrapping fs.ErrNotExist.
func Open(root, rel string) (*os.File, fs.FileInfo, error) {
	f, err := openIn(root, rel)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("open %q: not a regular file: %w", rel, fs.ErrNotExist)
	}
	return f, fi, nil
}

// ListDirs returns the plain subdirectories of base/rel, sorted by name.
// Files, symlinks and ignored names are excluded. rel "" means base itself.
func ListDirs(base, rel string) ([]DirEntry, error) {
	f, err := openIn(base, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ents, err := f.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	segs, _ := clean(rel) // already validated by openIn
	prefix := strings.Join(segs, "/")
	out := []DirEntry{}
	for _, e := range ents {
		if !e.IsDir() || e.Type()&fs.ModeSymlink != 0 || Ignored(e.Name()) {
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
