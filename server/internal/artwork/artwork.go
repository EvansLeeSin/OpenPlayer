// Package artwork downloads, normalises, caches and serves images:
// local files from OpenList, remote URLs (NFO, TMDB) and video frames.
package artwork

import (
	"bytes"
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/buckket/go-blurhash"
	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/singleflight"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/tmdb"
)

// Source is what the service needs from OpenList.
type Source interface {
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	// FileURL + AuthHeader let ffmpeg read videos directly.
	FileURL(path string, public bool, sign string) string
	AuthHeader(ctx context.Context) (string, error)
}

type Service struct {
	DB     *sql.DB
	Dir    string // cache root, e.g. <data>/cache/artwork
	Source Source
	HTTP   *http.Client // remote images (proxy-aware)
	TMDB   *tmdb.Client // nil when no API key
	FFmpeg string       // ffmpeg binary, "" = no frame grabs
	Log    *slog.Logger

	flight singleflight.Group
	once   sync.Once
	wake   chan struct{}
	// Memory is the scarce resource on a small NAS. Full-size image decodes
	// (a 22 MP progressive JPEG needs ~330 MB in Go) and ffmpeg frame grabs
	// (~280 MB for 4K HEVC) share one slot, so they never overlap; poster
	// wall resizes of the ≤2048 px originals run two at a time.
	heavy, variants chan struct{}
}

func (s *Service) init() {
	s.once.Do(func() {
		s.wake = make(chan struct{}, 1)
		s.heavy = make(chan struct{}, 1)
		s.variants = make(chan struct{}, 2)
	})
}

func (s *Service) wakeCh() chan struct{} {
	s.init()
	return s.wake
}

