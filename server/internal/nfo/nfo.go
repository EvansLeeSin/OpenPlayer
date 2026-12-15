// Package nfo parses Kodi/Emby/Jellyfin style NFO files leniently.
//
// Real libraries contain BOMs, GBK files, trailing URL lines, CDATA,
// scraper-specific fields (MDC's <num>/<cover>, per-scene <movie> files) and
// "NFO" files that are just release-group adverts. Parse returns ErrNotNFO
// for the latter so callers can ignore them.
package nfo

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Kind is the NFO root element.
type Kind string

const (
	Movie   Kind = "movie"
	TVShow  Kind = "tvshow"
	Season  Kind = "season"
	Episode Kind = "episode"
)

// ErrNotNFO means the file is not a metadata NFO (e.g. a release advert).
var ErrNotNFO = errors.New("nfo: not a metadata file")

type Actor struct {
	Name  string
	Role  string
	Order int
	Thumb string
}

// Thumb is an image reference: an http(s) URL or a path relative to the NFO.
type Thumb struct {
	Value  string
	Aspect string // poster, landscape, banner, clearlogo, clearart, discart, fanart…
	Season *int   // tvshow.nfo season images
}

type VideoStream struct {
	Codec    string
	Width    int
	Height   int
	HDR      string
	Duration int // seconds
}

type AudioStream struct {
	Codec    string
	Channels int
	Language string
}

// Doc is one parsed root element. A multi-episode file yields several Docs.
type Doc struct {
	Kind          Kind
	Title         string
	OriginalTitle string
	SortTitle     string
	Year          int
	Premiered     string // YYYY-MM-DD when known
	Plot          string
	Outline       string
	Tagline       string
	Rating        float64
	Runtime       int // minutes
	MPAA          string
	Genres        []string
	Tags          []string
	Studios       []string
	Countries     []string
	Directors     []string
	Writers       []string
	Actors        []Actor
	Set           string
	Series        string
	UniqueIDs     map[string]string
	Thumbs        []Thumb
	Fanart        []string

	// Episode / season fields.
	SeasonNumber  *int
	EpisodeNumber *int
	EpisodeEnd    *int
	Aired         string

	Video    *VideoStream
	Audio    []AudioStream
	SubLangs []string

	// Unrecognised simple fields (maker, label, website, criticrating…).
	Extra map[string]string
}

// Parse parses all root elements of an NFO file.
func Parse(data []byte) ([]*Doc, error) {
	text, err := decodeText(data)
	if err != nil {
		return nil, err
	}
	roots, err := parseTree(text)
	if err != nil {
		return nil, err
	}
	var docs []*Doc
	for _, r := range roots {
		kind, ok := rootKind(r.name)
		if !ok {
			continue
		}
		docs = append(docs, buildDoc(kind, r))
	}
	if len(docs) == 0 {
		return nil, ErrNotNFO
	}
	return docs, nil
}

// ParseOne parses a file expected to hold one document (movie.nfo,
// tvshow.nfo, season.nfo) and returns the first root.
func ParseOne(data []byte) (*Doc, error) {
	docs, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return docs[0], nil
}

func rootKind(name string) (Kind, bool) {
	switch name {
	case "movie", "musicvideo":
		return Movie, true
	case "tvshow":
		return TVShow, true
	case "season":
		return Season, true
	case "episodedetails":
		return Episode, true
	}
	return "", false
}

var knownSimple = map[string]bool{
	"title": true, "originaltitle": true, "sorttitle": true, "year": true, "premiered": true,
	"releasedate": true, "release": true, "aired": true, "plot": true, "outline": true,
	"tagline": true, "rating": true, "ratings": true, "runtime": true, "mpaa": true,
	"genre": true, "tag": true, "studio": true, "country": true, "director": true,
	"credits": true, "writer": true, "actor": true, "set": true, "series": true,
	"uniqueid": true, "id": true, "imdbid": true, "imdb_id": true, "tmdbid": true,
	"tvdbid": true, "num": true, "thumb": true, "fanart": true, "poster": true,
	"cover": true, "season": true, "seasonnumber": true, "episode": true,
	"displayseason": true, "displayepisode": true, "fileinfo": true,
	// Bookkeeping we never need.
	"lockdata": true, "dateadded": true, "episodeguide": true, "displayorder": true,
	"userrating": true, "top250": true, "playcount": true, "lastplayed": true,
	"watched": true, "resume": true, "trailer": true, "status": true, "code": true,
	"art": true, "namedseason": true,
}

