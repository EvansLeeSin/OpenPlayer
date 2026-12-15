package detect

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Synthetic library modelled on real layouts (no real library content).
var libraryPaths = []string{
	// Emby-style movie folder: versions-free single file, external subs, art.
	"电影/动画/示例电影 (2009)/示例电影 (2009) - 1080p.mp4",
	"电影/动画/示例电影 (2009)/示例电影 (2009) - 1080p.nfo",
	"电影/动画/示例电影 (2009)/示例电影 (2009) - 1080p.chi.zh-cn.ass",
	"电影/动画/示例电影 (2009)/movie.nfo",
	"电影/动画/示例电影 (2009)/poster.jpg",
	"电影/动画/示例电影 (2009)/fanart.jpg",
	"电影/动画/示例电影 (2009)/clearlogo.png",
	// Two versions + release leftovers that must be skipped.
	"电影/外语/Movie Two (2016)/Movie Two (2016) - 2160p.mkv",
	"电影/外语/Movie Two (2016)/Movie Two (2016) - 1080p.mkv",
	"电影/外语/Movie Two (2016)/Movie Two (2016) - 2160p.nfo",
	"电影/外语/Movie Two (2016)/poster.jpg",
	"电影/外语/Movie Two (2016)/原种附件/abc/Movie.Two.2016.2160p/movie.nfo",
	"电影/外语/Movie Two (2016)/原种附件/abc/Movie.Two.2016.2160p/Movie.Two.2016.2160p.mkv",
	// TV show.
	"电视/示例剧集 (2022)/tvshow.nfo",
	"电视/示例剧集 (2022)/poster.jpg",
	"电视/示例剧集 (2022)/season01-poster.jpg",
	"电视/示例剧集 (2022)/Season 1/season.nfo",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E01 - 第1集.mkv",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E01 - 第1集.nfo",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E01 - 第1集-thumb.jpg",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E02 - 第2集.mkv",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E03 - 第3集.mkv",
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E03 - 第3集.nfo",
	// Code-style release with multi-part files and extrafanart.
	"编号/MakerX/ABC-125/ABC-125.wmv",
	"编号/MakerX/ABC-125/ABC-125-CD2.wmv",
	"编号/MakerX/ABC-125/ABC-125.nfo",
	"编号/MakerX/ABC-125/ABC-125-CD2.nfo",
	"编号/MakerX/ABC-125/extrafanart/extrafanart-1.jpg",
	"编号/MakerX/ABC-281/abc00281.mp4",
	"编号/MakerX/ABC-281/abc00281_2.mp4",
	"编号/MakerX/ABC-281/abc00281pl.jpg",
	// Scene-style film: one folder, several NFO'd scenes, junk NFO.
	"场景/Feature.[STUDIO.2023]/feature_sc1_2160p.mp4",
	"场景/Feature.[STUDIO.2023]/feature_sc1_2160p.nfo",
	"场景/Feature.[STUDIO.2023]/feature_sc1_2160p-poster.jpg",
	"场景/Feature.[STUDIO.2023]/feature_sc2_2160p.mp4",
	"场景/Feature.[STUDIO.2023]/feature_sc2_2160p.nfo",
	"场景/Feature.[STUDIO.2023]/00 -Advert- 00.nfo",
	"场景/Feature.[STUDIO.2023]/poster.jpg",
	// Unscraped release pack.
	"其他/2024-03-22 - Alice Minipack (1080p)/Studio.23.04.20.Alice.One.XXX.1080p.mp4",
	"其他/2024-03-22 - Alice Minipack (1080p)/Studio.23.05.18.Alice.Two.XXX.1080p.mp4",
	"其他/2024-03-22 - Alice Minipack (1080p)/Studio.23.04.20.Alice.One.XXX.1080p.mp4.jpg",
	// Unscraped single files in a shared folder, plus a disc image and a sample.
	"Movie/Fear.and.Loathing.in.Las.Vegas.1998.BluRay.1080p.x264-GRP.mkv",
	"Movie/Fear.and.Loathing.in.Las.Vegas.1998.BluRay.1080p.x264-GRP-sample.mkv",
	"Movie/Disc Movie (2001).iso",
	"Movie/Disc Movie (2001).nfo",
	// "Other" as a category is scanned; extras inside a title folder are not.
	"Other/Clip One (2020)/Clip One (2020).mp4",
	"Other/Clip One (2020)/Featurettes/Making of.mp4",
	// Ignored folder.
	"隐藏/.ignore",
	"隐藏/Secret.mkv",
}

