// Package runner runs library scans: detect models on disk, sync them into
// the database, mark unseen models missing and suggest renames.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"modelshelf/api/internal/fsafe"
	"modelshelf/api/internal/scan/detect"
	"modelshelf/api/internal/scan/match"
	"modelshelf/api/internal/settings"
	"modelshelf/api/internal/store"
)

// DefaultLockKey is the Postgres advisory lock that allows one scan at a
// time, across api replicas too.
const DefaultLockKey int64 = 7_000_001

// ErrBusy means another scan holds the scan lock.
var ErrBusy = errors.New("scan already running")

// ErrClosed is returned by Start after Close.
var ErrClosed = errors.New("scan runner closed")

// Thumbnailer queues thumbnail generation for an image and returns its key.
type Thumbnailer interface {
	Enqueue(ctx context.Context, root, rel string, size int64, mtime time.Time) (key string, err error)
}

// Runner scans libraries. Thumbs may be nil; a nil Log means slog.Default().
type Runner struct {
	Store    *store.Store
	Settings *settings.Store
	Thumbs   Thumbnailer
	Log      *slog.Logger
	// LockKey is the advisory lock key; 0 means DefaultLockKey.
	LockKey int64

	// beforeLibrary, when set, runs before each library is synced (test seam).
	beforeLibrary func(id int64)

	mu         sync.Mutex
	closed     bool
	stopCtx    context.Context
	stopCancel context.CancelFunc
	wg         sync.WaitGroup
}

func (r *Runner) log() *slog.Logger {
	if r.Log == nil {
		return slog.Default()
	}
	return r.Log
}

func (r *Runner) lockKey() int64 {
	if r.LockKey == 0 {
		return DefaultLockKey
	}
	return r.LockKey
}

// Run scans the given active libraries (empty = all active) and returns when
// the scan is done. It returns ErrBusy when another scan is running.
func (r *Runner) Run(ctx context.Context, libraryIDs []int64) (int64, error) {
	conn, id, err := r.begin(ctx)
	if err != nil {
		return 0, err
	}
	return id, r.execute(ctx, conn, id, libraryIDs)
}

// Start is Run in the background: it takes the lock and records the scan,
// returns its ID (or ErrBusy) and scans in a goroutine that outlives ctx's
// cancellation until it finishes or Close is called.
func (r *Runner) Start(ctx context.Context, libraryIDs []int64) (int64, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return 0, ErrClosed
	}
	if r.stopCtx == nil {
		r.stopCtx, r.stopCancel = context.WithCancel(context.Background())
	}
	stopCtx := r.stopCtx
	r.wg.Add(1)
	r.mu.Unlock()

	conn, id, err := r.begin(ctx)
	if err != nil {
		r.wg.Done()
		return 0, err
	}
	go func() {
		defer r.wg.Done()
		_ = r.execute(stopCtx, conn, id, libraryIDs)
	}()
	return id, nil
}

// Close rejects new Start calls, cancels any running background scans and
// waits for them to unwind cleanly.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	cancel := r.stopCancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	r.wg.Wait()
}

// Running reports whether any session, in any api replica, holds the scan
// lock.
func (r *Runner) Running(ctx context.Context) (bool, error) {
	// A bigint advisory key shows in pg_locks as classid (high 32 bits),
	// objid (low 32 bits) and objsubid 1.
	k := uint64(r.lockKey()) // #nosec G115 -- bit reinterpretation is intended
	var held bool
	err := r.Store.Pool.QueryRow(ctx, `select exists (select 1 from pg_locks
		where locktype = 'advisory' and granted and objsubid = 1
		  and database = (select oid from pg_database where datname = current_database())
		  and classid::bigint = $1 and objid::bigint = $2)`,
		int64(k>>32), int64(k&0xffffffff)).Scan(&held) // #nosec G115 -- both fit in 32 bits
	return held, err
}

