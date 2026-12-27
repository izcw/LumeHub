package editor

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestClip(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "recording.wav")
	// Two seconds of mono PCM, 8000 Hz.
	data := make([]byte, 44+32000)
	copy(data, "RIFF")
	put := func(offset int, n int) { binary.LittleEndian.PutUint32(data[offset:], uint32(n)) }
	put(4, len(data)-8)
	copy(data[8:], "WAVEfmt ")
	put(16, 16)
	put(20, 1+1<<16)
	put(24, 8000)
	put(28, 16000)
	put(32, 2+16<<16)
	copy(data[36:], "data")
	put(40, len(data)-44)
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dst := filepath.Join(dir, "output.wav")
	for _, c := range []Clip{{}, {-1, 1, false}, {1, 0, false}, {0, 1, true}, {math.NaN(), 1, false}} {
		if err := c.Render(context.Background(), f, dst); !errors.Is(err, os.ErrInvalid) {
			t.Fatal(c, err)
		}
	}
	c := Clip{Start: 0.25, End: 1.25}
	if MediaOutput(filename) == "" {
		if e := c.Render(context.Background(), f, dst); !errors.Is(e, ErrMediaUnavailable) {
			t.Fatal(e)
		}
		t.Log("ffmpeg unavailable. Validated metadata-only fallback")
		return
	}
	if e := c.Render(context.Background(), f, dst); e != nil {
		t.Fatal(e)
	}
	info, err := os.Stat(dst)
	if err != nil || info.Size() < 16044 || info.Size() > 16256 {
		t.Fatalf("expected one second, got %v, %v", info, err)
	}
}

func TestClipAvailability(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, name := range []string{"test.mp4", "s.wav", "p.m3u8", "doc.docx"} {
		if MediaOutput(name) != "" {
			t.Errorf("Unexpected encoder for %s", name)
		}
	}
}
