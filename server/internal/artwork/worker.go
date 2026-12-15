package artwork

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/tmdb"
)

type candidate struct {
	Ref    string `json:"ref"`
	Remote bool   `json:"remote"`
	Crop   string `json:"crop"`
}

// Wake asks the worker to look for pending items now.
func (s *Service) Wake() {
	select {
	case s.wakeCh() <- struct{}{}:
	default:
	}
}

// Run processes items whose artwork is pending until ctx ends.
func (s *Service) Run(ctx context.Context, workers int) {
	wake := s.wakeCh()
	for {
		n := s.RunOnce(ctx, workers)
		if ctx.Err() != nil {
			return
		}
		if n > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(15 * time.Minute):
		}
	}
}

type pendingItem struct {
	id              int64
	kind            string
	art, ids        string
	sourceID        int64
	title, original string
	year            int
	private         bool
	hasCode         bool
}

// RunOnce processes up to 50 pending items and returns how many it handled.
func (s *Service) RunOnce(ctx context.Context, workers int) int {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.kind, m.art_json, m.uniqueids_json, m.source_id, m.title,
		COALESCE(m.original_title,''), COALESCE(m.year,0), l.private, COALESCE(m.code,'')<>''
		FROM media_item m JOIN library l ON l.id=m.library_id
		WHERE m.art_status='pending' AND m.status='ok' ORDER BY m.added_at DESC LIMIT 50`)
	if err != nil {
		return 0
	}
	var items []pendingItem
	for rows.Next() {
		var p pendingItem
		if err := rows.Scan(&p.id, &p.kind, &p.art, &p.ids, &p.sourceID, &p.title, &p.original, &p.year, &p.private, &p.hasCode); err == nil {
			items = append(items, p)
		}
	}
	rows.Close()
	if workers < 1 {
		workers = 1
	}
	ch := make(chan pendingItem)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ch {
				s.processItem(ctx, p)
			}
		}()
	}
	for _, p := range items {
		ch <- p
	}
	close(ch)
	wg.Wait()
	return len(items)
}

var roles = []struct{ role, column string }{
	{"poster", "poster_artwork_id"},
	{"fanart", "fanart_artwork_id"},
	{"logo", "logo_artwork_id"},
}

func (s *Service) processItem(ctx context.Context, p pendingItem) {
	var art map[string][]candidate
	_ = json.Unmarshal([]byte(p.art), &art)
	var ids map[string]string
	_ = json.Unmarshal([]byte(p.ids), &ids)
	var tm *tmdb.Images
	tmLoaded := false
	tmKind := "movie"
	if p.kind == "tvshow" {
		tmKind = "tv"
	}
	loadTMDB := func() *tmdb.Images {
		if tmLoaded || s.TMDB == nil {
			return tm
		}
		tmLoaded = true
		id := ids["tmdb"]
		if id == "" && ids["imdb"] != "" {
			id, _ = s.TMDB.FindIMDb(ctx, tmKind, ids["imdb"])
		}
		// Search by title + year, but never for private libraries (titles
		// would leave the house) or code-named releases.
		if id == "" && !p.private && !p.hasCode && p.year > 0 {
			id, _ = s.TMDB.Search(ctx, tmKind, p.title, p.year)
			if id == "" && p.original != "" && p.original != p.title {
				id, _ = s.TMDB.Search(ctx, tmKind, p.original, p.year)
			}
		}
		if id == "" {
			return nil
		}
		im, err := s.TMDB.Images(ctx, tmKind, id)
		if err != nil {
			s.Log.Debug("tmdb images", "item", p.id, "err", err)
			return nil
		}
		tm = im
		return tm
	}

	for _, r := range roles {
		chosen := int64(0)
		try := func(kind, ref, crop string) {
			if chosen != 0 || ref == "" {
				return
			}
			id, err := EnsureRow(ctx, s.DB, r.role, kind, ref, crop, p.sourceID)
			if err != nil {
				return
			}
			if _, err := s.Ensure(ctx, id); err == nil {
				chosen = id
			}
		}
		for _, c := range art[r.role] {
			kind := "source"
			if c.Remote {
				kind = "remote"
			}
			try(kind, c.Ref, c.Crop)
		}
		if chosen == 0 {
			if im := loadTMDB(); im != nil {
				switch r.role {
				case "poster":
					if x := tmdb.Pick(im.Posters, "zh", "en", ""); x != nil {
						try("remote", s.TMDB.URL("w780", x.FilePath), "")
					}
				case "fanart":
					if x := tmdb.Pick(im.Backdrops, "", "en", "zh"); x != nil {
						try("remote", s.TMDB.URL("w1280", x.FilePath), "")
					}
				case "logo":
					if x := tmdb.Pick(im.Logos, "zh", "en"); x != nil {
						try("remote", s.TMDB.URL("w500", x.FilePath), "")
					}
				}
			}
		}
		if chosen == 0 && r.role != "logo" && s.FFmpeg != "" {
			if v := s.firstVideo(ctx, p); v != "" {
				try("frame", v, "")
			}
		}
		var val any
		if chosen != 0 {
			val = chosen
		}
		s.DB.ExecContext(ctx, "UPDATE media_item SET "+r.column+"=? WHERE id=?", val, p.id)
	}
	s.DB.ExecContext(ctx, "UPDATE media_item SET art_status='done' WHERE id=? AND art_json=?", p.id, p.art)
}

func (s *Service) firstVideo(ctx context.Context, p pendingItem) string {
	var loc string
	var err error
	if p.kind == "tvshow" {
		err = s.DB.QueryRowContext(ctx, `SELECT pp.locator FROM episode e
			JOIN play_source ps ON ps.owner_type='episode' AND ps.owner_id=e.id
			JOIN play_part pp ON pp.play_source_id=ps.id
			WHERE e.item_id=? AND ps.playable=1 ORDER BY e.season_no=0, e.season_no, e.episode_no, ps.priority, pp.part_no LIMIT 1`, p.id).Scan(&loc)
	} else {
		err = s.DB.QueryRowContext(ctx, `SELECT pp.locator FROM play_source ps JOIN play_part pp ON pp.play_source_id=ps.id
			WHERE ps.owner_type='item' AND ps.owner_id=? AND ps.playable=1 ORDER BY ps.priority, pp.part_no LIMIT 1`, p.id).Scan(&loc)
	}
	if err != nil && err != sql.ErrNoRows {
		return ""
	}
	return loc
}