// RecoverStale marks scans left running by a crashed process as failed. It
// takes the scan lock first, so a scan running in another replica is left
// alone (and nothing is recovered: that replica owns the lock).
func (r *Runner) RecoverStale(ctx context.Context) (int64, error) {
	conn, err := r.Store.Pool.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock($1)`, r.lockKey()).Scan(&ok); err != nil {
		conn.Release()
		return 0, err
	}
	if !ok {
		conn.Release()
		return 0, nil
	}
	defer r.unlock(conn)
	return r.Store.FailRunningScans(ctx, "interrupted")
}

// begin takes the scan lock on a dedicated connection and inserts the scan
// row. On success the caller owns conn and must pass it to execute.
func (r *Runner) begin(ctx context.Context) (*pgxpool.Conn, int64, error) {
	conn, err := r.Store.Pool.Acquire(ctx)
	if err != nil {
		return nil, 0, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock($1)`, r.lockKey()).Scan(&ok); err != nil {
		conn.Release()
		return nil, 0, err
	}
	if !ok {
		conn.Release()
		return nil, 0, ErrBusy
	}
	// Holding the lock, any running row is left over from a crashed
	// process (possibly another replica): close it before starting.
	if _, err := r.Store.FailRunningScans(ctx, "interrupted"); err != nil {
		r.unlock(conn)
		return nil, 0, err
	}
	id, err := r.Store.BeginScan(ctx)
	if err != nil {
		r.unlock(conn)
		return nil, 0, err
	}
	return conn, id, nil
}

