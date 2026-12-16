package scan

import (
	"context"
	"database/sql"
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/artwork"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/detect"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/nfo"
)

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return "[]"
	}
	return string(b)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullFloat(f float64) any {
	if f == 0 {
		return nil
	}
	return f
}

type writer struct {
	ctx  context.Context
	tx   *sql.Tx
	root library.Root
	st   *Stats
}

// ensureArtwork returns the artwork row for an origin, creating it pending.
func (w *writer) ensureArtwork(typ string, ref detect.ArtRef, sourceID int64) (int64, error) {
	kind := "source"
	if ref.Remote {
		kind = "remote"
	}
	return artwork.EnsureRow(w.ctx, w.tx, typ, kind, ref.Ref, ref.Crop, sourceID)
}

func (w *writer) collection(c *detect.Collection) (any, error) {
	if c == nil {
		return nil, nil
	}
	// Loose videos directly in a library root are that library's own
	// items, not a "release pack" named after the root folder.
	if c.Kind == "pack" && strings.TrimSuffix(c.Dir, "/") == strings.TrimSuffix(w.root.Path, "/") {
		return nil, nil
	}
	var id int64
	err := w.tx.QueryRowContext(w.ctx, "SELECT id FROM collection WHERE library_id=? AND kind=? AND name=? AND COALESCE(dir_path,'')=?",
		w.root.LibraryID, c.Kind, c.Name, c.Dir).Scan(&id)
	if err == sql.ErrNoRows {
		res, err := w.tx.ExecContext(w.ctx, "INSERT INTO collection(library_id, kind, name, dir_path) VALUES(?,?,?,?)",
			w.root.LibraryID, c.Kind, c.Name, nullStr(c.Dir))
		if err != nil {
			return nil, err
		}
		id, _ = res.LastInsertId()
	} else if err != nil {
		return nil, err
	}
	if len(c.Poster) > 0 {
		aid, err := w.ensureArtwork("poster", c.Poster[0], w.root.SourceID)
		if err != nil {
			return nil, err
		}
		if _, err := w.tx.ExecContext(w.ctx, "UPDATE collection SET poster_artwork_id=? WHERE id=? AND poster_artwork_id IS NULL", aid, id); err != nil {
			return nil, err
		}
	}
	return id, nil
}

// item upserts one detected item and everything under it.
func (w *writer) item(it *detect.Item) (int64, error) {
	collID, err := w.collection(it.Collection)
	if err != nil {
		return 0, err
	}
	doc := it.NFO
	if doc == nil {
		doc = &nfo.Doc{UniqueIDs: map[string]string{}, Extra: map[string]string{}}
	}
	if it.Code != "" {
		doc.UniqueIDs["num"] = it.Code
	}
	sortTitle := doc.SortTitle
	if sortTitle == "" || sortTitle == doc.Title {
		sortTitle = it.Title
	}
	py := library.Pinyin(sortTitle)
	search := library.SearchText(it.Title, doc.OriginalTitle, it.Code, it.Parsed.Studio)
	artJSON, _ := json.Marshal(it.Art)
	if it.Art == nil {
		artJSON = []byte("{}")
	}
	studio := strings.Join(doc.Studios, " / ")
	if studio == "" {
		studio = it.Parsed.Studio
	}
	premiered := doc.Premiered
	if premiered == "" {
		premiered = it.Parsed.Date
	}
	added := addedAt(it)

	// A library picked by hand in the app wins over the root's library;
	// the item then leaves its folder's collection.
	libID := w.root.LibraryID
	var coll any = collID
	var override int64
	err = w.tx.QueryRowContext(w.ctx, "SELECT library_id FROM item_library_override WHERE source_id=? AND ext_key=?", w.root.SourceID, it.Key).Scan(&override)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	if override != 0 && override != w.root.LibraryID {
		libID, coll = override, nil
	}

	var id int64
	var oldArt string
	err = w.tx.QueryRowContext(w.ctx, "SELECT id, art_json FROM media_item WHERE source_id=? AND ext_key=?", w.root.SourceID, it.Key).Scan(&id, &oldArt)
	isNew := err == sql.ErrNoRows
	if err != nil && !isNew {
		return 0, err
	}
	args := []any{
		libID, w.root.ID, coll, it.Kind, it.Title, nullStr(doc.OriginalTitle), sortTitle, py,
		nullInt(it.Year), nullStr(doc.Plot), nullStr(doc.Tagline), nullFloat(doc.Rating), nullInt(doc.Runtime),
		nullStr(premiered), nullStr(doc.MPAA), nullStr(studio), nullStr(strings.Join(doc.Directors, " / ")),
		jsonText(doc.UniqueIDs), jsonText(doc.Genres), jsonText(doc.Tags), jsonText(doc.Extra),
		it.MetaOrigin, nullStr(it.NFOPath), nullStr(it.Code), b2i(it.Unplayable), string(artJSON), search, now(),
	}
	if isNew {
		res, err := w.tx.ExecContext(w.ctx, `INSERT INTO media_item(
			library_id, root_id, collection_id, kind, title, original_title, sort_title, sort_pinyin,
			year, plot, tagline, rating, runtime, premiered, mpaa, studio, director,
			uniqueids_json, genres_json, tags_json, extra_json,
			meta_origin, nfo_path, code, unplayable, art_json, search_text, updated_at,
			source_id, ext_key, added_at, status, missing_scans, art_status)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'ok',0,'pending')`,
			append(args, w.root.SourceID, it.Key, added)...)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
		w.st.New++
	} else {
		artStatus := "art_status"
		if oldArt != string(artJSON) {
			artStatus = "'pending'"
		}
		_, err := w.tx.ExecContext(w.ctx, `UPDATE media_item SET
			library_id=?, root_id=?, collection_id=?, kind=?, title=?, original_title=?, sort_title=?, sort_pinyin=?,
			year=?, plot=?, tagline=?, rating=?, runtime=?, premiered=?, mpaa=?, studio=?, director=?,
			uniqueids_json=?, genres_json=?, tags_json=?, extra_json=?,
			meta_origin=?, nfo_path=?, code=?, unplayable=?, art_json=?, search_text=?, updated_at=?,
			status='ok', missing_scans=0, art_status=`+artStatus+` WHERE id=?`, append(args, id)...)
		if err != nil {
			return 0, err
		}
		w.st.Updated++
	}

	if err := w.people(id, doc); err != nil {
		return 0, err
	}
	if err := w.extras(id, it.Extrafanart); err != nil {
		return 0, err
	}
	if it.Kind == detect.KindTVShow {
		return id, w.seasons(id, it)
	}
	return id, w.sources("item", id, it.Versions, doc)
}

