package naming

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Version labels Jellyfin/Emby users put after " - ": "Movie - 2160p".
var versionLabelRe = regexp.MustCompile(`(?i)^(?:\[[^\]]+\]|[^\[\]]*?(?:\d{3,4}p|4k|8k|uhd|hdr|dv|dolby ?vision|remux|blu-?ray|bdrip|web-?dl|webrip|hdtv|dvd|imax|extended|director'?s cut|theatrical|unrated|uncut|hevc|x265|h\.?265|x264|h\.?264|av1|60fps|3d|sdr)[^\[\]]*)$`)

// SplitVersion splits "Name - 2160p" into ("Name", "2160p"). Names without
// a recognisable version label are returned unchanged.
func SplitVersion(base string) (stem, label string) {
	i := strings.LastIndex(base, " - ")
	if i <= 0 {
		return base, ""
	}
	lbl := strings.TrimSpace(base[i+3:])
	if lbl == "" || !versionLabelRe.MatchString(lbl) {
		return base, ""
	}
	return strings.TrimSpace(base[:i]), strings.Trim(lbl, "[]")
}

var partRe = regexp.MustCompile(`(?i)^(.*?)[ ._-]*(?:cd|dvd|disc|disk|part|pt)[ ._-]*(\d{1,2})$`)

// No spaces: "Show - 01" is an episode, "abc00123_2" is a part.
var numSuffixRe = regexp.MustCompile(`^(.*\S)[._-](\d{1,2})$`)
var letterSuffixRe = regexp.MustCompile(`^(.*\d)([a-hA-H])$`)

// PartNumber returns the part number a file name announces ("-CD2",
// "part3", "_2", "abc-123b" → 2), or 0 when it has none.
func PartNumber(base string) int {
	if _, n, ok := partOf(base); ok {
		return n
	}
	if m := numSuffixRe.FindStringSubmatch(base); m != nil {
		n, _ := strconv.Atoi(m[2])
		return n
	}
	if m := letterSuffixRe.FindStringSubmatch(base); m != nil {
		return int(strings.ToLower(m[2])[0]-'a') + 1
	}
	return 0
}

// partOf returns the explicit part number in a base name ("-CD2", "part3").
func partOf(base string) (stem string, part int, ok bool) {
	if m := partRe.FindStringSubmatch(base); m != nil && strings.TrimSpace(m[1]) != "" {
		n, _ := strconv.Atoi(m[2])
		return strings.TrimSpace(m[1]), n, true
	}
	return base, 0, false
}

// File is the minimal view of a video file the grouping needs.
type File struct {
	Name string
	Size int64
}

// Part is one file of a multi-part title, in play order.
type Part struct {
	File File
	No   int
}

// Version is one way to play a title; it may have several parts.
type Version struct {
	Label string
	Parts []Part
}

// Group is one title found among the videos of a directory.
type Group struct {
	Stem     string // shared name without version label and part suffix
	Versions []Version
}

// Files returns every file of the group.
func (g Group) Files() []File {
	var out []File
	for _, v := range g.Versions {
		for _, p := range v.Parts {
			out = append(out, p.File)
		}
	}
	return out
}

// GroupVideos clusters the videos of one directory into titles:
// "X - 2160p" and "X - 1080p" become two versions of X; "X-CD1", "X-CD2"
// (or "X", "X_2", "X_3"; or "X", "Xb", "Xc") become parts of one version.
func GroupVideos(files []File) []Group {
	type entry struct {
		file  File
		stem  string // without part suffix
		key   string // grouping key (stem, or product code)
		label string
		part  int
	}
	byKey := map[string][]*entry{}
	var keys []string
	add := func(e *entry) {
		if e.key == "" {
			e.key = strings.ToLower(e.stem)
		}
		k := e.key + "\x00" + strings.ToLower(e.label)
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], e)
	}

	bases := map[string]bool{}
	codes := map[string]int{}
	codeRests := map[string][]string{}
	for _, f := range files {
		bases[strings.ToLower(Base(f.Name))] = true
		if c, rest := SplitCode(Base(f.Name)); c != "" {
			codes[c]++
			codeRests[c] = append(codeRests[c], strings.ToLower(rest))
		}
	}
	for _, f := range files {
		b := Base(f.Name)
		stem, label := SplitVersion(b)
		e := &entry{file: f, stem: stem, label: label}
		// Code-named releases: files sharing a product code are one title.
		// "-C" (Chinese subs) / "-UC" / "-U" are versions; "b", "-CD2",
		// "_2" are parts; any other trailing text is the title.
		if c, rest := SplitCode(stem); c != "" && codes[c] >= 2 {
			e.key = "code:" + c
			if lbl, part, ok := codeSuffix(rest, codeRests[c]); ok {
				if lbl != "" {
					e.label = lbl
				}
				e.part = part
				if (lbl != "" || part > 0) && strings.HasSuffix(stem, rest) {
					// "abc00281_2" → "abc00281": the stem names the title.
					e.stem = strings.TrimRight(stem[:len(stem)-len(rest)], " ._-")
				}
			}
			add(e)
			continue
		}
		if s, n, ok := partOf(stem); ok {
			e.stem, e.part = s, n
		} else if m := numSuffixRe.FindStringSubmatch(stem); m != nil && siblingSeries(bases, strings.ToLower(m[1]), label, numSuffixRe) {
			e.stem = m[1]
			e.part, _ = strconv.Atoi(m[2])
		} else if m := letterSuffixRe.FindStringSubmatch(stem); m != nil && letterSiblings(bases, strings.ToLower(m[1])) {
			e.stem = m[1]
			e.part = int(strings.ToLower(m[2])[0]-'a') + 1
		}
		add(e)
	}

	// Merge version groups that share a stem.
	type acc struct {
		stem     string
		versions map[string]*Version
		order    []string
	}
	byStem := map[string]*acc{}
	var stems []string
	for _, k := range keys {
		es := byKey[k]
		sort.SliceStable(es, func(i, j int) bool {
			if es[i].part != es[j].part {
				return es[i].part < es[j].part
			}
			return NaturalLess(es[i].file.Name, es[j].file.Name)
		})
		sk := es[0].key
		a, ok := byStem[sk]
		if !ok {
			a = &acc{stem: es[0].stem, versions: map[string]*Version{}}
			byStem[sk] = a
			stems = append(stems, sk)
		}
		v := &Version{Label: es[0].label}
		for i, e := range es {
			v.Parts = append(v.Parts, Part{File: e.file, No: i + 1})
		}
		a.versions[k] = v
		a.order = append(a.order, k)
	}
	sort.Slice(stems, func(i, j int) bool { return NaturalLess(stems[i], stems[j]) })
	out := make([]Group, 0, len(stems))
	for _, sk := range stems {
		a := byStem[sk]
		g := Group{Stem: a.stem}
		for _, k := range a.order {
			g.Versions = append(g.Versions, *a.versions[k])
		}
		sort.SliceStable(g.Versions, func(i, j int) bool {
			return versionRank(g.Versions[i].Label) > versionRank(g.Versions[j].Label)
		})
		out = append(out, g)
	}
	return out
}