// acquire takes a slot of sem, or fails when ctx ends.
func acquire(ctx context.Context, sem chan struct{}) (func(), error) {
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Record is one artwork row.
type Record struct {
	ID       int64
	Type     string
	Kind     string // source | remote | frame
	Locator  string // without the "#crop=" suffix
	Crop     string
	Status   string
	Format   string
	CacheKey string
	Width    int
	Height   int
	Color    string
	Blurhash string
	Attempts int
	Updated  string
}

const (
	maxOrigin = 2048     // longest side of the cached original
	maxBytes  = 25 << 20 // largest image download
	maxPixels = 50e6     // refuse to decode anything bigger (~7000×7000)
	bigPixels = 8e6      // after decoding more than this, return memory to the OS

	downloadTimeout = 60 * time.Second
	frameTimeout    = 3 * time.Minute // ffprobe + ffmpeg (+ fallback) on a slow NAS
)

var ErrNotFound = errors.New("artwork not found")

func (s *Service) load(ctx context.Context, id int64) (*Record, error) {
	r := &Record{ID: id}
	var format, cacheKey, color, bh sql.NullString
	var w, h sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT type, origin_kind, origin_locator, crop, status, format, cache_key, width, height,
		dominant_color, blurhash, attempts, COALESCE(updated_at,'') FROM artwork WHERE id=?`, id).
		Scan(&r.Type, &r.Kind, &r.Locator, &r.Crop, &r.Status, &format, &cacheKey, &w, &h, &color, &bh, &r.Attempts, &r.Updated)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if i := strings.Index(r.Locator, "#crop="); i >= 0 {
		r.Locator = r.Locator[:i]
	}
	r.Format, r.CacheKey, r.Color, r.Blurhash = format.String, cacheKey.String, color.String, bh.String
	r.Width, r.Height = int(w.Int64), int(h.Int64)
	return r, nil
}

// Ensure makes sure the artwork is cached, fetching it if needed.
func (s *Service) Ensure(ctx context.Context, id int64) (*Record, error) {
	r, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Status == "ok" {
		if _, err := os.Stat(s.origPath(r)); err == nil {
			return r, nil
		}
	}
	if r.Status == "failed" && r.Attempts >= 3 && time.Since(parseTime(r.Updated)) < 24*time.Hour {
		return r, fmt.Errorf("artwork %d failed: giving up for now", id)
	}
	v, err, _ := s.flight.Do(fmt.Sprint("fetch:", id), func() (any, error) {
		return s.fetch(ctx, r)
	})
	if err != nil {
		return r, err
	}
	return v.(*Record), nil
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (s *Service) key(r *Record) string {
	h := sha1.Sum([]byte(r.Kind + "\x00" + r.Locator + "\x00" + r.Crop))
	return hex.EncodeToString(h[:])
}

func (s *Service) dirOf(r *Record) string {
	k := r.CacheKey
	if k == "" {
		k = s.key(r)
	}
	return filepath.Join(s.Dir, k[:2], k)
}

func (s *Service) origPath(r *Record) string {
	ext := "jpg"
	if r.Format == "png" {
		ext = "png"
	}
	return filepath.Join(s.dirOf(r), "orig."+ext)
}

// fetch has no overall deadline: waiting for the heavy slot can take
// minutes while ffmpeg works on other videos. Downloads and ffmpeg get
// their own timeouts once they actually start.
func (s *Service) fetch(ctx context.Context, r *Record) (*Record, error) {
	s.init()
	data, err := s.originBytes(ctx, r)
	if err == nil {
		err = s.process(ctx, r, data)
	}
	if err != nil && ctx.Err() != nil {
		return r, err // shutting down or the request went away: not the image's fault
	}
	if err != nil {
		s.DB.Exec("UPDATE artwork SET status='failed', attempts=attempts+1, error=?, updated_at=? WHERE id=?", trimErr(err), now(), r.ID)
		r.Status = "failed"
		return r, err
	}
	_, err = s.DB.Exec(`UPDATE artwork SET status='ok', attempts=0, error=NULL, format=?, cache_key=?, width=?, height=?,
		dominant_color=?, blurhash=?, updated_at=? WHERE id=?`, r.Format, r.CacheKey, r.Width, r.Height, r.Color, r.Blurhash, now(), r.ID)
	r.Status = "ok"
	return r, err
}

func trimErr(err error) string {
	s := err.Error()
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Service) originBytes(ctx context.Context, r *Record) ([]byte, error) {
	switch r.Kind {
	case "source":
		ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
		defer cancel()
		rc, err := s.Source.Open(ctx, r.Locator)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return readLimit(rc, maxBytes)
	case "remote":
		return s.download(ctx, r.Locator)
	case "frame":
		return s.grabFrame(ctx, r.Locator)
	}
	return nil, fmt.Errorf("unknown artwork kind %q", r.Kind)
}

func readLimit(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("image larger than %d MB", max>>20)
	}
	return b, nil
}

// Some image hosts refuse hot-linking without a matching Referer.
var refererByHost = map[string]string{
	"jdbstatic.com": "https://javdb.com/",
	"javbus.com":    "https://www.javbus.com/",
	"dmm.co.jp":     "https://www.dmm.co.jp/",
}

func (s *Service) download(ctx context.Context, raw string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("bad image url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130 Mobile Safari/537.36")
	req.Header.Set("Accept", "image/avif,image/webp,image/*,*/*;q=0.8")
	for host, ref := range refererByHost {
		if u.Hostname() == host || strings.HasSuffix(u.Hostname(), "."+host) {
			req.Header.Set("Referer", ref)
		}
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: http %d", u.Host, res.StatusCode)
	}
	return readLimit(res.Body, maxBytes)
}

// process decodes, crops, downsizes and writes the cached original.
func (s *Service) process(ctx context.Context, r *Record, data []byte) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("decode image: %w", err)
	}
	pixels := float64(cfg.Width) * float64(cfg.Height)
	if pixels > maxPixels {
		return fmt.Errorf("image too large: %d×%d", cfg.Width, cfg.Height)
	}
	release, err := acquire(ctx, s.heavy)
	if err != nil {
		return err
	}
	defer release()
	if pixels > bigPixels {
		defer debug.FreeOSMemory()
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	data = nil
	if err != nil {
		return fmt.Errorf("decode image: %w", err)
	}
	if r.Crop == "right" {
		img = cropRight(img)
	}
	img = fit(img, maxOrigin)
	r.Width, r.Height = img.Bounds().Dx(), img.Bounds().Dy()
	r.Format = "jpeg"
	if (r.Type == "logo" || r.Type == "clearart") || !opaque(img) {
		r.Format = "png"
	}
	r.CacheKey = s.key(r)
	r.Color = dominant(img)
	r.Blurhash = hash(img)
	dir := s.dirOf(r)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeImage(s.origPath(r), img, r.Format, 90)
}

// cropRight takes the front cover from a landscape package scan
// (back | spine | front): the right part with a ~0.7 aspect ratio.
// Decoded images support SubImage, which crops without copying.
func cropRight(img image.Image) image.Image {
	b := img.Bounds()
	w := int(float64(b.Dy()) * 0.704)
	if w <= 0 || w >= b.Dx() {
		return img
	}
	rect := image.Rect(b.Max.X-w, b.Min.Y, b.Max.X, b.Max.Y)
	if si, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return si.SubImage(rect)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, rect.Min, draw.Src)
	return dst
}

func fit(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return img
	}
	if w >= h {
		h = h * max / w
		w = max
	} else {
		w = w * max / h
		h = max
	}
	return resize(img, w, h)
}

func resize(img image.Image, w, h int) image.Image {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return dst
}

func opaque(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	return true
}

func dominant(img image.Image) string {
	small := resize(img, 16, 16)
	var r, g, b, n uint64
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			c := color.NRGBAModel.Convert(small.At(x, y)).(color.NRGBA)
			if c.A < 128 {
				continue
			}
			r, g, b, n = r+uint64(c.R), g+uint64(c.G), b+uint64(c.B), n+1
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", r/n, g/n, b/n)
}

func hash(img image.Image) string {
	b := img.Bounds()
	w := 32
	h := b.Dy() * 32 / max(b.Dx(), 1)
	if h < 1 {
		h = 1
	}
	small := resize(img, w, h)
	xc, yc := 4, 3
	if h > w {
		xc, yc = 3, 4
	}
	s, err := blurhash.Encode(xc, yc, small)
	if err != nil {
		return ""
	}
	return s
}

func writeImage(path string, img image.Image, format string, quality int) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if format == "png" {
		err = png.Encode(f, img)
	} else {
		err = jpeg.Encode(f, flatten(img), &jpeg.Options{Quality: quality})
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// flatten draws transparent images on black before JPEG encoding.
func flatten(img image.Image) image.Image {
	if opaque(img) {
		return img
	}
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst
}
