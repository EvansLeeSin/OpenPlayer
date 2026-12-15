package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path"
)

// GET /api/play/{id}: everything the app needs to play one play source
// straight from OpenList (URLs, the header to send, external subtitles).
// Progress and resume arrive in M5.

type playSubtitle struct {
	URL    string `json:"url"`
	Label  string `json:"label"`
	Lang   string `json:"lang,omitempty"`
	Format string `json:"format"`
	Forced bool   `json:"forced,omitempty"`
}

type playPart struct {
	No        int            `json:"no"`
	URL       string         `json:"url"`
	Name      string         `json:"name"`
	Size      int64          `json:"size"`
	Subtitles []playSubtitle `json:"subtitles"`
}

type playOut struct {
	SourceID int64             `json:"sourceId"`
	ItemID   int64             `json:"itemId"`
	Title    string            `json:"title"`
	Subtitle string            `json:"subtitle,omitempty"` // episode or version label
	Playable bool              `json:"playable"`
	Headers  map[string]string `json:"headers"`
	Parts    []playPart        `json:"parts"`
	// Where to start: the saved position unless it was finished.
	Resume *stateOut `json:"resume,omitempty"`
	// The next episode, for auto-play.
	Next *playNext `json:"next,omitempty"`
}

type playNext struct {
	SourceID int64  `json:"sourceId"`
	Episode  string `json:"episode"`
	Title    string `json:"title,omitempty"`
}

func (s *Server) play(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "播放来源编号不对")
		return
	}
	ctx := r.Context()
	db := s.Store.DB
	var out playOut
	var owner string
	var ownerID int64
	var label string
	err := db.QueryRowContext(ctx, "SELECT id, owner_type, owner_id, label, playable FROM play_source WHERE id=?", id).
		Scan(&out.SourceID, &owner, &ownerID, &label, &out.Playable)
	var private bool
	if err == nil {
		if owner == "episode" {
			var season, ep int
			var epTitle sql.NullString
			err = db.QueryRowContext(ctx, `SELECT e.item_id, e.season_no, e.episode_no, e.title, m.title, l.private
				FROM episode e JOIN media_item m ON m.id=e.item_id JOIN library l ON l.id=m.library_id WHERE e.id=?`, ownerID).
				Scan(&out.ItemID, &season, &ep, &epTitle, &out.Title, &private)
			out.Subtitle = episodeLabel(season, ep)
			if epTitle.String != "" {
				out.Subtitle += "　" + epTitle.String
			}
			if err == nil {
				if n, nerr := s.nextEpisode(ctx, out.ItemID, season, ep, false); nerr == nil && n != nil {
					out.Next = &playNext{SourceID: n.sourceID, Episode: episodeLabel(n.season, n.episode), Title: n.title}
				}
			}
		} else {
			out.ItemID = ownerID
			err = db.QueryRowContext(ctx, `SELECT m.title, l.private FROM media_item m JOIN library l ON l.id=m.library_id WHERE m.id=?`, ownerID).
				Scan(&out.Title, &private)
			out.Subtitle = label
		}
	}
	if err == nil && private && !s.unlocked(r) {
		err = errLocked
	}
	if err != nil {
		s.writeLookupError(w, err, "播放来源")
		return
	}
	tok, err := s.OpenList.AuthHeader(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "openlist_unreachable", "服务端连不上 OpenList："+err.Error())
		return
	}
	out.Headers = map[string]string{"Authorization": tok}
	if st, err := s.sourceState(ctx, id); err == nil && st != nil && !st.Finished && (st.Part > 0 || st.Position >= 10) {
		out.Resume = st
	}
	rows, err := db.QueryContext(ctx, "SELECT part_no, locator, COALESCE(size,0), subtitles_json FROM play_part WHERE play_source_id=? ORDER BY part_no", id)
	if err != nil {
		s.writeLookupError(w, err, "播放来源")
		return
	}
	defer rows.Close()
	out.Parts = []playPart{}
	for rows.Next() {
		var p playPart
		var loc, subs string
		if err := rows.Scan(&p.No, &loc, &p.Size, &subs); err != nil {
			s.writeLookupError(w, err, "播放来源")
			return
		}
		p.URL = s.OpenList.FileURL(loc, true, "")
		p.Name = path.Base(loc)
		var list []subtitleOut
		_ = json.Unmarshal([]byte(subs), &list)
		p.Subtitles = []playSubtitle{}
		for _, st := range list {
			p.Subtitles = append(p.Subtitles, playSubtitle{URL: s.OpenList.FileURL(st.Path, true, ""), Label: st.Label, Lang: st.Lang, Format: st.Format, Forced: st.Forced})
		}
		out.Parts = append(out.Parts, p)
	}
	writeJSON(w, http.StatusOK, out)
}
