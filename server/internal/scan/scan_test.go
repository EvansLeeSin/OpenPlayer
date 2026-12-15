package scan

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/detect"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

type fakeFS struct {
	files map[string]string // path → content
	reads int
}

func (f *fakeFS) list(_ context.Context, dir string) ([]detect.Entry, error) {
	dir = strings.TrimSuffix(dir, "/") + "/"
	seen := map[string]bool{}
	var out []detect.Entry
	for p, c := range f.files {
		if !strings.HasPrefix(p, dir) {
			continue
		}
		rest := strings.TrimPrefix(p, dir)
		name, _, isDir := strings.Cut(rest, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, detect.Entry{Name: name, IsDir: isDir, Size: int64(len(c) + 1), Modified: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("not found: %s", dir)
	}
	return out, nil
}

func (f *fakeFS) fetch(_ context.Context, p string, _ int64) ([]byte, error) {
	f.reads++
	c, ok := f.files[p]
	if !ok {
		return nil, fmt.Errorf("no %s", p)
	}
	return []byte(c), nil
}

func setup(t *testing.T, fs *fakeFS) (*Scanner, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	src, _ := library.EnsureOpenListSource(ctx, st.DB)
	roots, err := library.Sync(ctx, st.DB, src, []config.Library{
		{Name: "电影", Roots: []string{"/影视/电影"}},
		{Name: "剧集", Roots: []string{"/影视/电视"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sc := &Scanner{DB: st.DB, List: fs.list, Fetch: fs.fetch, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Roots: func() []library.Root { return roots }}
	return sc, st
}

func count(t *testing.T, st *store.Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func TestScanAndRescan(t *testing.T) {
	fs := &fakeFS{files: map[string]string{
		"/影视/电影/Up (2009)/Up (2009) - 1080p.mp4":        "v",
		"/影视/电影/Up (2009)/Up (2009) - 1080p.nfo":        `<movie><title>飞屋环游记</title><year>2009</year><actor><name>A</name><thumb>https://img.example.com/a.jpg</thumb></actor><director>D</director><uniqueid type="tmdb">14160</uniqueid></movie>`,
		"/影视/电影/Up (2009)/Up (2009) - 1080p.chs.ass":    "s",
		"/影视/电影/Up (2009)/poster.jpg":                   "i",
		"/影视/电影/Two (2016)/Two (2016) - 2160p.mkv":      "v",
		"/影视/电影/Two (2016)/Two (2016) - 1080p.mkv":      "v",
		"/影视/电影/Pack/Site.23.04.20.Alice.XXX.1080p.mp4": "v",
		"/影视/电影/Pack/Site.23.05.18.Bob.XXX.1080p.mp4":   "v",
		"/影视/电影/Loose.One.2020.mp4":                     "v",
		"/影视/电影/Loose.Two.2021.mp4":                     "v",
		"/影视/电视/Show (2022)/tvshow.nfo":                 `<tvshow><title>剧集</title></tvshow>`,
		"/影视/电视/Show (2022)/Season 1/Show - S01E01.mkv": "v",
		"/影视/电视/Show (2022)/Season 1/Show - S01E02.mkv": "v",
	}}
	sc, st := setup(t, fs)
	ctx := context.Background()
	stats, err := sc.Run(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM media_item WHERE ext_key LIKE '%Loose%' AND collection_id IS NULL"); n != 2 {
		t.Errorf("loose root videos in a pack: %d without collection", n)
	}
	if stats.Items != 7 || stats.New != 7 || stats.Episodes != 2 || len(stats.Errors) != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM media_item WHERE library_id=(SELECT id FROM library WHERE name='电影')"); n != 6 {
		t.Errorf("movies = %d", n)
	}
	var title, py, search, art string
	st.DB.QueryRow("SELECT title, sort_pinyin, search_text, art_json FROM media_item WHERE ext_key='/影视/电影/Up (2009)'").Scan(&title, &py, &search, &art)
	if title != "飞屋环游记" || py != "fei wu huan you ji" || !strings.Contains(search, " fwhyj ") || !strings.Contains(art, "poster.jpg") {
		t.Errorf("up: %q %q %q %q", title, py, search, art)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM item_person"); n != 2 {
		t.Errorf("people = %d", n)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM collection WHERE kind='pack'"); n != 1 {
		t.Errorf("packs = %d", n)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM play_source ps JOIN media_item m ON m.id=ps.owner_id AND ps.owner_type='item' WHERE m.ext_key='/影视/电影/Two (2016)'"); n != 2 {
		t.Errorf("versions = %d", n)
	}
	var subs string
	st.DB.QueryRow("SELECT subtitles_json FROM play_part WHERE locator LIKE '%Up (2009) - 1080p.mp4'").Scan(&subs)
	if !strings.Contains(subs, "简中") {
		t.Errorf("subtitles = %s", subs)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM episode WHERE thumb_artwork_id IN (SELECT id FROM artwork WHERE origin_kind='frame')"); n != 2 {
		t.Errorf("episode frame thumbs = %d", n)
	}

	// Progress on the 2160p version must survive a rescan.
	var sid int64
	st.DB.QueryRow("SELECT ps.id FROM play_source ps JOIN media_item m ON m.id=ps.owner_id WHERE m.ext_key='/影视/电影/Two (2016)' AND ps.label='2160p'").Scan(&sid)
	st.DB.Exec("INSERT INTO playback_state(play_source_id, position, updated_at) VALUES(?, 600, 'x')", sid)

	reads := fs.reads
	delete(fs.files, "/影视/电影/Pack/Site.23.05.18.Bob.XXX.1080p.mp4")
	delete(fs.files, "/影视/电视/Show (2022)/Season 1/Show - S01E02.mkv")
	if _, err := sc.Run(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if fs.reads != reads {
		t.Errorf("unchanged NFOs were read again: %d → %d", reads, fs.reads)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM playback_state WHERE play_source_id=?", sid); n != 1 {
		t.Error("playback progress lost on rescan")
	}
	// The pack now has one title: no pack, single item keyed by its folder.
	if n := count(t, st, "SELECT COUNT(*) FROM media_item WHERE status='missing'"); n != 2 {
		t.Errorf("missing = %d", n)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM episode"); n != 1 {
		t.Errorf("episodes after delete = %d", n)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM play_source WHERE owner_type='episode'"); n != 1 {
		t.Errorf("episode sources = %d", n)
	}
	// After three scans without them, missing items are deleted.
	sc.Run(ctx, 0)
	sc.Run(ctx, 0)
	if n := count(t, st, "SELECT COUNT(*) FROM media_item WHERE status='missing'"); n != 0 {
		t.Errorf("missing after limit = %d", n)
	}
	if n := count(t, st, "SELECT COUNT(*) FROM play_source WHERE owner_type='item' AND owner_id NOT IN (SELECT id FROM media_item)"); n != 0 {
		t.Errorf("orphan play sources = %d", n)
	}
	_ = path.Base
}

func TestListingErrorKeepsItems(t *testing.T) {
	fs := &fakeFS{files: map[string]string{
		"/影视/电影/A (2000)/A (2000).mkv": "v",
	}}
	sc, st := setup(t, fs)
	ctx := context.Background()
	if _, err := sc.Run(ctx, 0); err != nil {
		t.Fatal(err)
	}
	// OpenList down: the movie root cannot be listed.
	sc.List = func(context.Context, string) ([]detect.Entry, error) { return nil, fmt.Errorf("connection refused") }
	if _, err := sc.Run(ctx, 0); err == nil {
		t.Error("expected failure when every root fails")
	}
	if n := count(t, st, "SELECT COUNT(*) FROM media_item WHERE status='ok'"); n != 1 {
		t.Errorf("items marked missing after a failed listing: ok=%d", n)
	}
}
