package artwork

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/naming"
)

// FindFFmpeg returns the ffmpeg path, or "" when it is not installed.
func FindFFmpeg() string {
	p, err := exec.LookPath("ffmpeg")
	if err != nil {
		return ""
	}
	return p
}

func (s *Service) ffprobe() string {
	p := filepath.Join(filepath.Dir(s.FFmpeg), "ffprobe")
	if _, err := exec.LookPath(p); err == nil {
		return p
	}
	if p, err := exec.LookPath("ffprobe"); err == nil {
		return p
	}
	return ""
}

// grabFrame takes one frame at ~10% of the video (past intros and logos),
// reading the file over HTTP from OpenList.
func (s *Service) grabFrame(ctx context.Context, path string) ([]byte, error) {
	if s.FFmpeg == "" {
		return nil, errors.New("ffmpeg not installed")
	}
	if naming.IsDiscImage(path) {
		return nil, errors.New("disc images have no frames")
	}
	u := s.Source.FileURL(path, false, "")
	tok, err := s.Source.AuthHeader(ctx)
	if err != nil {
		return nil, err
	}
	headers := "Authorization: " + tok + "\r\n"
	release, err := acquire(ctx, s.heavy)
	if err != nil {
		return nil, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, frameTimeout)
	defer cancel()
	at := 60.0
	if d := s.duration(ctx, u, headers); d > 0 {
		at = d * 0.1
		if at > 900 {
			at = 900
		}
	}
	// Decoding only the next keyframe with one thread keeps a 4K HEVC grab
	// around 280 MB instead of 450 MB, and is faster. Some old files have
	// no usable keyframe flags, so fall back to a normal decode.
	b, err := s.ffmpeg(ctx, headers, u, at, true)
	if err != nil || len(b) == 0 {
		b, err = s.ffmpeg(ctx, headers, u, at, false)
	}
	return b, err
}

func (s *Service) ffmpeg(ctx context.Context, headers, u string, at float64, keyOnly bool) ([]byte, error) {
	args := []string{"-nostdin", "-v", "error", "-threads", "1"}
	if keyOnly {
		args = append(args, "-skip_frame", "nokey")
	}
	args = append(args, "-headers", headers, "-ss", strconv.FormatFloat(at, 'f', 1, 64), "-i", u,
		"-frames:v", "1", "-an", "-sn", "-vf", "scale='min(1280,iw)':-2", "-f", "image2", "-c:v", "mjpeg", "-q:v", "3", "pipe:1")
	var out, stderr bytes.Buffer
	cmd := s.lowPriority(ctx, s.FFmpeg, args...)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil || out.Len() == 0 {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("ffmpeg: %v %s", err, msg)
	}
	return out.Bytes(), nil
}

// lowPriority runs a command under nice so frame grabs yield the CPU to
// OpenList streaming on the same NAS.
func (s *Service) lowPriority(ctx context.Context, name string, args ...string) *exec.Cmd {
	if nice, err := exec.LookPath("nice"); err == nil {
		return exec.CommandContext(ctx, nice, append([]string{"-n", "10", name}, args...)...)
	}
	return exec.CommandContext(ctx, name, args...)
}

func (s *Service) duration(ctx context.Context, u, headers string) float64 {
	probe := s.ffprobe()
	if probe == "" {
		return 0
	}
	out, err := s.lowPriority(ctx, probe, "-v", "error", "-headers", headers,
		"-show_entries", "format=duration", "-of", "default=nw=1:nk=1", u).Output()
	if err != nil {
		return 0
	}
	d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return d
}
