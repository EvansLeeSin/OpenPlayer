package library

import (
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

var pyArgs = func() pinyin.Args {
	a := pinyin.NewArgs()
	a.Style = pinyin.Normal
	a.Fallback = func(r rune, _ pinyin.Args) []string { return []string{string(r)} }
	return a
}()

// Pinyin returns the lower-case full pinyin of s ("飞屋环游记" → "fei wu huan
// you ji"); other characters are kept, lower-cased.
func Pinyin(s string) string {
	var b strings.Builder
	prevHan := false
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			py := pinyin.SinglePinyin(r, pyArgs)
			if len(py) > 0 && py[0] != "" {
				if b.Len() > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(py[0])
				prevHan = true
				continue
			}
		}
		if prevHan && !unicode.IsSpace(r) {
			b.WriteByte(' ')
		}
		prevHan = false
		b.WriteRune(unicode.ToLower(r))
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// Initials returns the first letter of every pinyin syllable or word.
func Initials(py string) string {
	var b strings.Builder
	for _, w := range strings.Fields(py) {
		for _, r := range w {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
				break
			}
		}
	}
	return b.String()
}

// IndexLetter is the A–Z bucket for the index bar ("#" for others).
func IndexLetter(sortPinyin string) string {
	for _, r := range sortPinyin {
		if r >= 'a' && r <= 'z' {
			return string(r - 32)
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return "#"
		}
	}
	return "#"
}

// SearchText builds the lower-case text matched by search.
func SearchText(parts ...string) string {
	var fields []string
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		fields = append(fields, p)
		if py := Pinyin(p); py != p {
			fields = append(fields, strings.ReplaceAll(py, " ", ""), Initials(py))
		}
	}
	return " " + strings.Join(fields, " ") + " "
}
