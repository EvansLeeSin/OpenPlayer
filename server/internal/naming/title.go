package naming

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Parsed is what can be read from an unscraped file or folder name.
type Parsed struct {
	Title      string
	Year       int
	Date       string // YYYY-MM-DD from scene-style "23.04.20" or "2024-03-22"
	Code       string // normalised product code, e.g. "ABC-123"
	Resolution string // 2160p, 1080p, …
	Studio     string // "[STUDIO.2023]" tag or scene prefix
}

var (
	// Watermarks: "(996gg.cc)", "[www.x.com]", "x.com@", "【…】".
	// Only bracketed, www.-prefixed or @-suffixed domains: "Loathing.in.Las" is a title.
	domainRe   = regexp.MustCompile(`(?i)[\[(（【]\s*(?:www\.)?[a-z0-9-]{2,}\.(?:com|net|org|cc|tv|me|xyz|top|vip|club|la|to|io|info|cn|co|in|one)\s*[\])）】]|www\.[a-z0-9-]{2,}\.(?:com|net|org|cc|tv|me|xyz|top|vip|club|la|to|io|info|cn|co|in|one)|[a-z0-9-]{2,}\.(?:com|net|org|cc|tv|me|xyz|top|vip|club|la|to|io|info|cn|co|in|one)@`)
	cjkBracket = regexp.MustCompile(`【[^】]*】`)
	tagYearRe  = regexp.MustCompile(`\[([A-Za-z][A-Za-z0-9 &'-]+)[. ](\d{4})\]`)
	dateYMDRe  = regexp.MustCompile(`(?:^|[^0-9])((?:19|20)\d{2})[-._ ](0[1-9]|1[0-2])[-._ ](0[1-9]|[12]\d|3[01])(?:[^0-9]|$)`)
	dateYYRe   = regexp.MustCompile(`(?:^|[ .])(\d{2})\.(0[1-9]|1[0-2])\.(0[1-9]|[12]\d|3[01])(?:[ .]|$)`)
	dateDMYRe  = regexp.MustCompile(`(?:^|[^0-9])(0[1-9]|[12]\d|3[01])[.-](0[1-9]|1[0-2])[.-]((?:19|20)\d{2})(?:[^0-9]|$)`)
	yearRe     = regexp.MustCompile(`(?:^|[^0-9a-z])((?:19[2-9]|20[0-4])\d)(?:[^0-9a-z]|$)`)
	resTokRe   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(2160p|1080p|1080i|720p|576p|480p|4k|uhd|8k)(?:[^a-z0-9]|$)`)
	// The first of these tokens ends the title in a release name.
	cutRe    = regexp.MustCompile(`(?i)(?:^|[ ._\-\[(])(?:2160p|1080[pi]|720p|576p|480p|4k|uhd|hdr10?|dv|dovi|bluray|blu-ray|bdrip|brrip|bdremux|remux|web-?dl|webrip|web|hdtv|dvdrip|dvd|hdrip|x264|x265|h\.?26[45]|hevc|avc|xvid|divx|aac|ac3|dts(?:-hd)?|truehd|atmos|ddp?5\.1|flac|mp3|proper|repack|extended|unrated|uncut|imax|complete|xxx|p2p|internal|limited|multi|subbed|dubbed|chs|cht|eng|中字|国语|粤语|双语|字幕)(?:[ ._\-\])]|$)`)
	codeRe   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([a-z]{2,6})[-_ ]?(\d{3,5})(?:[^0-9]|$)`)
	dmmRe    = regexp.MustCompile(`(?i)^(?:\d{0,3})?([a-z]{2,6})0{1,2}(\d{3,5})(?:[^0-9]|$)`)
	fc2Re    = regexp.MustCompile(`(?i)fc2[-_ ]?(?:ppv[-_ ]?)?(\d{5,8})`)
	multiSep = regexp.MustCompile(`\s{2,}`)
)

// Words that look like codes but are not ("DTS-HD", "BT2020", "AAC20" …).
var notCodePrefix = set("bt", "hdr", "dv", "aac", "dts", "ddp", "dd", "ac", "truehd", "atmos", "web", "mp",
	"avc", "hevc", "vc", "cd", "dvd", "part", "pt", "disc", "s", "e", "ep", "se", "nf", "amzn", "x", "h",
	"season", "episode", "vol", "no", "top", "the", "and", "chs", "cht", "eng", "flac", "opus", "pcm",
	"lpcm", "ma", "hd", "sd", "fhd", "uhd", "ii", "iii", "iv", "mp4", "mkv", "fps", "bit", "ch")