func (r *Runner) unlock(conn *pgxpool.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock($1)`, r.lockKey()); err != nil {
		// Closing the session drops its locks; the pool discards the conn.
		r.log().Warn("scan lock unlock failed; closing connection", "err", err)
		_ = conn.Conn().Close(ctx)
	}
	conn.Release()
}

// execute runs scan id, records its outcome and releases the lock.
func (r *Runner) execute(ctx context.Context, conn *pgxpool.Conn, id int64, libraryIDs []int64) error {
	defer r.unlock(conn)
	start := time.Now()
	st, err := r.scan(ctx, id, libraryIDs)
	st.Status = "ok"
	if err != nil {
		st.Status = "failed"
		st.Error = joinNonEmpty(st.Error, err.Error())
	}
	if ferr := r.Store.FinishScan(context.WithoutCancel(ctx), id, st); ferr != nil {
		r.log().Error("record scan result", "scan", id, "err", ferr)
		if err == nil {
			err = ferr
		}
	}
	r.log().Info("scan finished", "scan", id, "status", st.Status, "found", st.ModelsFound,
		"new", st.ModelsNew, "missing", st.ModelsMissing, "duration", time.Since(start).Round(time.Millisecond))
	return err
}

func joinNonEmpty(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func (r *Runner) scan(ctx context.Context, id int64, libraryIDs []int64) (store.ScanStatus, error) {
	var st store.ScanStatus
	eff, err := r.Settings.Get(ctx)
	if err != nil {
		return st, fmt.Errorf("load settings: %w", err)
	}
	libs, err := r.Store.ActiveLibraries(ctx)
	if err != nil {
		return st, fmt.Errorf("list libraries: %w", err)
	}
	var unreachable []string
	for _, lib := range libs {
		if len(libraryIDs) > 0 && !slices.Contains(libraryIDs, lib.ID) {
			continue
		}
		if r.beforeLibrary != nil {
			r.beforeLibrary(lib.ID)
		}
		reached, err := r.scanLibrary(ctx, id, lib, eff.Values.ModelSubdirNames, eff.Values.ModelSubdirContains, &st)
		if isGone(err) {
			// Removed or deleted since the list was read: not a scan failure.
			r.log().Info("library skipped: removed during scan", "library", lib.ID)
			continue
		}
		if err != nil {
			return st, fmt.Errorf("library %d: %w", lib.ID, err)
		}
		if !reached {
			unreachable = append(unreachable, lib.Path)
		}
	}
	if len(unreachable) > 0 {
		st.Error = "unreachable: " + strings.Join(unreachable, ", ")
	}
	if err := r.suggest(ctx); err != nil {
		return st, fmt.Errorf("rename suggestions: %w", err)
	}
	return st, nil
}

// scanLibrary syncs one library into st. It returns false, and leaves the
// library's models untouched, when the root is unreachable.
func (r *Runner) scanLibrary(ctx context.Context, id int64, lib store.Library, exact, contains []string, st *store.ScanStatus) (bool, error) {
	log := r.log().With("library", lib.ID)
	models, err := detectRoot(lib.Path, exact, contains, log)
	if err != nil {
		log.Warn("library unreachable", "err", err)
		return false, r.Store.SetLibraryStatus(ctx, lib.ID, "unreachable", &id)
	}
	res, err := r.Store.SyncLibrary(ctx, id, lib.ID, models)
	if err != nil {
		return true, err
	}
	missing, err := r.Store.MarkMissing(ctx, id, lib.ID)
	if err != nil {
		return true, err
	}
	if err := r.Store.SetLibraryStatus(ctx, lib.ID, "ok", &id); err != nil {
		return true, err
	}
	st.ModelsFound += res.Found
	st.ModelsNew += res.New
	st.ModelsMissing += missing
	log.Debug("library synced", "found", res.Found, "new", res.New, "changed", res.Changed,
		"reappeared", res.Reappeared, "missing", missing)
	r.thumbnail(ctx, lib.ID, log)
	return true, nil
}

// isGone reports whether err means the library row is no longer active or
// no longer exists.
func isGone(err error) bool {
	var pgErr *pgconn.PgError
	return errors.Is(err, store.ErrNotFound) ||
		(errors.As(err, &pgErr) && pgErr.Code == "23503") // foreign_key_violation
}

var errEmptyRoot = errors.New("library root is empty")

// detectRoot walks root. An error means the root is unreachable: missing,
// unreadable, empty (only ignored entries count as empty, e.g. an unmounted
// share), or failing mid-walk.
func detectRoot(root string, exact, contains []string, log *slog.Logger) ([]detect.ModelDir, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(ents, func(e os.DirEntry) bool { return !fsafe.Ignored(e.Name()) }) {
		return nil, errEmptyRoot
	}
	models, warnings, err := detect.Detect(os.DirFS(root), exact, contains)
	if err != nil {
		return nil, err
	}
	for _, w := range warnings {
		log.Warn("scan warning", "path", w.Path, "msg", w.Msg)
	}
	return models, nil
}

// thumbnail enqueues every image of the library's present models. The service
// returns at once for thumbnails that exist, so only missing ones regenerate
// (after a failure or restart). Failures are logged and never fail the scan.
func (r *Runner) thumbnail(ctx context.Context, rootID int64, log *slog.Logger) {
	if r.Thumbs == nil {
		return
	}
	imgs, err := r.Store.ImagesForThumbs(ctx, rootID)
	if err != nil {
		log.Warn("list images for thumbnails", "err", err)
		return
	}
	for _, f := range imgs {
		key, err := r.Thumbs.Enqueue(ctx, f.Root, f.Rel, f.Size, f.MTime)
		if err != nil {
			log.Warn("thumbnail enqueue failed", "file", f.ID, "err", err)
			continue
		}
		if key == f.ThumbKey {
			continue
		}
		if err := r.Store.SetThumbKey(ctx, f.ID, key); err != nil {
			log.Warn("store thumbnail key", "file", f.ID, "err", err)
		}
	}
}

// suggest recomputes rename suggestions for all missing models in active
// libraries against all present ones, never re-suggesting a dismissed pair.
func (r *Runner) suggest(ctx context.Context) error {
	missing, err := r.Store.Fingerprints(ctx, "missing")
	if err != nil {
		return err
	}
	pool, err := r.Store.Fingerprints(ctx, "present")
	if err != nil {
		return err
	}
	dismissed, err := r.Store.DismissedPairs(ctx)
	if err != nil {
		return err
	}
	sugg := match.SuggestExcept(missing, pool, match.DefaultThreshold, func(m, c int64) bool {
		return dismissed[[2]int64{m, c}]
	})
	return r.Store.ReplaceSuggestions(ctx, sugg)
}
