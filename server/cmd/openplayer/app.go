package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/artwork"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/config"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/library"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/scan"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/store"
	"github.com/EvansLeeSin/OpenPlayer/server/internal/tmdb"
)

// app bundles the long-lived services shared by serve and the CLI.
type app struct {
	cfg     *config.Config
	store   *store.Store
	ol      *openlist.Client
	roots   []library.Root
	art     *artwork.Service
	scanner *scan.Scanner
}

// defaultMemoryLimit is the Go heap target when GOMEMLIMIT is not set.
// Normal use stays far below it; it makes the garbage collector work
// harder (instead of growing) while large images are being decoded.
const defaultMemoryLimit = 256 << 20

func setMemoryLimit() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(defaultMemoryLimit)
	}
}

func openApp(ctx context.Context, cfg *config.Config, log *slog.Logger) (*app, error) {
	setMemoryLimit()
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	ol, err := newOpenList(cfg)
	if err != nil {
		st.Close()
		return nil, err
	}
	srcID, err := library.EnsureOpenListSource(ctx, st.DB)
	if err != nil {
		st.Close()
		return nil, err
	}
	roots, err := library.Sync(ctx, st.DB, srcID, cfg.Libraries)
	if err != nil {
		st.Close()
		return nil, err
	}
	tr, err := proxyTransport(cfg.ArtworkProxy)
	if err != nil {
		st.Close()
		return nil, err
	}
	hc := &http.Client{Timeout: 45 * time.Second, Transport: tr}
	a := &app{cfg: cfg, store: st, ol: ol, roots: roots}
	a.art = &artwork.Service{
		DB: st.DB, Dir: filepath.Join(cfg.DataDir, "cache", "artwork"), Source: ol, HTTP: hc,
		FFmpeg: artwork.FindFFmpeg(), Log: log,
	}
	if cfg.TMDBKey != "" {
		a.art.TMDB = tmdb.New(cfg.TMDBKey, hc)
	}
	a.scanner = &scan.Scanner{
		DB: st.DB, List: scan.Lister(listFunc(ol)), Fetch: ol.Fetch, Log: log,
		Roots: func() []library.Root { return a.roots }, OnDone: a.art.Wake,
	}
	return a, nil
}

func (a *app) Close() { a.store.Close() }

// proxyTransport routes remote artwork and TMDB requests through proxy
// (http://, https:// or socks5://host:port). Without one, the standard
// HTTP(S)_PROXY environment variables apply.
func proxyTransport(proxy string) (*http.Transport, error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
	if proxy == "" {
		return t, nil
	}
	u, err := url.Parse(proxy)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
		return nil, fmt.Errorf("补图代理地址 %q 不对，应该像 http://192.168.1.2:7890 或 socks5://192.168.1.2:7891", proxy)
	}
	t.Proxy = http.ProxyURL(u)
	return t, nil
}

// schedule runs the first scan when the library has never been scanned,
// then every day at cfg.ScanAt.
func (a *app) schedule(ctx context.Context, log *slog.Logger) {
	var done int
	a.store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM scan_job WHERE status='done'").Scan(&done)
	if done == 0 && len(a.roots) > 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		log.Info("首次启动，开始扫描片库")
		_ = a.scanner.Start(0)
	}
	if a.cfg.ScanAt == "" || a.cfg.ScanAt == "off" {
		return
	}
	for {
		next := nextAt(time.Now(), a.cfg.ScanAt)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
			if err := a.scanner.Start(0); err != nil {
				log.Info("定时扫描跳过", "err", err)
			}
		}
	}
}

func nextAt(now time.Time, hhmm string) time.Time {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return now.Add(24 * time.Hour)
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

func pendingArtwork(ctx context.Context, db *sql.DB) int {
	var n int
	db.QueryRowContext(ctx, "SELECT COUNT(*) FROM media_item WHERE art_status='pending' AND status='ok'").Scan(&n)
	return n
}
