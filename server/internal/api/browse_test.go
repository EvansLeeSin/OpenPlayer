package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/detect"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/scan"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

var browseFiles = map[string]string{
	"/m/电影/Up (2009)/Up (2009) - 1080p.mp4":        "v",
	"/m/电影/Up (2009)/Up (2009) - 1080p.nfo":        `<movie><title>飞屋环游记</title><originaltitle>Up</originaltitle><year>2009</year><plot>气球</plot><genre>动画</genre><actor><name>A</name><role>Carl</role></actor><director>D</director><set><name>皮克斯</name></set></movie>`,
	"/m/电影/Up (2009)/Up (2009) - 1080p.chs.ass":    "s",
	"/m/电影/Up (2009)/poster.jpg":                   "i",
	"/m/电影/Cars (2006)/Cars (2006).mkv":            "v",
	"/m/电影/Cars (2006)/Cars (2006).nfo":            `<movie><title>赛车总动员</title><year>2006</year><set><name>皮克斯</name></set></movie>`,
	"/m/电影/Two (2016)/Two (2016) - 2160p.mkv":      "v",
	"/m/电影/Two (2016)/Two (2016) - 1080p.mkv":      "v",
	"/m/电影/Long (2010)/Long (2010) cd1.avi":        "v",
	"/m/电影/Long (2010)/Long (2010) cd2.avi":        "v",
	"/m/电影/Pack/Site.23.04.20.Alice.XXX.1080p.mp4": "v",
	"/m/电影/Pack/Site.23.05.18.Bob.XXX.1080p.mp4":   "v",
	"/m/剧集/Show (2022)/tvshow.nfo":                 `<tvshow><title>剧集</title><year>2022</year></tvshow>`,
	"/m/剧集/Show (2022)/Season 1/Show - S01E01.mkv": "v",
	"/m/剧集/Show (2022)/Season 1/Show - S01E02.mkv": "v",
	"/m/私密/ABC-123/ABC-123.mp4":                    "v",
}

// testScanner is the scanner of the last browseServer (rescans in tests).
var testScanner *scan.Scanner

