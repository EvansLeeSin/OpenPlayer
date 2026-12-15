// Package scan indexes library roots into the database: walk OpenList,
// recognise items (internal/detect) and upsert them, keeping ids stable so
// playback progress survives rescans.
package scan

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/detect"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
)

// Lister and Fetcher are the OpenList operations a scan needs.
type Lister func(ctx context.Context, dir string) ([]detect.Entry, error)
type Fetcher func(ctx context.Context, path string, max int64) ([]byte, error)

// Items not seen for this many consecutive scans are deleted.
const missingLimit = 3

type Stats struct {
	Roots    int      `json:"roots"`
	Items    int      `json:"items"`
	New      int      `json:"new"`
	Updated  int      `json:"updated"`
	Episodes int      `json:"episodes"`
	Missing  int      `json:"missing"`
	Deleted  int      `json:"deleted"`
	NFORead  int      `json:"nfoRead"`
	JunkNFO  int      `json:"junkNfo"`
	Errors   []string `json:"errors,omitempty"`
}

type Status struct {
	Running  bool       `json:"running"`
	JobID    int64      `json:"jobId,omitempty"`
	Phase    string     `json:"phase,omitempty"`
	Started  *time.Time `json:"started,omitempty"`
	Finished *time.Time `json:"finished,omitempty"`
	Stats    *Stats     `json:"stats,omitempty"`
	Error    string     `json:"error,omitempty"`
}

type Scanner struct {
	DB    *sql.DB
	List  Lister
	Fetch Fetcher
	Log   *slog.Logger
	// Roots returns the configured roots (already synced into the DB).
	Roots func() []library.Root
	// OnDone runs after a successful scan (wakes the artwork worker).
	OnDone func()

	mu     sync.Mutex
	status Status
}

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Scanner) setPhase(p string) {
	s.mu.Lock()
	s.status.Phase = p
	s.mu.Unlock()
}

// ErrBusy means a scan is already running.
var ErrBusy = errors.New("scan already running")

// Start runs a scan in the background. libraryID 0 = all libraries.
func (s *Scanner) Start(libraryID int64) error {
	s.mu.Lock()
	if s.status.Running {
		s.mu.Unlock()
		return ErrBusy
	}
	s.status.Running = true
	s.mu.Unlock()
	go func() {
		_, err := s.run(context.Background(), libraryID)
		if err != nil {
			s.Log.Error("scan failed", "err", err)
		}
	}()
	return nil
}

