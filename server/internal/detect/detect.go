package detect

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/nfo"
)

// NFOLoader returns the bytes of an NFO file by path.
type NFOLoader func(ctx context.Context, path string) ([]byte, error)

// ArtRef is one artwork candidate. Candidates per role are best-first.
type ArtRef struct {
	Ref    string `json:"ref"` // OpenList path, or URL when Remote
	Remote bool   `json:"remote,omitempty"`
	Crop   string `json:"crop,omitempty"` // "right": portrait poster from a landscape cover
}

type Subtitle struct {
	Path   string `json:"path"`
	Lang   string `json:"lang,omitempty"`
	Label  string `json:"label"`
	Format string `json:"format"`
	Forced bool   `json:"forced,omitempty"`
}

type Part struct {
	Path      string     `json:"path"`
	Size      int64      `json:"size"`
	Modified  time.Time  `json:"modified"`
	Subtitles []Subtitle `json:"subtitles,omitempty"`
}

type Version struct {
	Label string `json:"label,omitempty"`
	Parts []Part `json:"parts"`
}

type Episode struct {
	Key        string    `json:"key"`
	Season     int       `json:"season"`
	Episode    int       `json:"episode"`
	EpisodeEnd int       `json:"episodeEnd,omitempty"`
	Title      string    `json:"title"`
	NFO        *nfo.Doc  `json:"-"`
	NFOPath    string    `json:"nfoPath,omitempty"`
	Versions   []Version `json:"versions"`
	Thumb      []ArtRef  `json:"thumb,omitempty"`
}

type Season struct {
	Number   int        `json:"number"`
	Title    string     `json:"title,omitempty"`
	Plot     string     `json:"-"`
	Poster   []ArtRef   `json:"poster,omitempty"`
	Episodes []*Episode `json:"episodes"`
}

type Collection struct {
	Kind   string   `json:"kind"` // pack | set | series
	Name   string   `json:"name"`
	Dir    string   `json:"dir,omitempty"`
	Poster []ArtRef `json:"poster,omitempty"`
}

const (
	KindMovie  = "movie"
	KindTVShow = "tvshow"

	OriginNFO      = "nfo"
	OriginFilename = "filename"
)

type Item struct {
	Kind        string              `json:"kind"`
	Key         string              `json:"key"`
	Dir         string              `json:"dir"`
	Title       string              `json:"title"`
	Year        int                 `json:"year,omitempty"`
	Code        string              `json:"code,omitempty"`
	MetaOrigin  string              `json:"metaOrigin"`
	NFO         *nfo.Doc            `json:"-"`
	NFOPath     string              `json:"nfoPath,omitempty"`
	Parsed      naming.Parsed       `json:"-"`
	Versions    []Version           `json:"versions,omitempty"`
	Seasons     []*Season           `json:"seasons,omitempty"`
	Art         map[string][]ArtRef `json:"art,omitempty"`
	Extrafanart []ArtRef            `json:"extrafanart,omitempty"`
	Collection  *Collection         `json:"collection,omitempty"`
	Unplayable  bool                `json:"unplayable,omitempty"`
}

type Report struct {
	Items       []*Item  `json:"items"`
	Merged      []string `json:"merged,omitempty"` // keys folded into another item or dropped as junk
	SkippedDirs []string `json:"skippedDirs,omitempty"`
	JunkNFO     []string `json:"junkNfo,omitempty"`
	Errors      []string `json:"errors,omitempty"`
}

type detector struct {
	ctx  context.Context
	load NFOLoader
	root string
	rep  *Report
}

// Detect recognises every item under root.
func Detect(ctx context.Context, root *Dir, load NFOLoader) *Report {
	d := &detector{ctx: ctx, load: load, root: root.Path, rep: &Report{}}
	d.dir(root)
	d.rep.Items, d.rep.Merged = MergeByCode(d.rep.Items)
	return d.rep
}

