package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
)

// Browsing API for the app (M4): home, library walls, collections, item
// details and search. Private libraries are left out unless the request
// carries a valid X-Private-Unlock token (issued after the app's own
// fingerprint/PIN check). This only prevents accidental exposure; it is
// not meant as strong security.

const unlockTTL = 2 * time.Hour

type unlocks struct {
	mu     sync.Mutex
	tokens map[string]time.Time
}

func (u *unlocks) issue() (string, time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.tokens == nil {
		u.tokens = map[string]time.Time{}
	}
	now := time.Now()
	for t, exp := range u.tokens {
		if now.After(exp) {
			delete(u.tokens, t)
		}
	}
	t := newToken()
	exp := now.Add(unlockTTL)
	u.tokens[t] = exp
	return t, exp
}

func (u *unlocks) valid(t string) bool {
	if t == "" {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	exp, ok := u.tokens[t]
	return ok && time.Now().Before(exp)
}

func (u *unlocks) revoke(t string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.tokens, t)
}

func (s *Server) unlocked(r *http.Request) bool {
	return s.private.valid(r.Header.Get("X-Private-Unlock"))
}

func (s *Server) privateUnlock(w http.ResponseWriter, r *http.Request) {
	t, exp := s.private.issue()
	writeJSON(w, http.StatusOK, map[string]any{"token": t, "expiresAt": exp.UTC().Format(time.RFC3339)})
}

func (s *Server) privateLock(w http.ResponseWriter, r *http.Request) {
	s.private.revoke(r.Header.Get("X-Private-Unlock"))
	w.WriteHeader(http.StatusNoContent)
}

// ---- shared shapes ----

// Img describes one artwork for the app: fetch /api/image/{id}?w=.
// Width/height/colour are known once the image has been cached.
type Img struct {
	ID       int64  `json:"id"`
	W        int    `json:"w,omitempty"`
	H        int    `json:"h,omitempty"`
	Color    string `json:"color,omitempty"`
	Blurhash string `json:"blurhash,omitempty"`
}

// Entry is one card on a wall: an item or a folded release pack.
type Entry struct {
	Type       string  `json:"type"` // item | collection
	ID         int64   `json:"id"`
	Title      string  `json:"title"`
	SortKey    string  `json:"sortKey"`
	Year       int     `json:"year,omitempty"`
	Kind       string  `json:"kind,omitempty"` // movie | tvshow | pack | set | series
	Code       string  `json:"code,omitempty"`
	Unscraped  bool    `json:"unscraped,omitempty"`
	Unplayable bool    `json:"unplayable,omitempty"`
	Count      int     `json:"count,omitempty"`
	Poster     *Img    `json:"poster,omitempty"`
	AddedAt    string  `json:"addedAt"`
	LibraryID  int64   `json:"libraryId"`
	Progress   float64 `json:"progress,omitempty"` // 0..1, partly watched
	Watched    bool    `json:"watched,omitempty"`
}

type libInfo struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Private   bool   `json:"private"`
	CardShape string `json:"cardShape"`
	Count     int    `json:"count"`
}

type queryer interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func img(id sql.NullInt64, w, h sql.NullInt64, color, bh sql.NullString) *Img {
	if !id.Valid {
		return nil
	}
	return &Img{ID: id.Int64, W: int(w.Int64), H: int(h.Int64), Color: color.String, Blurhash: bh.String}
}

// imgCols selects an artwork as (id, w, h, color, blurhash); only cached
// images report a size, but every id can be requested (lazy fetch).
func imgCols(alias string) string {
	return alias + ".id, CASE WHEN " + alias + ".status='ok' THEN " + alias + ".width END, CASE WHEN " + alias + ".status='ok' THEN " + alias + ".height END, " +
		alias + ".dominant_color, " + alias + ".blurhash"
}

const itemCardSelect = `SELECT m.id, m.title, COALESCE(m.sort_pinyin, m.title), COALESCE(m.year,0), m.kind, COALESCE(m.code,''),
	m.meta_origin='filename', m.unplayable, m.added_at, m.library_id, COALESCE(m.collection_id,0), COALESCE(c.kind,''), COALESCE(c.expand,0),
	pa.id, CASE WHEN pa.status='ok' THEN pa.width END, CASE WHEN pa.status='ok' THEN pa.height END, pa.dominant_color, pa.blurhash
	FROM media_item m
	LEFT JOIN artwork pa ON pa.id=m.poster_artwork_id
	LEFT JOIN collection c ON c.id=m.collection_id`

