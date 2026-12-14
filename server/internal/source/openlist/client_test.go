package openlist

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeOpenList struct {
	t         *testing.T
	token     atomic.Value // current valid token
	logins    atomic.Int32
	failNext  atomic.Int32 // number of 500s to return before succeeding
	lastPath  atomic.Value
	lastAuthD atomic.Value
}

func newFake(t *testing.T) (*fakeOpenList, *httptest.Server) {
	f := &fakeOpenList{t: t}
	f.token.Store("tok-1")
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["username"] != "u" || body["password"] != "p" {
			reply(w, 400, "password is incorrect", nil)
			return
		}
		n := f.logins.Add(1)
		tok := "tok-" + string(rune('0'+n))
		f.token.Store(tok)
		reply(w, 200, "success", map[string]string{"token": tok})
	})
	mux.HandleFunc("POST /api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		if f.failNext.Load() > 0 {
			f.failNext.Add(-1)
			w.WriteHeader(502)
			return
		}
		if r.Header.Get("Authorization") != f.token.Load().(string) {
			reply(w, 401, "token is expired", nil)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.lastPath.Store(body["path"])
		if body["refresh"] != false || body["per_page"] != float64(0) {
			t.Errorf("unexpected list body %v", body)
		}
		if body["path"] == "/missing" {
			reply(w, 500, "failed get storage: storage not found; please add a storage first", nil)
			return
		}
		reply(w, 200, "success", map[string]any{
			"content": []map[string]any{
				{"name": "电影", "size": 0, "is_dir": true, "modified": "2024-11-15T16:34:55+08:00"},
				{"name": "a b#1.mkv", "size": 123, "is_dir": false, "modified": "2024-06-04T22:56:41Z", "sign": ""},
			},
			"total": 2,
		})
	})
	mux.HandleFunc("GET /d/", func(w http.ResponseWriter, r *http.Request) {
		f.lastAuthD.Store(r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, "<movie><title>x</title></movie>")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func reply(w http.ResponseWriter, code int, msg string, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": msg, "data": data})
}

func TestLoginListAndRelogin(t *testing.T) {
	f, srv := newFake(t)
	c, err := New(Config{URL: srv.URL + "/", Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	entries, err := c.List(ctx, "/影视/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || !entries[0].IsDir || entries[1].Name != "a b#1.mkv" || entries[1].Size != 123 {
		t.Fatalf("entries = %+v", entries)
	}
	if got := f.lastPath.Load(); got != "/影视" {
		t.Errorf("path sent = %v, want /影视", got)
	}
	if f.logins.Load() != 1 {
		t.Errorf("logins = %d", f.logins.Load())
	}
	// Server-side token rotation → client re-logs in once and succeeds.
	f.token.Store("rotated")
	f.logins.Store(4)
	if _, err := c.List(ctx, "/"); err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	if f.logins.Load() != 5 {
		t.Errorf("expected a re-login, logins = %d", f.logins.Load())
	}
}

func TestRetryOn5xx(t *testing.T) {
	f, srv := newFake(t)
	c, _ := New(Config{URL: srv.URL, Username: "u", Password: "p"})
	f.failNext.Store(2)
	if _, err := c.List(context.Background(), "/"); err != nil {
		t.Fatalf("should recover after 2 failures: %v", err)
	}
}

func TestAPIErrorAndNotFound(t *testing.T) {
	_, srv := newFake(t)
	c, _ := New(Config{URL: srv.URL, Username: "u", Password: "p"})
	_, err := c.List(context.Background(), "/missing")
	if err == nil || !strings.Contains(err.Error(), "storage not found") {
		t.Fatalf("err = %v", err)
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false", err)
	}
}

func TestBadLogin(t *testing.T) {
	_, srv := newFake(t)
	c, _ := New(Config{URL: srv.URL, Username: "u", Password: "wrong"})
	_, err := c.List(context.Background(), "/")
	if err == nil || !strings.Contains(err.Error(), "password is incorrect") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchSendsAuthAndEscapes(t *testing.T) {
	f, srv := newFake(t)
	c, _ := New(Config{URL: srv.URL, PublicURL: "http://192.0.2.1:5244/", Username: "u", Password: "p"})
	b, err := c.Fetch(context.Background(), "/电影/A (2009)/movie.nfo", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<title>x</title>") {
		t.Errorf("body = %q", b)
	}
	if f.lastAuthD.Load() != "tok-1" {
		t.Errorf("auth on /d = %v", f.lastAuthD.Load())
	}
	if _, err := c.Fetch(context.Background(), "/x.nfo", 4); err == nil {
		t.Error("maxBytes not enforced")
	}
	got := c.FileURL("/电影/a b#1.mkv", true, "")
	want := "http://192.0.2.1:5244/d/%E7%94%B5%E5%BD%B1/a%20b%231.mkv"
	if got != want {
		t.Errorf("FileURL = %s, want %s", got, want)
	}
	if got := c.FileURL("/x.mkv", false, "s=1:0"); !strings.HasSuffix(got, "/d/x.mkv?sign=s%3D1%3A0") {
		t.Errorf("signed FileURL = %s", got)
	}
}

func TestJoin(t *testing.T) {
	for _, tc := range [][3]string{{"/", "a", "/a"}, {"/a/", "b", "/a/b"}, {"", "b", "/b"}, {"/a", "b c", "/a/b c"}} {
		if got := Join(tc[0], tc[1]); got != tc[2] {
			t.Errorf("Join(%q,%q) = %q want %q", tc[0], tc[1], got, tc[2])
		}
	}
}
