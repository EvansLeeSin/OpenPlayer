package api

import (
	"context"
	"fmt"
	"testing"
)

func TestMoveItemSurvivesRescan(t *testing.T) {
	srv := browseServer(t)
	var libs struct{ Libraries []libInfo }
	call(t, srv, "GET", "/api/libraries", "", &libs)
	movies, shows := libs.Libraries[0].ID, libs.Libraries[1].ID
	var wall struct{ Entries []Entry }
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", movies), "", &wall)
	var up Entry
	for _, e := range wall.Entries {
		if e.Title == "飞屋环游记" {
			up = e
		}
	}
	if code := postJSON(t, srv, fmt.Sprintf("/api/items/%d/library", up.ID), map[string]any{"libraryId": shows}); code != 204 {
		t.Fatalf("move = %d", code)
	}
	check := func(when string) {
		t.Helper()
		var d detailOut
		call(t, srv, "GET", fmt.Sprintf("/api/items/%d", up.ID), "", &d)
		if d.Library.ID != shows || d.HomeLibraryID != movies || d.Collection != nil {
			t.Errorf("%s: library=%d home=%d coll=%v", when, d.Library.ID, d.HomeLibraryID, d.Collection)
		}
		var sw struct{ Entries []Entry }
		call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", shows), "", &sw)
		if len(sw.Entries) != 2 {
			t.Errorf("%s: shows wall = %d", when, len(sw.Entries))
		}
	}
	check("after move")
	if _, err := testScanner.Run(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	check("after rescan")

	// Back home: the override goes, the collection comes back on rescan.
	if code := postJSON(t, srv, fmt.Sprintf("/api/items/%d/library", up.ID), map[string]any{"libraryId": movies}); code != 204 {
		t.Fatalf("move back = %d", code)
	}
	testScanner.Run(context.Background(), 0)
	var d detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", up.ID), "", &d)
	if d.Library.ID != movies || d.Collection == nil {
		t.Errorf("back home: %d %v", d.Library.ID, d.Collection)
	}
	// Into a private library needs the unlock.
	if code := postJSON(t, srv, fmt.Sprintf("/api/items/%d/library", up.ID), map[string]any{"libraryId": 3}); code != 403 {
		t.Errorf("move into locked private = %d", code)
	}
	if code := postJSON(t, srv, fmt.Sprintf("/api/items/%d/library", up.ID), map[string]any{"libraryId": 99}); code != 404 {
		t.Errorf("move into missing library = %d", code)
	}
}

func TestDismissContinue(t *testing.T) {
	srv := browseServer(t)
	var libs struct{ Libraries []libInfo }
	call(t, srv, "GET", "/api/libraries", "", &libs)
	var wall struct{ Entries []Entry }
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[0].ID), "", &wall)
	var d detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", wall.Entries[0].ID), "", &d)
	src := d.Sources[0].ID
	postJSON(t, srv, "/api/progress", map[string]any{"sourceId": src, "position": 600, "duration": 6000})
	var home homeOut
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 1 {
		t.Fatalf("continue = %+v", home.Continue)
	}
	if code := call(t, srv, "DELETE", fmt.Sprintf("/api/continue/%d", d.ID), "", nil); code != 204 {
		t.Fatalf("dismiss = %d", code)
	}
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 0 {
		t.Errorf("dismissed item still listed")
	}
	// Watching again brings it back (dismissal is older than the new progress).
	testNow = func() string { return "2999-01-01T00:00:00Z" }
	defer func() { testNow = nil }()
	postJSON(t, srv, "/api/progress", map[string]any{"sourceId": src, "position": 900, "duration": 6000})
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 1 {
		t.Errorf("played again but not back in continue")
	}
}
