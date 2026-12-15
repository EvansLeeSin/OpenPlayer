package detect

import (
	"sort"
	"strings"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/nfo"
)

// show builds a TV show from a directory containing tvshow.nfo.
func (dt *detector) show(d *Dir) {
	it := &Item{Kind: KindTVShow, Key: d.Path, Dir: d.Path, Art: map[string][]ArtRef{}, MetaOrigin: OriginFilename}
	p := d.join("tvshow.nfo")
	if f, ok := d.file("tvshow.nfo"); ok {
		p = d.join(f.Name)
	}
	if docs := dt.loadNFO(p); docs != nil {
		it.NFO, it.NFOPath, it.MetaOrigin = docs[0], p, OriginNFO
		it.Title, it.Year = it.NFO.Title, it.NFO.Year
	}
	folder := naming.ParseName(d.Name)
	if it.Title == "" {
		it.Title = folder.Title
	}
	if it.Year == 0 {
		it.Year = folder.Year
	}

	seasons := map[int]*Season{}
	getSeason := func(n int) *Season {
		s, ok := seasons[n]
		if !ok {
			s = &Season{Number: n}
			seasons[n] = s
		}
		return s
	}

	// Show-level images, including "seasonNN-poster.jpg".
	var showImgs []naming.ImageRef
	for _, f := range d.Files {
		if ref, ok := naming.ClassifyImage(f.Name, nil); ok {
			if ref.Role == naming.RoleSeason {
				s := getSeason(ref.Season)
				s.Poster = appendArt(s.Poster, ArtRef{Ref: d.join(f.Name)})
				continue
			}
			showImgs = append(showImgs, ref)
		}
	}
	addImages(it.Art, d, showImgs)
	if it.NFO != nil {
		addNFOArt(it.Art, d, it.NFO)
		for _, t := range it.NFO.Thumbs {
			if t.Season != nil && nfo.IsRemote(t.Value) && (t.Aspect == "" || t.Aspect == "poster") {
				s := getSeason(*t.Season)
				s.Poster = appendArt(s.Poster, ArtRef{Ref: t.Value, Remote: true})
			}
		}
	}

	// Episodes in the show root, season folders and other non-skipped folders.
	dt.episodes(d, -1, getSeason)
	for _, sd := range d.Dirs {
		if n, ok := naming.ParseSeasonDir(sd.Name); ok {
			s := getSeason(n)
			if f, ok := sd.file("season.nfo"); ok {
				if docs := dt.loadNFO(sd.join(f.Name)); docs != nil {
					s.Title, s.Plot = docs[0].Title, docs[0].Plot
				}
			}
			for _, f := range sd.Files {
				if ref, ok := naming.ClassifyImage(f.Name, nil); ok && ref.Role == naming.RolePoster {
					s.Poster = appendArt(s.Poster, ArtRef{Ref: sd.join(f.Name)})
				}
			}
			dt.walkEpisodes(sd, n, getSeason)
			continue
		}
		if naming.SkipDir(sd.Name) || naming.ExtrasDir(sd.Name) {
			continue
		}
		dt.walkEpisodes(sd, -1, getSeason)
	}

	for _, s := range seasons {
		if len(s.Episodes) == 0 && s.Number != 0 && len(s.Poster) == 0 {
			continue
		}
		sort.SliceStable(s.Episodes, func(i, j int) bool {
			a, b := s.Episodes[i], s.Episodes[j]
			if (a.Episode == 0) != (b.Episode == 0) {
				return b.Episode == 0
			}
			if a.Episode != b.Episode {
				return a.Episode < b.Episode
			}
			return naming.NaturalLess(a.Key, b.Key)
		})
		it.Seasons = append(it.Seasons, s)
	}
	sort.Slice(it.Seasons, func(i, j int) bool {
		// Specials (0) last.
		a, b := it.Seasons[i].Number, it.Seasons[j].Number
		if (a == 0) != (b == 0) {
			return b == 0
		}
		return a < b
	})
	// Drop empty seasons that only had posters.
	kept := it.Seasons[:0]
	for _, s := range it.Seasons {
		if len(s.Episodes) > 0 {
			kept = append(kept, s)
		}
	}
	it.Seasons = kept
	if len(it.Art) == 0 {
		it.Art = nil
	}
	dt.rep.Items = append(dt.rep.Items, it)
}

func (dt *detector) walkEpisodes(d *Dir, season int, getSeason func(int) *Season) {
	dt.episodes(d, season, getSeason)
	for _, sd := range d.Dirs {
		if naming.SkipDir(sd.Name) || naming.ExtrasDir(sd.Name) {
			continue
		}
		dt.walkEpisodes(sd, season, getSeason)
	}
}