type itemRow struct {
	Entry
	collectionID   int64
	collectionKind string
	expand         bool
}

func scanItems(rows *sql.Rows) ([]itemRow, error) {
	defer rows.Close()
	var out []itemRow
	for rows.Next() {
		var it itemRow
		var pid, pw, ph sql.NullInt64
		var pc, pb sql.NullString
		it.Type = "item"
		if err := rows.Scan(&it.ID, &it.Title, &it.SortKey, &it.Year, &it.Kind, &it.Code, &it.Unscraped, &it.Unplayable,
			&it.AddedAt, &it.LibraryID, &it.collectionID, &it.collectionKind, &it.expand, &pid, &pw, &ph, &pc, &pb); err != nil {
			return nil, err
		}
		it.Poster = img(pid, pw, ph, pc, pb)
		out = append(out, it)
	}
	return out, rows.Err()
}

// fold turns the items of unexpanded release packs into one card per pack,
// placed where the pack's newest item would be.
func (s *Server) fold(ctx context.Context, items []itemRow) ([]Entry, error) {
	packs := map[int64]*Entry{}
	var order []Entry
	for _, it := range items {
		if it.collectionKind != "pack" || it.expand {
			order = append(order, it.Entry)
			continue
		}
		p := packs[it.collectionID]
		if p == nil {
			p = &Entry{Type: "collection", ID: it.collectionID, Kind: "pack", AddedAt: it.AddedAt, LibraryID: it.LibraryID}
			packs[it.collectionID] = p
			order = append(order, Entry{Type: "collection", ID: it.collectionID}) // placeholder
		}
		p.Count++
		if it.AddedAt > p.AddedAt {
			p.AddedAt = it.AddedAt
		}
		if it.Year > p.Year {
			p.Year = it.Year
		}
		if p.Poster == nil && it.Poster != nil {
			p.Poster = it.Poster
		}
	}
	if len(packs) == 0 {
		return order, nil
	}
	// Names and own posters of the packs.
	ids := make([]string, 0, len(packs))
	for id := range packs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT c.id, c.name, `+imgCols("a")+` FROM collection c
		LEFT JOIN artwork a ON a.id=c.poster_artwork_id WHERE c.id IN (`+strings.Join(ids, ",")+`)`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var name string
		var aid, aw, ah sql.NullInt64
		var ac, ab sql.NullString
		if err := rows.Scan(&id, &name, &aid, &aw, &ah, &ac, &ab); err != nil {
			rows.Close()
			return nil, err
		}
		p := packs[id]
		p.Title, p.SortKey = name, sortKeyOf(name)
		if own := img(aid, aw, ah, ac, ab); own != nil {
			p.Poster = own
		}
	}
	rows.Close()
	for i, e := range order {
		if e.Type == "collection" {
			order[i] = *packs[e.ID]
		}
	}
	return order, nil
}

func sortKeyOf(name string) string {
	return library.Pinyin(name)
}

// libraryRows returns the libraries visible to this request.
func (s *Server) visibleLibraries(ctx context.Context, unlocked bool) ([]libInfo, int, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT l.id, l.name, l.private, l.card_shape,
		(SELECT COUNT(*) FROM media_item m WHERE m.library_id=l.id AND m.status='ok')
		FROM library l ORDER BY l.sort_order, l.id`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []libInfo
	hidden := 0
	for rows.Next() {
		var l libInfo
		if err := rows.Scan(&l.ID, &l.Name, &l.Private, &l.CardShape, &l.Count); err != nil {
			return nil, 0, err
		}
		if l.Private && !unlocked {
			hidden++
			continue
		}
		out = append(out, l)
	}
	return out, hidden, rows.Err()
}

