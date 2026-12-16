// Package api is the HTTP API used by the Android app.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/artwork"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/scan"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

type Server struct {
	Version  string
	Token    string
	Store    *store.Store
	OpenList *openlist.Client
	Log      *slog.Logger
	Scanner  *scan.Scanner    // nil in tests that do not need it
	Artwork  *artwork.Service // nil in tests that do not need it

	limit   limiter
	private unlocks
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.limit.fails = map[string][]time.Time{}
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/auth/login", s.apiLogin)
	mux.HandleFunc("POST /api/auth/logout", s.apiLogout)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.loginPage)
	mux.Handle("GET /api/openlist/list", s.auth(http.HandlerFunc(s.openListList)))
	mux.Handle("GET /api/libraries", s.auth(http.HandlerFunc(s.libraryList)))
	mux.Handle("GET /api/libraries/{id}/items", s.auth(http.HandlerFunc(s.libraryItems)))
	mux.Handle("GET /api/home", s.auth(http.HandlerFunc(s.home)))
	mux.Handle("GET /api/collections/{id}", s.auth(http.HandlerFunc(s.collection)))
	mux.Handle("GET /api/items/{id}", s.auth(http.HandlerFunc(s.itemDetail)))
	mux.Handle("GET /api/search", s.auth(http.HandlerFunc(s.search)))
	mux.Handle("GET /api/play/{id}", s.auth(http.HandlerFunc(s.play)))
	mux.Handle("POST /api/progress", s.auth(http.HandlerFunc(s.progress)))
	mux.Handle("POST /api/items/{id}/watched", s.auth(http.HandlerFunc(s.setWatched)))
	mux.Handle("POST /api/items/{id}/library", s.auth(http.HandlerFunc(s.moveItem)))
	mux.Handle("DELETE /api/continue/{id}", s.auth(http.HandlerFunc(s.dismissContinue)))
	mux.Handle("POST /api/private/unlock", s.auth(http.HandlerFunc(s.privateUnlock)))
	mux.Handle("POST /api/private/lock", s.auth(http.HandlerFunc(s.privateLock)))
	mux.Handle("POST /api/scan", s.auth(http.HandlerFunc(s.startScan)))
	mux.Handle("GET /api/scan", s.auth(http.HandlerFunc(s.scanStatus)))
	mux.Handle("GET /api/image/{id}", s.auth(http.HandlerFunc(s.image)))
	mux.Handle("GET /debug", s.auth(http.HandlerFunc(s.debugPage)))
	mux.Handle("POST /debug/scan", s.auth(http.HandlerFunc(s.debugScan)))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "没有这个接口："+r.Method+" "+r.URL.Path)
	})
	return s.recoverer(s.logger(mux))
}

type healthResponse struct {
	Status   string       `json:"status"`
	Version  string       `json:"version"`
	Schema   int          `json:"schema"`
	OpenList healthTarget `json:"openlist"`
}

type healthTarget struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	res := healthResponse{Status: "ok", Version: s.Version}
	v, err := s.Store.SchemaVersion(ctx)
	if err != nil {
		res.Status = "degraded"
	}
	res.Schema = v
	if _, err := s.OpenList.List(ctx, "/"); err != nil {
		res.Status = "degraded"
		res.OpenList.Error = err.Error()
	} else {
		res.OpenList.OK = true
	}
	writeJSON(w, http.StatusOK, res)
}

type listEntry struct {
	Name     string    `json:"name"`
	IsDir    bool      `json:"isDir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// openListList lets the app pick library folders (and verifies M1).
func (s *Server) openListList(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		p = "/"
	}
	entries, err := s.OpenList.List(r.Context(), p)
	if err != nil {
		if openlist.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "path_not_found", "OpenList 里没有这个路径："+p)
			return
		}
		writeError(w, http.StatusBadGateway, "openlist_error", "读取 OpenList 目录失败："+err.Error())
		return
	}
	out := make([]listEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, listEntry{Name: e.Name, IsDir: e.IsDir, Size: e.Size, Modified: e.Modified})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "entries": out})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.Log.Debug("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				s.Log.Error("panic", "path", r.URL.Path, "err", v)
				writeError(w, http.StatusInternalServerError, "internal", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
