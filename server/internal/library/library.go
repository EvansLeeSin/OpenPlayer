// Package library maps configured libraries and roots into the database.
package library

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"strings"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
)

// Root is one scanned folder of a library.
type Root struct {
	ID        int64
	LibraryID int64
	Library   string
	SourceID  int64
	Path      string
	Unscraped bool
}

// EnsureOpenListSource returns the id of the (single) OpenList source row.
func EnsureOpenListSource(ctx context.Context, db *sql.DB) (int64, error) {
	var id int64
	err := db.QueryRowContext(ctx, "SELECT id FROM source WHERE type='openlist' ORDER BY id LIMIT 1").Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := db.ExecContext(ctx, "INSERT INTO source(type,name) VALUES('openlist','OpenList')")
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Sync makes the library and library_root tables match the configuration.
// Libraries are matched by name; removed libraries are deleted with their items.
func Sync(ctx context.Context, db *sql.DB, sourceID int64, libs []config.Library) ([]Root, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	existing := map[string]int64{}
	rows, err := tx.QueryContext(ctx, "SELECT id, name FROM library")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		existing[name] = id
	}
	rows.Close()

	var roots []Root
	keep := map[int64]bool{}
	for i, l := range libs {
		shape := l.CardShape
		if shape == "" {
			shape = "portrait"
		}
		mode := "nfo_then_filename"
		if !l.ShowUnscraped() {
			mode = "nfo"
		}
		id, ok := existing[l.Name]
		if ok {
			if _, err := tx.ExecContext(ctx, "UPDATE library SET sort_order=?, private=?, card_shape=?, metadata_mode=? WHERE id=?",
				i, b2i(l.Private), shape, mode, id); err != nil {
				return nil, err
			}
		} else {
			res, err := tx.ExecContext(ctx, "INSERT INTO library(name, sort_order, private, card_shape, metadata_mode) VALUES(?,?,?,?,?)",
				l.Name, i, b2i(l.Private), shape, mode)
			if err != nil {
				return nil, err
			}
			id, _ = res.LastInsertId()
		}
		keep[id] = true

		keepRoot := map[int64]bool{}
		for _, r := range l.Roots {
			p := CleanPath(r)
			var rid int64
			err := tx.QueryRowContext(ctx, "SELECT id FROM library_root WHERE source_id=? AND root_path=?", sourceID, p).Scan(&rid)
			switch {
			case err == sql.ErrNoRows:
				res, err := tx.ExecContext(ctx, "INSERT INTO library_root(library_id, source_id, root_path) VALUES(?,?,?)", id, sourceID, p)
				if err != nil {
					return nil, err
				}
				rid, _ = res.LastInsertId()
			case err != nil:
				return nil, err
			default:
				// A root moved to another library: its items follow.
				if _, err := tx.ExecContext(ctx, "UPDATE library_root SET library_id=? WHERE id=?", id, rid); err != nil {
					return nil, err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE media_item SET library_id=? WHERE root_id=?", id, rid); err != nil {
					return nil, err
				}
			}
			keepRoot[rid] = true
			roots = append(roots, Root{ID: rid, LibraryID: id, Library: l.Name, SourceID: sourceID, Path: p, Unscraped: l.ShowUnscraped()})
		}
		if err := deleteExcept(ctx, tx, "library_root", "library_id=?", id, keepRoot); err != nil {
			return nil, err
		}
	}
	for name, id := range existing {
		if !keep[id] {
			if err := DeleteItemsWhere(ctx, tx, "library_id=?", id); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM library WHERE id=?", id); err != nil {
				return nil, fmt.Errorf("delete library %s: %w", name, err)
			}
		}
	}
	if err := checkNesting(roots); err != nil {
		return nil, err
	}
	return roots, tx.Commit()
}

func deleteExcept(ctx context.Context, tx *sql.Tx, table, where string, arg int64, keep map[int64]bool) error {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM "+table+" WHERE "+where, arg)
	if err != nil {
		return err
	}
	var drop []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keep[id] {
			drop = append(drop, id)
		}
	}
	rows.Close()
	for _, id := range drop {
		if table == "library_root" {
			if err := DeleteItemsWhere(ctx, tx, "root_id=?", id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE id=?", id); err != nil {
			return err
		}
	}
	return nil
}

// DeleteItemsWhere removes media items and their polymorphic play sources.
func DeleteItemsWhere(ctx context.Context, tx *sql.Tx, where string, args ...any) error {
	q := "SELECT id FROM media_item WHERE " + where
	for _, stmt := range []string{
		"DELETE FROM play_source WHERE owner_type='episode' AND owner_id IN (SELECT id FROM episode WHERE item_id IN (" + q + "))",
		"DELETE FROM play_source WHERE owner_type='item' AND owner_id IN (" + q + ")",
		"DELETE FROM media_item WHERE " + where,
	} {
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			return err
		}
	}
	return nil
}

// checkNesting rejects roots inside other roots (items would be found twice).
func checkNesting(roots []Root) error {
	for i, a := range roots {
		for j, b := range roots {
			if i != j && (a.Path == b.Path || strings.HasPrefix(a.Path, strings.TrimSuffix(b.Path, "/")+"/")) {
				return fmt.Errorf("片库目录重叠：%s（%s）在 %s（%s）里面", a.Path, a.Library, b.Path, b.Library)
			}
		}
	}
	return nil
}

func CleanPath(p string) string { return path.Clean("/" + strings.TrimSpace(p)) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
