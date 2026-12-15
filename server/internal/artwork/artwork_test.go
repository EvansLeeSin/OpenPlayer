package artwork

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/tmdb"
)

func jpegBytes(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	// Right half red, to check the cover crop.
	for y := 0; y < h; y++ {
		for x := w / 2; x < w; x++ {
			img.Set(x, y, color.RGBA{200, 0, 0, 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 95})
	return b.Bytes()
}

type fakeSource map[string][]byte

func (f fakeSource) Open(_ context.Context, p string) (io.ReadCloser, error) {
	b, ok := f[p]
	if !ok {
		return nil, fmt.Errorf("no %s", p)
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}
func (f fakeSource) FileURL(p string, _ bool, _ string) string  { return "http://ol" + p }
func (f fakeSource) AuthHeader(context.Context) (string, error) { return "t", nil }

func newService(t *testing.T, src fakeSource) (*Service, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.DB.Exec("INSERT INTO source(id,type,name) VALUES(1,'openlist','x')")
	return &Service{DB: st.DB, Dir: t.TempDir(), Source: src, HTTP: http.DefaultClient, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, st
}

func TestFetchCropServe(t *testing.T) {
	src := fakeSource{"/m/poster.jpg": jpegBytes(600, 900, color.RGBA{0, 0, 200, 255}), "/m/cover.jpg": jpegBytes(800, 538, color.RGBA{0, 0, 200, 255})}
	s, _ := newService(t, src)
	ctx := context.Background()
	id, err := EnsureRow(ctx, s.DB, "poster", "source", "/m/poster.jpg", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := EnsureRow(ctx, s.DB, "poster", "source", "/m/poster.jpg", "", 1); again != id {
		t.Fatal("EnsureRow not idempotent")
	}
	rec, err := s.Ensure(ctx, id)
	if err != nil || rec.Status != "ok" || rec.Width != 600 || rec.Height != 900 || rec.Format != "jpeg" || rec.Blurhash == "" || !strings.HasPrefix(rec.Color, "#") {
		t.Fatalf("rec = %+v err=%v", rec, err)
	}
	crop, _ := EnsureRow(ctx, s.DB, "poster", "source", "/m/cover.jpg", "right", 1)
	rc, err := s.Ensure(ctx, crop)
	if err != nil || rc.Height != 538 || rc.Width != 378 || rc.Color[1:3] < "a0" {
		t.Fatalf("crop = %+v err=%v (expected the red right part)", rc, err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n int64
		fmt.Sscan(strings.TrimPrefix(r.URL.Path, "/"), &n)
		s.Serve(w, r, n)
	}))
	defer srv.Close()
	res, err := http.Get(fmt.Sprintf("%s/%d?w=300", srv.URL, id))
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("serve: %v %v", res, err)
	}
	img, _, err := image.Decode(res.Body)
	res.Body.Close()
	if err != nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 480 {
		t.Fatalf("variant size = %v err=%v", img.Bounds(), err)
	}
	etag := res.Header.Get("ETag")
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/%d?w=300", srv.URL, id), nil)
	req.Header.Set("If-None-Match", etag)
	res2, _ := http.DefaultClient.Do(req)
	if res2.StatusCode != 304 {
		t.Errorf("etag revalidation = %d", res2.StatusCode)
	}
	if res, _ := http.Get(srv.URL + "/999"); res.StatusCode != 404 {
		t.Errorf("missing id = %d", res.StatusCode)
	}

	// Failure is recorded and not retried more than three times a day.
	bad, _ := EnsureRow(ctx, s.DB, "poster", "source", "/m/missing.jpg", "", 1)
	for i := 0; i < 4; i++ {
		s.Ensure(ctx, bad)
	}
	var attempts int
	s.DB.QueryRow("SELECT attempts FROM artwork WHERE id=?", bad).Scan(&attempts)
	if attempts != 3 {
		t.Errorf("attempts = %d", attempts)
	}
}

func TestPNGLogoKeepsAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	img.Set(5, 5, color.NRGBA{255, 255, 255, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	s, _ := newService(t, fakeSource{"/m/logo.png": b.Bytes()})
	id, _ := EnsureRow(context.Background(), s.DB, "logo", "source", "/m/logo.png", "", 1)
	rec, err := s.Ensure(context.Background(), id)
	if err != nil || rec.Format != "png" {
		t.Fatalf("logo = %+v %v", rec, err)
	}
}

func TestWorkerUsesCandidatesThenTMDB(t *testing.T) {
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/t/p/"):
			w.Write(jpegBytes(300, 450, color.RGBA{0, 120, 0, 255}))
		case r.URL.Path == "/search/movie":
			w.Write([]byte(`{"results":[{"id":7,"release_date":"1999-10-15"}]}`))
		case r.URL.Path == "/movie/7/images":
			w.Write([]byte(`{"posters":[{"file_path":"/p.jpg","iso_639_1":"zh"}],"backdrops":[{"file_path":"/b.jpg","iso_639_1":null}],"logos":[]}`))
		case r.URL.Path == "/broken.jpg":
			w.WriteHeader(404)
		default:
			w.WriteHeader(404)
		}
	}))
	defer imgSrv.Close()
	s, st := newService(t, fakeSource{})
	s.TMDB = tmdb.New("k", nil)
	s.TMDB.APIBase = imgSrv.URL
	s.TMDB.ImageBase = imgSrv.URL + "/t/p/"
	ctx := context.Background()
	st.DB.Exec("INSERT INTO library(id,name) VALUES(1,'电影')")
	art := `{"poster":[{"ref":"` + imgSrv.URL + `/broken.jpg","remote":true}]}`
	_, err := st.DB.Exec(`INSERT INTO media_item(id, library_id, source_id, kind, ext_key, title, meta_origin, added_at, updated_at, art_json, uniqueids_json)
		VALUES(1,1,1,'movie','/m','电影','nfo','2024-01-01T00:00:00Z','x',?, '{"tmdb":"7"}')`, art)
	if err != nil {
		t.Fatal(err)
	}
	if n := s.RunOnce(ctx, 2); n != 1 {
		t.Fatalf("processed %d", n)
	}
	var poster, fanart sql0
	var status string
	st.DB.QueryRow("SELECT poster_artwork_id, fanart_artwork_id, art_status FROM media_item WHERE id=1").Scan(&poster.v, &fanart.v, &status)
	if poster.v == nil || fanart.v == nil || status != "done" {
		t.Fatalf("poster=%v fanart=%v status=%s", poster.v, fanart.v, status)
	}
	var loc string
	st.DB.QueryRow("SELECT origin_locator FROM artwork WHERE id=?", poster.v).Scan(&loc)
	if !strings.HasSuffix(loc, "/t/p/w780/p.jpg") {
		t.Errorf("poster from %s, want TMDB after the broken NFO url", loc)
	}
	if n := s.RunOnce(ctx, 2); n != 0 {
		t.Errorf("done items processed again: %d", n)
	}

	// No ids: found by title + year in a normal library, never in a private one.
	st.DB.Exec("INSERT INTO library(id,name,private) VALUES(2,'私密',1)")
	st.DB.Exec(`INSERT INTO media_item(id, library_id, source_id, kind, ext_key, title, year, meta_origin, added_at, updated_at) VALUES
		(2,1,1,'movie','/a','某电影',1999,'nfo','2024-01-01T00:00:00Z','x'),
		(3,2,1,'movie','/b','某电影',1999,'nfo','2024-01-01T00:00:00Z','x')`)
	s.RunOnce(ctx, 1)
	var p2, p3 sql0
	st.DB.QueryRow("SELECT poster_artwork_id FROM media_item WHERE id=2").Scan(&p2.v)
	st.DB.QueryRow("SELECT poster_artwork_id FROM media_item WHERE id=3").Scan(&p3.v)
	if p2.v == nil || p3.v != nil {
		t.Errorf("search fill: public=%v private=%v", p2.v, p3.v)
	}
}

type sql0 struct{ v any }
