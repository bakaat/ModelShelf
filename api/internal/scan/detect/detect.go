// Package detect finds model directories in a library file tree. It is pure:
// it only reads through an fs.FS and never follows symlinks.
package detect

import (
	"io/fs"
	"modelshelf/api/internal/fsafe"
	"path"
	"sort"
	"strings"
	"time"
)

// FileEntry is a file inside a model. RelPath is relative to the model dir.
type FileEntry struct {
	RelPath string
	Size    int64
	ModTime time.Time
	Kind    Kind
}

// ModelDir is one detected model. RelPath is relative to the library root;
// Folder is the parent RelPath ("" at the root).
type ModelDir struct {
	RelPath string
	Folder  string
	DirName string
	Files   []FileEntry
}

// Warning reports something odd found during detection.
type Warning struct {
	Path string
	Msg  string
}

type rec struct {
	dir  string // library-relative dir holding the file
	path string // library-relative file path
	e    FileEntry
}

// Detect walks fsys and returns model directories sorted by RelPath, each with
// its files sorted by RelPath. A folder is generic (not a model name itself)
// if its name equals an exact entry or contains a contains entry; both
// ignore case, and empty contains entries are skipped.
func Detect(fsys fs.FS, exact, contains []string) ([]ModelDir, []Warning, error) {
	gen := make(map[string]bool, len(exact))
	for _, g := range exact {
		gen[strings.ToLower(g)] = true
	}
	var parts []string
	for _, c := range contains {
		if c != "" {
			parts = append(parts, strings.ToLower(c))
		}
	}
	isGeneric := func(name string) bool {
		name = strings.ToLower(name)
		if gen[name] {
			return true
		}
		for _, c := range parts {
			if strings.Contains(name, c) {
				return true
			}
		}
		return false
	}

	var recs []rec
	holders := map[string]bool{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if fsafe.Ignored(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		k := KindOf(d.Name())
		dir := path.Dir(p)
		recs = append(recs, rec{dir: dir, path: p, e: FileEntry{Size: info.Size(), ModTime: info.ModTime(), Kind: k}})
		if (k == KindModel || k == KindArchive) && dir != "." {
			holders[dir] = true
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	var warnings []Warning
	cands := map[string]bool{}
	for h := range holders {
		d := h
		for isGeneric(path.Base(d)) && path.Dir(d) != "." {
			d = path.Dir(d)
		}
		if isGeneric(path.Base(d)) {
			// climb stopped at the library root: keep the original holder
			warnings = append(warnings, Warning{Path: h, Msg: "model folder has a generic name and no parent folder to promote to"})
			d = h
		}
		cands[d] = true
	}
	sort.Slice(warnings, func(i, j int) bool { return warnings[i].Path < warnings[j].Path })

	// Drop candidates that have another candidate as a proper ancestor.
	nearest := func(dir string) (string, bool) {
		for d := dir; d != "."; d = path.Dir(d) {
			if cands[d] {
				return d, true
			}
		}
		return "", false
	}
	var roots []string
	for c := range cands {
		if _, ok := nearest(path.Dir(c)); ok {
			continue
		}
		roots = append(roots, c)
	}
	sort.Strings(roots)

	byRoot := map[string]*ModelDir{}
	out := make([]ModelDir, len(roots))
	for i, r := range roots {
		folder := path.Dir(r)
		if folder == "." {
			folder = ""
		}
		out[i] = ModelDir{RelPath: r, Folder: folder, DirName: path.Base(r)}
		byRoot[r] = &out[i]
	}

	// Assign files to the topmost surviving candidate ancestor.
	for _, r := range recs {
		var owner string
		for d := r.dir; d != "."; d = path.Dir(d) {
			if byRoot[d] != nil {
				owner = d
				break
			}
		}
		if owner == "" {
			continue
		}
		m := byRoot[owner]
		e := r.e
		e.RelPath = strings.TrimPrefix(r.path, owner+"/")
		m.Files = append(m.Files, e)
	}
	for i := range out {
		sort.Slice(out[i].Files, func(a, b int) bool { return out[i].Files[a].RelPath < out[i].Files[b].RelPath })
	}
	return out, warnings, nil
}
