package store

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func testGallery(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "categories.json"), []byte(`{"categories":[{"key":"main","subcategories":[{"folderKey":"lab"}]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	return New(dir)
}

func TestLargePhotoThumbnail(t *testing.T) {
	// A large pixel count need not imply a large compressed file, or vice versa.
	// Use sparse padding for the file-size regression, no real photos required.
	for _, tc := range []struct {
		name   string
		w, h   int
		padded bool
	}{
		{"bytes", 900, 650, true}, {"pixels", 8569, 5888, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testGallery(t)
			source := filepath.Join(s.dataDir, "merged.bin")
			f, err := os.Create(source)
			if err != nil {
				t.Fatal(err)
			}
			if err = jpeg.Encode(f, image.NewGray(image.Rect(0, 0, tc.w, tc.h)), nil); err != nil {
				t.Fatal(err)
			}
			if tc.padded {
				if err = f.Truncate(50_064_763); err != nil {
					t.Fatal(err)
				}
			}
			if err = f.Close(); err != nil {
				t.Fatal(err)
			}
			it, err := s.SaveUploadedFileFromLocalPath("lab", "image.jpeg", source)
			if err != nil || it.Thumbnail == "" {
				t.Fatalf("upload: %+v %v", it, err)
			}
			thumb := filepath.Join(s.dataDir, "resource", "lab", it.Thumbnail)
			data, err := os.ReadFile(thumb)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != min(1568, tc.w) {
				t.Fatalf("thumbnail: %+v %v", cfg, err)
			}
			if err = os.Remove(thumb); err != nil {
				t.Fatal(err)
			}
			if rel := s.ItemThumbnailRel("lab", it); rel != PreviewPrefix+it.ID+".jpg" {
				t.Fatal(rel)
			}
			preview, err := s.ItemPreview(context.Background(), "lab", it.ID)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err = jpeg.DecodeConfig(bytes.NewReader(preview))
			if err != nil || cfg.Width != 720 {
				t.Fatalf("preview: %+v %v", cfg, err)
			}
			if _, err = os.Stat(thumb); !os.IsNotExist(err) {
				t.Fatal("on-demand preview modified gallery")
			}
		})
	}
}

func TestThumbTransparencyAndOrientation(t *testing.T) {
	s := testGallery(t)
	var src bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 48, 32))
	img.Set(1, 1, color.White)
	if err := png.Encode(&src, img); err != nil {
		t.Fatal(err)
	}
	it, err := s.SaveUploadedFile("lab", "image.png", bytes.NewReader(src.Bytes()))
	if err != nil || it.Thumbnail == "" {
		t.Fatal(it, err)
	}
	data, err := os.ReadFile(filepath.Join(s.dataDir, "resource", "lab", it.Thumbnail))
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := out.At(0, 0).RGBA(); a != 0 {
		t.Fatal("lost transparency")
	}
	src.Reset()
	if err := jpeg.Encode(&src, img, nil); err != nil {
		t.Fatal(err)
	}
	// EXIF Orientation = 6 (portrait).
	meta := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	photo := append([]byte{0xff, 0xd8}, meta...)
	photo = append(photo, src.Bytes()[2:]...)
	thumb, err := renderThumbnail(context.Background(), bytes.NewReader(photo), int64(len(photo)), true, false)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || cfg.Width != 32 || cfg.Height != 48 {
		t.Fatal(cfg, err)
	}
}
