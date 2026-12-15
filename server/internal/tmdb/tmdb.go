// Package tmdb fetches image URLs from The Movie Database (v3 API).
package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	apiBase   = "https://api.themoviedb.org/3"
	imageBase = "https://image.tmdb.org/t/p/"
)

type Client struct {
	Key  string
	HTTP *http.Client
	// Base URLs, overridable in tests.
	APIBase, ImageBase string
}

func New(key string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &Client{Key: key, HTTP: hc, APIBase: apiBase, ImageBase: imageBase}
}

type Image struct {
	FilePath string  `json:"file_path"`
	Lang     string  `json:"iso_639_1"`
	Vote     float64 `json:"vote_average"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
}

type Images struct {
	Posters   []Image `json:"posters"`
	Backdrops []Image `json:"backdrops"`
	Logos     []Image `json:"logos"`
}

// Kind is "movie" or "tv".
func (c *Client) Images(ctx context.Context, kind, id string) (*Images, error) {
	var out Images
	err := c.get(ctx, fmt.Sprintf("/%s/%s/images", kind, url.PathEscape(id)), url.Values{"include_image_language": {"zh,en,null"}}, &out)
	return &out, err
}

// FindIMDb resolves an IMDb id to a TMDB id of the given kind.
func (c *Client) FindIMDb(ctx context.Context, kind, imdb string) (string, error) {
	var out struct {
		Movie []struct {
			ID int `json:"id"`
		} `json:"movie_results"`
		TV []struct {
			ID int `json:"id"`
		} `json:"tv_results"`
	}
	if err := c.get(ctx, "/find/"+url.PathEscape(imdb), url.Values{"external_source": {"imdb_id"}}, &out); err != nil {
		return "", err
	}
	if kind == "tv" && len(out.TV) > 0 {
		return fmt.Sprint(out.TV[0].ID), nil
	}
	if kind == "movie" && len(out.Movie) > 0 {
		return fmt.Sprint(out.Movie[0].ID), nil
	}
	return "", nil
}

// Search finds a TMDB id by title and year (kind "movie" or "tv"). The
// first result whose year is within one of the given year wins.
func (c *Client) Search(ctx context.Context, kind, query string, year int) (string, error) {
	if strings.TrimSpace(query) == "" || year == 0 {
		return "", nil
	}
	q := url.Values{"query": {query}, "language": {"zh-CN"}, "include_adult": {"false"}}
	yearKey := "year"
	if kind == "tv" {
		yearKey = "first_air_date_year"
	}
	var out struct {
		Results []struct {
			ID       int    `json:"id"`
			Release  string `json:"release_date"`
			FirstAir string `json:"first_air_date"`
		} `json:"results"`
	}
	for _, y := range []int{year, 0} {
		if y != 0 {
			q.Set(yearKey, fmt.Sprint(y))
		} else {
			q.Del(yearKey)
		}
		if err := c.get(ctx, "/search/"+kind, q, &out); err != nil {
			return "", err
		}
		for _, r := range out.Results {
			d := r.Release
			if kind == "tv" {
				d = r.FirstAir
			}
			var ry int
			fmt.Sscan(strings.SplitN(d, "-", 2)[0], &ry)
			if ry != 0 && ry >= year-1 && ry <= year+1 {
				return fmt.Sprint(r.ID), nil
			}
		}
	}
	return "", nil
}

func (c *Client) get(ctx context.Context, p string, q url.Values, out any) error {
	q.Set("api_key", c.Key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIBase+p+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("tmdb: %w", redact(err, c.Key))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb %s: http %d", p, res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// redact keeps the API key out of logged URL errors.
func redact(err error, key string) error {
	if key == "" {
		return err
	}
	return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), key, "***"))
}

// Pick chooses the best image by language preference, then votes.
func Pick(list []Image, langs ...string) *Image {
	if len(list) == 0 {
		return nil
	}
	rank := func(l string) int {
		for i, x := range langs {
			if x == l {
				return i
			}
		}
		return len(langs)
	}
	sorted := append([]Image(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool {
		ri, rj := rank(sorted[i].Lang), rank(sorted[j].Lang)
		if ri != rj {
			return ri < rj
		}
		return sorted[i].Vote > sorted[j].Vote
	})
	return &sorted[0]
}

// URL builds an image URL at a size ("w780", "w1280", "original").
func (c *Client) URL(size, filePath string) string { return c.ImageBase + size + filePath }