func fakeList(_ context.Context, dir string) ([]detect.Entry, error) {
	dir = strings.TrimSuffix(dir, "/") + "/"
	seen := map[string]bool{}
	var out []detect.Entry
	for p, c := range browseFiles {
		if !strings.HasPrefix(p, dir) {
			continue
		}
		name, _, isDir := strings.Cut(strings.TrimPrefix(p, dir), "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, detect.Entry{Name: name, IsDir: isDir, Size: int64(len(c) + 1), Modified: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("not found")
	}
	return out, nil
}

func browseServer(t *testing.T) *httptest.Server {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	src, _ := library.EnsureOpenListSource(ctx, st.DB)
	roots, err := library.Sync(ctx, st.DB, src, []config.Library{
		{Name: "电影", Roots: []string{"/m/电影"}},
		{Name: "剧集", Roots: []string{"/m/剧集"}},
		{Name: "私密", Roots: []string{"/m/私密"}, Private: true, CardShape: "landscape"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sc := &scan.Scanner{DB: st.DB, List: fakeList, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Fetch: func(_ context.Context, p string, _ int64) ([]byte, error) { return []byte(browseFiles[p]), nil },
		Roots: func() []library.Root { return roots }}
	if _, err := sc.Run(ctx, 0); err != nil {
		t.Fatal(err)
	}
	testScanner = sc
	ol, err := openlist.New(openlist.Config{URL: "http://ol.internal:5244", PublicURL: "http://ol.lan:5244", Token: "oltoken"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Version: "t", Token: "k", Store: st, OpenList: ol, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Scanner: sc}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, url, unlock string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+url, nil)
	req.Header.Set("Authorization", "Bearer k")
	if unlock != "" {
		req.Header.Set("X-Private-Unlock", unlock)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		b, _ := io.ReadAll(res.Body)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: %v\n%s", url, err, b)
		}
	}
	return res.StatusCode
}

func TestBrowse(t *testing.T) {
	srv := browseServer(t)

	var libs struct {
		Libraries     []libInfo `json:"libraries"`
		PrivateLocked int       `json:"privateLocked"`
	}
	call(t, srv, "GET", "/api/libraries", "", &libs)
	if len(libs.Libraries) != 2 || libs.PrivateLocked != 1 {
		t.Fatalf("libraries = %+v", libs)
	}
	movies := libs.Libraries[0].ID

	var home struct {
		Recent        []Entry   `json:"recent"`
		Rows          []homeRow `json:"rows"`
		PrivateLocked int       `json:"privateLocked"`
	}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Rows) != 2 || home.PrivateLocked != 1 || len(home.Recent) == 0 {
		t.Fatalf("home = %+v", home)
	}
	for _, e := range home.Recent {
		if e.Code == "ABC-123" {
			t.Fatal("private item in recent")
		}
	}

	var wall struct {
		Library libInfo `json:"library"`
		Entries []Entry `json:"entries"`
	}
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", movies), "", &wall)
	var pack *Entry
	titles := map[string]Entry{}
	for i, e := range wall.Entries {
		titles[e.Title] = e
		if e.Type == "collection" {
			pack = &wall.Entries[i]
		}
	}
	// Up, Cars, Two, Long + one pack card.
	if len(wall.Entries) != 5 || pack == nil || pack.Count != 2 || pack.Kind != "pack" {
		t.Fatalf("wall = %+v", wall.Entries)
	}
	if up := titles["飞屋环游记"]; up.Year != 2009 || up.SortKey != "fei wu huan you ji" {
		t.Errorf("up card = %+v", up)
	}

	var coll collectionOut
	call(t, srv, "GET", fmt.Sprintf("/api/collections/%d", pack.ID), "", &coll)
	if coll.Count != 2 || len(coll.Entries) != 2 || coll.Library.ID != movies {
		t.Errorf("pack = %+v", coll)
	}

	var up detailOut
	if code := call(t, srv, "GET", fmt.Sprintf("/api/items/%d", titles["飞屋环游记"].ID), "", &up); code != 200 {
		t.Fatalf("detail = %d", code)
	}
	if up.OriginalTitle != "Up" || up.Plot != "气球" || len(up.Genres) != 1 || len(up.People) != 2 || up.People[0].Role != "director" ||
		len(up.Sources) != 1 || len(up.Sources[0].Parts) != 1 || up.Sources[0].Parts[0].Subtitles[0].Label != "简中" ||
		up.Collection == nil || up.Collection.Name != "皮克斯" || up.Collection.Count != 2 || len(up.Collection.Entries) != 1 {
		t.Errorf("up detail = %+v", up)
	}
	var pl playOut
	if code := call(t, srv, "GET", fmt.Sprintf("/api/play/%d", up.Sources[0].ID), "", &pl); code != 200 {
		t.Fatalf("play = %d", code)
	}
	if pl.Title != "飞屋环游记" || pl.Headers["Authorization"] != "oltoken" || len(pl.Parts) != 1 ||
		pl.Parts[0].URL != "http://ol.lan:5244/d/m/%E7%94%B5%E5%BD%B1/Up%20%282009%29/Up%20%282009%29%20-%201080p.mp4" ||
		len(pl.Parts[0].Subtitles) != 1 || !strings.HasSuffix(pl.Parts[0].Subtitles[0].URL, ".chs.ass") {
		t.Errorf("play = %+v", pl)
	}
	var two, long detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", titles["Two"].ID), "", &two)
	if len(two.Sources) != 2 || two.Sources[0].Resolution == "" {
		t.Errorf("two versions = %+v", two.Sources)
	}
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", titles["Long"].ID), "", &long)
	if len(long.Sources) != 1 || len(long.Sources[0].Parts) != 2 {
		t.Errorf("long parts = %+v", long.Sources)
	}

	var showWall struct{ Entries []Entry }
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[1].ID), "", &showWall)
	var show detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", showWall.Entries[0].ID), "", &show)
	var epPlay playOut
	call(t, srv, "GET", fmt.Sprintf("/api/play/%d", show.Seasons[0].Episodes[1].Sources[0].ID), "", &epPlay)
	if epPlay.Subtitle != "第 1 季第 2 集" || epPlay.Title != "剧集" {
		t.Errorf("episode play = %+v", epPlay)
	}
	if show.Kind != "tvshow" || len(show.Seasons) != 1 || len(show.Seasons[0].Episodes) != 2 || len(show.Seasons[0].Episodes[0].Sources) != 1 ||
		show.Seasons[0].Episodes[1].Thumb == nil {
		t.Errorf("show = %+v", show)
	}

	var found struct{ Entries []Entry }
	call(t, srv, "GET", "/api/search?q=fwhy", "", &found)
	if len(found.Entries) != 1 || found.Entries[0].Title != "飞屋环游记" {
		t.Errorf("search pinyin initials = %+v", found.Entries)
	}
	call(t, srv, "GET", "/api/search?q=abc-123", "", &found)
	if len(found.Entries) != 0 {
		t.Errorf("private item found while locked: %+v", found.Entries)
	}

	// Unlock.
	var unlock struct{ Token string }
	call(t, srv, "POST", "/api/private/unlock", "", &unlock)
	if len(unlock.Token) != 64 {
		t.Fatalf("unlock = %+v", unlock)
	}
	call(t, srv, "GET", "/api/libraries", unlock.Token, &libs)
	if len(libs.Libraries) != 3 || libs.PrivateLocked != 0 {
		t.Fatalf("unlocked libraries = %+v", libs)
	}
	priv := libs.Libraries[2]
	if code := call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", priv.ID), "", nil); code != 403 {
		t.Errorf("locked private wall = %d", code)
	}
	var pw struct{ Entries []Entry }
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", priv.ID), unlock.Token, &pw)
	if len(pw.Entries) != 1 || pw.Entries[0].Code != "ABC-123" || !pw.Entries[0].Unscraped {
		t.Fatalf("private wall = %+v", pw.Entries)
	}
	if code := call(t, srv, "GET", fmt.Sprintf("/api/items/%d", pw.Entries[0].ID), "", nil); code != 403 {
		t.Errorf("locked private detail = %d", code)
	}
	call(t, srv, "GET", "/api/search?q=abc-123", unlock.Token, &found)
	if len(found.Entries) != 1 {
		t.Errorf("private search when unlocked = %+v", found.Entries)
	}
	call(t, srv, "GET", "/api/home", unlock.Token, &home)
	if len(home.Rows) != 3 {
		t.Errorf("unlocked home rows = %d", len(home.Rows))
	}
	var pd detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", pw.Entries[0].ID), unlock.Token, &pd)
	if code := call(t, srv, "GET", fmt.Sprintf("/api/play/%d", pd.Sources[0].ID), "", nil); code != 403 {
		t.Errorf("locked private play = %d", code)
	}
	if code := call(t, srv, "GET", fmt.Sprintf("/api/play/%d", pd.Sources[0].ID), unlock.Token, nil); code != 200 {
		t.Errorf("unlocked private play = %d", code)
	}
	call(t, srv, "POST", "/api/private/lock", unlock.Token, nil)
	if code := call(t, srv, "GET", fmt.Sprintf("/api/items/%d", pw.Entries[0].ID), unlock.Token, nil); code != 403 {
		t.Errorf("detail after lock = %d", code)
	}
	if code := call(t, srv, "GET", "/api/items/99999", "", nil); code != 404 {
		t.Errorf("missing item = %d", code)
	}
}
