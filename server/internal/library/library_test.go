package library

import (
	"context"
	"testing"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
)

func TestPinyin(t *testing.T) {
	if got := Pinyin("飞屋环游记"); got != "fei wu huan you ji" {
		t.Errorf("Pinyin = %q", got)
	}
	if got := Pinyin("破·地狱 2024"); got != "po · di yu 2024" {
		t.Errorf("Pinyin mixed = %q", got)
	}
	if got := Initials(Pinyin("黑暗荣耀")); got != "hary" {
		t.Errorf("Initials = %q", got)
	}
	if IndexLetter(Pinyin("疯狂动物城")) != "F" || IndexLetter("1917") != "#" || IndexLetter("the matrix") != "T" {
		t.Error("IndexLetter")
	}
	st := SearchText("飞屋环游记", "Up", "ABC-123")
	for _, want := range []string{" 飞屋环游记 ", "feiwuhuanyouji", " fwhyj ", " up ", " abc-123 "} {
		if !contains(st, want) {
			t.Errorf("search text %q lacks %q", st, want)
		}
	}
}

func contains(s, sub string) bool { return len(s) >= len(sub) && (s == sub || index(s, sub) >= 0) }

func index(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src, err := EnsureOpenListSource(ctx, st.DB)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := EnsureOpenListSource(ctx, st.DB); again != src {
		t.Fatal("source not reused")
	}
	libs := []config.Library{{Name: "电影", Roots: []string{"/m/"}}, {Name: "私密", Roots: []string{"/a", "/b"}, Private: true}}
	roots, err := Sync(ctx, st.DB, src, libs)
	if err != nil || len(roots) != 3 || roots[0].Path != "/m" {
		t.Fatalf("roots = %+v err=%v", roots, err)
	}
	// Move /b to the first library, drop the second library.
	libs = []config.Library{{Name: "电影", Roots: []string{"/m", "/b"}}}
	roots2, err := Sync(ctx, st.DB, src, libs)
	if err != nil || len(roots2) != 2 || roots2[1].ID != roots[2].ID || roots2[1].LibraryID != roots[0].LibraryID {
		t.Fatalf("resync = %+v err=%v", roots2, err)
	}
	var n int
	st.DB.QueryRow("SELECT COUNT(*) FROM library").Scan(&n)
	if n != 1 {
		t.Errorf("libraries left = %d", n)
	}
	if _, err := Sync(ctx, st.DB, src, []config.Library{{Name: "x", Roots: []string{"/m", "/m/sub"}}}); err == nil {
		t.Error("nested roots accepted")
	}
}
