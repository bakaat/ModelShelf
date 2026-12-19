package detect

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

var generic = []string{"files", "stl", "stls", "obj", "parts", "supported", "unsupported", "presupported", "models"}

func mk(paths ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for _, p := range paths {
		m[p] = &fstest.MapFile{Data: []byte("x")}
	}
	return m
}

func rels(ms []ModelDir) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.RelPath)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDetectBasic(t *testing.T) {
	ms, ws, err := Detect(mk("parent1/Model 1/a.stl", "parent1/Model 2/b.obj", "parent2/Model 3/c.zip"), generic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 0 {
		t.Fatalf("warnings: %v", ws)
	}
	if !eq(rels(ms), []string{"parent1/Model 1", "parent1/Model 2", "parent2/Model 3"}) {
		t.Fatalf("got %v", rels(ms))
	}
	wantFolder := []string{"parent1", "parent1", "parent2"}
	wantName := []string{"Model 1", "Model 2", "Model 3"}
	for i, m := range ms {
		if m.Folder != wantFolder[i] || m.DirName != wantName[i] {
			t.Errorf("model %d: folder %q name %q", i, m.Folder, m.DirName)
		}
	}
}

func TestDetectSubfoldersBelongToModel(t *testing.T) {
	ms, _, err := Detect(mk("Dragon/body.stl", "Dragon/supported/body_s.stl", "Dragon/images/x.png"), generic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !eq(rels(ms), []string{"Dragon"}) {
		t.Fatalf("got %v", rels(ms))
	}
	m := ms[0]
	if m.Folder != "" || m.DirName != "Dragon" {
		t.Errorf("folder %q name %q", m.Folder, m.DirName)
	}
	if len(m.Files) != 3 {
		t.Fatalf("files %v", m.Files)
	}
	want := []string{"body.stl", "images/x.png", "supported/body_s.stl"}
	for i, f := range m.Files {
		if f.RelPath != want[i] {
			t.Errorf("file %d: %q want %q", i, f.RelPath, want[i])
		}
	}
	if m.Files[1].Kind != KindImage || m.Files[0].Kind != KindModel || m.Files[0].Size != 1 {
		t.Errorf("kinds/size: %+v", m.Files)
	}
}

func TestDetectGenericPromotion(t *testing.T) {
	ms, ws, err := Detect(mk("Dragon/files/body.stl", "Dragon/images/a.png"), generic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !eq(rels(ms), []string{"Dragon"}) || len(ws) != 0 {
		t.Fatalf("got %v %v", rels(ms), ws)
	}
	if len(ms[0].Files) != 2 {
		t.Errorf("files %v", ms[0].Files)
	}

	ms, _, _ = Detect(mk("Dragon/files/stl/x.stl"), generic, nil)
	if !eq(rels(ms), []string{"Dragon"}) {
		t.Fatalf("nested got %v", rels(ms))
	}

	ms, _, _ = Detect(mk("Dragon/STLS/x.stl"), generic, nil)
	if !eq(rels(ms), []string{"Dragon"}) {
		t.Fatalf("case got %v", rels(ms))
	}
}

func TestDetectGenericAtRoot(t *testing.T) {
	ms, ws, err := Detect(mk("files/x.stl"), generic, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !eq(rels(ms), []string{"files"}) || ms[0].Folder != "" {
		t.Fatalf("got %v", rels(ms))
	}
	if len(ws) != 1 || ws[0].Path != "files" {
		t.Fatalf("warnings %v", ws)
	}
}

func TestDetectAncestorWins(t *testing.T) {
	ms, _, _ := Detect(mk("Pack/a.stl", "Pack/Sub/b.stl"), generic, nil)
	if !eq(rels(ms), []string{"Pack"}) || len(ms[0].Files) != 2 {
		t.Fatalf("got %v", ms)
	}
}

func TestDetectIgnoresJunk(t *testing.T) {
	ms, _, _ := Detect(mk(".hidden/x.stl", "M/.DS_Store", "M/Thumbs.db", "@eaDir/x.stl", "#recycle/x.stl", "M/a.stl"), generic, nil)
	if !eq(rels(ms), []string{"M"}) || len(ms[0].Files) != 1 {
		t.Fatalf("got %v", ms)
	}
}

func TestDetectSkipsSymlinks(t *testing.T) {
	m := mk("M/a.stl")
	m["M/link.stl"] = &fstest.MapFile{Data: []byte("x"), Mode: fs.ModeSymlink}
	ms, _, _ := Detect(m, generic, nil)
	if len(ms) != 1 || len(ms[0].Files) != 1 {
		t.Fatalf("got %v", ms)
	}
}

func TestDetectImagesOnlyNotModel(t *testing.T) {
	ms, _, _ := Detect(mk("Gallery/a.png"), generic, nil)
	if len(ms) != 0 {
		t.Fatalf("got %v", ms)
	}
}

func TestKindOf(t *testing.T) {
	cases := map[string]Kind{"A.STL": KindModel, "b.Obj": KindModel, "c.ZIP": KindArchive, "d.jpeg": KindImage, "e.3mf": KindOther, "f.AVIF": KindImage}
	for n, want := range cases {
		if got := KindOf(n); got != want {
			t.Errorf("%s: %s want %s", n, got, want)
		}
	}
}

func TestKindOfVideo(t *testing.T) {
	cases := map[string]Kind{"clip.mp4": KindVideo, "B.MOV": KindVideo, "c.m4v": KindVideo, "d.webm": KindVideo, "e.mkv": KindOther}
	for n, want := range cases {
		if got := KindOf(n); got != want {
			t.Errorf("%s: %s want %s", n, got, want)
		}
	}
}

func TestVideoDoesNotMakeModel(t *testing.T) {
	ms, _, _ := Detect(mk("clips/a.mp4"), generic, nil)
	if len(ms) != 0 {
		t.Fatalf("videos alone made models: %v", rels(ms))
	}
	ms, _, _ = Detect(mk("M/a.stl", "M/clips/b.mp4"), generic, nil)
	if !eq(rels(ms), []string{"M"}) {
		t.Fatalf("got %v", rels(ms))
	}
	var kind Kind
	for _, f := range ms[0].Files {
		if f.RelPath == "clips/b.mp4" {
			kind = f.Kind
		}
	}
	if kind != KindVideo {
		t.Fatalf("clips/b.mp4 kind %q, want video", kind)
	}
}

func TestDetectContains(t *testing.T) {
	ms, ws, err := Detect(mk(
		"model_x/model_x_pre_supported_stl/a.stl",
		"model_x/model_x_no_supports/b.stl",
		"model_x/images/c.png",
	), generic, []string{"support"})
	if err != nil || len(ws) != 0 {
		t.Fatalf("err %v warnings %v", err, ws)
	}
	if !eq(rels(ms), []string{"model_x"}) || len(ms[0].Files) != 3 {
		t.Fatalf("got %+v", ms)
	}
}

func TestDetectContainsCaseInsensitive(t *testing.T) {
	ms, _, _ := Detect(mk("M/Model_SUPPORTED/a.stl"), nil, []string{"Support"})
	if !eq(rels(ms), []string{"M"}) {
		t.Fatalf("got %v", rels(ms))
	}
}

func TestDetectContainsClimbsWithExact(t *testing.T) {
	ms, _, _ := Detect(mk("Dragon/files/dragon_supported/x.stl"), generic, []string{"support"})
	if !eq(rels(ms), []string{"Dragon"}) || ms[0].Files[0].RelPath != "files/dragon_supported/x.stl" {
		t.Fatalf("got %+v", ms)
	}
}

func TestDetectContainsAtRoot(t *testing.T) {
	ms, ws, _ := Detect(mk("presupported_stl/x.stl"), nil, []string{"support"})
	if !eq(rels(ms), []string{"presupported_stl"}) {
		t.Fatalf("got %v", rels(ms))
	}
	if len(ws) != 1 || ws[0].Path != "presupported_stl" {
		t.Fatalf("warnings %v", ws)
	}
}

func TestDetectContainsDefaultsUnchanged(t *testing.T) {
	for _, contains := range [][]string{nil, {}} {
		ms, _, _ := Detect(mk("Fantasy/Castle/castle.stl", "Fantasy/Dragon/d.stl"), generic, contains)
		if !eq(rels(ms), []string{"Fantasy/Castle", "Fantasy/Dragon"}) {
			t.Fatalf("%#v: got %v", contains, rels(ms))
		}
	}
}

func TestDetectContainsSkipsEmptyEntry(t *testing.T) {
	ms, _, _ := Detect(mk("Fantasy/Castle/castle.stl"), nil, []string{""})
	if !eq(rels(ms), []string{"Fantasy/Castle"}) {
		t.Fatalf("got %v", rels(ms))
	}
}

// Accepted: a contains entry also matches a model folder, and the promoted
// parent then takes in its sibling models (ancestor wins).
func TestDetectContainsMatchesModelFolderToo(t *testing.T) {
	ms, _, _ := Detect(mk("Fantasy/Support Beams/x.stl", "Fantasy/Castle/c.stl"), nil, []string{"support"})
	if !eq(rels(ms), []string{"Fantasy"}) || len(ms[0].Files) != 2 {
		t.Fatalf("got %+v", ms)
	}
}