func (dt *detector) dir(d *Dir) {
	if dt.ctx.Err() != nil {
		return
	}
	if d.Err != "" {
		dt.rep.Errors = append(dt.rep.Errors, d.Path+": "+d.Err)
	}
	for _, f := range d.Files {
		if naming.IgnoreMarker(f.Name) {
			dt.rep.SkippedDirs = append(dt.rep.SkippedDirs, d.Path)
			return
		}
	}
	if _, ok := d.file("tvshow.nfo"); ok {
		dt.show(d)
		return
	}
	hasTitle := dt.movies(d)
	for _, s := range d.Dirs {
		if naming.SkipDir(s.Name) || (hasTitle && naming.ExtrasDir(s.Name)) {
			if !isSupportDir(s.Name) {
				dt.rep.SkippedDirs = append(dt.rep.SkippedDirs, s.Path)
			}
			continue
		}
		dt.dir(s)
	}
}

// Support folders are consumed by their parent item, not reported as skipped.
func isSupportDir(name string) bool {
	switch strings.ToLower(name) {
	case "extrafanart", "extrathumbs", ".actors", "subs", "subtitles", "字幕", "metadata":
		return true
	}
	return false
}

// loadNFO returns parsed docs, or nil when missing/junk.
func (dt *detector) loadNFO(p string) []*nfo.Doc {
	b, err := dt.load(dt.ctx, p)
	if err != nil {
		dt.rep.Errors = append(dt.rep.Errors, p+": "+err.Error())
		return nil
	}
	docs, err := nfo.Parse(b)
	if err != nil {
		if errors.Is(err, nfo.ErrNotNFO) {
			dt.rep.JunkNFO = append(dt.rep.JunkNFO, p)
		} else {
			dt.rep.Errors = append(dt.rep.Errors, p+": "+err.Error())
		}
		return nil
	}
	return docs
}

// A video this much smaller than the biggest one in its folder (and small
// in absolute terms) is a sample, trailer or advertisement next to the
// real file, not a title of its own.
const (
	companionRatio = 20
	companionMax   = 200 << 20
)

// IsCompanion reports whether a video of size sits next to a much bigger one.
func IsCompanion(size, biggest int64) bool {
	return size > 0 && size < companionMax && size*companionRatio < biggest
}

func videoFiles(d *Dir) (main []naming.File, sizes map[string]int64) {
	sizes = map[string]int64{}
	var biggest int64
	for _, f := range d.Files {
		if naming.IsVideo(f.Name) && f.Size > biggest {
			biggest = f.Size
		}
	}
	for _, f := range d.Files {
		if naming.IsVideo(f.Name) && !naming.IsExtraVideo(f.Name) && !IsCompanion(f.Size, biggest) {
			main = append(main, naming.File{Name: f.Name, Size: f.Size})
			sizes[f.Name] = f.Size
		}
	}
	return main, sizes
}

func fileNames(d *Dir) []string {
	out := make([]string, len(d.Files))
	for i, f := range d.Files {
		out[i] = f.Name
	}
	return out
}

func (dt *detector) versions(d *Dir, g naming.Group, names []string) []Version {
	var out []Version
	for _, v := range g.Versions {
		ver := Version{Label: v.Label}
		for _, p := range v.Parts {
			part := Part{Path: d.join(p.File.Name), Size: p.File.Size}
			if f, ok := d.file(p.File.Name); ok {
				part.Modified = f.Modified
			}
			for _, s := range naming.MatchSubtitles(p.File.Name, names) {
				part.Subtitles = append(part.Subtitles, Subtitle{
					Path: d.join(s.Name), Lang: s.Lang, Label: s.Label, Format: s.Format, Forced: s.Forced,
				})
			}
			ver.Parts = append(ver.Parts, part)
		}
		out = append(out, ver)
	}
	return out
}