func (s *Server) library(ctx context.Context, id int64) (*libInfo, error) {
	var l libInfo
	err := s.Store.DB.QueryRowContext(ctx, `SELECT l.id, l.name, l.private, l.card_shape,
		(SELECT COUNT(*) FROM media_item m WHERE m.library_id=l.id AND m.status='ok') FROM library l WHERE l.id=?`, id).
		Scan(&l.ID, &l.Name, &l.Private, &l.CardShape, &l.Count)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

var errLocked = errors.New("private library locked")

func (s *Server) writeLookupError(w http.ResponseWriter, err error, what string) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not_found", "没有找到这个"+what+"，可能已经被删除。")
	case errors.Is(err, errLocked):
		writeError(w, http.StatusForbidden, "private_locked", "这是私密内容，先解锁私密库。")
	default:
		writeError(w, http.StatusInternalServerError, "db", err.Error())
	}
}

// ---- handlers ----

type homeRow struct {
	Library libInfo `json:"library"`
	Entries []Entry `json:"entries"`
}

const homeRowSize = 20

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	unlocked := s.unlocked(r)
	libs, hidden, err := s.visibleLibraries(ctx, unlocked)
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	out := struct {
		Continue        []continueOut `json:"continue"`
		Recent          []Entry       `json:"recent"`
		Rows            []homeRow     `json:"rows"`
		PrivateLocked   int           `json:"privateLocked"`
		PrivateUnlocked bool          `json:"privateUnlocked"`
	}{Recent: []Entry{}, Rows: []homeRow{}, PrivateLocked: hidden, PrivateUnlocked: unlocked}
	if out.Continue, err = s.continueWatching(ctx, unlocked); err != nil {
		s.writeLookupError(w, err, "播放进度")
		return
	}
	if out.Continue == nil {
		out.Continue = []continueOut{}
	}

	// Recently added: public libraries only, even when unlocked.
	rows, err := s.Store.DB.QueryContext(ctx, itemCardSelect+` JOIN library l ON l.id=m.library_id
		WHERE m.status='ok' AND l.private=0 ORDER BY m.added_at DESC, m.id DESC LIMIT ?`, homeRowSize*3)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	items, err := scanItems(rows)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	if out.Recent, err = s.fold(ctx, items); err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	if len(out.Recent) > homeRowSize {
		out.Recent = out.Recent[:homeRowSize]
	}
	if err := s.annotate(ctx, out.Recent); err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	for _, l := range libs {
		entries, err := s.wall(ctx, "m.library_id=?", l.ID)
		if err != nil {
			s.writeLookupError(w, err, "片库")
			return
		}
		if len(entries) > homeRowSize {
			entries = entries[:homeRowSize]
		}
		out.Rows = append(out.Rows, homeRow{Library: l, Entries: entries})
	}
	writeJSON(w, http.StatusOK, out)
}

