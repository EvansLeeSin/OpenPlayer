package detect

import (
	"testing"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
)

func mv(key, code, origin string, parts ...Part) *Item {
	return &Item{Kind: KindMovie, Key: key, Code: code, MetaOrigin: origin, Versions: []Version{{Parts: parts}}}
}

func p(path string, mb int64) Part { return Part{Path: path, Size: mb << 20} }

func TestMergeSplitRelease(t *testing.T) {
	a := mv("/jav/MOODYZ/MIRD-281", "MIRD-281", OriginNFO, p("/jav/MOODYZ/MIRD-281/MIRD-281.mp4", 8959))
	b := mv("/jav/MIRD-281", "MIRD-281", OriginFilename,
		p("/jav/MIRD-281/mird00281_2.mp4", 7549), p("/jav/MIRD-281/mird00281_3.mp4", 9356), p("/jav/MIRD-281/mird00281_6.mp4", 3082))
	other := mv("/jav/X", "ABC-001", OriginNFO, p("/jav/X/ABC-001.mp4", 4000))
	out, merged := MergeByCode([]*Item{b, other, a})
	if len(out) != 2 || out[1] != a || len(merged) != 1 || merged[0] != b.Key {
		t.Fatalf("out=%v merged=%v", out, merged)
	}
	if len(a.Versions) != 1 || len(a.Versions[0].Parts) != 4 || a.Versions[0].Parts[0].Path != "/jav/MOODYZ/MIRD-281/MIRD-281.mp4" ||
		a.Versions[0].Parts[3].Path != "/jav/MIRD-281/mird00281_6.mp4" {
		t.Errorf("parts = %+v", a.Versions)
	}
}

func TestMergeClashingPartsBecomeVersions(t *testing.T) {
	a := mv("/jav/MOODYZ/MIRD-125", "MIRD-125", OriginNFO,
		p("/jav/MOODYZ/MIRD-125/MIRD-125.wmv", 2844), p("/jav/MOODYZ/MIRD-125/MIRD-125-CD5.wmv", 3109))
	b := mv("/jav/MIRD-125 x", "MIRD-125", OriginFilename,
		p("/jav/MIRD-125 x/MIRD-125 MOODYZ.wmv", 2544), p("/jav/MIRD-125 x/mird-125b.wmv", 3371), p("/jav/MIRD-125 x/mird-125d.wmv", 2002))
	out, _ := MergeByCode([]*Item{a, b})
	if len(out) != 1 || len(a.Versions) != 2 || a.Versions[0].Label != "2 段" || a.Versions[1].Label != "3 段" || len(a.Versions[1].Parts) != 3 {
		t.Fatalf("versions = %+v", a.Versions)
	}
}

func TestMergeDropsAdsSharingTheFolderCode(t *testing.T) {
	a := mv("/jav/S1/SONE-785", "SONE-785", OriginNFO, p("/jav/S1/SONE-785/SONE-785-C.mp4", 7010))
	ad := mv("/jav/SONE-785-UC", "SONE-785", OriginFilename, p("/jav/SONE-785-UC/台 妹 子 線 上.mp4", 24))
	small := mv("/other/NMSL-024", "NMSL-024", OriginNFO, p("/other/NMSL-024/NMSL-024.mp4", 15))
	ad2 := mv("/other/NMSL-024-U", "NMSL-024", OriginFilename, p("/other/NMSL-024-U/社 區 最 新 情 報.mp4", 15))
	out, merged := MergeByCode([]*Item{ad, a, ad2, small})
	if len(out) != 2 || len(merged) != 2 || len(a.Versions[0].Parts) != 1 || len(small.Versions[0].Parts) != 1 {
		t.Fatalf("out=%d merged=%v a=%+v", len(out), merged, a.Versions)
	}
}

func TestCompanionAndSampleFiles(t *testing.T) {
	if !IsCompanion(15<<20, 7010<<20) || IsCompanion(190<<20, 2000<<20) || IsCompanion(300<<20, 9000<<20) {
		t.Error("companion thresholds")
	}
	d := &Dir{Path: "/jav/SONE-785", Name: "SONE-785", Files: []File{
		{Name: "SONE-785-C.mp4", Size: 7010 << 20}, {Name: "SONE-785.mp4", Size: 15 << 20},
	}}
	if v, _ := videoFiles(d); len(v) != 1 || v[0].Name != "SONE-785-C.mp4" {
		t.Errorf("videos = %+v", v)
	}
	only := &Dir{Path: "/x", Name: "x", Files: []File{{Name: "movie.mp4", Size: 15 << 20}}}
	if v, _ := videoFiles(only); len(v) != 1 {
		t.Error("a lone small video must stay")
	}
	for _, n := range []string{"Western&HD-Jiggly@[DVD][1979]Couple Cherche Esclaves Sexuels~Sample(1).wmv", "x-sample.mp4", "x.trailer[2].mkv"} {
		if !naming.IsExtraVideo(n) {
			t.Errorf("%s is a sample", n)
		}
	}
	if naming.IsExtraVideo("Sample Street (2020).mkv") {
		t.Error("a title starting with Sample is not a sample")
	}
}
