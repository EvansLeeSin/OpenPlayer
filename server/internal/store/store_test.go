package store

import (
	"context"
	"testing"
)

func TestOpenMigratesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.SchemaVersion(ctx)
	if err != nil || v != 1 {
		t.Fatalf("version = %d, err = %v", v, err)
	}
	if _, err := s.DB.ExecContext(ctx, "INSERT INTO source(type,name) VALUES('openlist','home')"); err != nil {
		t.Fatal(err)
	}
	// Foreign keys must be enforced.
	if _, err := s.DB.ExecContext(ctx, "INSERT INTO library_root(library_id,source_id,root_path) VALUES(99,1,'/x')"); err == nil {
		t.Error("foreign key not enforced")
	}
	s.Close()
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	_ = s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM source").Scan(&n)
	if n != 1 {
		t.Errorf("data lost on reopen: %d rows", n)
	}
	var mode string
	_ = s.DB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Errorf("journal_mode = %s", mode)
	}
}
