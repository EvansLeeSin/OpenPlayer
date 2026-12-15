package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/scan"
)

type libraryOut struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Private   bool   `json:"private"`
	CardShape string `json:"cardShape"`
	Items     int    `json:"items"`
	Missing   int    `json:"missing"`
}

func (s *Server) libraries(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.DB.QueryContext(r.Context(), `SELECT l.id, l.name, l.private, l.card_shape,
		(SELECT COUNT(*) FROM media_item m WHERE m.library_id=l.id AND m.status='ok'),
		(SELECT COUNT(*) FROM media_item m WHERE m.library_id=l.id AND m.status='missing')
		FROM library l ORDER BY l.sort_order, l.id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	defer rows.Close()
	out := []libraryOut{}
	for rows.Next() {
		var l libraryOut
		if err := rows.Scan(&l.ID, &l.Name, &l.Private, &l.CardShape, &l.Items, &l.Missing); err != nil {
			writeError(w, http.StatusInternalServerError, "db", err.Error())
			return
		}
		out = append(out, l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"libraries": out})
}

func (s *Server) startScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LibraryID int64 `json:"libraryId"`
	}
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "请求内容不是有效的 JSON")
			return
		}
	}
	if err := s.Scanner.Start(body.LibraryID); err != nil {
		if errors.Is(err, scan.ErrBusy) {
			writeError(w, http.StatusConflict, "scan_running", "已经在扫描了，等这次扫描结束再试。")
			return
		}
		writeError(w, http.StatusInternalServerError, "scan_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.Scanner.Status())
}

type scanOut struct {
	scan.Status
	LastJob *lastJob `json:"lastJob,omitempty"`
	Artwork artStats `json:"artwork"`
}

type lastJob struct {
	ID       int64           `json:"id"`
	Status   string          `json:"status"`
	Started  string          `json:"started"`
	Finished string          `json:"finished,omitempty"`
	Stats    json.RawMessage `json:"stats,omitempty"`
	Error    string          `json:"error,omitempty"`
}

type artStats struct {
	PendingItems int `json:"pendingItems"`
	Cached       int `json:"cached"`
	Failed       int `json:"failed"`
}

func (s *Server) scanStatus(w http.ResponseWriter, r *http.Request) {
	out := scanOut{Status: s.Scanner.Status()}
	var j lastJob
	var fin, msg sql.NullString
	var stats string
	err := s.Store.DB.QueryRowContext(r.Context(), "SELECT id, status, started_at, finished_at, stats_json, error FROM scan_job ORDER BY id DESC LIMIT 1").
		Scan(&j.ID, &j.Status, &j.Started, &fin, &stats, &msg)
	if err == nil {
		j.Finished, j.Error, j.Stats = fin.String, msg.String, json.RawMessage(stats)
		out.LastJob = &j
	}
	db := s.Store.DB
	db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM media_item WHERE art_status='pending' AND status='ok'").Scan(&out.Artwork.PendingItems)
	db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM artwork WHERE status='ok'").Scan(&out.Artwork.Cached)
	db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM artwork WHERE status='failed'").Scan(&out.Artwork.Failed)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_id", "图片编号不对")
		return
	}
	s.Artwork.Serve(w, r, id)
}

func fmtTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04")
}