func buildDoc(kind Kind, r *node) *Doc {
	d := &Doc{Kind: kind, UniqueIDs: map[string]string{}, Extra: map[string]string{}}
	var ratingSet bool
	for _, c := range r.children {
		v := c.text()
		switch c.name {
		case "title":
			d.Title = first(d.Title, v)
		case "originaltitle":
			d.OriginalTitle = first(d.OriginalTitle, v)
		case "sorttitle":
			d.SortTitle = first(d.SortTitle, v)
		case "year":
			if d.Year == 0 {
				d.Year = atoiPrefix(v)
			}
		case "premiered", "releasedate", "release":
			if d.Premiered == "" {
				d.Premiered = normDate(v)
			}
		case "aired":
			d.Aired = first(d.Aired, normDate(v))
		case "plot":
			d.Plot = first(d.Plot, v)
		case "outline":
			d.Outline = first(d.Outline, v)
		case "tagline":
			d.Tagline = first(d.Tagline, v)
		case "rating":
			if !ratingSet {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
					d.Rating, ratingSet = f, true
				}
			}
		case "ratings":
			// Legacy <rating> (what Emby/MoviePilot write) wins when present.
			if f, ok := pickRating(c); ok && !ratingSet {
				d.Rating, ratingSet = f, true
			}
		case "runtime":
			if d.Runtime == 0 {
				d.Runtime = atoiPrefix(v)
			}
		case "mpaa":
			d.MPAA = first(d.MPAA, v)
		case "genre":
			d.Genres = appendSplit(d.Genres, v)
		case "tag":
			d.Tags = appendSplit(d.Tags, v)
		case "studio":
			d.Studios = appendUnique(d.Studios, v)
		case "country":
			d.Countries = appendUnique(d.Countries, v)
		case "director":
			d.Directors = appendUnique(d.Directors, v)
		case "credits", "writer":
			d.Writers = appendUnique(d.Writers, v)
		case "actor":
			if a := parseActor(c); a.Name != "" {
				d.Actors = append(d.Actors, a)
			}
		case "set":
			if n := c.child("name"); n != nil {
				d.Set = first(d.Set, n.text())
			} else {
				d.Set = first(d.Set, v)
			}
		case "series":
			d.Series = first(d.Series, v)
		case "uniqueid":
			typ := strings.ToLower(c.attr("type"))
			if typ == "" {
				typ = "unknown"
			}
			setID(d, typ, v, c.attr("default") == "true")
		case "imdbid", "imdb_id":
			setID(d, "imdb", v, false)
		case "tmdbid":
			setID(d, "tmdb", v, false)
		case "tvdbid":
			setID(d, "tvdb", v, false)
		case "num":
			setID(d, "num", strings.ToUpper(v), true)
		case "id":
			if strings.HasPrefix(v, "tt") {
				setID(d, "imdb", v, false)
			}
		case "thumb":
			if v != "" {
				t := Thumb{Value: v, Aspect: strings.ToLower(c.attr("aspect"))}
				if s := c.attr("season"); s != "" {
					if n, err := strconv.Atoi(s); err == nil {
						t.Season = &n
					}
				}
				d.Thumbs = append(d.Thumbs, t)
			}
		case "poster":
			if isImageRef(v) {
				d.Thumbs = append(d.Thumbs, Thumb{Value: v, Aspect: "poster"})
			}
		case "cover":
			if isImageRef(v) {
				d.Thumbs = append(d.Thumbs, Thumb{Value: v, Aspect: "cover"})
			}
		case "fanart":
			for _, t := range c.children {
				if t.name == "thumb" && t.text() != "" {
					d.Fanart = append(d.Fanart, t.text())
				}
			}
			if len(c.children) == 0 && v != "" {
				d.Fanart = append(d.Fanart, v)
			}
		case "season", "seasonnumber":
			if kind != TVShow {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 && d.SeasonNumber == nil {
					d.SeasonNumber = &n
				}
			}
		case "episode":
			if kind == Episode && d.EpisodeNumber == nil {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
					d.EpisodeNumber = &n
				}
			}
		case "fileinfo":
			parseStreams(d, c)
		default:
			if !knownSimple[c.name] && len(c.children) == 0 && v != "" {
				if _, dup := d.Extra[c.name]; !dup {
					d.Extra[c.name] = v
				}
			}
		}
	}
	if d.Year == 0 {
		if y := atoiPrefix(d.Premiered); y > 1800 {
			d.Year = y
		} else if y := atoiPrefix(d.Aired); y > 1800 {
			d.Year = y
		}
	}
	if len(d.Studios) == 0 {
		if m := d.Extra["maker"]; m != "" {
			d.Studios = []string{m}
		}
	}
	if d.Plot == "" {
		d.Plot = d.Outline
	}
	return d
}

