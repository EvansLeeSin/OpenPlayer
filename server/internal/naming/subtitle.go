package naming

import (
	"regexp"
	"strings"
)

// Subtitle describes an external subtitle file matched to a video.
type Subtitle struct {
	Name   string // file name
	Lang   string // BCP-47-ish: zh-Hans, zh-Hant, zh, en, ja, ko, or ""
	Label  string // short display label, e.g. "简中", "简英", "英文"
	Format string // ass, srt, …
	Forced bool
}

// MatchSubtitles returns the subtitles in names that belong to video:
// same base name followed by nothing or a separator and a tag
// ("Movie - 1080p.chi.zh-cn.ass", "Movie.chs&eng.srt").
func MatchSubtitles(video string, names []string) []Subtitle {
	base := strings.ToLower(Base(video))
	var out []Subtitle
	for _, n := range names {
		if !IsSubtitle(n) || Ext(n) == "idx" {
			continue
		}
		b := Base(n)
		lb := strings.ToLower(b)
		if !strings.HasPrefix(lb, base) {
			continue
		}
		rest := b[len(base):]
		if rest != "" && !strings.ContainsRune("._- [(", rune(rest[0])) {
			continue // "Movie2.srt" does not belong to "Movie.mkv"
		}
		out = append(out, describeSubtitle(n, rest))
	}
	sortSubtitles(out)
	return out
}

var forcedRe = regexp.MustCompile(`(?i)(^|[._ -])forced($|[._ -])`)

func describeSubtitle(name, tag string) Subtitle {
	s := Subtitle{Name: name, Format: Ext(name)}
	t := strings.ToLower(strings.Trim(tag, "._- []()"))
	s.Forced = forcedRe.MatchString(t)
	s.Lang, s.Label = subtitleLang(t)
	return s
}

var langRules = []struct {
	re    *regexp.Regexp
	lang  string
	label string
}{
	{regexp.MustCompile(`chs[&_.+-]?eng|sc[&_.+-]?en|简英|中英|chs\.eng|zh-cn[&_.+-]en`), "zh-Hans", "简英"},
	{regexp.MustCompile(`cht[&_.+-]?eng|tc[&_.+-]?en|繁英|cht\.eng|zh-tw[&_.+-]en`), "zh-Hant", "繁英"},
	{regexp.MustCompile(`(^|[^a-z])(chs|sc|gb|zh-cn|zh-hans|zh_cn|zhs|cn)([^a-z]|$)|简`), "zh-Hans", "简中"},
	{regexp.MustCompile(`(^|[^a-z])(cht|tc|big5|zh-tw|zh-hk|zh-hant|zh_tw|zht)([^a-z]|$)|繁`), "zh-Hant", "繁中"},
	{regexp.MustCompile(`(^|[^a-z])(chi|zho|zh|chinese)([^a-z]|$)|中`), "zh", "中文"},
	{regexp.MustCompile(`(^|[^a-z])(eng|en|english)([^a-z]|$)|英`), "en", "英文"},
	{regexp.MustCompile(`(^|[^a-z])(jpn|ja|jp|japanese)([^a-z]|$)|日`), "ja", "日文"},
	{regexp.MustCompile(`(^|[^a-z])(kor|ko|kr|korean)([^a-z]|$)|韩`), "ko", "韩文"},
}

func subtitleLang(tag string) (lang, label string) {
	if tag == "" || strings.Trim(tag, "0123456789") == "" {
		return "", "外挂" // "Movie.ass", "Movie(1).ass"
	}
	for _, r := range langRules {
		if r.re.MatchString(tag) {
			return r.lang, r.label
		}
	}
	return "", tag
}

// sortSubtitles puts Chinese first (bilingual, simplified, traditional),
// then the rest, keeping ASS before SRT within a language.
func sortSubtitles(s []Subtitle) {
	rank := func(x Subtitle) int {
		r := 50
		switch x.Label {
		case "简英":
			r = 0
		case "简中":
			r = 1
		case "中文":
			r = 2
		case "繁英":
			r = 3
		case "繁中":
			r = 4
		case "外挂":
			r = 5
		case "英文":
			r = 10
		}
		if x.Format == "ass" || x.Format == "ssa" {
			return r * 2
		}
		return r*2 + 1
	}
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && rank(s[j]) < rank(s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
