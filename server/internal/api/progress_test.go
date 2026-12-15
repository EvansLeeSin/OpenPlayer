package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func postJSON(t *testing.T, srv *httptest.Server, url string, body any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+url, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer k")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

type homeOut struct {
	Continue []continueOut `json:"continue"`
	Recent   []Entry       `json:"recent"`
}

func TestProgressContinueWatched(t *testing.T) {
	srv := browseServer(t)
	var libs struct{ Libraries []libInfo }
	call(t, srv, "GET", "/api/libraries", "", &libs)
	var wall struct{ Entries []Entry }
	wall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[0].ID), "", &wall)
	var upID int64
	for _, e := range wall.Entries {
		if e.Title == "飞屋环游记" {
			upID = e.ID
		}
	}
	var up detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", upID), "", &up)
	src := up.Sources[0].ID

	// 20 minutes into a 100-minute movie.
	if code := postJSON(t, srv, "/api/progress", map[string]any{"sourceId": src, "part": 0, "position": 1200.4, "duration": 6000, "device": "t"}); code != 200 {
		t.Fatalf("progress = %d", code)
	}
	var home homeOut
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 1 || home.Continue[0].ItemID != upID || home.Continue[0].Position != 1200 || home.Continue[0].SourceID != src {
		t.Fatalf("continue = %+v", home.Continue)
	}
	wall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[0].ID), "", &wall)
	for _, e := range wall.Entries {
		if e.ID == upID && (e.Progress < 0.19 || e.Progress > 0.21 || e.Watched) {
			t.Errorf("card progress = %+v", e)
		}
	}
	var pl playOut
	pl = playOut{}
	call(t, srv, "GET", fmt.Sprintf("/api/play/%d", src), "", &pl)
	if pl.Resume == nil || pl.Resume.Position != 1200 {
		t.Errorf("resume = %+v", pl.Resume)
	}
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", upID), "", &up)
	if up.Sources[0].State == nil || up.Sources[0].State.Position != 1200 {
		t.Errorf("detail state = %+v", up.Sources[0].State)
	}

	// Near the end counts as watched: gone from continue, card marked.
	if code := postJSON(t, srv, "/api/progress", map[string]any{"sourceId": src, "part": 0, "position": 5800, "duration": 6000}); code != 200 {
		t.Fatalf("progress = %d", code)
	}
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 0 {
		t.Errorf("finished movie still in continue: %+v", home.Continue)
	}
	pl = playOut{}
	call(t, srv, "GET", fmt.Sprintf("/api/play/%d", src), "", &pl)
	if pl.Resume != nil {
		t.Errorf("finished movie resumes: %+v", pl.Resume)
	}
	wall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[0].ID), "", &wall)
	for _, e := range wall.Entries {
		if e.ID == upID && !e.Watched {
			t.Errorf("not watched: %+v", e)
		}
	}
	// Unmark.
	if code := postJSON(t, srv, fmt.Sprintf("/api/items/%d/watched", upID), map[string]any{"watched": false}); code != 204 {
		t.Fatalf("unwatch = %d", code)
	}
	wall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[0].ID), "", &wall)
	for _, e := range wall.Entries {
		if e.ID == upID && (e.Watched || e.Progress != 0) {
			t.Errorf("still marked: %+v", e)
		}
	}

	// Shows: finishing episode 1 puts episode 2 up next; play offers next.
	var showWall struct{ Entries []Entry }
	showWall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[1].ID), "", &showWall)
	showID := showWall.Entries[0].ID
	var show detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", showID), "", &show)
	ep1 := show.Seasons[0].Episodes[0].Sources[0].ID
	ep2 := show.Seasons[0].Episodes[1].Sources[0].ID
	call(t, srv, "GET", fmt.Sprintf("/api/play/%d", ep1), "", &pl)
	if pl.Next == nil || pl.Next.SourceID != ep2 || pl.Next.Episode != "第 1 季第 2 集" {
		t.Errorf("next = %+v", pl.Next)
	}
	postJSON(t, srv, "/api/progress", map[string]any{"sourceId": ep1, "part": 0, "position": 10, "duration": 2700, "finished": true})
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 1 || !home.Continue[0].NextUp || home.Continue[0].SourceID != ep2 || home.Continue[0].Episode != "第 1 季第 2 集" {
		t.Fatalf("next up = %+v", home.Continue)
	}
	showWall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[1].ID), "", &showWall)
	if p := showWall.Entries[0].Progress; p < 0.49 || p > 0.51 {
		t.Errorf("show progress = %v", p)
	}
	postJSON(t, srv, fmt.Sprintf("/api/items/%d/watched", showID), map[string]any{"watched": true})
	showWall.Entries = nil
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", libs.Libraries[1].ID), "", &showWall)
	if !showWall.Entries[0].Watched {
		t.Errorf("show not watched: %+v", showWall.Entries[0])
	}
	home = homeOut{}
	call(t, srv, "GET", "/api/home", "", &home)
	if len(home.Continue) != 0 {
		t.Errorf("fully watched show in continue: %+v", home.Continue)
	}

	// Private sources need the unlock.
	var unlock struct{ Token string }
	call(t, srv, "POST", "/api/private/unlock", "", &unlock)
	var pw struct{ Entries []Entry }
	call(t, srv, "GET", fmt.Sprintf("/api/libraries/%d/items", 3), unlock.Token, &pw)
	var pd detailOut
	call(t, srv, "GET", fmt.Sprintf("/api/items/%d", pw.Entries[0].ID), unlock.Token, &pd)
	if code := postJSON(t, srv, "/api/progress", map[string]any{"sourceId": pd.Sources[0].ID, "position": 100, "duration": 1000}); code != 403 {
		t.Errorf("locked private progress = %d", code)
	}
}
