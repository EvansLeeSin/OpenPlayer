package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	fake := http.NewServeMux()
	fake.HandleFunc("POST /api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":200,"message":"success","data":{"content":[{"name":"b.mkv","is_dir":false,"size":5},{"name":"A","is_dir":true}]}}`)
	})
	ol := httptest.NewServer(fake)
	t.Cleanup(ol.Close)
	client, err := openlist.New(openlist.Config{URL: ol.URL, Token: "static", Username: "Evans", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := &Server{Version: "test", Token: "secret", Store: st, OpenList: client, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url, token string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res, body
}

func TestHealthIsPublic(t *testing.T) {
	srv := newTestServer(t)
	res, body := get(t, srv.URL+"/api/health", "")
	if res.StatusCode != 200 || body["status"] != "ok" || body["schema"] != float64(3) {
		t.Fatalf("health = %d %v", res.StatusCode, body)
	}
}

func TestListRequiresToken(t *testing.T) {
	srv := newTestServer(t)
	if res, _ := get(t, srv.URL+"/api/openlist/list?path=/", ""); res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res, _ := get(t, srv.URL+"/api/openlist/list?path=/", "wrong"); res.StatusCode != 401 {
		t.Fatalf("wrong token: %d", res.StatusCode)
	}
	res, body := get(t, srv.URL+"/api/openlist/list?path=/", "secret")
	if res.StatusCode != 200 {
		t.Fatalf("status %d %v", res.StatusCode, body)
	}
	entries := body["entries"].([]any)
	first := entries[0].(map[string]any)
	if len(entries) != 2 || first["name"] != "A" || first["isDir"] != true {
		t.Fatalf("dirs should sort first: %v", entries)
	}
}

func TestLoginSessions(t *testing.T) {
	srv := newTestServer(t)
	post := func(body string) (*http.Response, map[string]any) {
		res, err := http.Post(srv.URL+"/api/auth/login", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(res.Body).Decode(&m)
		return res, m
	}
	if res, _ := post(`{"username":"evans","password":"nope"}`); res.StatusCode != 401 {
		t.Fatalf("wrong password = %d", res.StatusCode)
	}
	if res, _ := post(`{"username":"other","password":"pw"}`); res.StatusCode != 401 {
		t.Fatalf("wrong user = %d", res.StatusCode)
	}
	res, body := post(`{"username":"Evans","password":"pw","device":"OnePlus 13"}`)
	tok, _ := body["token"].(string)
	if res.StatusCode != 200 || len(tok) != 64 {
		t.Fatalf("login = %d %v", res.StatusCode, body)
	}
	if res, _ := get(t, srv.URL+"/api/openlist/list?path=/", tok); res.StatusCode != 200 {
		t.Fatalf("session token rejected: %d", res.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	http.DefaultClient.Do(req)
	if res, _ := get(t, srv.URL+"/api/openlist/list?path=/", tok); res.StatusCode != 401 {
		t.Fatalf("token still valid after logout: %d", res.StatusCode)
	}
	// Two more failures reach the limit of five; then even the right password is refused.
	post(`{"username":"evans","password":"x"}`)
	post(`{"username":"evans","password":"x"}`)
	post(`{"username":"evans","password":"x"}`)
	if res, _ := post(`{"username":"Evans","password":"pw"}`); res.StatusCode != 429 {
		t.Fatalf("rate limit = %d", res.StatusCode)
	}
}

func TestDebugRedirectsToLogin(t *testing.T) {
	srv := newTestServer(t)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(srv.URL + "/debug")
	if err != nil || res.StatusCode != 303 || res.Header.Get("Location") != "/login?next=/debug" {
		t.Fatalf("debug = %v %v", res, err)
	}
	res, err = c.PostForm(srv.URL+"/login?next=/debug", map[string][]string{"username": {"Evans"}, "password": {"pw"}})
	if err != nil || res.StatusCode != 303 || len(res.Cookies()) != 1 || res.Cookies()[0].Name != "op_session" {
		t.Fatalf("form login = %v %v", res, err)
	}
	res, err = c.Get(srv.URL + "/login")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("login page = %v %v", res, err)
	}
}

func TestUnknownAPI(t *testing.T) {
	srv := newTestServer(t)
	res, body := get(t, srv.URL+"/api/nope", "secret")
	if res.StatusCode != 404 || !strings.Contains(body["error"].(map[string]any)["message"].(string), "/api/nope") {
		t.Fatalf("404 = %d %v", res.StatusCode, body)
	}
}
