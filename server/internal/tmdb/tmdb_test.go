package tmdb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImagesAndPick(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "k" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/movie/1/images":
			w.Write([]byte(`{"posters":[{"file_path":"/en.jpg","iso_639_1":"en","vote_average":9},{"file_path":"/zh.jpg","iso_639_1":"zh","vote_average":1}],"backdrops":[{"file_path":"/b-en.jpg","iso_639_1":"en","vote_average":9},{"file_path":"/b.jpg","iso_639_1":null,"vote_average":5}],"logos":[]}`))
		case "/search/movie":
			if r.URL.Query().Get("query") == "搏击俱乐部" {
				w.Write([]byte(`{"results":[{"id":5,"release_date":"2010-01-01"},{"id":550,"release_date":"1999-10-15"}]}`))
				return
			}
			w.Write([]byte(`{"results":[]}`))
		case "/find/tt1":
			w.Write([]byte(`{"movie_results":[{"id":1}],"tv_results":[]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := New("k", nil)
	c.APIBase = srv.URL
	id, err := c.FindIMDb(context.Background(), "movie", "tt1")
	if err != nil || id != "1" {
		t.Fatalf("find: %q %v", id, err)
	}
	if sid, err := c.Search(context.Background(), "movie", "搏击俱乐部", 1999); err != nil || sid != "550" {
		t.Errorf("search = %q %v", sid, err)
	}
	if sid, _ := c.Search(context.Background(), "movie", "nothing", 1999); sid != "" {
		t.Errorf("search miss = %q", sid)
	}
	im, err := c.Images(context.Background(), "movie", id)
	if err != nil {
		t.Fatal(err)
	}
	if p := Pick(im.Posters, "zh", "en", ""); p.FilePath != "/zh.jpg" {
		t.Errorf("poster = %+v", p)
	}
	if b := Pick(im.Backdrops, "", "en", "zh"); b.FilePath != "/b.jpg" {
		t.Errorf("backdrop = %+v", b)
	}
	if Pick(im.Logos, "zh") != nil {
		t.Error("empty logos")
	}
	if c.URL("w780", "/x.jpg") != "https://image.tmdb.org/t/p/w780/x.jpg" {
		t.Error("url")
	}
	c.Key = "bad"
	if _, err := c.Images(context.Background(), "movie", "1"); err == nil {
		t.Error("expected 401 error")
	}
}
