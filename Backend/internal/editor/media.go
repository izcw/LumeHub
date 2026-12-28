// Package editor prepares derivatives, published only after a revision check.
package editor

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	ErrMediaUnavailable = errors.New("media encoder unavailable")
	ErrMediaFailed      = errors.New("media processing failed")
	ErrBusy             = errors.New("another media edit is running")
	mediaSlot           = make(chan struct{}, 1)
)

type Clip struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Mute  bool    `json:"mute"`
}
type mediaType struct {
	demuxer, output string
	video           bool
}

// Force a known container, not an uploaded playlist. No external protocols or user-supplied commands.
var mediaTypes = map[string]mediaType{
	".mp4": {"mov", "mp4", true}, ".mov": {"mov", "mp4", true}, ".m4v": {"mov", "mp4", true},
	".mkv": {"matroska", "mp4", true}, ".webm": {"matroska", "mp4", true},
	".avi": {"avi", "mp4", true}, ".wmv": {"asf", "mp4", true}, ".flv": {"flv", "mp4", true},
	".mp3": {"mp3", "mp3", false}, ".wav": {"wav", "wav", false}, ".flac": {"flac", "flac", false},
	".aac": {"aac", "m4a", false}, ".m4a": {"mov", "m4a", false}, ".wma": {"asf", "m4a", false},
	".ogg": {"ogg", "m4a", false}, ".opus": {"ogg", "m4a", false}, ".oga": {"ogg", "m4a", false},
}

// An explicit path lets a service account use a private FFmpeg installation
// without modifying the system PATH. Never search the upload or working directory.
func ffmpegPath() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("LUMEHUB_FFMPEG")); configured != "" {
		if !filepath.IsAbs(configured) {
			return "", ErrMediaUnavailable
		}
		return exec.LookPath(configured)
	}
	if path, err := exec.LookPath("ffmpeg"); err == nil && filepath.IsAbs(path) {
		return path, nil
	}
	var paths []string
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "bin", "ffmpeg"))
	}
	if runtime.GOOS == "linux" {
		paths = append(paths, "/usr/local/bin/ffmpeg", "/usr/bin/ffmpeg", "/opt/ffmpeg/bin/ffmpeg", "/www/server/ffmpeg/bin/ffmpeg")
	}
	for _, candidate := range paths {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}
	return "", ErrMediaUnavailable
}

func SupportsMedia(name string) bool {
	_, ok := mediaTypes[strings.ToLower(filepath.Ext(name))]
	return ok
}

func MediaOutput(name string) string {
	m, ok := mediaTypes[strings.ToLower(filepath.Ext(name))]
	if !ok {
		return ""
	}
	if _, err := ffmpegPath(); err != nil {
		return ""
	}
	return m.output
}
func (c Clip) Render(ctx context.Context, src *os.File, dst string) error {
	m, ok := mediaTypes[strings.ToLower(filepath.Ext(src.Name()))]
	if !ok || filepath.Ext(dst) != "."+m.output || (!m.video && c.Mute) || c.Start < 0 || c.End <= c.Start || math.IsNaN(c.End-c.Start) || math.IsInf(c.End-c.Start, 0) {
		return os.ErrInvalid
	}
	encoder, err := ffmpegPath()
	if err != nil {
		return ErrMediaUnavailable
	}
	select {
	case mediaSlot <- struct{}{}:
		defer func() { <-mediaSlot }()
	default:
		return ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	seconds := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-n", "-protocol_whitelist", "file", "-threads", "2", "-f", m.demuxer,
		"-ss", seconds(c.Start), "-i", src.Name(), "-t", seconds(c.End - c.Start), "-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn"}
	if m.video {
		args = append(args, "-map", "0:V:0", "-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2", "-c:v", "libx264", "-crf", "18", "-preset", "veryfast", "-threads", "2", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
		if c.Mute {
			args = append(args, "-an")
		} else {
			args = append(args, "-map", "0:a:0?", "-c:a", "aac", "-b:a", "192k")
		}
	} else {
		args = append(args, "-vn", "-map", "0:a:0")
		switch m.output {
		case "wav":
			args = append(args, "-c:a", "pcm_s16le")
		case "flac":
			args = append(args, "-c:a", "flac")
		case "mp3":
			args = append(args, "-c:a", "libmp3lame", "-q:a", "2")
		default:
			args = append(args, "-c:a", "aac", "-b:a", "192k")
		}
	}
	args = append(args, "-abort_on", "empty_output", dst)
	if err := exec.CommandContext(ctx, encoder, args...).Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrMediaFailed
	}
	return ctx.Err()
}
