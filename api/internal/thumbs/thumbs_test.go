package thumbs

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newSvc(t *testing.T, workers int) (*Service, *logBuf) {
	t.Helper()
	lb := &logBuf{}
	s := New(t.TempDir(), workers, slog.New(slog.NewTextHandler(lb, nil)))
	t.Cleanup(s.Close)
	return s, lb
}

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	return img
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateEachFormat(t *testing.T) {
	root := t.TempDir()
	img := testImage(1000, 500)
	var jb, pb bytes.Buffer
	if err := jpeg.Encode(&jb, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&pb, img); err != nil {
		t.Fatal(err)
	}
	var gb bytes.Buffer
	pal := image.NewPaletted(image.Rect(0, 0, 1000, 500), color.Palette{color.Black, color.White})
	if err := gif.Encode(&gb, pal, nil); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"sub dir/a.jpg": jb.Bytes(), "b.png": pb.Bytes(), "c.gif": gb.Bytes()}
	// webp: tiny committed 1x1 lossless file stretched by nothing; size checked separately.
	webp, err := os.ReadFile("testdata/tiny.webp")
	if err != nil {
		t.Fatal(err)
	}
	files["d.webp"] = webp

	s, lb := newSvc(t, 2)
	now := time.Now()
	keys := map[string]string{}
	for rel, data := range files {
		write(t, filepath.Join(root, rel), data)
		k, err := s.Enqueue(context.Background(), root, rel, int64(len(data)), now)
		if err != nil {
			t.Fatal(err)
		}
		keys[rel] = k
	}
	s.Wait()
	for rel, k := range keys {
		f, err := os.Open(s.Path(k))
		if err != nil {
			t.Errorf("%s: %v\n%s", rel, err, lb.String())
			continue
		}
		cfg, format, err := image.DecodeConfig(f)
		f.Close()
		if err != nil || format != "jpeg" {
			t.Errorf("%s: format %q err %v", rel, format, err)
			continue
		}
		if cfg.Width > 400 || cfg.Height > 400 {
			t.Errorf("%s: %dx%d too big", rel, cfg.Width, cfg.Height)
		}
		if rel != "d.webp" && (cfg.Width != 400 || cfg.Height < 199 || cfg.Height > 201) {
			t.Errorf("%s: %dx%d aspect", rel, cfg.Width, cfg.Height)
		}
	}
}

func chunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
	body := append([]byte(typ), data...)
	b.Write(body)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(body))
	return b.Bytes()
}

func hugePNG(w, h uint32) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2 // 8-bit RGB
	out := []byte("\x89PNG\r\n\x1a\n")
	return append(out, chunk("IHDR", ihdr)...)
}