func addedAt(it *detect.Item) string {
	var newest time.Time
	visit := func(vs []detect.Version) {
		for _, v := range vs {
			for _, p := range v.Parts {
				if p.Modified.After(newest) {
					newest = p.Modified
				}
			}
		}
	}
	visit(it.Versions)
	for _, s := range it.Seasons {
		for _, e := range s.Episodes {
			visit(e.Versions)
		}
	}
	if newest.IsZero() || newest.After(time.Now()) {
		return now()
	}
	return newest.UTC().Format(time.RFC3339)
}

func (w *writer) people(itemID int64, doc *nfo.Doc) error {
	if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM item_person WHERE item_id=?", itemID); err != nil {
		return err
	}
	add := func(name, role, character, thumb string, ord int) error {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil
		}
		var pid int64
		err := w.tx.QueryRowContext(w.ctx, "SELECT id FROM person WHERE name=?", name).Scan(&pid)
		if err == sql.ErrNoRows {
			res, err := w.tx.ExecContext(w.ctx, "INSERT INTO person(name) VALUES(?)", name)
			if err != nil {
				return err
			}
			pid, _ = res.LastInsertId()
		} else if err != nil {
			return err
		}
		if nfo.IsRemote(thumb) {
			aid, err := artwork.EnsureRow(w.ctx, w.tx, "person", "remote", thumb, "", 0)
			if err != nil {
				return err
			}
			if _, err := w.tx.ExecContext(w.ctx, "UPDATE person SET thumb_artwork_id=? WHERE id=? AND thumb_artwork_id IS NULL", aid, pid); err != nil {
				return err
			}
		}
		_, err = w.tx.ExecContext(w.ctx, "INSERT OR IGNORE INTO item_person(item_id, person_id, role, character, ord) VALUES(?,?,?,?,?)",
			itemID, pid, role, nullStr(character), ord)
		return err
	}
	for i, a := range doc.Actors {
		ord := a.Order
		if ord == 0 {
			ord = i
		}
		if err := add(a.Name, "actor", a.Role, a.Thumb, ord); err != nil {
			return err
		}
	}
	for i, d := range doc.Directors {
		if err := add(d, "director", "", "", i); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) extras(itemID int64, refs []detect.ArtRef) error {
	if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM extra_artwork WHERE item_id=?", itemID); err != nil {
		return err
	}
	for i, r := range refs {
		aid, err := w.ensureArtwork("extrafanart", r, w.root.SourceID)
		if err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(w.ctx, "INSERT OR IGNORE INTO extra_artwork(item_id, artwork_id, ord) VALUES(?,?,?)", itemID, aid, i); err != nil {
			return err
		}
	}
	return nil
}

