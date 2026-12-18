package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"modelshelf/api/internal/scan/detect"
)

func syncDragon(t *testing.T, s *Store, rootID int64, files ...detect.FileEntry) int64 {
	t.Helper()
	ctx := context.Background()
	var scanID int64
	if err := s.Pool.QueryRow(ctx, `insert into scans default values returning id`).Scan(&scanID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SyncLibrary(ctx, scanID, rootID, []detect.ModelDir{{RelPath: "Dragon", DirName: "Dragon", Files: files}}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.Pool.QueryRow(ctx, `select id from models where root_id = $1 and rel_path = 'Dragon'`, rootID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func fe(rel string, kind detect.Kind, size int64) detect.FileEntry {
	return detect.FileEntry{RelPath: rel, Kind: kind, Size: size, ModTime: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
}

// coverRel returns the model's cover rel_path ("" if none) and pin flag.
func coverRel(t *testing.T, s *Store, modelID int64) (string, bool) {
	t.Helper()
	var rel *string
	var pinned bool
	if err := s.Pool.QueryRow(context.Background(), `select f.rel_path, m.cover_pinned from models m
		left join files f on f.id = m.cover_file_id where m.id = $1`, modelID).Scan(&rel, &pinned); err != nil {
		t.Fatal(err)
	}
	if rel == nil {
		return "", pinned
	}
	return *rel, pinned
}

func fileIDOf(t *testing.T, s *Store, modelID int64, rel string) int64 {
	t.Helper()
	var id int64
	if err := s.Pool.QueryRow(context.Background(), `select id from files where model_id = $1 and rel_path = $2`, modelID, rel).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPinnedCoverSurvivesScans(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	files := []detect.FileEntry{fe("a.png", detect.KindImage, 1), fe("cover.png", detect.KindImage, 1), fe("b.stl", detect.KindModel, 1)}
	id := syncDragon(t, s, lib, files...)
	if rel, pinned := coverRel(t, s, id); rel != "cover.png" || pinned {
		t.Fatalf("auto cover = %q pinned=%v", rel, pinned)
	}

	if err := s.SetCover(ctx, id, fileIDOf(t, s, id, "a.png")); err != nil {
		t.Fatal(err)
	}
	if rel, pinned := coverRel(t, s, id); rel != "a.png" || !pinned {
		t.Fatalf("after SetCover = %q pinned=%v", rel, pinned)
	}

	// A rescan that rewrites the files (b.stl changed) keeps the pin.
	files[2].Size = 2
	syncDragon(t, s, lib, files...)
	if rel, pinned := coverRel(t, s, id); rel != "a.png" || !pinned {
		t.Fatalf("after rescan = %q pinned=%v", rel, pinned)
	}

	// The pinned file disappears: automatic choice, pin cleared.
	syncDragon(t, s, lib, files[1:]...)
	if rel, pinned := coverRel(t, s, id); rel != "cover.png" || pinned {
		t.Fatalf("after pinned file removed = %q pinned=%v", rel, pinned)
	}
}

func TestSetCoverRejectsNonImages(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	lib := addLib(t, s, "/libraries/a")
	id := addModel(t, s, lib, "Dragon")
	other := addModel(t, s, lib, "Other")
	video := addFile(t, s, id, "clip.mp4", "video", 1)
	stl := addFile(t, s, id, "a.stl", "model", 1)
	foreign := addFile(t, s, other, "o.png", "image", 1)
	for name, fid := range map[string]int64{"video": video, "stl": stl, "other model": foreign, "unknown": 999999} {
		if err := s.SetCover(ctx, id, fid); !errors.Is(err, ErrNotCoverImage) {
			t.Errorf("%s: err %v, want ErrNotCoverImage", name, err)
		}
	}
	img := addFile(t, s, id, "a.png", "image", 1)
	if err := s.SetCover(ctx, 999999, img); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown model: err %v, want ErrNotFound", err)
	}
}

func TestMigrateCarriesPinnedCover(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	img := addFile(t, s, missing, "renders/b.png", "image", 1)
	addFile(t, s, missing, "a.png", "image", 1)
	addFile(t, s, target, "a.png", "image", 1)
	want := addFile(t, s, target, "renders/b.png", "image", 1)
	exec(t, s, `update models set cover_file_id = $2, cover_pinned = true where id = $1`, missing, img)

	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	var got *int64
	var pinned bool
	if err := s.Pool.QueryRow(ctx, `select cover_file_id, cover_pinned from models where id = $1`, target).Scan(&got, &pinned); err != nil {
		t.Fatal(err)
	}
	if got == nil || *got != want || !pinned {
		t.Fatalf("target cover = %v pinned=%v, want %d pinned", got, pinned, want)
	}
}

func TestMigrateKeepsTargetsOwnPinnedCover(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	missing, target := migratePair(t, s)
	src := addFile(t, s, missing, "a.png", "image", 1)
	addFile(t, s, target, "a.png", "image", 1)
	own := addFile(t, s, target, "b.png", "image", 1)
	exec(t, s, `update models set cover_file_id = $2, cover_pinned = true where id = $1`, missing, src)
	exec(t, s, `update models set cover_file_id = $2, cover_pinned = true where id = $1`, target, own)

	if err := s.Migrate(ctx, missing, target); err != nil {
		t.Fatal(err)
	}
	var got int64
	if err := s.Pool.QueryRow(ctx, `select cover_file_id from models where id = $1`, target).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != own {
		t.Fatalf("target cover = %d, want its own pin %d", got, own)
	}
}

func TestImagesForThumbsSkipsAvif(t *testing.T) {
	s := newStore(t)
	lib := addLib(t, s, "/libraries/a")
	id := addModel(t, s, lib, "Dragon")
	png := addFile(t, s, id, "a.png", "image", 1)
	addFile(t, s, id, "b.AVIF", "image", 1)
	got, err := s.ImagesForThumbs(context.Background(), lib)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != png {
		t.Fatalf("images for thumbs = %+v, want only a.png", got)
	}
}
