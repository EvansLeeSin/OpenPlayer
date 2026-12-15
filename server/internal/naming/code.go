package naming

import (
	"regexp"
	"strings"
)

// StripCode removes copies of the release code from the start of a title:
// some scrapers write "ADN-584 ADN-584 Title". The code is shown separately,
// so "ADN-584 Title" becomes "Title". A title that is only the code is kept.
func StripCode(title, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return title
	}
	// The code, optionally with a version suffix (-C, -UC, _4K …), then a separator.
	re, err := regexp.Compile(`(?i)^\s*[\[(【]?` + codePattern(code) + `(?:[-_ ]?(?:C|UC|U|4K|CH))?[\])】]?(?:[\s:：\-–—_]+|$)`)
	if err != nil {
		return title
	}
	out := title
	for i := 0; i < 3; i++ {
		next := re.ReplaceAllString(out, "")
		if next == out {
			break
		}
		out = next
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return title
	}
	return out
}

// codePattern matches "ADN-584" also as "ADN584", "adn_584" or "ADN 584".
func codePattern(code string) string {
	var b strings.Builder
	for _, r := range code {
		switch {
		case r == '-' || r == '_' || r == ' ':
			b.WriteString(`[-_ ]?`)
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	return b.String()
}