var resLabelRe = regexp.MustCompile(`(?i)(2160p|1080p|1080i|720p|576p|480p|4k|uhd)`)

// sources syncs play sources by label so their ids (and playback progress)
// survive rescans.
func (w *writer) sources(ownerType string, ownerID int64, versions []detect.Version, doc *nfo.Doc) error {
	type existing struct {
		id    int64
		label string
	}
	rows, err := w.tx.QueryContext(w.ctx, "SELECT id, label FROM play_source WHERE owner_type=? AND owner_id=? ORDER BY priority, id", ownerType, ownerID)
	if err != nil {
		return err
	}
	var old []existing
	for rows.Next() {
		var e existing
		if err := rows.Scan(&e.id, &e.label); err != nil {
			rows.Close()
			return err
		}
		old = append(old, e)
	}
	rows.Close()
	used := map[int64]bool{}
	for i, v := range versions {
		var sid int64
		for _, e := range old {
			if !used[e.id] && e.label == v.Label {
				sid = e.id
				break
			}
		}
		tech := techInfo(v, doc, len(versions) == 1)
		if sid == 0 {
			res, err := w.tx.ExecContext(w.ctx, `INSERT INTO play_source(owner_type, owner_id, source_id, label, priority,
				container, resolution, video_codec, hdr, audio_codec, channels, duration, playable) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				ownerType, ownerID, w.root.SourceID, v.Label, i, tech.container, nullStr(tech.resolution), nullStr(tech.vcodec),
				nullStr(tech.hdr), nullStr(tech.acodec), nullInt(tech.channels), nullInt(tech.duration), b2i(tech.playable))
			if err != nil {
				return err
			}
			sid, _ = res.LastInsertId()
		} else {
			_, err := w.tx.ExecContext(w.ctx, `UPDATE play_source SET priority=?, container=?, resolution=?, video_codec=?, hdr=?,
				audio_codec=?, channels=?, duration=?, playable=? WHERE id=?`,
				i, tech.container, nullStr(tech.resolution), nullStr(tech.vcodec), nullStr(tech.hdr), nullStr(tech.acodec),
				nullInt(tech.channels), nullInt(tech.duration), b2i(tech.playable), sid)
			if err != nil {
				return err
			}
		}
		used[sid] = true
		for n, p := range v.Parts {
			subs, _ := json.Marshal(p.Subtitles)
			if p.Subtitles == nil {
				subs = []byte("[]")
			}
			var mod any
			if !p.Modified.IsZero() {
				mod = p.Modified.UTC().Format(time.RFC3339)
			}
			_, err := w.tx.ExecContext(w.ctx, `INSERT INTO play_part(play_source_id, part_no, locator, size, subtitles_json, modified)
				VALUES(?,?,?,?,?,?) ON CONFLICT(play_source_id, part_no) DO UPDATE SET
				locator=excluded.locator, size=excluded.size, subtitles_json=excluded.subtitles_json, modified=excluded.modified`,
				sid, n+1, p.Path, p.Size, string(subs), mod)
			if err != nil {
				return err
			}
		}
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM play_part WHERE play_source_id=? AND part_no>?", sid, len(v.Parts)); err != nil {
			return err
		}
	}
	for _, e := range old {
		if !used[e.id] {
			if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM play_source WHERE id=?", e.id); err != nil {
				return err
			}
		}
	}
	return nil
}

type tech struct {
	container, resolution, vcodec, hdr, acodec string
	channels, duration                         int
	playable                                   bool
}

func techInfo(v detect.Version, doc *nfo.Doc, single bool) tech {
	t := tech{playable: true}
	if len(v.Parts) > 0 {
		t.container = naming.Ext(v.Parts[0].Path)
		t.playable = !naming.IsDiscImage(v.Parts[0].Path)
		if m := resLabelRe.FindString(v.Label); m != "" {
			t.resolution = normRes(m)
		} else if p := naming.ParseName(naming.Base(path.Base(v.Parts[0].Path))); p.Resolution != "" {
			t.resolution = p.Resolution
		}
	}
	if single && doc != nil {
		if vs := doc.Video; vs != nil {
			t.vcodec, t.hdr, t.duration = vs.Codec, vs.HDR, vs.Duration
			if t.resolution == "" && vs.Height > 0 {
				t.resolution = resFromHeight(vs.Width, vs.Height)
			}
		}
		if len(doc.Audio) > 0 {
			t.acodec, t.channels = doc.Audio[0].Codec, doc.Audio[0].Channels
		}
		if t.duration == 0 && doc.Runtime > 0 {
			t.duration = doc.Runtime * 60
		}
	}
	return t
}

func normRes(s string) string {
	switch strings.ToLower(s) {
	case "4k", "uhd":
		return "2160p"
	}
	return strings.ToLower(s)
}

func resFromHeight(w, h int) string {
	switch {
	case w >= 3200 || h >= 2000:
		return "2160p"
	case w >= 1800 || h >= 1000:
		return "1080p"
	case w >= 1200 || h >= 700:
		return "720p"
	default:
		return strconv.Itoa(h) + "p"
	}
}

func (w *writer) seasons(itemID int64, it *detect.Item) error {
	keepSeason := map[int64]bool{}
	keepEp := map[int64]bool{}
	for _, s := range it.Seasons {
		posters, _ := json.Marshal(s.Poster)
		if s.Poster == nil {
			posters = []byte("[]")
		}
		var sid int64
		err := w.tx.QueryRowContext(w.ctx, `INSERT INTO season(item_id, number, title, plot, poster_json) VALUES(?,?,?,?,?)
			ON CONFLICT(item_id, number) DO UPDATE SET title=excluded.title, plot=excluded.plot, poster_json=excluded.poster_json
			RETURNING id`, itemID, s.Number, nullStr(s.Title), nullStr(s.Plot), string(posters)).Scan(&sid)
		if err != nil {
			return err
		}
		keepSeason[sid] = true
		if len(s.Poster) > 0 {
			aid, err := w.ensureArtwork("season_poster", s.Poster[0], w.root.SourceID)
			if err != nil {
				return err
			}
			if _, err := w.tx.ExecContext(w.ctx, "UPDATE season SET poster_artwork_id=? WHERE id=?", aid, sid); err != nil {
				return err
			}
		}
		for _, e := range s.Episodes {
			thumbs, _ := json.Marshal(e.Thumb)
			if e.Thumb == nil {
				thumbs = []byte("[]")
			}
			var plot, aired string
			var runtime int
			if e.NFO != nil {
				plot, aired, runtime = e.NFO.Plot, e.NFO.Aired, e.NFO.Runtime
			}
			var eid int64
			err := w.tx.QueryRowContext(w.ctx, `INSERT INTO episode(item_id, season_id, season_no, episode_no, episode_end, ext_key, title, plot, aired, runtime, thumb_json)
				VALUES(?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(item_id, season_no, episode_no, ext_key) DO UPDATE SET season_id=excluded.season_id, episode_end=excluded.episode_end,
				title=excluded.title, plot=excluded.plot, aired=excluded.aired, runtime=excluded.runtime, thumb_json=excluded.thumb_json
				RETURNING id`, itemID, sid, e.Season, e.Episode, nullInt(e.EpisodeEnd), e.Key, nullStr(e.Title), nullStr(plot),
				nullStr(aired), nullInt(runtime), string(thumbs)).Scan(&eid)
			if err != nil {
				return err
			}
			keepEp[eid] = true
			var thumb detect.ArtRef
			kind := ""
			if len(e.Thumb) > 0 {
				thumb = e.Thumb[0]
			} else if len(e.Versions) > 0 && len(e.Versions[0].Parts) > 0 {
				thumb, kind = detect.ArtRef{Ref: e.Versions[0].Parts[0].Path}, "frame"
			}
			if thumb.Ref != "" {
				var aid int64
				var err error
				if kind == "frame" {
					aid, err = artwork.EnsureRow(w.ctx, w.tx, "thumb", "frame", thumb.Ref, "", w.root.SourceID)
				} else {
					aid, err = w.ensureArtwork("thumb", thumb, w.root.SourceID)
				}
				if err != nil {
					return err
				}
				if _, err := w.tx.ExecContext(w.ctx, "UPDATE episode SET thumb_artwork_id=? WHERE id=?", aid, eid); err != nil {
					return err
				}
			}
			if err := w.sources("episode", eid, e.Versions, e.NFO); err != nil {
				return err
			}
			w.st.Episodes++
		}
	}
	// Remove episodes and seasons that disappeared.
	rows, err := w.tx.QueryContext(w.ctx, "SELECT id FROM episode WHERE item_id=?", itemID)
	if err != nil {
		return err
	}
	var dropEp []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		if !keepEp[id] {
			dropEp = append(dropEp, id)
		}
	}
	rows.Close()
	for _, id := range dropEp {
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM play_source WHERE owner_type='episode' AND owner_id=?", id); err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM episode WHERE id=?", id); err != nil {
			return err
		}
	}
	rows, err = w.tx.QueryContext(w.ctx, "SELECT id FROM season WHERE item_id=?", itemID)
	if err != nil {
		return err
	}
	var dropS []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		if !keepSeason[id] {
			dropS = append(dropS, id)
		}
	}
	rows.Close()
	for _, id := range dropS {
		if _, err := w.tx.ExecContext(w.ctx, "DELETE FROM season WHERE id=?", id); err != nil {
			return err
		}
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
