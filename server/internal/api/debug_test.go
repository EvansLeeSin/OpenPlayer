package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/scan"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

func TestDebugPageRenders(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db := st.DB
	for _, q := range []string{
		"INSERT INTO source(id,type,name) VALUES(1,'openlist','x')",
		"INSERT INTO library(id,name,private,card_shape) VALUES(1,'私密',1,'auto')",
		"INSERT INTO artwork(id,type,origin_kind,source_id,origin_locator,status,width,height,updated_at) VALUES(1,'poster','frame',1,'/a/b.mp4','ok',1280,720,'x')",
		"INSERT INTO artwork(id,type,origin_kind,source_id,origin_locator,status,error,updated_at) VALUES(2,'poster','source',1,'/a/c-poster.jpg#crop=right','failed','decode image: boom','x')",
		"INSERT INTO media_item(id,library_id,source_id,kind,ext_key,title,meta_origin,added_at,updated_at,poster_artwork_id) VALUES(1,1,1,'movie','/a','宽卡片','filename','x','x',1)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s := &Server{Version: "t", Token: "k", Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Scanner: &scan.Scanner{DB: db}}
	req := httptest.NewRequest(http.MethodGet, "/debug", nil)
	req.Header.Set("Authorization", "Bearer k")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Body)
	page := string(body)
	if rec.Code != 200 || !strings.Contains(page, "card wide") || !strings.Contains(page, "c-poster.jpg") || !strings.Contains(page, "decode image: boom") || strings.Contains(page, "#crop") {
		t.Fatalf("debug page = %d\n%s", rec.Code, page)
	}
}
