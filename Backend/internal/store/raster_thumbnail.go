package store

import (
	"bufio"
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	jpegscaled "github.com/m8rge/go-scaled-jpeg"
	"golang.org/x/image/draw"
)

// Upload, edit and on-demand preview share the same decoder. Queue concurrent
// misses instead of rejecting photos based on their dimensions or file size.
var rasterSlot = make(chan struct{}, 1)

func isRasterSource(rel string) bool {
	switch originalBaseExtLower(rel) {
	case ".jpg", ".jpeg", ".jfif", ".png", ".webp", ".heic", ".heif", ".gif", ".bmp", ".tif", ".tiff", ".avif", ".ico", ".svg":
		return true
	}
	return false
}

func acquireRasterSlot(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case rasterSlot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releaseRasterSlot() { <-rasterSlot }

type previewReader struct {
	ctx context.Context
	src io.ReaderAt
}

func (r previewReader) ReadAt(p []byte, off int64) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.ReadAt(p, off)
}

func renderThumbnail(ctx context.Context, src io.ReaderAt, size int64, preview bool, asPNG bool) ([]byte, error) {
	if err := acquireRasterSlot(ctx); err != nil {
		return nil, err
	}
	defer releaseRasterSlot()
	return decodeThumbnail(ctx, src, size, preview, asPNG)
}

// Called with a raster slot. Reading in larger blocks reduces the syscall
// overhead on large photos. A closed tab can also interrupt an in-flight decode.
func decodeThumbnail(ctx context.Context, src io.ReaderAt, size int64, preview bool, asPNG bool) ([]byte, error) {
	if size <= 0 {
		return nil, os.ErrInvalid
	}
	if ctx.Done() != nil {
		src = previewReader{ctx, src}
	}

	// Each pass starts at the header. Even a very large compressed photo need
	// not be copied in full to memory to inspect its format or EXIF data.
	open := func() io.Reader { return bufio.NewReaderSize(io.NewSectionReader(src, 0, size), 64<<10) }
	cfg, format, err := image.DecodeConfig(open())
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, os.ErrInvalid
	}
	long := max(cfg.Width, cfg.Height)
	edge := pickThumbnailMaxEdge(cfg.Width, cfg.Height, size)
	quality := pickJPEGQuality(long, edge)
	if preview {
		edge, quality = 720, 84
	}
	orientation := 1
	var img image.Image
	if format == "jpeg" {
		orientation = readJPEGEXIFOrientation(open())
		// Select the smallest DCT block which still covers the target size.
		scale := min(8, (edge*8+long-1)/long)
		if scale < 8 {
			img, err = jpegscaled.Decode(open(), jpegscaled.DecodeOptions{DCTSizeScaled: scale})
		} else {
			img, err = jpeg.Decode(open())
		}
	} else {
		img, _, err = image.Decode(open())
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := encodeRasterThumbnail(&buf, img, edge, quality, asPNG, orientation); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeRasterThumbnail(dst io.Writer, src image.Image, edge, quality int, asPNG bool, orientation int) error {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || edge <= 0 {
		return os.ErrInvalid
	}
	long := max(w, h)
	if long > edge {
		w = max(1, (w*edge+long/2)/long)
		h = max(1, (h*edge+long/2)/long)
	}
	rgb := image.NewRGBA(image.Rect(0, 0, w, h))
	op := draw.Src
	if opaque, ok := src.(interface{ Opaque() bool }); !asPNG && (!ok || !opaque.Opaque()) {
		draw.Draw(rgb, rgb.Bounds(), image.White, image.Point{}, draw.Src)
		op = draw.Over
	}
	draw.ApproxBiLinear.Scale(rgb, rgb.Bounds(), src, b, op, nil)
	// Rotate only after resizing, avoiding full-resolution RGBA copies.
	rgb = applyEXIFOrientationToImage(rgb, orientation)
	if asPNG {
		return png.Encode(dst, rgb)
	}
	return jpeg.Encode(dst, rgb, &jpeg.Options{Quality: quality})
}

func saveRasterThumbnail(path string, src io.ReaderAt, size int64) error {
	data, err := renderThumbnail(context.Background(), src, size, false, strings.EqualFold(filepath.Ext(path), ".png"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