var (
	codeVersionRe = regexp.MustCompile(`(?i)^[-_ ](c|ch|uc|u|leak|uncensored|4k)$`)
	codeLetterRe  = regexp.MustCompile(`(?i)^[-_ ]?([a-h])$`)
	codeNumRe     = regexp.MustCompile(`(?i)^[-_ ]?(?:cd|part|pt|disc)?[-_ ]?(\d{1,2})$`)
)

var codeVersionLabels = map[string]string{"c": "中字", "ch": "中字", "uc": "无码中字", "u": "无码", "leak": "无码", "uncensored": "无码", "4k": "4K"}

// codeSuffix interprets the text after a product code. siblings are the
// lower-cased suffixes of every file with the same code.
func codeSuffix(rest string, siblings []string) (label string, part int, ok bool) {
	r := strings.ToLower(strings.TrimSpace(rest))
	if m := codeVersionRe.FindStringSubmatch(r); m != nil {
		// "-c" next to "-a"/"-b" is the third part, not "Chinese subs".
		if !(m[1] == "c" && (hasSuffix(siblings, "a") || hasSuffix(siblings, "b"))) {
			return codeVersionLabels[m[1]], 0, true
		}
	}
	if m := codeLetterRe.FindStringSubmatch(r); m != nil {
		return "", int(m[1][0]-'a') + 1, true
	}
	if m := codeNumRe.FindStringSubmatch(r); m != nil {
		n, _ := strconv.Atoi(m[1])
		return "", n, true
	}
	return "", 0, true // title text or nothing: the main file
}

func hasSuffix(siblings []string, letter string) bool {
	for _, s := range siblings {
		if strings.Trim(s, "-_ ") == letter {
			return true
		}
	}
	return false
}

// siblingSeries: "X_2" is a part only if "X" or "X_1"/"X_3"… also exists.
func siblingSeries(bases map[string]bool, stem, _ string, _ *regexp.Regexp) bool {
	if bases[stem] {
		return true
	}
	n := 0
	for b := range bases {
		if m := numSuffixRe.FindStringSubmatch(b); m != nil && m[1] == stem {
			n++
		}
	}
	return n >= 2
}

// letterSiblings: "abc-125b" is a part only if "abc-125" or "abc-125a" exists.
func letterSiblings(bases map[string]bool, stem string) bool {
	return bases[stem] || bases[stem+"a"]
}

var resRe = regexp.MustCompile(`(?i)(\d{3,4})p|(4k|uhd|2160)|(8k)`)

// versionRank orders versions best-first (2160p before 1080p; unlabeled last).
func versionRank(label string) int {
	if label == "" {
		return 0
	}
	m := resRe.FindStringSubmatch(label)
	switch {
	case m == nil:
		return 1
	case m[3] != "":
		return 4320
	case m[2] != "":
		return 2160
	default:
		n, _ := strconv.Atoi(m[1])
		return n
	}
}

// NaturalLess compares strings with embedded numbers numerically.
func NaturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		da, db := digitsPrefix(a), digitsPrefix(b)
		if da != "" && db != "" {
			na, _ := strconv.Atoi(strings.TrimLeft(da, "0") + "0")
			nb, _ := strconv.Atoi(strings.TrimLeft(db, "0") + "0")
			if na != nb {
				return na < nb
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func digitsPrefix(s string) string {
	i := 0
	for i < len(s) && i < 9 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
