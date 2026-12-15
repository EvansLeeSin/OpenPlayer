package naming

import (
	"reflect"
	"testing"
)

func TestSeasonDir(t *testing.T) {
	cases := map[string]int{"Season 1": 1, "Season 01": 1, "S02": 2, "season.3": 3, "第1季": 1, "第十二季": 12, "第二季": 2, "Specials": 0, "特别篇": 0}
	for in, want := range cases {
		if got, ok := ParseSeasonDir(in); !ok || got != want {
			t.Errorf("ParseSeasonDir(%q) = %d,%v want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"Extras", "Seasoning", "1080p", "S01E01"} {
		if _, ok := ParseSeasonDir(in); ok {
			t.Errorf("ParseSeasonDir(%q) should fail", in)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	cases := map[string]EpisodeRef{
		"示例剧集 - S01E01 - 第1集":      {1, 1, 1},
		"Show.S02E10.1080p.WEB-DL": {2, 10, 10},
		"Show S01E01-E02":          {1, 1, 2},
		"Show.s1e5":                {1, 5, 5},
		"Show 3x07":                {3, 7, 7},
		"某剧 第12集":                  {-1, 12, 12},
		"某剧 第十集":                   {-1, 10, 10},
		"Show EP03":                {-1, 3, 3},
	}
	for in, want := range cases {
		if got, ok := ParseEpisode(in); !ok || got != want {
			t.Errorf("ParseEpisode(%q) = %+v,%v want %+v", in, got, ok, want)
		}
	}
	for _, in := range []string{"Movie (2009) - 1080p", "Movie.2019.1080p.x264", "ABC-123"} {
		if got, ok := ParseEpisode(in); ok {
			t.Errorf("ParseEpisode(%q) = %+v, want none", in, got)
		}
	}
}

func TestSplitVersion(t *testing.T) {
	cases := [][3]string{
		{"Movie (2016) - 2160p", "Movie (2016)", "2160p"},
		{"Movie (2016) - 1080p BluRay", "Movie (2016)", "1080p BluRay"},
		{"Movie (2016) - [Director's Cut]", "Movie (2016)", "Director's Cut"},
		{"Mission - Impossible", "Mission - Impossible", ""},
		{"示例剧集 - S01E01 - 第1集", "示例剧集 - S01E01 - 第1集", ""},
	}
	for _, c := range cases {
		if s, l := SplitVersion(c[0]); s != c[1] || l != c[2] {
			t.Errorf("SplitVersion(%q) = %q,%q", c[0], s, l)
		}
	}
}

func names(g Group) [][]string {
	var out [][]string
	for _, v := range g.Versions {
		var ps []string
		for _, p := range v.Parts {
			ps = append(ps, p.File.Name)
		}
		out = append(out, append([]string{v.Label}, ps...))
	}
	return out
}

func files(ns ...string) []File {
	var out []File
	for _, n := range ns {
		out = append(out, File{Name: n})
	}
	return out
}

func TestGroupVersions(t *testing.T) {
	gs := GroupVideos(files("Movie (2016) - 1080p.mkv", "Movie (2016) - 2160p.mkv"))
	if len(gs) != 1 || gs[0].Stem != "Movie (2016)" {
		t.Fatalf("groups = %+v", gs)
	}
	want := [][]string{{"2160p", "Movie (2016) - 2160p.mkv"}, {"1080p", "Movie (2016) - 1080p.mkv"}}
	if got := names(gs[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("versions = %v", got)
	}
}

func TestGroupParts(t *testing.T) {
	cases := []struct {
		in   []string
		want [][]string
	}{
		{[]string{"ABC-125-CD6.wmv", "ABC-125.wmv", "ABC-125-CD5.wmv"}, [][]string{{"", "ABC-125.wmv", "ABC-125-CD5.wmv", "ABC-125-CD6.wmv"}}},
		{[]string{"abc00281_3.mp4", "abc00281_2.mp4", "abc00281.mp4", "abc00281_10.mp4"}, [][]string{{"", "abc00281.mp4", "abc00281_2.mp4", "abc00281_3.mp4", "abc00281_10.mp4"}}},
		{[]string{"abc-125c.wmv", "abc-125.wmv", "abc-125b.wmv"}, [][]string{{"", "abc-125.wmv", "abc-125b.wmv", "abc-125c.wmv"}}},
		{[]string{"Film part2.avi", "Film part1.avi"}, [][]string{{"", "Film part1.avi", "Film part2.avi"}}},
		// Code-named: long title on the main file, bare code + letter on parts.
		{[]string{"abc-125d.wmv", "ABC-125 Long Title!!.wmv", "abc-125b.wmv"}, [][]string{{"", "ABC-125 Long Title!!.wmv", "abc-125b.wmv", "abc-125d.wmv"}}},
		// "-A/-B/-C" with a dash are parts when -A/-B exist.
		{[]string{"XYZ-001-B.mp4", "XYZ-001-A.mp4", "XYZ-001-C.mp4"}, [][]string{{"", "XYZ-001-A.mp4", "XYZ-001-B.mp4", "XYZ-001-C.mp4"}}},
	}
	for _, c := range cases {
		gs := GroupVideos(files(c.in...))
		if len(gs) != 1 {
			t.Errorf("%v: %d groups %+v", c.in, len(gs), gs)
			continue
		}
		if got := names(gs[0]); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v", c.in, got)
		}
	}
}

func TestGroupCodeVersions(t *testing.T) {
	gs := GroupVideos(files("XYZ-321.mp4", "XYZ-321-C.mp4", "XYZ-321-UC.mp4"))
	if len(gs) != 1 {
		t.Fatalf("groups: %+v", gs)
	}
	got := names(gs[0])
	want := [][]string{{"中字", "XYZ-321-C.mp4"}, {"无码中字", "XYZ-321-UC.mp4"}, {"", "XYZ-321.mp4"}}
	if gs[0].Stem != "XYZ-321" {
		t.Errorf("stem = %q", gs[0].Stem)
	}
	if g := GroupVideos(files("abc00281_3.mp4", "abc00281_2.mp4")); len(g) != 1 || g[0].Stem != "abc00281" {
		t.Errorf("parts without a main file: %+v", g)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("versions = %v", got)
	}
}

func TestGroupKeepsIndependentFiles(t *testing.T) {
	// Episodes and unrelated releases must not be merged into parts.
	for _, in := range [][]string{
		{"Show - 01.mkv", "Show - 02.mkv", "Show - 03.mkv"},
		{"Clip_2.mp4", "Other.mp4"},
		{"Studio.23.04.20.Alice.XXX.1080p.mp4", "Studio.23.05.18.Bob.XXX.1080p.mp4"},
		{"Toy Story 2.mkv", "Toy Story 3.mkv"},
		{"stars11_sc1_2160p.mp4", "stars11_sc2_2160p.mp4"},
		{"ABC-123.mp4", "ABC-124.mp4"},
	} {
		if gs := GroupVideos(files(in...)); len(gs) != len(in) {
			t.Errorf("%v grouped into %d", in, len(gs))
		}
	}
}

func TestNaturalLess(t *testing.T) {
	if !NaturalLess("ep2", "ep10") || NaturalLess("ep10", "ep2") || !NaturalLess("a", "b") || !NaturalLess("x_2", "x_10") {
		t.Error("natural ordering broken")
	}
}

func TestMatchSubtitles(t *testing.T) {
	ns := []string{
		"Movie (2009) - 1080p.mp4",
		"Movie (2009) - 1080p.eng.srt",
		"Movie (2009) - 1080p.chi.zh-cn.ass",
		"Movie (2009) - 1080p.ass",
		"Movie (2009) - 1080p.chs&eng.ass",
		"Movie (2009) - 1080p.forced.eng.srt",
		"Movie (2009) - 1080p2.srt",
		"Other.ass",
		"poster.jpg",
	}
	subs := MatchSubtitles("Movie (2009) - 1080p.mp4", ns)
	var got []string
	for _, s := range subs {
		got = append(got, s.Label+"/"+s.Format)
	}
	want := []string{"简英/ass", "简中/ass", "外挂/ass", "英文/srt", "英文/srt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("subs = %v", got)
	}
	if subs[1].Lang != "zh-Hans" || !subs[4].Forced && !subs[3].Forced {
		t.Errorf("lang/forced: %+v", subs)
	}
}

func TestClassifyImage(t *testing.T) {
	bases := []string{"movie (2016) - 2160p", "abc00281", "x"}
	cases := map[string][2]string{
		"poster.jpg":                      {RolePoster, ""},
		"folder.jpg":                      {RolePoster, ""},
		"fanart.jpg":                      {RoleFanart, ""},
		"backdrop.jpg":                    {RoleFanart, ""},
		"clearlogo.png":                   {RoleLogo, ""},
		"Movie (2016) - 2160p-poster.jpg": {RolePoster, "movie (2016) - 2160p"},
		"Movie (2016) - 2160p-fanart.jpg": {RoleFanart, "movie (2016) - 2160p"},
		"Movie (2016) - 2160p-thumb.jpg":  {RoleThumb, "movie (2016) - 2160p"},
		"abc00281pl.jpg":                  {RoleCover, "abc00281"},
		"abc00281ps.jpg":                  {RolePoster, "abc00281"},
		"x.wmv.jpg":                       {RolePoster, "x"},
		"x.jpg":                           {RolePoster, "x"},
		"season01-poster.jpg":             {RoleSeason, ""},
		"season-specials-poster.jpg":      {RoleSeason, ""},
	}
	for in, want := range cases {
		r, ok := ClassifyImage(in, bases)
		if !ok || r.Role != want[0] || r.Owner != want[1] {
			t.Errorf("ClassifyImage(%q) = %+v,%v want %v", in, r, ok, want)
		}
	}
	if r, _ := ClassifyImage("season01-poster.jpg", nil); r.Season != 1 {
		t.Errorf("season number = %d", r.Season)
	}
	for _, in := range []string{"random.jpg", "season01-fanart.jpg", "notes.txt"} {
		if r, ok := ClassifyImage(in, bases); ok {
			t.Errorf("ClassifyImage(%q) = %+v, want none", in, r)
		}
	}
}

func TestParseCode(t *testing.T) {
	cases := map[string]string{
		"ABC-123":                     "ABC-123",
		"abc-123b":                    "ABC-123",
		"abc00281_2":                  "ABC-281",
		"ABC-123 Some Title":          "ABC-123",
		"(example.cc)xyz-045":         "XYZ-045",
		"FC2-PPV-1234567":             "FC2-PPV-1234567",
		"Movie.2019.1080p.x264-GRP":   "",
		"DTS-HD MA 5.1":               "",
		"BT2020 test":                 "",
		"Studio.23.04.20.Alice.1080p": "",
		"The Matrix 1999":             "",
		"stars11_sc2_2160p":           "",
	}
	for in, want := range cases {
		if got := ParseCode(in); got != want {
			t.Errorf("ParseCode(%q) = %q want %q", in, got, want)
		}
	}
}

func TestParseName(t *testing.T) {
	cases := []struct {
		in   string
		want Parsed
	}{
		{"Fear.and.Loathing.in.Las.Vegas.1998.BluRay.1080p.DTS-HD.MA.5.1.x264-GRP", Parsed{Title: "Fear and Loathing in Las Vegas", Year: 1998, Resolution: "1080p"}},
		{"Studio.23.04.20.Alice.Smith.XXX.1080p.MP4-P2P", Parsed{Title: "Alice Smith", Year: 2023, Date: "2023-04-20", Resolution: "1080p", Studio: "Studio"}},
		{"2024-03-22 - Alice Minipack (1080p)", Parsed{Title: "Alice Minipack", Year: 2024, Date: "2024-03-22", Resolution: "1080p"}},
		{"Feature.[STUDIO.2023]", Parsed{Title: "Feature", Year: 2023, Studio: "STUDIO"}},
		{"ABC-123 示例标题", Parsed{Title: "示例标题", Code: "ABC-123"}},
		{"(example.cc)XYZ-045", Parsed{Code: "XYZ-045"}},
		{"疯狂的麦克斯 (2024) - 2160p", Parsed{Title: "疯狂的麦克斯", Year: 2024, Resolution: "2160p"}},
		{"1917 (2019)", Parsed{Title: "1917", Year: 2019}},
		{"【某字幕组】示例 片名 2010", Parsed{Title: "示例 片名", Year: 2010}},
		{"Group&Site-Name@[1978]2 Soeurs~2 Sisters", Parsed{Title: "2 Soeurs / 2 Sisters", Year: 1978}},
		{"Group&Site-Name@[DVD][Actor Name][1979]Le Titre", Parsed{Title: "Le Titre", Year: 1979}},
		{"Group&Site-Name@[DVD]Parfums De Lingerie", Parsed{Title: "Parfums De Lingerie"}},
		{"Site.2023.Alice.Bob.Car.Trip.XXX.1080p-P2P", Parsed{Title: "Alice Bob Car Trip", Year: 2023, Resolution: "1080p", Studio: "Site"}},
		{"Site - Alice - Home Video (05.06.2023)", Parsed{Title: "Site - Alice - Home Video", Year: 2023, Date: "2023-06-05"}},
	}
	for _, c := range cases {
		if got := ParseName(c.in); got != c.want {
			t.Errorf("ParseName(%q)\n got %+v\nwant %+v", c.in, got, c.want)
		}
	}
}

func TestExtraVideo(t *testing.T) {
	for _, n := range []string{"Movie-trailer.mkv", "sample.mkv", "Title~Sample.wmv", "x.sample.mp4"} {
		if !IsExtraVideo(n) {
			t.Errorf("%s should be an extra", n)
		}
	}
	for _, n := range []string{"Sampler Movie.mkv", "Trailer Park Boys S01E01.mkv"} {
		if IsExtraVideo(n) {
			t.Errorf("%s is not an extra", n)
		}
	}
}
