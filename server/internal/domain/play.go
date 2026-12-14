// Package domain holds source-neutral types shared by API, library and sources.
package domain

import "time"

// StreamKind tells the player how to open a URL.
type StreamKind string

const (
	StreamDirect StreamKind = "direct" // progressive file (mkv, mp4, avi…)
	StreamHLS    StreamKind = "hls"
)

// ProxyMode says whether the app talks to the origin directly.
type ProxyMode string

const (
	ProxyNone  ProxyMode = "none"  // app fetches URL itself (default, LAN)
	ProxyRelay ProxyMode = "relay" // server relays the stream (phase 2 fallback)
)

type Subtitle struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Lang   string `json:"lang,omitempty"`
	Format string `json:"format,omitempty"`
}

// PlayPart is one file of a play source; multi-part titles have several.
type PlayPart struct {
	URL       string     `json:"url"`
	Title     string     `json:"title"`
	Size      int64      `json:"size,omitempty"`
	Subtitles []Subtitle `json:"subtitles,omitempty"`
}

// PlayInfo is produced by a Source's Resolver at play time. Libraries only
// store locators; URLs are never persisted.
type PlayInfo struct {
	Kind      StreamKind        `json:"kind"`
	Parts     []PlayPart        `json:"parts"`
	Headers   map[string]string `json:"headers,omitempty"`
	ProxyMode ProxyMode         `json:"proxyMode"`
	ExpiresAt *time.Time        `json:"expiresAt,omitempty"`
}