// ParseCode extracts a product code like "ABC-123" from a name, also from
// DMM style "abc00123" and "FC2-PPV-1234567". Only codes at the start of the
// name (after watermarks) are trusted, to avoid matching inside titles.
func ParseCode(name string) string {
	s := stripWatermarks(name)
	s = strings.TrimLeft(s, " ._-[(")
	if m := fc2Re.FindStringSubmatch(s); m != nil && m[0] != "" && strings.Index(strings.ToLower(s), "fc2") < 3 {
		return "FC2-PPV-" + m[1]
	}
	if m := dmmRe.FindStringSubmatch(s); m != nil && !notCodePrefix[strings.ToLower(m[1])] {
		return fmtCode(m[1], m[2])
	}
	loc := codeRe.FindStringSubmatchIndex(s)
	if loc == nil || loc[2] > 2 {
		return ""
	}
	letters, digits := s[loc[2]:loc[3]], s[loc[4]:loc[5]]
	if notCodePrefix[strings.ToLower(letters)] {
		return ""
	}
	return fmtCode(letters, digits)
}

// SplitCode returns the code at the start of name and the text after it
// ("XYZ-321-C" → "XYZ-321", "-C"; "abc00123_2" → "ABC-123", "_2").
// rest is "" when the name has a watermark prefix or no code.
func SplitCode(name string) (code, rest string) {
	s := strings.TrimLeft(name, " ._-[(")
	if stripWatermarks(s) != strings.TrimSpace(s) {
		return ParseCode(name), ""
	}
	if loc := fc2Re.FindStringSubmatchIndex(s); loc != nil && loc[0] < 3 {
		return "FC2-PPV-" + s[loc[2]:loc[3]], s[loc[1]:]
	}
	if loc := dmmRe.FindStringSubmatchIndex(s); loc != nil && !notCodePrefix[strings.ToLower(s[loc[2]:loc[3]])] {
		return fmtCode(s[loc[2]:loc[3]], s[loc[4]:loc[5]]), s[loc[5]:]
	}
	loc := codeRe.FindStringSubmatchIndex(s)
	if loc == nil || loc[2] > 2 || notCodePrefix[strings.ToLower(s[loc[2]:loc[3]])] {
		return "", ""
	}
	return fmtCode(s[loc[2]:loc[3]], s[loc[4]:loc[5]]), s[loc[5]:]
}

func fmtCode(letters, digits string) string {
	n, _ := strconv.Atoi(digits)
	return fmt.Sprintf("%s-%03d", strings.ToUpper(letters), n)
}

var (
	// "Group&Site@Title": release-site prefix ending in "@".
	atPrefixRe = regexp.MustCompile(`^[^\s@\[\]()]{2,40}@`)
	// Leading "[1978]", "[DVD]", "[Actor Name]" tags before the title.
	leadTagRe = regexp.MustCompile(`^\s*[\[(]([^\[\]()]{1,40})[\])]\s*`)
)

