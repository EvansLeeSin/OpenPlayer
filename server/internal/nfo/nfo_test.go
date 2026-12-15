package nfo

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMovieEmby(t *testing.T) {
	d, err := ParseOne(load(t, "movie_emby.nfo"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != Movie || d.Title != "示例电影" || d.OriginalTitle != "Sample Movie" || d.Year != 2009 {
		t.Fatalf("basic fields: %+v", d)
	}
	if d.Plot != "一位老人把气球绑在房子上，\n飞向南美。" {
		t.Errorf("plot (CDATA) = %q", d.Plot)
	}
	if d.Rating != 7.958 || d.Runtime != 96 || d.Premiered != "2009-05-28" || d.MPAA != "PG" {
		t.Errorf("rating/runtime/premiered: %v %v %v", d.Rating, d.Runtime, d.Premiered)
	}
	if !reflect.DeepEqual(d.Genres, []string{"动画", "喜剧", "家庭"}) {
		t.Errorf("genres = %v", d.Genres)
	}
	if d.UniqueIDs["tmdb"] != "101" || d.UniqueIDs["imdb"] != "tt0000001" {
		t.Errorf("ids = %v", d.UniqueIDs)
	}
	if d.Set != "示例合集" || len(d.Actors) != 2 || d.Actors[0].Role != "主角 Hero" || d.Actors[0].Thumb == "" {
		t.Errorf("set/actors: %q %+v", d.Set, d.Actors)
	}
	if len(d.Thumbs) != 1 || d.Thumbs[0].Aspect != "poster" || len(d.Fanart) != 1 {
		t.Errorf("art: %+v %v", d.Thumbs, d.Fanart)
	}
	if d.Video == nil || d.Video.Codec != "hevc" || d.Video.Height != 2160 || d.Video.HDR != "hdr10" || d.Video.Duration != 5767 {
		t.Errorf("video = %+v", d.Video)
	}
	if len(d.Audio) != 2 || d.Audio[0].Codec != "truehd" || d.Audio[0].Channels != 8 {
		t.Errorf("audio = %+v", d.Audio)
	}
	if d.Extra["criticrating"] != "98" {
		t.Errorf("extra = %v", d.Extra)
	}
	if _, ok := d.Extra["lockdata"]; ok {
		t.Error("bookkeeping fields should not land in Extra")
	}
}

func TestMovieWithCode(t *testing.T) {
	d, err := ParseOne(load(t, "movie_code.nfo"))
	if err != nil {
		t.Fatal(err)
	}
	if d.UniqueIDs["num"] != "ABC-123" || d.Series != "示例系列" || d.Set != "" {
		t.Errorf("num/series/set: %v %q %q", d.UniqueIDs, d.Series, d.Set)
	}
	// <poster> with a scraper-internal path is dropped; <cover> URL kept.
	if len(d.Thumbs) != 1 || d.Thumbs[0].Aspect != "cover" || !IsRemote(d.Thumbs[0].Value) {
		t.Errorf("thumbs = %+v", d.Thumbs)
	}
	if !reflect.DeepEqual(d.Studios, []string{"MakerX"}) || d.Extra["label"] != "LabelX" || d.Extra["javdbid"] == "" {
		t.Errorf("studio/extra: %v %v", d.Studios, d.Extra)
	}
	if !reflect.DeepEqual(d.Genres, []string{"标签一"}) || d.Rating != 4.47 {
		t.Errorf("genres/rating %v %v", d.Genres, d.Rating)
	}
}

func TestMovieScene(t *testing.T) {
	d, err := ParseOne(load(t, "movie_scene.nfo"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Set != "Feature Film" || d.Year != 2023 || d.UniqueIDs["studioclub"] != "115183" || d.Extra["website"] == "" {
		t.Errorf("scene: %+v", d)
	}
	if len(d.Thumbs) != 2 || IsRemote(d.Thumbs[0].Value) || d.Thumbs[1].Aspect != "landscape" {
		t.Errorf("relative thumbs = %+v", d.Thumbs)
	}
}

func TestTVShowSeasonEpisodes(t *testing.T) {
	show, err := ParseOne(load(t, "tvshow.nfo"))
	if err != nil {
		t.Fatal(err)
	}
	if show.Kind != TVShow || show.SeasonNumber != nil || show.UniqueIDs["imdb"] != "tt0000002" || show.UniqueIDs["tvdb"] != "303" {
		t.Errorf("show: %+v", show)
	}
	if show.Rating != 8.522 {
		t.Errorf("plain <rating> wins over <ratings>: %v", show.Rating)
	}
	if len(show.Thumbs) != 1 || show.Thumbs[0].Season == nil || *show.Thumbs[0].Season != 1 {
		t.Errorf("season thumb: %+v", show.Thumbs)
	}
	season, err := ParseOne(load(t, "season.nfo"))
	if err != nil || season.Kind != Season || season.SeasonNumber == nil || *season.SeasonNumber != 1 {
		t.Fatalf("season: %+v %v", season, err)
	}
	eps, err := Parse(load(t, "episode_multi.nfo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 2 || *eps[0].EpisodeNumber != 3 || *eps[1].EpisodeNumber != 4 || eps[0].Aired != "2022-12-30" || eps[0].Year != 2022 {
		t.Errorf("episodes: %+v %+v", eps[0], eps[1])
	}
}

func TestRatingsBlockOnly(t *testing.T) {
	d, err := ParseOne([]byte(`<movie><title>x</title><ratings><rating name="a" max="5" default="true"><value>4</value></rating></ratings></movie>`))
	if err != nil {
		t.Fatal(err)
	}
	if d.Rating != 8 {
		t.Errorf("rating scaled from max=5: %v", d.Rating)
	}
}

func TestJunk(t *testing.T) {
	for _, name := range []string{"junk_advert.nfo", "junk_html.nfo"} {
		if _, err := Parse(load(t, name)); !errors.Is(err, ErrNotNFO) {
			t.Errorf("%s: err = %v, want ErrNotNFO", name, err)
		}
	}
	if _, err := Parse(nil); !errors.Is(err, ErrNotNFO) {
		t.Errorf("empty: %v", err)
	}
}

func TestGBKAndUTF16(t *testing.T) {
	src := "<?xml version=\"1.0\" encoding=\"gb2312\"?>\n<movie><title>中文片名</title><year>1999</year></movie>"
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseOne(gbk)
	if err != nil || d.Title != "中文片名" || d.Year != 1999 {
		t.Fatalf("gbk: %+v %v", d, err)
	}
	u16 := []byte{0xFF, 0xFE}
	for _, r := range "<movie><title>宽字符</title></movie>" {
		u16 = append(u16, byte(r), byte(r>>8))
	}
	d, err = ParseOne(u16)
	if err != nil || d.Title != "宽字符" {
		t.Fatalf("utf16: %+v %v", d, err)
	}
}

func TestTruncatedAndEntities(t *testing.T) {
	d, err := ParseOne([]byte("<movie><title>Tom &amp; Jerry&nbsp;2</title><plot>未完"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Tom & Jerry\u00a02" || d.Plot != "未完" {
		t.Errorf("got %q %q", d.Title, d.Plot)
	}
}