var nfoFiles = map[string]string{
	"电影/动画/示例电影 (2009)/示例电影 (2009) - 1080p.nfo":           `<movie><title>示例电影</title><year>2009</year><set><name>示例合集</name></set><thumb aspect="poster">https://img.example.com/p.jpg</thumb></movie>`,
	"电影/动画/示例电影 (2009)/movie.nfo":                         `<movie><title>旧数据</title></movie>`,
	"电影/外语/Movie Two (2016)/Movie Two (2016) - 2160p.nfo": `<movie><title>第二部电影</title><year>2016</year></movie>`,
	"电视/示例剧集 (2022)/tvshow.nfo":                           `<tvshow><title>示例剧集</title><year>2022</year></tvshow>`,
	"电视/示例剧集 (2022)/Season 1/season.nfo":                  `<season><title>季 1</title><seasonnumber>1</seasonnumber></season>`,
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E01 - 第1集.nfo":     `<episodedetails><title>霸凌</title><season>1</season><episode>1</episode></episodedetails>`,
	"电视/示例剧集 (2022)/Season 1/示例剧集 - S01E03 - 第3集.nfo":     `<episodedetails><title>三</title><season>1</season><episode>3</episode></episodedetails><episodedetails><title>四</title><season>1</season><episode>4</episode></episodedetails>`,
	"编号/MakerX/ABC-125/ABC-125.nfo":                       `<movie><title>ABC-125 示例</title><num>ABC-125</num><cover>https://img.example.com/c/abc125.jpg</cover><series>系列甲</series></movie>`,
	"编号/MakerX/ABC-125/ABC-125-CD2.nfo":                   `<movie><title>ABC-125 示例</title><num>ABC-125</num></movie>`,
	"场景/Feature.[STUDIO.2023]/feature_sc1_2160p.nfo":      `<movie><title>Scene One</title><set><name>Feature</name></set><thumb aspect="poster">feature_sc1_2160p-poster.jpg</thumb></movie>`,
	"场景/Feature.[STUDIO.2023]/feature_sc2_2160p.nfo":      `<movie><title>Scene Two</title><set><name>Feature</name></set></movie>`,
	"场景/Feature.[STUDIO.2023]/00 -Advert- 00.nfo":         "Downloaded from example site",
	"Movie/Disc Movie (2001).nfo":                         "Torrent downloaded from example.site",
}

func detectLibrary(t *testing.T) *Report {
	t.Helper()
	root := TreeFromPaths("/lib", libraryPaths)
	load := func(_ context.Context, p string) ([]byte, error) {
		rel := strings.TrimPrefix(p, "/lib/")
		if s, ok := nfoFiles[rel]; ok {
			return []byte(s), nil
		}
		return nil, fmt.Errorf("no such nfo %s", p)
	}
	return Detect(context.Background(), root, load)
}

func byKey(r *Report) map[string]*Item {
	m := map[string]*Item{}
	for _, it := range r.Items {
		m[strings.TrimPrefix(it.Key, "/lib/")] = it
	}
	return m
}