// Run scans synchronously (CLI).
func (s *Scanner) Run(ctx context.Context, libraryID int64) (*Stats, error) {
	s.mu.Lock()
	if s.status.Running {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	s.status.Running = true
	s.mu.Unlock()
	return s.run(ctx, libraryID)
}

func (s *Scanner) run(ctx context.Context, libraryID int64) (st *Stats, err error) {
	started := time.Now()
	st = &Stats{}
	res, err := s.DB.ExecContext(ctx, "INSERT INTO scan_job(mode, status, started_at) VALUES('full','running',?)", now())
	var jobID int64
	if err == nil {
		jobID, _ = res.LastInsertId()
	}
	s.mu.Lock()
	s.status = Status{Running: true, JobID: jobID, Started: &started, Stats: st}
	s.mu.Unlock()

	defer func() {
		fin := time.Now()
		status := "done"
		msg := ""
		if err != nil {
			status, msg = "failed", err.Error()
		}
		statsJSON, _ := json.Marshal(st)
		if jobID != 0 {
			s.DB.Exec("UPDATE scan_job SET status=?, stats_json=?, error=?, finished_at=? WHERE id=?", status, string(statsJSON), nullStr(msg), now(), jobID)
		}
		s.mu.Lock()
		s.status = Status{JobID: jobID, Started: &started, Finished: &fin, Stats: st, Error: msg}
		s.mu.Unlock()
		s.Log.Info("scan finished", "status", status, "items", st.Items, "new", st.New, "missing", st.Missing,
			"deleted", st.Deleted, "nfo_read", st.NFORead, "took", time.Since(started).Round(time.Millisecond))
		if err == nil && s.OnDone != nil {
			s.OnDone()
		}
	}()

	for _, root := range s.Roots() {
		if libraryID != 0 && root.LibraryID != libraryID {
			continue
		}
		if err := ctx.Err(); err != nil {
			return st, err
		}
		s.setPhase("扫描 " + root.Path)
		if err := s.scanRoot(ctx, root, st); err != nil {
			st.Errors = append(st.Errors, root.Path+": "+err.Error())
			s.Log.Warn("scan root failed", "root", root.Path, "err", err)
		}
		st.Roots++
	}
	// Items still without a poster get another try (new TMDB key, ffmpeg,
	// images added later); failed origins back off for a day by themselves.
	if _, err := s.DB.ExecContext(ctx, "UPDATE media_item SET art_status='pending' WHERE status='ok' AND art_status='done' AND poster_artwork_id IS NULL"); err != nil {
		return st, err
	}
	if st.Roots > 0 && len(st.Errors) == st.Roots {
		return st, fmt.Errorf("所有片库目录都扫描失败：%s", strings.Join(st.Errors, "；"))
	}
	return st, nil
}

func (s *Scanner) scanRoot(ctx context.Context, root library.Root, st *Stats) error {
	tree, err := detect.Walk(ctx, detect.ListFunc(s.List), root.Path, 4)
	if err != nil {
		return err
	}
	walkErrors := collectWalkErrors(tree)
	st.Errors = append(st.Errors, walkErrors...)

	loader, err := s.nfoLoader(ctx, tree, root, st, len(walkErrors) == 0)
	if err != nil {
		return err
	}
	rep := detect.Detect(ctx, tree, loader)
	st.JunkNFO += len(rep.JunkNFO)
	for _, e := range rep.Errors {
		if !strings.Contains(e, ": list ") {
			st.Errors = append(st.Errors, e)
		}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w := &writer{ctx: ctx, tx: tx, root: root, st: st}
	seen := map[string]bool{}
	for _, it := range rep.Items {
		if !root.Unscraped && it.MetaOrigin != detect.OriginNFO {
			continue
		}
		if seen[it.Key] {
			continue
		}
		seen[it.Key] = true
		if _, err := w.item(it); err != nil {
			return fmt.Errorf("%s: %w", it.Key, err)
		}
		st.Items++
	}
	// Mark items that disappeared; never when the listing was incomplete.
	if len(walkErrors) == 0 {
		if err := s.markMissing(ctx, tx, root, seen, st); err != nil {
			return err
		}
	}
	// Collections without items go away.
	if _, err := tx.ExecContext(ctx, "DELETE FROM collection WHERE library_id=? AND id NOT IN (SELECT collection_id FROM media_item WHERE collection_id IS NOT NULL)", root.LibraryID); err != nil {
		return err
	}
	return tx.Commit()
}

func collectWalkErrors(d *detect.Dir) []string {
	var out []string
	if d.Err != "" {
		out = append(out, d.Path+": "+d.Err)
	}
	for _, s := range d.Dirs {
		out = append(out, collectWalkErrors(s)...)
	}
	return out
}

func (s *Scanner) markMissing(ctx context.Context, tx *sql.Tx, root library.Root, seen map[string]bool, st *Stats) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, ext_key, missing_scans FROM media_item WHERE root_id=?", root.ID)
	if err != nil {
		return err
	}
	type miss struct {
		id int64
		n  int
	}
	var gone []miss
	for rows.Next() {
		var id int64
		var key string
		var n int
		if err := rows.Scan(&id, &key, &n); err != nil {
			rows.Close()
			return err
		}
		if !seen[key] {
			gone = append(gone, miss{id, n + 1})
		}
	}
	rows.Close()
	for _, g := range gone {
		if g.n >= missingLimit {
			if err := library.DeleteItemsWhere(ctx, tx, "id=?", g.id); err != nil {
				return err
			}
			st.Deleted++
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE media_item SET status='missing', missing_scans=? WHERE id=?", g.n, g.id); err != nil {
			return err
		}
		st.Missing++
	}
	return nil
}

// nfoLoader serves NFOs from nfo_cache when (size, mtime) match and fetches
// the rest in parallel up front.
func (s *Scanner) nfoLoader(ctx context.Context, tree *detect.Dir, root library.Root, st *Stats, prune bool) (detect.NFOLoader, error) {
	type ref struct {
		path  string
		size  int64
		mtime string
	}
	var refs []ref
	var walk func(d *detect.Dir)
	walk = func(d *detect.Dir) {
		for _, f := range d.Files {
			if naming.IsNFO(f.Name) && f.Size > 0 && f.Size < 4<<20 {
				p := d.Path + "/" + f.Name
				if d.Path == "/" {
					p = "/" + f.Name
				}
				refs = append(refs, ref{p, f.Size, f.Modified.UTC().Format(time.RFC3339)})
			}
		}
		for _, sd := range d.Dirs {
			walk(sd)
		}
	}
	walk(tree)

	cache := map[string]ref{}
	data := map[string][]byte{}
	prefix := strings.TrimSuffix(root.Path, "/") + "/"
	// instr, not substr: substr counts characters, len() counts bytes.
	rows, err := s.DB.QueryContext(ctx, "SELECT path, size, mtime, data FROM nfo_cache WHERE instr(path, ?) = 1", prefix)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r ref
		var b []byte
		if err := rows.Scan(&r.path, &r.size, &r.mtime, &b); err != nil {
			rows.Close()
			return nil, err
		}
		cache[r.path] = r
		data[r.path] = b
	}
	rows.Close()

	var todo []ref
	current := map[string]bool{}
	for _, r := range refs {
		current[r.path] = true
		if c, ok := cache[r.path]; ok && c.size == r.size && c.mtime == r.mtime {
			continue
		}
		delete(data, r.path)
		todo = append(todo, r)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	ch := make(chan ref)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range ch {
				b, err := s.Fetch(ctx, r.path, 4<<20)
				if err != nil {
					continue
				}
				mu.Lock()
				data[r.path] = b
				mu.Unlock()
				s.DB.ExecContext(ctx, "INSERT INTO nfo_cache(path,size,mtime,data) VALUES(?,?,?,?) ON CONFLICT(path) DO UPDATE SET size=excluded.size, mtime=excluded.mtime, data=excluded.data",
					r.path, r.size, r.mtime, b)
			}
		}()
	}
	for _, r := range todo {
		ch <- r
	}
	close(ch)
	wg.Wait()
	st.NFORead += len(todo)
	if prune {
		for p := range cache {
			if !current[p] {
				s.DB.ExecContext(ctx, "DELETE FROM nfo_cache WHERE path=?", p)
			}
		}
	}
	return func(ctx context.Context, p string) ([]byte, error) {
		mu.Lock()
		b, ok := data[p]
		mu.Unlock()
		if ok {
			return b, nil
		}
		return s.Fetch(ctx, p, 4<<20)
	}, nil
}
