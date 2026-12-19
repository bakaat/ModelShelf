// Command modelshelf runs the Model Shelf HTTP API, background scanner and
// thumbnail worker pool.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/config"
	"modelshelf/api/internal/db"
	"modelshelf/api/internal/httpapi"
	"modelshelf/api/internal/scan/runner"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
	"modelshelf/api/internal/thumbs"
)

func main() {
	// Dispatched before signal handling is installed so Ctrl-C aborts the
	// PIN prompt (term.ReadPassword keeps ISIG on).
	if len(os.Args) > 1 && os.Args[1] == "reset-pin" {
		os.Exit(resetPIN(context.Background(), os.Args[2:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "modelshelf: %v\n", err)
		os.Exit(1)
	}
}

type swapHandler struct {
	cur atomic.Pointer[http.Handler]
}

func (h *swapHandler) set(next http.Handler) { h.cur.Store(&next) }

func (h *swapHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	(*h.cur.Load()).ServeHTTP(w, r)
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func run(ctx context.Context, getenv func(string) string, stdout io.Writer) error {
	boot, err := config.LoadBootstrap(getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: parseLogLevel(boot.LogLevel)}))
	if err := os.MkdirAll(filepath.Join(boot.DataPath, "thumbs"), 0o750); err != nil {
		return fmt.Errorf("create thumbs dir: %w", err)
	}

	var handler swapHandler
	handler.set(httpapi.NewServer(httpapi.Deps{
		Boot:    boot,
		DBReady: func() bool { return false },
		Log:     log,
	}))

	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", boot.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", boot.ListenAddr, err)
	}
	srv := &http.Server{
		Handler:           &handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	if _, err := fmt.Fprintf(stdout, "listening on %s\n", ln.Addr().String()); err != nil {
		_ = ln.Close()
		return err
	}
	log.Info("server listening", "addr", ln.Addr().String(), "mount_base", boot.MountBase, "data_path", boot.DataPath)

	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	bgCtx, bgCancel := context.WithCancel(ctx)
	defer bgCancel()

	var (
		mu       sync.Mutex
		pool     *pgxpool.Pool
		thumbSvc *thumbs.Service
		runr     *runner.Runner
		bgDone   = make(chan struct{})
	)

	go func() {
		defer close(bgDone)
		p, err := db.Open(bgCtx, boot.DatabaseURL, db.RetryPolicy{Initial: time.Second, Max: 30 * time.Second}, log)
		if err != nil {
			if bgCtx.Err() == nil {
				log.Error("database open aborted", "err", err)
			}
			return
		}
		mu.Lock()
		pool = p
		mu.Unlock()

		if err := migrateWithRetry(bgCtx, p, log); err != nil {
			return
		}

		st := &store.Store{Pool: p}
		set := settings.NewStore(p, getenv)
		eff, err := set.Get(bgCtx)
		if err != nil {
			if bgCtx.Err() != nil {
				return
			}
			log.Warn("load initial settings failed, using defaults and env", "err", err)
			eff = set.Fallback()
		}

		ts := thumbs.New(boot.DataPath, eff.Values.ScanWorkers, log)
		r := &runner.Runner{Store: st, Settings: set, Thumbs: ts, Log: log}
		if n, err := r.RecoverStale(bgCtx); err != nil {
			if bgCtx.Err() == nil {
				log.Warn("recover interrupted scans failed", "err", err)
			}
		} else if n > 0 {
			log.Info("marked interrupted scans failed", "count", n)
		}
		mu.Lock()
		thumbSvc = ts
		runr = r
		mu.Unlock()

		handler.set(httpapi.NewServer(httpapi.Deps{
			Store:    st,
			Settings: set,
			Runner:   r,
			Thumbs:   ts,
			Boot:     boot,
			DBReady:  func() bool { return true },
			Log:      log,
		}))
		log.Info("database ready")

		if done, err := set.SetupCompleted(bgCtx); err != nil {
			if bgCtx.Err() == nil {
				log.Warn("check setup completed failed", "err", err)
			}
		} else if done && eff.Values.ScanOnStart {
			if _, err := r.Start(bgCtx, nil); err != nil && !errors.Is(err, runner.ErrBusy) && !errors.Is(err, runner.ErrClosed) && bgCtx.Err() == nil {
				log.Warn("startup scan failed", "err", err)
			}
		}

		runner.RunScheduler(bgCtx, r, func() time.Duration {
			cur, err := set.Get(bgCtx)
			if err != nil {
				if bgCtx.Err() == nil {
					log.Warn("scheduler settings read failed", "err", err)
				}
				return set.Fallback().Values.ScanInterval
			}
			return cur.Values.ScanInterval
		})
	}()

	var (
		retErr    error
		serveDone bool
	)
	select {
	case <-ctx.Done():
	case err := <-serveErr:
		serveDone = true
		retErr = err
	}

	bgCancel()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		if retErr == nil {
			retErr = err
		}
	}
	if !serveDone {
		if err := <-serveErr; err != nil && retErr == nil {
			retErr = err
		}
	}

	<-bgDone

	mu.Lock()
	r, ts, p := runr, thumbSvc, pool
	mu.Unlock()

	if r != nil {
		r.Close()
	}
	if ts != nil {
		ts.Close()
	}
	if p != nil {
		p.Close()
	}
	return retErr
}

func migrateWithRetry(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	delay := time.Second
	for attempt := 1; ; attempt++ {
		err := db.Migrate(ctx, pool)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Warn("database migration failed, retrying", "attempt", attempt, "retry_in", delay, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}