func TestDetectLibrary(t *testing.T) {
	r := detectLibrary(t)
	items := byKey(r)
	var keys []string
	for k := range items {
		keys = append(keys, k)
	}
	if len(r.Items) != 12 {
		t.Fatalf("got %d items: %v", len(r.Items), keys)
	}
	if len(r.Errors) != 0 {
		t.Errorf("errors: %v", r.Errors)
	}

	m := items["电影/动画/示例电影 (2009)"]
	if m == nil || m.Title != "示例电影" || m.Year != 2009 || m.MetaOrigin != OriginNFO || !strings.HasSuffix(m.NFOPath, "- 1080p.nfo") {
		t.Fatalf("movie: %+v", m)
	}
	if len(m.Versions) != 1 || len(m.Versions[0].Parts[0].Subtitles) != 1 || m.Versions[0].Parts[0].Subtitles[0].Label != "简中" {
		t.Errorf("movie subtitles: %+v", m.Versions)
	}
	if p := m.Art["poster"]; len(p) != 2 || p[0].Remote || !p[1].Remote {
		t.Errorf("poster candidates (local first, then NFO URL): %+v", p)
	}
	if len(m.Art["fanart"]) != 1 || len(m.Art["logo"]) != 1 {
		t.Errorf("art: %+v", m.Art)
	}
	if m.Collection == nil || m.Collection.Kind != "set" || m.Collection.Name != "示例合集" {
		t.Errorf("collection: %+v", m.Collection)
	}

	two := items["电影/外语/Movie Two (2016)"]
	if two == nil || two.Title != "第二部电影" || len(two.Versions) != 2 || two.Versions[0].Label != "2160p" {
		t.Errorf("versions: %+v", two)
	}

	show := items["电视/示例剧集 (2022)"]
	if show == nil || show.Kind != KindTVShow || show.Title != "示例剧集" || len(show.Seasons) != 1 {
		t.Fatalf("show: %+v", show)
	}
	s1 := show.Seasons[0]
	if s1.Number != 1 || s1.Title != "季 1" || len(s1.Poster) != 1 || len(s1.Episodes) != 4 {
		t.Fatalf("season: %+v", s1)
	}
	var eps []string
	for _, e := range s1.Episodes {
		eps = append(eps, fmt.Sprintf("%d:%s", e.Episode, e.Title))
	}
	if strings.Join(eps, ",") != "1:霸凌,2:第2集,3:三,4:四" {
		t.Errorf("episodes = %v", eps)
	}
	if len(s1.Episodes[0].Thumb) != 1 {
		t.Errorf("episode thumb: %+v", s1.Episodes[0].Thumb)
	}

	code := items["编号/MakerX/ABC-125"]
	if code == nil || code.Code != "ABC-125" || len(code.Versions) != 1 || len(code.Versions[0].Parts) != 2 || len(code.Extrafanart) != 1 {
		t.Fatalf("multi-part: %+v", code)
	}
	if p := code.Art["poster"]; len(p) != 1 || p[0].Crop != "right" || !p[0].Remote {
		t.Errorf("poster from cover: %+v", code.Art)
	}
	if code.Collection == nil || code.Collection.Kind != "series" {
		t.Errorf("series: %+v", code.Collection)
	}
	dmm := items["编号/MakerX/ABC-281"]
	if dmm == nil || dmm.MetaOrigin != OriginFilename || dmm.Code != "ABC-281" || dmm.Title != "ABC-281" || len(dmm.Versions[0].Parts) != 2 {
		t.Errorf("dmm parts: %+v", dmm)
	}
	if p := dmm.Art["poster"]; len(p) != 1 || p[0].Crop != "right" {
		t.Errorf("dmm poster from pl cover: %+v", dmm.Art)
	}

	sc1 := items["场景/Feature.[STUDIO.2023]/feature_sc1_2160p"]
	if sc1 == nil || sc1.Title != "Scene One" || sc1.Collection == nil || sc1.Collection.Kind != "pack" || sc1.Collection.Name != "Feature" {
		t.Fatalf("scene pack: %+v", sc1)
	}
	if len(sc1.Art["poster"]) != 1 || len(sc1.Collection.Poster) != 1 {
		t.Errorf("scene art: %+v / pack poster %+v", sc1.Art, sc1.Collection.Poster)
	}
	// Only NFOs that belong to a video are read; the advert next to the
	// scenes is never opened, the one named like the disc image is junk.
	if len(r.JunkNFO) != 1 || !strings.Contains(r.JunkNFO[0], "Disc Movie") {
		t.Errorf("junk: %v", r.JunkNFO)
	}

	a := items["其他/2024-03-22 - Alice Minipack (1080p)/Studio.23.04.20.Alice.One.XXX.1080p"]
	if a == nil || a.Title != "Alice One" || a.Year != 2023 || a.Collection == nil || a.Collection.Name != "Alice Minipack" {
		t.Fatalf("pack item: %+v %+v", a, a.Collection)
	}
	if len(a.Art["poster"]) != 1 {
		t.Errorf("sidecar poster: %+v", a.Art)
	}

	fl := items["Movie/Fear.and.Loathing.in.Las.Vegas.1998.BluRay.1080p.x264-GRP"]
	if fl == nil || fl.Title != "Fear and Loathing in Las Vegas" || fl.Year != 1998 || fl.Collection == nil {
		t.Errorf("unscraped single: %+v", fl)
	}
	iso := items["Movie/Disc Movie (2001)"]
	if iso == nil || !iso.Unplayable || iso.Title != "Disc Movie" || iso.MetaOrigin != OriginFilename {
		t.Errorf("iso: %+v", iso)
	}

	if c := items["Other/Clip One (2020)"]; c == nil || c.Title != "Clip One" {
		t.Errorf("Other category: %+v", c)
	}

	var skipped []string
	for _, s := range r.SkippedDirs {
		skipped = append(skipped, strings.TrimPrefix(s, "/lib/"))
	}
	if strings.Join(skipped, "|") != "电影/外语/Movie Two (2016)/原种附件|Other/Clip One (2020)/Featurettes|隐藏" {
		t.Errorf("skipped = %v", skipped)
	}
}
