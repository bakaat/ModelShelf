package fsafe

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"../etc/passwd", "a/../../x", "/etc/passwd"} {
		if _, err := Resolve(root, rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) err = %v, want ErrOutside", rel, err)
		}
	}
}

func TestResolveRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(os.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"link", "link/x"} {
		if _, err := Resolve(root, rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) err = %v, want ErrOutside", rel, err)
		}
	}
}

func TestResolveOK(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Model 1")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "a b#%.stl")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(root, "Model 1/a b#%.stl")
	if err != nil || got != f {
		t.Fatalf("got %q, %v; want %q", got, err, f)
	}
	if _, err := Resolve(root, "Model 1/missing.stl"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: err = %v, want ErrNotExist", err)
	}
}

func TestResolveRootMaySymlink(t *testing.T) {
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "f.stl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "mnt")
	if err := os.Symlink(real, root); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "f.stl"); err != nil {
		t.Fatal(err)
	}
}

func TestListDirsOnlyDirs(t *testing.T) {
	base := t.TempDir()
	for _, d := range []string{"b", "a", ".hidden", "@eaDir", "#recycle", "a/sub"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "file.stl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.TempDir(), filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	got, err := ListDirs(base, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []DirEntry{{"a", "a"}, {"b", "b"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
	sub, err := ListDirs(base, "a")
	if err != nil || len(sub) != 1 || sub[0] != (DirEntry{"sub", "a/sub"}) {
		t.Fatalf("sub: %v, %v", sub, err)
	}
}

func TestListDirsRejectsEscape(t *testing.T) {
	if _, err := ListDirs(t.TempDir(), "../"); !errors.Is(err, ErrOutside) {
		t.Fatalf("err = %v, want ErrOutside", err)
	}
}

func TestOverlaps(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/libraries/prints", "/libraries/prints/minis", true},
		{"/libraries/prints/minis", "/libraries/prints", true},
		{"/libraries/prints", "/libraries/prints2", false},
		{"/libraries/prints", "/libraries/prints", true},
		{"/libraries/prints/", "/libraries/prints", true},
	}
	for _, c := range cases {
		if got := Overlaps(c.a, c.b); got != c.want {
			t.Errorf("Overlaps(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}