// episodes adds the videos of one directory. season = -1 means "unknown":
// take it from the NFO or file name, else 1.
func (dt *detector) episodes(d *Dir, season int, getSeason func(int) *Season) {
	videos, _ := videoFiles(d)
	if len(videos) == 0 {
		return
	}
	names := fileNames(d)
	var bases []string
	for _, v := range videos {
		bases = append(bases, strings.ToLower(naming.Base(v.Name)))
	}

	type epFiles struct {
		key   string
		files []naming.File
		docs  []*nfo.Doc
		nfo   string
		ref   naming.EpisodeRef
		hasNo bool
	}
	byKey := map[string]*epFiles{}
	var order []string
	for _, v := range videos {
		base := naming.Base(v.Name)
		stem, _ := naming.SplitVersion(base)
		e := &epFiles{}
		if f, ok := d.file(base + ".nfo"); ok {
			e.nfo = d.join(f.Name)
			e.docs = dt.loadNFO(e.nfo)
		}
		ref, ok := naming.ParseEpisode(stem)
		if len(e.docs) > 0 && e.docs[0].EpisodeNumber != nil {
			ref.Episode = *e.docs[0].EpisodeNumber
			ref.EpisodeEnd = ref.Episode
			if e.docs[0].SeasonNumber != nil {
				ref.Season = *e.docs[0].SeasonNumber
			} else if !ok {
				ref.Season = -1
			}
			ok = true
		}
		if ref.Season < 0 || !ok {
			if season >= 0 {
				ref.Season = season
			} else {
				ref.Season = 1
			}
		}
		e.ref, e.hasNo = ref, ok
		if ok {
			e.key = itoa(ref.Season) + "x" + itoa(ref.Episode)
		} else {
			e.key = "file:" + strings.ToLower(stem)
		}
		if prev, dup := byKey[e.key]; dup {
			prev.files = append(prev.files, naming.File{Name: v.Name, Size: v.Size})
			if prev.docs == nil {
				prev.docs, prev.nfo = e.docs, e.nfo
			}
			continue
		}
		e.files = []naming.File{{Name: v.Name, Size: v.Size}}
		byKey[e.key] = e
		order = append(order, e.key)
	}

	for _, k := range order {
		e := byKey[k]
		groups := naming.GroupVideos(e.files)
		var vers []Version
		for _, g := range groups {
			vers = append(vers, dt.versions(d, g, names)...)
		}
		first := e.files[0].Name
		var thumbs []ArtRef
		for _, n := range names {
			if ref, ok := naming.ClassifyImage(n, bases); ok && ref.Role == naming.RoleThumb && ref.Owner == strings.ToLower(naming.Base(first)) {
				thumbs = appendArt(thumbs, ArtRef{Ref: d.join(n)})
			}
		}
		docs := e.docs
		if len(docs) == 0 {
			docs = []*nfo.Doc{nil}
		}
		for i, doc := range docs {
			ep := &Episode{Key: d.join(first), Season: e.ref.Season, Episode: e.ref.Episode, Versions: vers, Thumb: thumbs, NFOPath: e.nfo}
			if e.ref.EpisodeEnd > e.ref.Episode {
				ep.EpisodeEnd = e.ref.EpisodeEnd
			}
			if !e.hasNo {
				ep.Episode = 0
			}
			if doc != nil {
				ep.NFO = doc
				ep.Title = doc.Title
				if doc.EpisodeNumber != nil {
					ep.Episode = *doc.EpisodeNumber
				}
				if doc.SeasonNumber != nil {
					ep.Season = *doc.SeasonNumber
				}
				for _, t := range doc.Thumbs {
					if nfo.IsRemote(t.Value) {
						ep.Thumb = appendArt(ep.Thumb, ArtRef{Ref: t.Value, Remote: true})
					}
				}
				if i > 0 {
					ep.Key = d.join(first) + "#" + itoa(i)
				}
			}
			if ep.Title == "" {
				ep.Title = episodeTitle(naming.Base(first))
			}
			s := getSeason(ep.Season)
			s.Episodes = append(s.Episodes, ep)
		}
	}
}

// episodeTitle: the part after "SxxEyy - " in "Show - S01E01 - Title".
func episodeTitle(base string) string {
	stem, _ := naming.SplitVersion(base)
	if i := strings.LastIndex(stem, " - "); i > 0 {
		if _, ok := naming.ParseEpisode(stem[:i]); ok {
			return strings.TrimSpace(stem[i+3:])
		}
	}
	// "Show - S01E02" has no episode title of its own.
	t := naming.ParseName(stem).Title
	if _, ok := naming.ParseEpisode(t); ok {
		return ""
	}
	return t
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