func stripWatermarks(s string) string {
	s = atPrefixRe.ReplaceAllString(strings.TrimSpace(s), "")
	s = cjkBracket.ReplaceAllString(s, " ")
	s = domainRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ParseName reads title, year, date, code and resolution from a release
// file or folder name (extension already removed).
func ParseName(base string) Parsed {
	var p Parsed
	s := stripWatermarks(base)
	p.Code = ParseCode(base)
	// Leading tags: keep a year, drop the rest ("[DVD][Actor][1979]Title").
	for i := 0; i < 4; i++ {
		m := leadTagRe.FindStringSubmatch(s)
		if m == nil || len(m[0]) == len(s) {
			break
		}
		if y, err := strconv.Atoi(strings.TrimSpace(m[1])); err == nil && y >= 1900 && y <= 2100 {
			p.Year = y
		} else if ParseCode(m[1]) != "" {
			break // "[ABC-123] Title": let code handling see it
		}
		s = s[len(m[0]):]
	}
	if m := tagYearRe.FindStringSubmatch(s); m != nil {
		p.Studio = m[1]
		p.Year, _ = strconv.Atoi(m[2])
		s = strings.Replace(s, m[0], " ", 1)
	}
	if m := resTokRe.FindStringSubmatch(s); m != nil {
		p.Resolution = strings.ToLower(m[1])
		if p.Resolution == "4k" || p.Resolution == "uhd" {
			p.Resolution = "2160p"
		}
	}
	// Dates first, so "2024-03-22" is not taken as a year + junk.
	if loc := dateYMDRe.FindStringSubmatchIndex(s); loc != nil {
		p.Date = s[loc[2]:loc[3]] + "-" + s[loc[4]:loc[5]] + "-" + s[loc[6]:loc[7]]
		s = s[:loc[2]] + " " + s[loc[7]:]
	} else if loc := dateDMYRe.FindStringSubmatchIndex(s); loc != nil {
		p.Date = s[loc[6]:loc[7]] + "-" + s[loc[4]:loc[5]] + "-" + s[loc[2]:loc[3]]
		s = s[:loc[2]] + " " + s[loc[7]:]
	} else if loc := dateYYRe.FindStringSubmatchIndex(s); loc != nil && spacesLow(s) {
		p.Date = "20" + s[loc[2]:loc[3]] + "-" + s[loc[4]:loc[5]] + "-" + s[loc[6]:loc[7]]
		pre := strings.TrimRight(s[:loc[2]], " .")
		if p.Studio == "" && pre != "" && !strings.ContainsAny(pre, " ") {
			p.Studio = pre // "Studio.23.04.20.Title" scene naming
			s = s[loc[7]:]
		} else {
			s = s[:loc[2]] + " " + s[loc[7]:]
		}
	}
	if p.Date != "" && p.Year == 0 {
		p.Year, _ = strconv.Atoi(p.Date[:4])
	}

	// Scene names use dots/underscores as spaces.
	if spacesLow(s) {
		s = strings.NewReplacer(".", " ", "_", " ").Replace(s)
	}
	// Cut at the first technical token.
	if loc := cutRe.FindStringIndex(s); loc != nil && loc[0] > 0 {
		s = s[:loc[0]]
	}
	// Year: usually follows the title ("Title 1998"). Scene names put a
	// one-word site before it instead: "Site 2023 Title".
	if ms := yearRe.FindAllStringSubmatchIndex(s, -1); len(ms) > 0 {
		last := ms[len(ms)-1]
		y, _ := strconv.Atoi(s[last[2]:last[3]])
		pre := strings.TrimSpace(s[:last[2]])
		post := strings.TrimSpace(s[last[3]:])
		switch {
		case last[2] == 0:
			// A title that *is* a year ("1917"): keep it.
		case !strings.Contains(pre, " ") && len(post) > 2 && p.Code == "":
			if p.Studio == "" {
				p.Studio = pre
			}
			if p.Year == 0 {
				p.Year = y
			}
			s = post
		default:
			if p.Year == 0 {
				p.Year = y
			}
			s = s[:last[2]]
		}
	}
	if p.Code != "" {
		s = removeCode(s, p.Code)
	}
	s = strings.ReplaceAll(s, "~", " / ") // "Titre français~English title"
	s = strings.Trim(s, " ._-[](){}（）【】/")
	if strings.Count(s, "(") > strings.Count(s, ")") {
		s += ")"
	}
	s = multiSep.ReplaceAllString(s, " ")
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "-"))
	p.Title = s
	return p
}

func removeCode(s, code string) string {
	letters := strings.SplitN(code, "-", 2)[0]
	re := regexp.MustCompile(`(?i)^[\s._\-\[(]*` + regexp.QuoteMeta(letters) + `[-_ ]?0*\d{2,5}[\s._\-\])]*`)
	return re.ReplaceAllString(s, "")
}

// spacesLow reports names that use separators other than spaces.
func spacesLow(s string) bool {
	spaces, others := 0, 0
	for _, r := range s {
		switch {
		case r == ' ':
			spaces++
		case r == '.' || r == '_':
			others++
		}
	}
	return others > spaces
}

// CleanFolderTitle turns a folder name into a display title.
func CleanFolderTitle(name string) string {
	p := ParseName(name)
	t := p.Title
	if t == "" {
		t = strings.TrimSpace(name)
	}
	return strings.TrimFunc(t, func(r rune) bool { return unicode.IsSpace(r) || r == '-' })
}