func setID(d *Doc, typ, v string, override bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	if _, ok := d.UniqueIDs[typ]; ok && !override {
		return
	}
	d.UniqueIDs[typ] = v
}

func pickRating(c *node) (float64, bool) {
	var best *node
	for _, r := range c.children {
		if r.name != "rating" {
			continue
		}
		if best == nil || r.attr("default") == "true" {
			best = r
		}
	}
	if best == nil {
		return 0, false
	}
	vn := best.child("value")
	if vn == nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(vn.text()), 64)
	if err != nil || f <= 0 {
		return 0, false
	}
	if mx, err := strconv.ParseFloat(best.attr("max"), 64); err == nil && mx > 0 && mx != 10 {
		f = f * 10 / mx
	}
	return f, true
}

func parseActor(c *node) Actor {
	a := Actor{}
	for _, x := range c.children {
		switch x.name {
		case "name":
			a.Name = x.text()
		case "role":
			a.Role = x.text()
		case "order":
			a.Order = atoiPrefix(x.text())
		case "thumb":
			a.Thumb = x.text()
		}
	}
	return a
}

func parseStreams(d *Doc, fileinfo *node) {
	sd := fileinfo.child("streamdetails")
	if sd == nil {
		return
	}
	for _, s := range sd.children {
		switch s.name {
		case "video":
			if d.Video != nil {
				continue
			}
			v := &VideoStream{}
			for _, x := range s.children {
				switch x.name {
				case "codec":
					v.Codec = strings.ToLower(x.text())
				case "width":
					v.Width = atoiPrefix(x.text())
				case "height":
					v.Height = atoiPrefix(x.text())
				case "hdrtype":
					v.HDR = strings.ToLower(x.text())
				case "durationinseconds":
					v.Duration = atoiPrefix(x.text())
				case "duration":
					if v.Duration == 0 {
						v.Duration = atoiPrefix(x.text()) * 60
					}
				}
			}
			d.Video = v
		case "audio":
			a := AudioStream{}
			for _, x := range s.children {
				switch x.name {
				case "codec":
					a.Codec = strings.ToLower(x.text())
				case "channels":
					a.Channels = atoiPrefix(x.text())
				case "language":
					a.Language = x.text()
				}
			}
			d.Audio = append(d.Audio, a)
		case "subtitle":
			if l := s.child("language"); l != nil && l.text() != "" {
				d.SubLangs = append(d.SubLangs, l.text())
			}
		}
	}
}

func isImageRef(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
		return true
	}
	// Relative file next to the NFO (not a scraper's internal API path).
	if strings.HasPrefix(v, "/") {
		return false
	}
	l := strings.ToLower(v)
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
		if strings.HasSuffix(l, ext) {
			return true
		}
	}
	return false
}

// IsRemote reports whether an image reference is an http(s) URL.
func IsRemote(ref string) bool {
	return strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://")
}

func first(cur, v string) string {
	if cur != "" {
		return cur
	}
	return v
}

func appendUnique(list []string, v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// appendSplit handles "Drama / Comedy" style combined genre values.
func appendSplit(list []string, v string) []string {
	for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == '|' }) {
		list = appendUnique(list, part)
	}
	return list
}

func atoiPrefix(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

func normDate(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 10 && v[4] == '-' && v[7] == '-' {
		return v[:10]
	}
	if len(v) == 4 && atoiPrefix(v) > 1800 {
		return v
	}
	return v
}

// decodeText turns raw bytes into UTF-8 text without BOM.
func decodeText(b []byte) (string, error) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b = b[3:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		s, err := decodeUTF16(b)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrNotNFO, err)
		}
		return s, nil
	}
	if !utf8Valid(b) {
		s, err := decodeGB18030(b)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrNotNFO, err)
		}
		return s, nil
	}
	return string(b), nil
}