// wall returns folded entries, newest first.
func (s *Server) wall(ctx context.Context, where string, args ...any) ([]Entry, error) {
	rows, err := s.Store.DB.QueryContext(ctx, itemCardSelect+` WHERE m.status='ok' AND `+where+` ORDER BY m.added_at DESC, m.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	items, err := scanItems(rows)
	if err != nil {
		return nil, err
	}
	entries, err := s.fold(ctx, items)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].AddedAt > entries[j].AddedAt })
	return entries, s.annotate(ctx, entries)
}

func (s *Server) libraryList(w http.ResponseWriter, r *http.Request) {
	libs, hidden, err := s.visibleLibraries(r.Context(), s.unlocked(r))
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	if libs == nil {
		libs = []libInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"libraries": libs, "privateLocked": hidden})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) libraryItems(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "片库编号不对")
		return
	}
	l, err := s.library(r.Context(), id)
	if err == nil && l.Private && !s.unlocked(r) {
		err = errLocked
	}
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	entries, err := s.wall(r.Context(), "m.library_id=?", id)
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	if entries == nil {
		entries = []Entry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"library": l, "entries": entries})
}

type collectionOut struct {
	ID      int64   `json:"id"`
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	Count   int     `json:"count"`
	Expand  bool    `json:"expand"`
	Poster  *Img    `json:"poster,omitempty"`
	Library libInfo `json:"library"`
	Entries []Entry `json:"entries"`
}

func (s *Server) collection(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "合集编号不对")
		return
	}
	ctx := r.Context()
	var c collectionOut
	var libID int64
	var aid, aw, ah sql.NullInt64
	var ac, ab sql.NullString
	err := s.Store.DB.QueryRowContext(ctx, `SELECT c.id, c.kind, c.name, c.expand, c.library_id, `+imgCols("a")+`
		FROM collection c LEFT JOIN artwork a ON a.id=c.poster_artwork_id WHERE c.id=?`, id).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Expand, &libID, &aid, &aw, &ah, &ac, &ab)
	var l *libInfo
	if err == nil {
		l, err = s.library(ctx, libID)
	}
	if err == nil && l.Private && !s.unlocked(r) {
		err = errLocked
	}
	if err != nil {
		s.writeLookupError(w, err, "合集")
		return
	}
	c.Poster = img(aid, aw, ah, ac, ab)
	c.Library = *l
	rows, err := s.Store.DB.QueryContext(ctx, itemCardSelect+` WHERE m.status='ok' AND m.collection_id=? ORDER BY m.sort_pinyin, m.id`, id)
	if err == nil {
		var items []itemRow
		if items, err = scanItems(rows); err == nil {
			c.Entries = make([]Entry, 0, len(items))
			for _, it := range items {
				c.Entries = append(c.Entries, it.Entry)
			}
		}
	}
	if err != nil {
		s.writeLookupError(w, err, "合集")
		return
	}
	if err := s.annotate(ctx, c.Entries); err != nil {
		s.writeLookupError(w, err, "合集")
		return
	}
	c.Count = len(c.Entries)
	if c.Poster == nil {
		for _, e := range c.Entries {
			if e.Poster != nil {
				c.Poster = e.Poster
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"entries": []Entry{}})
		return
	}
	cond := "instr(m.search_text, ?) > 0"
	args := []any{q}
	if !s.unlocked(r) {
		cond += " AND m.library_id IN (SELECT id FROM library WHERE private=0)"
	}
	rows, err := s.Store.DB.QueryContext(r.Context(), itemCardSelect+` WHERE m.status='ok' AND `+cond+`
		ORDER BY instr(m.search_text, ?) , m.added_at DESC LIMIT 200`, append(args, q)...)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	items, err := scanItems(rows)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		out = append(out, it.Entry)
	}
	if err := s.annotate(r.Context(), out); err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// ---- detail ----

type subtitleOut struct {
	Path   string `json:"path"`
	Lang   string `json:"lang,omitempty"`
	Label  string `json:"label"`
	Format string `json:"format"`
	Forced bool   `json:"forced,omitempty"`
}

type partOut struct {
	No        int           `json:"no"`
	Name      string        `json:"name"`
	Size      int64         `json:"size"`
	Subtitles []subtitleOut `json:"subtitles"`
}

type sourceOut struct {
	ID         int64     `json:"id"`
	Label      string    `json:"label"`
	Container  string    `json:"container,omitempty"`
	Resolution string    `json:"resolution,omitempty"`
	VideoCodec string    `json:"videoCodec,omitempty"`
	HDR        string    `json:"hdr,omitempty"`
	AudioCodec string    `json:"audioCodec,omitempty"`
	Channels   int       `json:"channels,omitempty"`
	Duration   int       `json:"duration,omitempty"`
	Playable   bool      `json:"playable"`
	Parts      []partOut `json:"parts"`
	State      *stateOut `json:"state,omitempty"`
}

type personOut struct {
	Name      string `json:"name"`
	Role      string `json:"role"`
	Character string `json:"character,omitempty"`
	Thumb     *Img   `json:"thumb,omitempty"`
}

type episodeOut struct {
	ID         int64       `json:"id"`
	Season     int         `json:"season"`
	Episode    int         `json:"episode"`
	EpisodeEnd int         `json:"episodeEnd,omitempty"`
	Title      string      `json:"title,omitempty"`
	Plot       string      `json:"plot,omitempty"`
	Aired      string      `json:"aired,omitempty"`
	Runtime    int         `json:"runtime,omitempty"`
	Thumb      *Img        `json:"thumb,omitempty"`
	Sources    []sourceOut `json:"sources"`
}

type seasonOut struct {
	ID       int64        `json:"id"`
	Number   int          `json:"number"`
	Title    string       `json:"title,omitempty"`
	Plot     string       `json:"plot,omitempty"`
	Poster   *Img         `json:"poster,omitempty"`
	Episodes []episodeOut `json:"episodes"`
}

type detailOut struct {
	ID            int64       `json:"id"`
	Library       libInfo     `json:"library"`
	HomeLibraryID int64       `json:"homeLibraryId"` // the library its folder belongs to
	Kind          string      `json:"kind"`
	Title         string      `json:"title"`
	OriginalTitle string      `json:"originalTitle,omitempty"`
	Year          int         `json:"year,omitempty"`
	Plot          string      `json:"plot,omitempty"`
	Tagline       string      `json:"tagline,omitempty"`
	Rating        float64     `json:"rating,omitempty"`
	Runtime       int         `json:"runtime,omitempty"`
	Premiered     string      `json:"premiered,omitempty"`
	MPAA          string      `json:"mpaa,omitempty"`
	Studio        string      `json:"studio,omitempty"`
	Director      string      `json:"director,omitempty"`
	Code          string      `json:"code,omitempty"`
	Genres        []string    `json:"genres"`
	Tags          []string    `json:"tags"`
	Unscraped     bool        `json:"unscraped"`
	Unplayable    bool        `json:"unplayable"`
	AddedAt       string      `json:"addedAt"`
	Poster        *Img        `json:"poster,omitempty"`
	Fanart        *Img        `json:"fanart,omitempty"`
	Logo          *Img        `json:"logo,omitempty"`
	People        []personOut `json:"people"`
	Extras        []Img       `json:"extras"`
	Sources       []sourceOut `json:"sources"`
	Seasons       []seasonOut `json:"seasons"`
	Collection    *struct {
		ID      int64   `json:"id"`
		Kind    string  `json:"kind"`
		Name    string  `json:"name"`
		Count   int     `json:"count"`
		Entries []Entry `json:"entries"`
	} `json:"collection,omitempty"`
}

func (s *Server) itemDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "条目编号不对")
		return
	}
	d, err := s.loadDetail(r.Context(), id, s.unlocked(r))
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) loadDetail(ctx context.Context, id int64, unlocked bool) (*detailOut, error) {
	db := s.Store.DB
	d := &detailOut{ID: id}
	var libID, collID int64
	var orig, plot, tagline, premiered, mpaa, studio, director, code sql.NullString
	var rating sql.NullFloat64
	var year, runtime sql.NullInt64
	var genres, tags string
	var p [3]struct {
		id, w, h  sql.NullInt64
		color, bh sql.NullString
	}
	err := db.QueryRowContext(ctx, `SELECT m.library_id, COALESCE(m.collection_id,0), m.kind, m.title, m.original_title, m.year, m.plot, m.tagline,
		m.rating, m.runtime, m.premiered, m.mpaa, m.studio, m.director, m.code, m.genres_json, m.tags_json,
		m.meta_origin='filename', m.unplayable, m.added_at,
		`+imgCols("pa")+`, `+imgCols("fa")+`, `+imgCols("la")+`
		FROM media_item m
		LEFT JOIN artwork pa ON pa.id=m.poster_artwork_id
		LEFT JOIN artwork fa ON fa.id=m.fanart_artwork_id
		LEFT JOIN artwork la ON la.id=m.logo_artwork_id
		WHERE m.id=? AND m.status='ok'`, id).Scan(&libID, &collID, &d.Kind, &d.Title, &orig, &year, &plot, &tagline,
		&rating, &runtime, &premiered, &mpaa, &studio, &director, &code, &genres, &tags,
		&d.Unscraped, &d.Unplayable, &d.AddedAt,
		&p[0].id, &p[0].w, &p[0].h, &p[0].color, &p[0].bh,
		&p[1].id, &p[1].w, &p[1].h, &p[1].color, &p[1].bh,
		&p[2].id, &p[2].w, &p[2].h, &p[2].color, &p[2].bh)
	if err != nil {
		return nil, err
	}
	l, err := s.library(ctx, libID)
	if err != nil {
		return nil, err
	}
	if l.Private && !unlocked {
		return nil, errLocked
	}
	d.Library = *l
	if err := db.QueryRowContext(ctx, "SELECT r.library_id FROM media_item m JOIN library_root r ON r.id=m.root_id WHERE m.id=?", id).Scan(&d.HomeLibraryID); err != nil {
		d.HomeLibraryID = l.ID
	}
	d.OriginalTitle, d.Plot, d.Tagline = orig.String, plot.String, tagline.String
	if d.OriginalTitle == d.Title {
		d.OriginalTitle = ""
	}
	d.Year, d.Rating, d.Runtime = int(year.Int64), rating.Float64, int(runtime.Int64)
	d.Premiered, d.MPAA, d.Studio, d.Director, d.Code = premiered.String, mpaa.String, studio.String, director.String, code.String
	_ = json.Unmarshal([]byte(genres), &d.Genres)
	_ = json.Unmarshal([]byte(tags), &d.Tags)
	if d.Genres == nil {
		d.Genres = []string{}
	}
	if d.Tags == nil {
		d.Tags = []string{}
	}
	d.Poster = img(p[0].id, p[0].w, p[0].h, p[0].color, p[0].bh)
	d.Fanart = img(p[1].id, p[1].w, p[1].h, p[1].color, p[1].bh)
	d.Logo = img(p[2].id, p[2].w, p[2].h, p[2].color, p[2].bh)

	if d.People, err = s.people(ctx, id); err != nil {
		return nil, err
	}
	if d.Extras, err = s.extras(ctx, id); err != nil {
		return nil, err
	}
	d.Sources, d.Seasons = []sourceOut{}, []seasonOut{}
	if d.Kind == "tvshow" {
		if d.Seasons, err = s.seasons(ctx, id); err != nil {
			return nil, err
		}
	} else if d.Sources, err = s.sources(ctx, "item", id); err != nil {
		return nil, err
	}
	if collID != 0 {
		if err := s.attachCollection(ctx, d, collID); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func (s *Server) people(ctx context.Context, id int64) ([]personOut, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT p.name, ip.role, COALESCE(ip.character,''), `+imgCols("a")+`
		FROM item_person ip JOIN person p ON p.id=ip.person_id LEFT JOIN artwork a ON a.id=p.thumb_artwork_id
		WHERE ip.item_id=? ORDER BY ip.role='director' DESC, ip.ord, p.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []personOut{}
	for rows.Next() {
		var p personOut
		var aid, aw, ah sql.NullInt64
		var ac, ab sql.NullString
		if err := rows.Scan(&p.Name, &p.Role, &p.Character, &aid, &aw, &ah, &ac, &ab); err != nil {
			return nil, err
		}
		p.Thumb = img(aid, aw, ah, ac, ab)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Server) extras(ctx context.Context, id int64) ([]Img, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT `+imgCols("a")+` FROM extra_artwork e JOIN artwork a ON a.id=e.artwork_id
		WHERE e.item_id=? AND a.status<>'failed' ORDER BY e.ord`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Img{}
	for rows.Next() {
		var aid, aw, ah sql.NullInt64
		var ac, ab sql.NullString
		if err := rows.Scan(&aid, &aw, &ah, &ac, &ab); err != nil {
			return nil, err
		}
		out = append(out, *img(aid, aw, ah, ac, ab))
	}
	return out, rows.Err()
}

func (s *Server) sources(ctx context.Context, owner string, id int64) ([]sourceOut, error) {
	rows, err := s.Store.DB.QueryContext(ctx, `SELECT ps.id, ps.label, COALESCE(ps.container,''), COALESCE(ps.resolution,''),
		COALESCE(ps.video_codec,''), COALESCE(ps.hdr,''), COALESCE(ps.audio_codec,''), COALESCE(ps.channels,0), COALESCE(ps.duration,0), ps.playable,
		pp.part_no, pp.locator, COALESCE(pp.size,0), pp.subtitles_json
		FROM play_source ps JOIN play_part pp ON pp.play_source_id=ps.id
		WHERE ps.owner_type=? AND ps.owner_id=? ORDER BY ps.priority, ps.id, pp.part_no`, owner, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []sourceOut{}
	for rows.Next() {
		var src sourceOut
		var part partOut
		var loc, subs string
		if err := rows.Scan(&src.ID, &src.Label, &src.Container, &src.Resolution, &src.VideoCodec, &src.HDR, &src.AudioCodec,
			&src.Channels, &src.Duration, &src.Playable, &part.No, &loc, &part.Size, &subs); err != nil {
			return nil, err
		}
		part.Name = path.Base(loc)
		_ = json.Unmarshal([]byte(subs), &part.Subtitles)
		if part.Subtitles == nil {
			part.Subtitles = []subtitleOut{}
		}
		for i := range part.Subtitles {
			part.Subtitles[i].Path = path.Base(part.Subtitles[i].Path)
		}
		if n := len(out); n > 0 && out[n-1].ID == src.ID {
			out[n-1].Parts = append(out[n-1].Parts, part)
			continue
		}
		src.Parts = []partOut{part}
		out = append(out, src)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		st, err := s.sourceState(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].State = st
	}
	return out, nil
}

func (s *Server) seasons(ctx context.Context, id int64) ([]seasonOut, error) {
	db := s.Store.DB
	rows, err := db.QueryContext(ctx, `SELECT s.id, s.number, COALESCE(s.title,''), COALESCE(s.plot,''), `+imgCols("a")+`
		FROM season s LEFT JOIN artwork a ON a.id=s.poster_artwork_id WHERE s.item_id=? ORDER BY s.number=0, s.number`, id)
	if err != nil {
		return nil, err
	}
	var out []seasonOut
	idx := map[int]int{}
	for rows.Next() {
		var se seasonOut
		var aid, aw, ah sql.NullInt64
		var ac, ab sql.NullString
		if err := rows.Scan(&se.ID, &se.Number, &se.Title, &se.Plot, &aid, &aw, &ah, &ac, &ab); err != nil {
			rows.Close()
			return nil, err
		}
		se.Poster = img(aid, aw, ah, ac, ab)
		se.Episodes = []episodeOut{}
		idx[se.Number] = len(out)
		out = append(out, se)
	}
	rows.Close()
	erows, err := db.QueryContext(ctx, `SELECT e.id, e.season_no, e.episode_no, COALESCE(e.episode_end,0), COALESCE(e.title,''), COALESCE(e.plot,''),
		COALESCE(e.aired,''), COALESCE(e.runtime,0), `+imgCols("a")+`
		FROM episode e LEFT JOIN artwork a ON a.id=e.thumb_artwork_id WHERE e.item_id=? ORDER BY e.season_no, e.episode_no, e.id`, id)
	if err != nil {
		return nil, err
	}
	var eps []episodeOut
	for erows.Next() {
		var e episodeOut
		var aid, aw, ah sql.NullInt64
		var ac, ab sql.NullString
		if err := erows.Scan(&e.ID, &e.Season, &e.Episode, &e.EpisodeEnd, &e.Title, &e.Plot, &e.Aired, &e.Runtime, &aid, &aw, &ah, &ac, &ab); err != nil {
			erows.Close()
			return nil, err
		}
		e.Thumb = img(aid, aw, ah, ac, ab)
		eps = append(eps, e)
	}
	erows.Close()
	for _, e := range eps {
		if e.Sources, err = s.sources(ctx, "episode", e.ID); err != nil {
			return nil, err
		}
		i, ok := idx[e.Season]
		if !ok {
			idx[e.Season] = len(out)
			i = len(out)
			out = append(out, seasonOut{Number: e.Season, Episodes: []episodeOut{}})
		}
		out[i].Episodes = append(out[i].Episodes, e)
	}
	if out == nil {
		out = []seasonOut{}
	}
	return out, nil
}

func (s *Server) attachCollection(ctx context.Context, d *detailOut, collID int64) error {
	c := &struct {
		ID      int64   `json:"id"`
		Kind    string  `json:"kind"`
		Name    string  `json:"name"`
		Count   int     `json:"count"`
		Entries []Entry `json:"entries"`
	}{ID: collID}
	if err := s.Store.DB.QueryRowContext(ctx, "SELECT kind, name FROM collection WHERE id=?", collID).Scan(&c.Kind, &c.Name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	rows, err := s.Store.DB.QueryContext(ctx, itemCardSelect+` WHERE m.status='ok' AND m.collection_id=? ORDER BY m.sort_pinyin, m.id`, collID)
	if err != nil {
		return err
	}
	items, err := scanItems(rows)
	if err != nil {
		return err
	}
	c.Count = len(items)
	c.Entries = []Entry{}
	for _, it := range items {
		if it.ID != d.ID && len(c.Entries) < 30 {
			c.Entries = append(c.Entries, it.Entry)
		}
	}
	d.Collection = c
	return s.annotate(ctx, c.Entries)
}
