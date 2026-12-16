// Package naming holds the file-name rules used to recognise media on
// disk: file types, seasons and episodes, versions, multi-part files,
// subtitle languages, artwork roles and titles of unscraped releases.
package naming

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var videoExt = set("mkv", "mp4", "m4v", "avi", "divx", "wmv", "mov", "ts", "m2ts", "mts",
	"flv", "webm", "rmvb", "rm", "mpg", "mpeg", "vob", "3gp", "iso", "asf", "ogv", "f4v")
var subtitleExt = set("ass", "ssa", "srt", "vtt", "sub", "sup", "idx", "smi")
var imageExt = set("jpg", "jpeg", "png", "webp", "tbn", "gif", "bmp")

func set(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Ext returns the lower-case extension without the dot.
func Ext(name string) string {
	e := path.Ext(name)
	if e == "" {
		return ""
	}
	return strings.ToLower(e[1:])
}

// Base strips the last extension.
func Base(name string) string { return strings.TrimSuffix(name, path.Ext(name)) }

func IsVideo(name string) bool    { return videoExt[Ext(name)] }
func IsSubtitle(name string) bool { return subtitleExt[Ext(name)] }
func IsImage(name string) bool    { return imageExt[Ext(name)] }
func IsNFO(name string) bool      { return Ext(name) == "nfo" }

// IsDiscImage reports formats the player cannot open directly.
func IsDiscImage(name string) bool { return Ext(name) == "iso" }

// Directory names never scanned for items (compared case-insensitively).
var skipDirs = set("原种附件", "@eadir", "#recycle", "#snapshot", "$recycle.bin", "lost+found",
	"extrafanart", "extrathumbs", ".actors", "metadata", "subs", "subtitles", "字幕")

// Extras folders (Jellyfin/Plex names): skipped only inside a title's folder,
// because "Other" or "Scenes" can also be a library category.
var extrasDirs = set("extras", "extra", "sample", "samples", "trailers", "trailer",
	"featurettes", "behind the scenes", "deleted scenes", "interviews", "scenes", "shorts",
	"other", "others", "specials-extras", "花絮", "预告片")

// SkipDir reports whether a directory is excluded from item recognition.
// Its listing may still be used (extrafanart, subtitle folders).
func SkipDir(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") {
		return true
	}
	return skipDirs[strings.ToLower(strings.TrimSpace(name))]
}

// ExtrasDir reports a bonus-material folder inside a title's folder.
func ExtrasDir(name string) bool { return extrasDirs[strings.ToLower(strings.TrimSpace(name))] }

// IgnoreMarker files make a directory (and its subtree) invisible.
func IgnoreMarker(name string) bool {
	switch strings.ToLower(name) {
	case ".ignore", ".nomedia", ".plexignore", ".openplayerignore":
		return true
	}
	return false
}

var extraVideoRe = regexp.MustCompile(`(?i)(^|[ ._~-])(trailer|sample|featurette|behindthescenes|deleted|interview|short|teaser|clip)[ ._-]?(\d*|\(\d+\)|\[\d+\])$`)

// IsExtraVideo reports trailers/samples that sit next to the main video.
func IsExtraVideo(name string) bool {
	b := strings.ToLower(Base(name))
	if b == "sample" || b == "trailer" {
		return true
	}
	return extraVideoRe.MatchString(b)
}

var seasonDirRe = regexp.MustCompile(`(?i)^(?:season|series|s|staffel|saison|temporada)[ ._-]*(\d{1,3})$`)
var seasonCNRe = regexp.MustCompile(`^第\s*([0-9一二三四五六七八九十百零〇两]+)\s*季$`)

// ParseSeasonDir recognises "Season 1", "S01", "第1季", "第一季", "Specials".
func ParseSeasonDir(name string) (int, bool) {
	n := strings.TrimSpace(name)
	l := strings.ToLower(n)
	if l == "specials" || l == "special" || l == "特别篇" || l == "特典" || l == "sp" {
		return 0, true
	}
	if m := seasonDirRe.FindStringSubmatch(n); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v, true
	}
	if m := seasonCNRe.FindStringSubmatch(n); m != nil {
		if v, ok := chineseNumber(m[1]); ok {
			return v, true
		}
	}
	return 0, false
}

func chineseNumber(s string) (int, bool) {
	if v, err := strconv.Atoi(s); err == nil {
		return v, true
	}
	digits := map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	total, cur := 0, 0
	for _, r := range s {
		switch r {
		case '十':
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
		case '百':
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
		default:
			d, ok := digits[r]
			if !ok {
				return 0, false
			}
			cur = d
		}
	}
	return total + cur, true
}

// EpisodeRef is a season/episode number parsed from a file name.
type EpisodeRef struct {
	Season     int // -1 when the name has no season
	Episode    int
	EpisodeEnd int // >Episode for multi-episode files
}

var (
	sxeRe  = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,3})[ ._-]*e(\d{1,4})(?:(?:[ ._-]*-?[ ._-]*e|-)(\d{1,4}))?(?:[^0-9]|$)`)
	nxnRe  = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d{1,2})x(\d{2,3})(?:[^0-9p]|$)`)
	epRe   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:ep?)[ ._-]?(\d{1,4})(?:[^0-9p]|$)`)
	epCNRe = regexp.MustCompile(`第\s*([0-9一二三四五六七八九十百零〇两]+)\s*[集话話]`)
)

// ParseEpisode finds an episode reference in a file base name.
func ParseEpisode(base string) (EpisodeRef, bool) {
	if m := sxeRe.FindStringSubmatch(base); m != nil {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		ref := EpisodeRef{Season: s, Episode: e, EpisodeEnd: e}
		if m[3] != "" {
			if end, _ := strconv.Atoi(m[3]); end > e {
				ref.EpisodeEnd = end
			}
		}
		return ref, true
	}
	if m := nxnRe.FindStringSubmatch(base); m != nil {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		return EpisodeRef{Season: s, Episode: e, EpisodeEnd: e}, true
	}
	if m := epCNRe.FindStringSubmatch(base); m != nil {
		if e, ok := chineseNumber(m[1]); ok {
			return EpisodeRef{Season: -1, Episode: e, EpisodeEnd: e}, true
		}
	}
	if m := epRe.FindStringSubmatch(base); m != nil {
		e, _ := strconv.Atoi(m[1])
		return EpisodeRef{Season: -1, Episode: e, EpisodeEnd: e}, true
	}
	return EpisodeRef{}, false
}
