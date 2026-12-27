package editor

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"
	"unicode"
)

var (
	ErrArchive   = errors.New("archive is encrypted, corrupt or contains unsupported paths")
	ErrDuplicate = errors.New("duplicate archive path")
)

type Entry struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Size  uint64 `json:"size"`
}
type ArchiveEdit struct {
	// Empty names remove an entry. Unchanged files stay in their original order.
	Changes map[int]string `json:"changes"`
	Add     []string       `json:"add"`
}

func safeName(name string) bool {
	return name != "." && fs.ValidPath(name) && len(name) <= 65535 && !strings.ContainsAny(name, "\\:") && strings.IndexFunc(name, unicode.IsControl) == -1
}

type pathSet map[string]bool // directories have value true
func (seen pathSet) insert(name string, dir bool) error {
	if !safeName(name) {
		return ErrArchive
	}
	key := strings.ToLower(name)
	if prev, ok := seen[key]; ok && (!prev || !dir) {
		return ErrDuplicate
	}
	seen[key] = dir
	for p := path.Dir(key); p != "."; p = path.Dir(p) {
		if prev, ok := seen[p]; ok && !prev {
			return ErrDuplicate
		}
		seen[p] = true
	}
	return nil
}
func openZIP(src *os.File) (*zip.Reader, error) {
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(src, info.Size())
	if err != nil {
		return nil, ErrArchive
	}
	for _, f := range zr.File {
		if f.Flags&1 != 0 || (!f.Mode().IsRegular() && !f.FileInfo().IsDir()) || !safeName(strings.TrimSuffix(f.Name, "/")) {
			return nil, ErrArchive
		}
	}
	return zr, nil
}
func ListZIP(src *os.File) ([]Entry, error) {
	zr, err := openZIP(src)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(zr.File))
	for i, f := range zr.File {
		if !f.FileInfo().IsDir() {
			entries = append(entries, Entry{i, f.Name, f.UncompressedSize64})
		}
	}
	return entries, nil
}

// An addition is only opened for the time it takes to copy it. A large batch
// of multipart uploads can share temporary storage without holding N handles.
type Addition func() (io.ReadCloser, error)

// Copy compressed bytes directly without extracting or inflating any member.
func (edit ArchiveEdit) Render(ctx context.Context, src *os.File, dst string, files []Addition) error {
	if len(edit.Add) != len(files) || (len(edit.Changes) == 0 && len(files) == 0) {
		return os.ErrInvalid
	}
	zr, err := openZIP(src)
	if err != nil {
		return err
	}
	for index := range edit.Changes {
		if index < 0 || index >= len(zr.File) || zr.File[index].FileInfo().IsDir() {
			return os.ErrInvalid
		}
	}
	names := make([]string, len(zr.File))
	seen := pathSet{}
	count := len(files)
	for i, f := range zr.File {
		name := f.Name
		if next, ok := edit.Changes[i]; ok {
			if next == "" {
				continue
			}
			name = next
		}
		dir := f.FileInfo().IsDir()
		key := name
		if dir {
			key = strings.TrimSuffix(key, "/")
		} else {
			count++
		}
		if err := seen.insert(key, dir); err != nil {
			return err
		}
		names[i] = name
	}
	if count == 0 {
		return os.ErrInvalid
	}
	for _, name := range edit.Add {
		if err := seen.insert(name, false); err != nil {
			return err
		}
	}
	return writeZIP(dst, zr.Comment, func(zw *zip.Writer) error {
		for i, f := range zr.File {
			if err := ctx.Err(); err != nil {
				return err
			}
			if names[i] == "" {
				continue
			}
			if names[i] == f.Name {
				if err := zw.Copy(f); err != nil {
					return err
				}
				continue
			}
			header := f.FileHeader
			header.Name = names[i]
			header.NonUTF8 = false
			header.Flags |= 0x800
			// Avoid an old Unicode path record overriding the new name.
			header.Extra = nil
			raw, err := f.OpenRaw()
			if err != nil {
				return err
			}
			w, err := zw.CreateRaw(&header)
			if err != nil {
				return err
			}
			n, err := io.Copy(w, raw)
			if err != nil {
				return err
			}
			if uint64(n) != header.CompressedSize64 {
				return ErrArchive
			}
		}
		for i, open := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			header := &zip.FileHeader{Name: edit.Add[i], Method: zip.Deflate, Modified: time.Now()}
			w, err := zw.CreateHeader(header)
			if err != nil {
				return err
			}
			r, err := open()
			if err != nil {
				return err
			}
			_, err = io.Copy(w, r)
			r.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func writeZIP(dst, comment string, populate func(*zip.Writer) error) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer out.Close()
	zw := zip.NewWriter(out)
	if err := zw.SetComment(comment); err != nil {
		return err
	}
	if err := populate(zw); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return out.Close()
}
