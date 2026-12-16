package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// POST /api/items/{id}/library {"libraryId": N}: show the item in another
// library. Only the database changes (files stay where they are); the
// choice is kept across rescans. Choosing the folder's own library undoes it.
func (s *Server) moveItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	var body struct {
		LibraryID int64 `json:"libraryId"`
	}
	if !ok || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil || body.LibraryID <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "请求内容不对")
		return
	}
	ctx := r.Context()
	db := s.Store.DB
	var sourceID, curLib, homeLib int64
	var key string
	err := db.QueryRowContext(ctx, `SELECT m.source_id, m.ext_key, m.library_id, r.library_id
		FROM media_item m JOIN library_root r ON r.id=m.root_id WHERE m.id=? AND m.status='ok'`, id).Scan(&sourceID, &key, &curLib, &homeLib)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	cur, err := s.library(ctx, curLib)
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	target, err := s.library(ctx, body.LibraryID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "没有这个片库")
		return
	}
	if err != nil {
		s.writeLookupError(w, err, "片库")
		return
	}
	if (cur.Private || target.Private) && !s.unlocked(r) {
		s.writeLookupError(w, errLocked, "片库")
		return
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	defer tx.Rollback()
	if target.ID == homeLib {
		_, err = tx.ExecContext(ctx, "DELETE FROM item_library_override WHERE source_id=? AND ext_key=?", sourceID, key)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO item_library_override(source_id, ext_key, library_id, updated_at) VALUES(?,?,?,?)
			ON CONFLICT(source_id, ext_key) DO UPDATE SET library_id=excluded.library_id, updated_at=excluded.updated_at`,
			sourceID, key, target.ID, time.Now().UTC().Format(time.RFC3339))
	}
	if err == nil && target.ID != curLib {
		// Its folder's collection belongs to the old library; the next scan
		// restores it when the item goes back home.
		_, err = tx.ExecContext(ctx, "UPDATE media_item SET library_id=?, collection_id=NULL WHERE id=?", target.ID, id)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, "DELETE FROM collection WHERE library_id=? AND id NOT IN (SELECT collection_id FROM media_item WHERE collection_id IS NOT NULL)", curLib)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	s.Log.Info("item moved", "item", id, "from", cur.Name, "to", target.Name)
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/continue/{id}: take an item off "continue watching" (its
// progress stays; playing it again brings it back).
func (s *Server) dismissContinue(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "bad_id", "条目编号不对")
		return
	}
	ctx := r.Context()
	var private bool
	err := s.Store.DB.QueryRowContext(ctx, "SELECT l.private FROM media_item m JOIN library l ON l.id=m.library_id WHERE m.id=?", id).Scan(&private)
	if err == nil && private && !s.unlocked(r) {
		err = errLocked
	}
	if err == nil {
		_, err = s.Store.DB.ExecContext(ctx, `INSERT INTO continue_dismissed(item_id, dismissed_at) VALUES(?,?)
			ON CONFLICT(item_id) DO UPDATE SET dismissed_at=excluded.dismissed_at`, id, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		s.writeLookupError(w, err, "条目")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
