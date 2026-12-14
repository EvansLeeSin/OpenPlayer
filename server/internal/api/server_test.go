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
	client, err := openlist.New(openlist.Config{URL: ol.URL, Token: "static"})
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
	if res.StatusCode != 200 || body["status"] != "ok" || body["schema"] != float64(1) {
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

func TestUnknownAPI(t *testing.T) {
	srv := newTestServer(t)
	res, body := get(t, srv.URL+"/api/nope", "secret")
	if res.StatusCode != 404 || !strings.Contains(body["error"].(map[string]any)["message"].(string), "/api/nope") {
		t.Fatalf("404 = %d %v", res.StatusCode, body)
	}
}