// movies reports whether the directory holds at least one title.
func (dt *detector) movies(d *Dir) bool {
	videos, _ := videoFiles(d)
	if len(videos) == 0 {
		return false
	}
	groups := naming.GroupVideos(videos)
	names := fileNames(d)
	single := len(groups) == 1

	// Lower-case base/stem → group index, for per-file artwork ownership.
	owner := map[string]int{}
	var bases []string
	for i, g := range groups {
		for _, f := range g.Files() {
			b := strings.ToLower(naming.Base(f.Name))
			owner[b] = i
			bases = append(bases, b)
		}
		s := strings.ToLower(g.Stem)
		if _, ok := owner[s]; !ok {
			owner[s] = i
			bases = append(bases, s)
		}
	}
	perGroup := make([][]naming.ImageRef, len(groups))
	var dirWide []naming.ImageRef
	for _, n := range names {
		ref, ok := naming.ClassifyImage(n, bases)
		if !ok {
			continue
		}
		if ref.Owner == "" {
			dirWide = append(dirWide, ref)
		} else if i, ok := owner[ref.Owner]; ok {
			perGroup[i] = append(perGroup[i], ref)
		}
	}

	items := make([]*Item, 0, len(groups))
	for i, g := range groups {
		it := &Item{Kind: KindMovie, Dir: d.Path, Art: map[string][]ArtRef{}}
		if single {
			it.Key = d.Path
		} else {
			it.Key = d.Path + "/" + g.Stem
		}
		it.Versions = dt.versions(d, g, names)
		it.Unplayable = allDiscImages(g)

		// NFO: <file>.nfo for any file, <stem>.nfo, then movie.nfo.
		var cands []string
		for _, f := range g.Files() {
			cands = append(cands, naming.Base(f.Name)+".nfo")
		}
		cands = append(cands, g.Stem+".nfo")
		if single {
			cands = append(cands, "movie.nfo")
		}
		seen := map[string]bool{}
		for _, c := range cands {
			f, ok := d.file(c)
			if !ok || seen[strings.ToLower(f.Name)] {
				continue
			}
			seen[strings.ToLower(f.Name)] = true
			p := d.join(f.Name)
			if docs := dt.loadNFO(p); docs != nil {
				it.NFO, it.NFOPath = docs[0], p
				break
			}
		}

		it.Parsed = naming.ParseName(g.Stem)
		if it.NFO != nil {
			it.MetaOrigin = OriginNFO
			it.Title = it.NFO.Title
			it.Year = it.NFO.Year
			it.Code = it.NFO.UniqueIDs["num"]
		} else {
			it.MetaOrigin = OriginFilename
		}
		if it.Code == "" {
			it.Code = it.Parsed.Code
		}
		if it.Title == "" {
			it.Title = it.Parsed.Title
		}
		if single && d.Path != dt.root {
			folder := naming.ParseName(d.Name)
			if it.Title == "" {
				it.Title = folder.Title
			}
			if it.Year == 0 {
				it.Year = folder.Year
			}
			if it.Code == "" {
				it.Code = folder.Code
			}
		}
		it.Title = naming.StripCode(it.Title, it.Code)
		if it.Title == "" {
			it.Title = it.Code
		}
		if it.Title == "" {
			it.Title = g.Stem
		}
		if it.Year == 0 {
			it.Year = it.Parsed.Year
		}

		// Artwork: per-file images, directory images (single item only),
		// NFO references, then remote URLs.
		addImages(it.Art, d, perGroup[i])
		if single {
			addImages(it.Art, d, dirWide)
			if ef := d.sub("extrafanart"); ef != nil {
				for _, f := range ef.Files {
					if naming.IsImage(f.Name) {
						it.Extrafanart = append(it.Extrafanart, ArtRef{Ref: ef.join(f.Name)})
					}
				}
			}
		}
		if it.NFO != nil {
			addNFOArt(it.Art, d, it.NFO)
		}
		if len(it.Art[naming.RolePoster]) == 0 {
			for _, c := range it.Art[naming.RoleCover] {
				it.Art[naming.RolePoster] = append(it.Art[naming.RolePoster], ArtRef{Ref: c.Ref, Remote: c.Remote, Crop: "right"})
			}
		}
		if len(it.Art) == 0 {
			it.Art = nil
		}
		items = append(items, it)
	}

	// Collections.
	if len(items) >= 2 {
		c := &Collection{Kind: "pack", Dir: d.Path, Name: commonSet(items)}
		if c.Name == "" {
			c.Name = naming.CleanFolderTitle(d.Name)
		}
		art := map[string][]ArtRef{}
		addImages(art, d, dirWide)
		c.Poster = art[naming.RolePoster]
		for _, it := range items {
			it.Collection = c
		}
	} else if it := items[0]; it.NFO != nil {
		if it.NFO.Set != "" {
			it.Collection = &Collection{Kind: "set", Name: it.NFO.Set}
		} else if it.NFO.Series != "" {
			it.Collection = &Collection{Kind: "series", Name: it.NFO.Series}
		}
	}
	dt.rep.Items = append(dt.rep.Items, items...)
	return true
}

