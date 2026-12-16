package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// Playback progress (M5): one row per play source in playback_state.
// Positions are seconds within the current part (0-based part index).

const (
	finishedRatio  = 0.92 // past this share of the last part counts as watched
	continueMinSec = 30   // shorter starts do not show up in continue watching
	continueLimit  = 12
)

type stateOut struct {
	Part      int    `json:"part"`
	Position  int    `json:"position"`
	Duration  int    `json:"duration,omitempty"`
	Finished  bool   `json:"finished"`
	UpdatedAt string `json:"updatedAt"`
}

func (s *Server) sourceState(ctx context.Context, sourceID int64) (*stateOut, error) {
	var st stateOut
	err := s.Store.DB.QueryRowContext(ctx, `SELECT part_no, position, COALESCE(duration,0), finished, updated_at
		FROM playback_state WHERE play_source_id=?`, sourceID).Scan(&st.Part, &st.Position, &st.Duration, &st.Finished, &st.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// sourceOwner returns the item of a play source and whether its library is private.
func (s *Server) sourceOwner(ctx context.Context, sourceID int64) (itemID int64, parts int, private bool, err error) {
	var owner string
	var ownerID int64
	err = s.Store.DB.QueryRowContext(ctx, `SELECT owner_type, owner_id, (SELECT COUNT(*) FROM play_part WHERE play_source_id=ps.id)
		FROM play_source ps WHERE id=?`, sourceID).Scan(&owner, &ownerID, &parts)
	if err != nil {
		return
	}
	itemID = ownerID
	if owner == "episode" {
		if err = s.Store.DB.QueryRowContext(ctx, "SELECT item_id FROM episode WHERE id=?", ownerID).Scan(&itemID); err != nil {
			return
		}
	}
	err = s.Store.DB.QueryRowContext(ctx, "SELECT l.private FROM media_item m JOIN library l ON l.id=m.library_id WHERE m.id=?", itemID).Scan(&private)
	return
}

func (s *Server) progress(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SourceID int64   `json:"sourceId"`
		Part     int     `json:"part"`
		Position float64 `json:"position"`
		Duration float64 `json:"duration"`
		Finished bool    `json:"finished"`
		Device   string  `json:"device"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || body.SourceID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "进度内容不对")
		return
	}
	ctx := r.Context()
	_, parts, private, err := s.sourceOwner(ctx, body.SourceID)
	if err == nil && private && !s.unlocked(r) {
		err = errLocked
	}
	if err != nil {
		s.writeLookupError(w, err, "播放来源")
		return
	}
	pos, dur := int(body.Position), int(body.Duration)
	if pos < 0 {
		pos = 0
	}
	last := body.Part >= parts-1
	finished := body.Finished || (last && dur > 0 && float64(pos) >= finishedRatio*float64(dur))
	if len(body.Device) > 100 {
		body.Device = body.Device[:100]
	}
	_, err = s.Store.DB.ExecContext(ctx, `INSERT INTO playback_state(play_source_id, part_no, position, duration, finished, updated_at, device)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(play_source_id) DO UPDATE SET part_no=excluded.part_no, position=excluded.position,
		duration=excluded.duration, finished=excluded.finished, updated_at=excluded.updated_at, device=excluded.device`,
		body.SourceID, body.Part, pos, nullInt(dur), finished, nowText(), body.Device)
	if err != nil {
		s.writeLookupError(w, err, "播放来源")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"finished": finished})
}

// testNow overrides the clock in tests.
var testNow func() string

func nowText() string {
	if testNow != nil {
		return testNow()
	}
	return time.Now().UTC().Format(time.RFC3339)
}

func nullInt(n int) any {
	if n <= 0 {
		return nil
	}
	return n
}

// POST /api/items/{id}/watched {"watched":true,"episodeId":0}
func (s *Server) setWatched(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	var body struct {
		Watched   bool  `json:"watched"`
		EpisodeID int64 `json:"episodeId"`
	}
	if !ok || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求内容不对")
		return
	}
	ctx := r.Context()
	db := s.Store.DB
	var kind string
	var private bool
	err := db.QueryRowContext(ctx, "SELECT m.kind, l.private FROM media_item m JOIN library l ON l.id=m.library_id WHERE m.id=? AND m.status='ok'", id).Scan(&kind, &private)
	if err == nil && private && !s.unlocked(r) {
		err = errLocked
	}
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	var q string
	var args []any
	switch {
	case body.EpisodeID != 0:
		q, args = "SELECT ps.id FROM play_source ps JOIN episode e ON e.id=ps.owner_id WHERE ps.owner_type='episode' AND e.id=? AND e.item_id=?", []any{body.EpisodeID, id}
	case kind == "tvshow":
		q, args = "SELECT ps.id FROM play_source ps JOIN episode e ON e.id=ps.owner_id WHERE ps.owner_type='episode' AND e.item_id=?", []any{id}
	default:
		q, args = "SELECT id FROM play_source WHERE owner_type='item' AND owner_id=?", []any{id}
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	var ids []int64
	for rows.Next() {
		var sid int64
		if rows.Scan(&sid) == nil {
			ids = append(ids, sid)
		}
	}
	rows.Close()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, sid := range ids {
		if body.Watched {
			_, err = db.ExecContext(ctx, `INSERT INTO playback_state(play_source_id, part_no, position, finished, updated_at, device)
				VALUES(?,0,0,1,?,'') ON CONFLICT(play_source_id) DO UPDATE SET finished=1, position=0, part_no=0, updated_at=excluded.updated_at`, sid, now)
		} else {
			_, err = db.ExecContext(ctx, "DELETE FROM playback_state WHERE play_source_id=?", sid)
		}
		if err != nil {
			s.writeLookupError(w, err, "条目")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- progress on cards ----

type itemProgress struct {
	progress float64
	watched  bool
}

// itemProgresses: movies by their most recent version, shows by the share
// of episodes watched.
func (s *Server) itemProgresses(ctx context.Context) (map[int64]itemProgress, error) {
	db := s.Store.DB
	out := map[int64]itemProgress{}
	rows, err := db.QueryContext(ctx, `SELECT ps.owner_id, st.part_no, st.position, COALESCE(st.duration,0), st.finished,
		(SELECT COUNT(*) FROM play_part WHERE play_source_id=ps.id)
		FROM playback_state st JOIN play_source ps ON ps.id=st.play_source_id
		WHERE ps.owner_type='item' ORDER BY st.updated_at`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var item int64
		var part, pos, dur, parts int
		var fin bool
		if err := rows.Scan(&item, &part, &pos, &dur, &fin, &parts); err != nil {
			rows.Close()
			return nil, err
		}
		p := itemProgress{watched: fin}
		if !fin && dur > 0 && parts > 0 {
			p.progress = (float64(part) + float64(pos)/float64(dur)) / float64(parts)
		}
		out[item] = p // later rows (newer) win
	}
	rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT e.item_id, COUNT(DISTINCT e.id),
		COUNT(DISTINCT CASE WHEN st.finished=1 THEN e.id END)
		FROM episode e
		LEFT JOIN play_source ps ON ps.owner_type='episode' AND ps.owner_id=e.id
		LEFT JOIN playback_state st ON st.play_source_id=ps.id
		GROUP BY e.item_id HAVING COUNT(st.play_source_id) > 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item int64
		var total, done int
		if err := rows.Scan(&item, &total, &done); err != nil {
			return nil, err
		}
		p := itemProgress{watched: total > 0 && done == total}
		if !p.watched && total > 0 {
			p.progress = float64(done) / float64(total)
		}
		out[item] = p
	}
	return out, rows.Err()
}

func (s *Server) annotate(ctx context.Context, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	m, err := s.itemProgresses(ctx)
	if err != nil {
		return err
	}
	for i := range entries {
		if entries[i].Type != "item" {
			continue
		}
		if p, ok := m[entries[i].ID]; ok {
			entries[i].Progress, entries[i].Watched = p.progress, p.watched
		}
	}
	return nil
}

// ---- continue watching ----

type continueOut struct {
	ItemID       int64  `json:"itemId"`
	SourceID     int64  `json:"sourceId"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Episode      string `json:"episode,omitempty"`
	EpisodeTitle string `json:"episodeTitle,omitempty"`
	Part         int    `json:"part"`
	Parts        int    `json:"parts"`
	Position     int    `json:"position"`
	Duration     int    `json:"duration,omitempty"`
	NextUp       bool   `json:"nextUp,omitempty"` // the next episode, from the start
	LibraryID    int64  `json:"libraryId"`
	Fanart       *Img   `json:"fanart,omitempty"`
	Poster       *Img   `json:"poster,omitempty"`
	UpdatedAt    string `json:"updatedAt"`
}

func episodeLabel(season, ep int) string {
	if season == 0 {
		return fmt.Sprintf("特别篇 %d", ep)
	}
	return fmt.Sprintf("第 %d 季第 %d 集", season, ep)
}

func (s *Server) continueWatching(ctx context.Context, unlocked bool) ([]continueOut, error) {
	db := s.Store.DB
	rows, err := db.QueryContext(ctx, `SELECT st.play_source_id, st.part_no, st.position, COALESCE(st.duration,0), st.finished, st.updated_at,
		ps.owner_type, ps.owner_id, (SELECT COUNT(*) FROM play_part WHERE play_source_id=ps.id)
		FROM playback_state st JOIN play_source ps ON ps.id=st.play_source_id
		ORDER BY st.updated_at DESC LIMIT 300`)
	if err != nil {
		return nil, err
	}
	type row struct {
		source        int64
		part, pos     int
		dur, parts    int
		fin           bool
		updated       string
		owner         string
		ownerID, item int64
		season, ep    int
		epTitle       string
	}
	var list []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.source, &x.part, &x.pos, &x.dur, &x.fin, &x.updated, &x.owner, &x.ownerID, &x.parts); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, x)
	}
	rows.Close()
	dismissed := map[int64]string{}
	if drows, err := db.QueryContext(ctx, "SELECT item_id, dismissed_at FROM continue_dismissed"); err == nil {
		for drows.Next() {
			var id int64
			var at string
			if drows.Scan(&id, &at) == nil {
				dismissed[id] = at
			}
		}
		drows.Close()
	}
	seen := map[int64]bool{}
	var out []continueOut
	for _, x := range list {
		x.item = x.ownerID
		if x.owner == "episode" {
			var t sql.NullString
			if err := db.QueryRowContext(ctx, "SELECT item_id, season_no, episode_no, title FROM episode WHERE id=?", x.ownerID).
				Scan(&x.item, &x.season, &x.ep, &t); err != nil {
				continue
			}
			x.epTitle = t.String
		}
		if seen[x.item] {
			continue
		}
		seen[x.item] = true
		if at, ok := dismissed[x.item]; ok && at >= x.updated {
			continue
		}
		var c continueOut
		var private bool
		var p [2]struct {
			id, w, h  sql.NullInt64
			color, bh sql.NullString
		}
		err := db.QueryRowContext(ctx, `SELECT m.kind, m.title, m.library_id, l.private, `+imgCols("fa")+`, `+imgCols("pa")+`
			FROM media_item m JOIN library l ON l.id=m.library_id
			LEFT JOIN artwork fa ON fa.id=m.fanart_artwork_id LEFT JOIN artwork pa ON pa.id=m.poster_artwork_id
			WHERE m.id=? AND m.status='ok'`, x.item).Scan(&c.Kind, &c.Title, &c.LibraryID, &private,
			&p[0].id, &p[0].w, &p[0].h, &p[0].color, &p[0].bh, &p[1].id, &p[1].w, &p[1].h, &p[1].color, &p[1].bh)
		if err != nil || (private && !unlocked) {
			continue
		}
		c.ItemID, c.UpdatedAt = x.item, x.updated
		c.Fanart = img(p[0].id, p[0].w, p[0].h, p[0].color, p[0].bh)
		c.Poster = img(p[1].id, p[1].w, p[1].h, p[1].color, p[1].bh)
		switch {
		case !x.fin && (x.part > 0 || x.pos >= continueMinSec):
			c.SourceID, c.Part, c.Parts, c.Position, c.Duration = x.source, x.part, x.parts, x.pos, x.dur
			if x.owner == "episode" {
				c.Episode, c.EpisodeTitle = episodeLabel(x.season, x.ep), x.epTitle
			}
		case x.fin && x.owner == "episode":
			next, err := s.nextEpisode(ctx, x.item, x.season, x.ep, true)
			if err != nil || next == nil {
				continue
			}
			c.SourceID, c.Parts, c.NextUp = next.sourceID, next.parts, true
			c.Episode, c.EpisodeTitle = episodeLabel(next.season, next.episode), next.title
		default:
			continue
		}
		out = append(out, c)
		if len(out) >= continueLimit {
			break
		}
	}
	return out, nil
}

