// Package thumbs generates bounded-memory JPEG thumbnails of library images.
package thumbs

import (
	"context"
	"crypto/sha1" // #nosec G505 -- cache key, not security
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	// Decoders for the supported image kinds.
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"modelshelf/api/internal/fsafe"
)

const queueSize = 1024

// ErrClosed is returned by Enqueue after Close.
var ErrClosed = errors.New("thumbs: service closed")

type job struct {
	root, rel, key string
}

// Service generates thumbnails in the background with Workers goroutines.
type Service struct {
	Dir       string
	MaxEdge   int
	MaxPixels int64
	// MaxSourceBytes skips larger source files.
	MaxSourceBytes int64
	Workers        int
	Log            *slog.Logger

	queue     chan job
	done      chan struct{}
	pending   sync.WaitGroup
	workers   sync.WaitGroup
	mu        sync.Mutex // guards closed and Add on pending
	closed    bool
	closeOnce sync.Once
}

// New returns a running Service writing to dataPath/thumbs.
func New(dataPath string, workers int, log *slog.Logger) *Service {
	if workers < 1 {
		workers = 1
	}
	if log == nil {
		log = slog.Default()
	}
	s := &Service{
		Dir:            filepath.Join(dataPath, "thumbs"),
		MaxEdge:        400,
		MaxPixels:      50_000_000,
		MaxSourceBytes: 64 << 20,
		Workers:        workers,
		Log:            log,
		queue:          make(chan job, queueSize),
		done:           make(chan struct{}),
	}
	// Drop temp files left by a crash mid-write.
	if tmps, err := filepath.Glob(filepath.Join(s.Dir, "*.tmp")); err == nil {
		for _, t := range tmps {
			_ = os.Remove(t)
		}
	}
	for range workers {
		s.workers.Add(1)
		go s.work()
	}
	return s
}

// Key is the hex sha1 identifying a source image version.
func Key(root, rel string, size int64, mtime time.Time) string {
	h := sha1.New() // #nosec G401 -- cache key, not security
	h.Write([]byte(root + "/" + rel))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(size, 10)))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(mtime.UnixNano(), 10)))
	return hex.EncodeToString(h.Sum(nil))
}

// Path is where the thumbnail of key lives (it may not exist).
func (s *Service) Path(key string) string { return filepath.Join(s.Dir, key+".jpg") }

// Enqueue queues generation of the thumbnail of root/rel and returns its key
// at once. It blocks while the queue is full, until ctx is done or the
// service is closed.
func (s *Service) Enqueue(ctx context.Context, root, rel string, size int64, mtime time.Time) (string, error) {
	key := Key(root, rel, size, mtime)
	if _, err := os.Stat(s.Path(key)); err == nil {
		return key, nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", ErrClosed
	}
	s.pending.Add(1)
	s.mu.Unlock()
	select {
	case s.queue <- job{root, rel, key}:
		return key, nil
	case <-ctx.Done():
		s.pending.Done()
		return "", ctx.Err()
	case <-s.done:
		s.pending.Done()
		return "", ErrClosed
	}
}

// Wait blocks until every queued job is processed.
func (s *Service) Wait() { s.pending.Wait() }

// Close stops the workers and drops queued jobs.
func (s *Service) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.done)
		s.workers.Wait()
		for {
			select {
			case <-s.queue:
				s.pending.Done()
			default:
				return
			}
		}
	})
}

func (s *Service) work() {
	defer s.workers.Done()
	for {
		select {
		case <-s.done:
			return
		case j := <-s.queue:
			s.process(j)
			s.pending.Done()
		}
	}
}

func (s *Service) process(j job) {
	defer func() {
		if r := recover(); r != nil {
			s.Log.Warn("thumbnail panic", "file", j.rel, "panic", r)
		}
	}()
	if _, err := os.Stat(s.Path(j.key)); err == nil {
		return
	}
	if err := s.generate(j); err != nil {
		s.Log.Warn("thumbnail skipped", "file", j.rel, "err", err)
	}
}

func (s *Service) generate(j job) error {
	f, fi, err := fsafe.Open(j.root, j.rel)
	if err != nil {
		return err
	}
	defer f.Close()
	if s.MaxSourceBytes > 0 && fi.Size() > s.MaxSourceBytes {
		return fmt.Errorf("image file too large: %d bytes", fi.Size())
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > s.MaxPixels {
		return fmt.Errorf("image too large: %dx%d", cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	// gif.Decode keeps only the first frame, so an animation costs one frame.
	src, _, err := image.Decode(f)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > s.MaxEdge {
		w, h = max(1, w*s.MaxEdge/long), max(1, h*s.MaxEdge/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Flatten transparency onto white so PNG/GIF/WebP alpha doesn't go black.
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)

	if err := os.MkdirAll(s.Dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.Dir, j.key+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := jpeg.Encode(tmp, dst, &jpeg.Options{Quality: 80}); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.Path(j.key))
}
