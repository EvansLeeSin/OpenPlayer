package artwork

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// Variant widths served to the app (requests snap up to the next one).
var widths = []int{160, 320, 480, 640, 960, 1280, 1920}

func snap(w int) int {
	if w <= 0 {
		return 0
	}
	for _, x := range widths {
		if w <= x {
			return x
		}
	}
	return 0 // original
}

// ServeHTTP handles GET /api/image/{id}?w=N.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, id int64) {
	rec, err := s.Ensure(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "image not found", http.StatusNotFound)
			return
		}
		http.Error(w, "image unavailable", http.StatusNotFound)
		return
	}
	width, _ := strconv.Atoi(r.URL.Query().Get("w"))
	path, err := s.variant(r.Context(), rec, snap(width))
	if err != nil {
		s.Log.Warn("image variant", "id", id, "err", err)
		http.Error(w, "image unavailable", http.StatusInternalServerError)
		return
	}
	etag := fmt.Sprintf("\"%s-%d\"", rec.CacheKey[:12], snap(width))
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	if rec.Format == "png" {
		w.Header().Set("Content-Type", "image/png")
	} else {
		w.Header().Set("Content-Type", "image/jpeg")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	http.ServeFile(w, r, path)
}

func (s *Service) variant(ctx context.Context, rec *Record, width int) (string, error) {
	orig := s.origPath(rec)
	if width == 0 || width >= rec.Width {
		return orig, nil
	}
	ext := filepath.Ext(orig)
	p := filepath.Join(s.dirOf(rec), "w"+strconv.Itoa(width)+ext)
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	_, err, _ := s.flight.Do("variant:"+p, func() (any, error) {
		s.init()
		release, err := acquire(ctx, s.variants)
		if err != nil {
			return nil, err
		}
		defer release()
		f, err := os.Open(orig)
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		h := rec.Height * width / max(rec.Width, 1)
		return nil, writeImage(p, resize(img, width, h), rec.Format, 82)
	})
	return p, err
}
