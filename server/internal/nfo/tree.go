package nfo

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

type node struct {
	name     string
	attrs    map[string]string
	buf      strings.Builder
	children []*node
}

func (n *node) text() string { return strings.TrimSpace(n.buf.String()) }

func (n *node) attr(k string) string { return n.attrs[k] }

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// parseTree reads every top-level element. Text after the last root (Kodi
// allows a trailing scraper URL) and malformed tails are ignored as long as
// at least one root parsed.
func parseTree(s string) ([]*node, error) {
	if !strings.Contains(s, "<") {
		return nil, ErrNotNFO
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	// Text is already UTF-8; ignore whatever the declaration claims.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }

	var roots []*node
	var stack []*node
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) || len(roots) > 0 || len(stack) > 0 {
				break
			}
			return nil, ErrNotNFO
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: strings.ToLower(t.Name.Local), attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[strings.ToLower(a.Name.Local)] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.children = append(p.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				roots = append(roots, n)
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].buf.Write(t)
			}
		}
	}
	// Unclosed root (truncated file): keep what we have.
	if len(roots) == 0 && len(stack) > 0 {
		roots = append(roots, stack[0])
	}
	if len(roots) == 0 {
		return nil, ErrNotNFO
	}
	return roots, nil
}

func utf8Valid(b []byte) bool { return utf8.Valid(b) }

func decodeGB18030(b []byte) (string, error) {
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b)
	return string(out), err
}

func decodeUTF16(b []byte) (string, error) {
	out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(b)
	return string(out), err
}