func commonSet(items []*Item) string {
	name := ""
	for _, it := range items {
		if it.NFO == nil || it.NFO.Set == "" {
			return ""
		}
		if name == "" {
			name = it.NFO.Set
		} else if name != it.NFO.Set {
			return ""
		}
	}
	return name
}

func allDiscImages(g naming.Group) bool {
	for _, f := range g.Files() {
		if !naming.IsDiscImage(f.Name) {
			return false
		}
	}
	return true
}

func addImages(art map[string][]ArtRef, d *Dir, refs []naming.ImageRef) {
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].Priority < refs[j].Priority })
	for _, r := range refs {
		if r.Role == naming.RoleSeason {
			continue
		}
		art[r.Role] = appendArt(art[r.Role], ArtRef{Ref: d.join(r.Name)})
	}
}

func appendArt(list []ArtRef, a ArtRef) []ArtRef {
	for _, x := range list {
		if x.Ref == a.Ref {
			return list
		}
	}
	return append(list, a)
}

var aspectRole = map[string]string{
	"": naming.RolePoster, "poster": naming.RolePoster, "landscape": naming.RoleThumb, "thumb": naming.RoleThumb,
	"banner": naming.RoleBanner, "clearlogo": naming.RoleLogo, "logo": naming.RoleLogo,
	"clearart": naming.RoleClearArt, "discart": naming.RoleDisc, "fanart": naming.RoleFanart,
	"cover": naming.RoleCover, "keyart": naming.RolePoster,
}

// addNFOArt appends NFO image references: relative files first (they exist
// on disk), remote URLs last.
func addNFOArt(art map[string][]ArtRef, d *Dir, doc *nfo.Doc) {
	type cand struct {
		role string
		ref  ArtRef
	}
	var local, remote []cand
	resolve := func(role, v string) {
		if role == "" {
			return
		}
		if nfo.IsRemote(v) {
			remote = append(remote, cand{role, ArtRef{Ref: v, Remote: true}})
			return
		}
		rel := path.Clean(strings.ReplaceAll(v, "\\", "/"))
		if strings.HasPrefix(rel, "../") || strings.Contains(rel, "/") {
			return
		}
		if f, ok := d.file(rel); ok {
			local = append(local, cand{role, ArtRef{Ref: d.join(f.Name)}})
		}
	}
	for _, t := range doc.Thumbs {
		if t.Season != nil {
			continue
		}
		resolve(aspectRole[t.Aspect], t.Value)
	}
	for _, v := range doc.Fanart {
		resolve(naming.RoleFanart, v)
	}
	for _, c := range append(local, remote...) {
		art[c.role] = appendArt(art[c.role], c.ref)
	}
}