func TestGenerateRejectsHugeImage(t *testing.T) {
	root := t.TempDir()
	data := hugePNG(20000, 20000)
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 20000 {
		t.Fatalf("fixture not readable: %v %+v", err, cfg)
	}
	write(t, filepath.Join(root, "huge.png"), data)
	s, lb := newSvc(t, 1)
	k, err := s.Enqueue(context.Background(), root, "huge.png", int64(len(data)), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.Wait()
	if _, err := os.Stat(s.Path(k)); err == nil {
		t.Error("thumbnail written for huge image")
	}
	if !strings.Contains(lb.String(), "level=WARN") || !strings.Contains(lb.String(), "image too large") {
		t.Errorf("pixel check did not reject: %q", lb.String())
	}
}

func TestGenerateSkipsExisting(t *testing.T) {
	root := t.TempDir()
	var pb bytes.Buffer
	_ = png.Encode(&pb, testImage(50, 50))
	write(t, filepath.Join(root, "a.png"), pb.Bytes())
	s, _ := newSvc(t, 1)
	mt := time.Now()
	k, _ := s.Enqueue(context.Background(), root, "a.png", int64(pb.Len()), mt)
	s.Wait()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(s.Path(k), old, old); err != nil {
		t.Fatal(err)
	}
	k2, err := s.Enqueue(context.Background(), root, "a.png", int64(pb.Len()), mt)
	if err != nil || k2 != k {
		t.Fatalf("key %q %q err %v", k, k2, err)
	}
	s.Wait()
	fi, err := os.Stat(s.Path(k))
	if err != nil {
		t.Fatal(err)
	}
	if fi.ModTime().After(old.Add(time.Second)) {
		t.Errorf("regenerated: mtime %v", fi.ModTime())
	}
}

func TestKeyChangesWithMtime(t *testing.T) {
	t0 := time.Unix(1700000000, 0)
	a := Key("/lib", "m/a.png", 10, t0)
	if a != Key("/lib", "m/a.png", 10, t0) {
		t.Error("key not stable")
	}
	for name, k := range map[string]string{
		"mtime": Key("/lib", "m/a.png", 10, t0.Add(time.Second)),
		"size":  Key("/lib", "m/a.png", 11, t0),
		"rel":   Key("/lib", "m/b.png", 10, t0),
		"root":  Key("/lib2", "m/a.png", 10, t0),
	} {
		if k == a {
			t.Errorf("key unchanged with %s", name)
		}
	}
	if len(a) != 40 {
		t.Errorf("key %q not sha1 hex", a)
	}
}

func TestEnqueueBlocksWhenFullAndHonoursContext(t *testing.T) {
	s, _ := newSvc(t, 1)
	s2 := &Service{Dir: s.Dir, Workers: 1, queue: make(chan job, 1), done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := s2.Enqueue(ctx, "/nope", "a.png", 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Enqueue(ctx, "/nope", "b.png", 1, time.Now()); err != context.DeadlineExceeded {
		t.Errorf("err = %v, want deadline exceeded", err)
	}
}

func TestSourceSizeCap(t *testing.T) {
	root := t.TempDir()
	var pb bytes.Buffer
	_ = png.Encode(&pb, testImage(20, 20))
	write(t, filepath.Join(root, "a.png"), pb.Bytes())
	s, lb := newSvc(t, 1)
	s.MaxSourceBytes = int64(pb.Len()) - 1
	k, err := s.Enqueue(context.Background(), root, "a.png", int64(pb.Len()), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s.Wait()
	if _, err := os.Stat(s.Path(k)); err == nil {
		t.Error("thumbnail written for oversize file")
	}
	if !strings.Contains(lb.String(), "image file too large") {
		t.Errorf("log: %q", lb.String())
	}
}

func TestAnimatedGIFUsesFirstFrame(t *testing.T) {
	root := t.TempDir()
	red := image.NewPaletted(image.Rect(0, 0, 100, 50), color.Palette{color.RGBA{255, 0, 0, 255}, color.White})
	blue := image.NewPaletted(image.Rect(0, 0, 100, 50), color.Palette{color.RGBA{0, 0, 255, 255}, color.White})
	var gb bytes.Buffer
	if err := gif.EncodeAll(&gb, &gif.GIF{Image: []*image.Paletted{red, blue}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "anim.gif"), gb.Bytes())
	s, _ := newSvc(t, 1)
	k, _ := s.Enqueue(context.Background(), root, "anim.gif", int64(gb.Len()), time.Now())
	s.Wait()
	f, err := os.Open(s.Path(k))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, _, b, _ := img.At(50, 25).RGBA()
	if r>>8 < 200 || b>>8 > 80 {
		t.Errorf("not first (red) frame: r=%d b=%d", r>>8, b>>8)
	}
}

func TestEnqueueAfterClose(t *testing.T) {
	s, _ := newSvc(t, 1)
	s.Close()
	_, err := s.Enqueue(context.Background(), "/x", "a.png", 1, time.Now())
	if err == nil || err.Error() != "thumbs: service closed" {
		t.Errorf("err = %v", err)
	}
	s.Wait() // must not hang
}

func TestNewRemovesStaleTmp(t *testing.T) {
	dp := t.TempDir()
	write(t, filepath.Join(dp, "thumbs", "abc.123.tmp"), []byte("x"))
	write(t, filepath.Join(dp, "thumbs", "keep.jpg"), []byte("x"))
	s := New(dp, 1, nil)
	defer s.Close()
	if _, err := os.Stat(filepath.Join(dp, "thumbs", "abc.123.tmp")); err == nil {
		t.Error("tmp not removed")
	}
	if _, err := os.Stat(filepath.Join(dp, "thumbs", "keep.jpg")); err != nil {
		t.Error("jpg removed")
	}
}
