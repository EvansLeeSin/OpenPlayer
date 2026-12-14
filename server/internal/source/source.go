// Package source defines the plug-in contract every media source implements.
// Phase 1: openlist (Indexed). Phase 2: rule-based sites (Live).
package source

import (
	"context"
	"io"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/domain"
)

// CatalogMode says how a source's catalogue reaches the app.
type CatalogMode string

const (
	// Indexed sources are scanned into the local library (OpenList).
	Indexed CatalogMode = "indexed"
	// Live sources are browsed on demand with a TTL cache (phase 2 sites).
	Live CatalogMode = "live"
)

type Capabilities struct {
	Mode       CatalogMode `json:"mode"`
	Search     bool        `json:"search"`
	Categories bool        `json:"categories"`
}

type Source interface {
	ID() string
	Type() string
	Capabilities() Capabilities
}

// Resolver turns stored locators into playable URLs at play time.
type Resolver interface {
	Resolve(ctx context.Context, locators []string) (*domain.PlayInfo, error)
}

// ArtworkFetcher downloads an image by locator (auth, Referer… are the
// source's business).
type ArtworkFetcher interface {
	FetchArtwork(ctx context.Context, locator string) (io.ReadCloser, string, error)
}