type nextEp struct {
	episodeID       int64
	sourceID        int64
	season, episode int
	title           string
	parts           int
}

// nextEpisode: the first episode after (season, ep) that has a playable source;
// specials (season 0) come last.
// skipWatched leaves out episodes already watched (continue watching);
// auto-play after an episode does not (rewatching a season).
func (s *Server) nextEpisode(ctx context.Context, item int64, season, ep int, skipWatched bool) (*nextEp, error) {
	cond := ""
	if skipWatched {
		cond = ` AND NOT EXISTS (SELECT 1 FROM play_source ps2 JOIN playback_state st ON st.play_source_id=ps2.id
			WHERE ps2.owner_type='episode' AND ps2.owner_id=e.id AND st.finished=1)`
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT e.id, e.season_no, e.episode_no, COALESCE(e.title,''),
		(SELECT ps.id FROM play_source ps WHERE ps.owner_type='episode' AND ps.owner_id=e.id AND ps.playable=1 ORDER BY ps.priority, ps.id LIMIT 1)
		FROM episode e WHERE e.item_id=?`+cond, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	key := func(sn, en int) int {
		if sn == 0 {
			sn = 10000
		}
		return sn*100000 + en
	}
	cur := key(season, ep)
	var cands []nextEp
	for rows.Next() {
		var n nextEp
		var src sql.NullInt64
		if err := rows.Scan(&n.episodeID, &n.season, &n.episode, &n.title, &src); err != nil {
			return nil, err
		}
		if !src.Valid || key(n.season, n.episode) <= cur {
			continue
		}
		n.sourceID = src.Int64
		cands = append(cands, n)
	}
	if len(cands) == 0 {
		return nil, rows.Err()
	}
	sort.Slice(cands, func(i, j int) bool {
		return key(cands[i].season, cands[i].episode) < key(cands[j].season, cands[j].episode)
	})
	n := cands[0]
	_ = s.Store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM play_part WHERE play_source_id=?", n.sourceID).Scan(&n.parts)
	return &n, nil
}
