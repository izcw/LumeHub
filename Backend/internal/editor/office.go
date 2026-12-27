package editor

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var ErrOffice = errors.New("unsupported Office document")

type OfficeRun struct {
	ID   string `json:"id"`
	Part string `json:"part"`
	Text string `json:"text"`
}

type OfficePage struct {
	Runs []OfficeRun `json:"runs"`
	Next string      `json:"next,omitempty"`
}

type OfficeEdit struct {
	Changes map[string]string `json:"changes"`
}

func IsOffice(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".docx", ".pptx", ".xlsx":
		return true
	}
	return false
}

func officePart(ext, path string) bool {
	numbered := func(prefix string) bool {
		if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, ".xml") {
			return false
		}
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path, prefix), ".xml"))
		return err == nil && n > 0
	}
	switch ext {
	case ".docx":
		return path == "word/document.xml"
	case ".pptx":
		return numbered("ppt/slides/slide")
	case ".xlsx":
		return path == "xl/sharedStrings.xml" || numbered("xl/worksheets/sheet")
	}
	return false
}

func officeArchive(src *os.File) (*zip.Reader, string, error) {
	ext := strings.ToLower(filepath.Ext(src.Name()))
	z, err := openZIP(src)
	if err != nil {
		return nil, "", ErrOffice
	}
	found := false
	for _, f := range z.File {
		if strings.HasPrefix(strings.ToLower(f.Name), "_xmlsignatures/") {
			return nil, "", ErrOffice
		}
		if officePart(ext, f.Name) {
			found = true
		}
	}
	if !found {
		return nil, "", ErrOffice
	}
	return z, ext, nil
}

func officeTextElement(n xml.Name) bool {
	if n.Local != "t" {
		return false
	}
	// Only literal Word, DrawingML and spreadsheet text. Leave formulas, cached values,
	// attributes, field instructions, and embedded content byte-for-byte unchanged.
	switch n.Space {
	case "http://schemas.openxmlformats.org/wordprocessingml/2006/main",
		"http://schemas.openxmlformats.org/drawingml/2006/main",
		"http://schemas.openxmlformats.org/spreadsheetml/2006/main",
		"http://purl.oclc.org/ooxml/wordprocessingml/main",
		"http://purl.oclc.org/ooxml/drawingml/main",
		"http://purl.oclc.org/ooxml/spreadsheetml/main":
		return true
	}
	return false
}

// Copy untouched XML tokens verbatim. Re-encoding the whole tree would lose
// namespace prefixes and can break styles or formulas. ZIP parts stay streams.
func walkOfficeText(ctx context.Context, f *zip.File, out io.Writer, visit func(int64, string) (*string, error)) error {
	file, err := f.Open()
	if err != nil {
		return ErrOffice
	}
	defer file.Close()
	var raw bytes.Buffer
	var input io.Reader = file
	if out != nil {
		input = io.TeeReader(input, &raw)
	}
	d := xml.NewDecoder(input)
	text := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		pos := d.InputOffset()
		token, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return ErrOffice
		}
		var replacement *string
		switch t := token.(type) {
		case xml.StartElement:
			text = officeTextElement(t.Name)
		case xml.EndElement:
			text = false
		case xml.CharData:
			if text && len(t) > 0 {
				replacement, err = visit(pos, string(t))
				if err != nil {
					return err
				}
			}
		}
		if out != nil {
			n := d.InputOffset() - pos
			if n < 0 || n > int64(raw.Len()) {
				return ErrOffice
			}
			chunk := raw.Next(int(n))
			if replacement == nil {
				if _, err := out.Write(chunk); err != nil {
					return err
				}
			} else if err := xml.EscapeText(out, []byte(*replacement)); err != nil {
				return err
			}
		}
	}
}

// IDs reference an XML text token in the current revision, never a filesystem path.
func runPosition(id string) (int, int64, error) {
	a, b, ok := strings.Cut(id, ".")
	index, ie := strconv.Atoi(a)
	pos, pe := strconv.ParseInt(b, 10, 64)
	if !ok || ie != nil || pe != nil || index < 0 || pos < 0 {
		return 0, 0, os.ErrInvalid
	}
	return index, pos, nil
}
func runKey(index int, pos int64) string {
	return strconv.Itoa(index) + "." + strconv.FormatInt(pos, 10)
}

func ReadOffice(ctx context.Context, src *os.File, cursor, search string) (*OfficePage, error) {
	z, ext, err := officeArchive(src)
	if err != nil {
		return nil, err
	}
	start, offset := 0, int64(0)
	if cursor != "" {
		start, offset, err = runPosition(cursor)
		if err != nil || start >= len(z.File) {
			return nil, os.ErrInvalid
		}
	}
	term := strings.ToLower(strings.TrimSpace(search))
	page := &OfficePage{Runs: []OfficeRun{}}
	filled := errors.New("page ready")
	for i := start; i < len(z.File); i++ {
		f := z.File[i]
		if !officePart(ext, f.Name) {
			continue
		}
		err = walkOfficeText(ctx, f, nil, func(pos int64, value string) (*string, error) {
			if (i == start && pos < offset) || (term != "" && !strings.Contains(strings.ToLower(value), term)) {
				return nil, nil
			}
			if len(page.Runs) == 60 {
				page.Next = runKey(i, pos)
				return nil, filled
			}
			page.Runs = append(page.Runs, OfficeRun{runKey(i, pos), f.Name, value})
			return nil, nil
		})
		if err == filled {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return page, nil
}
func (edit OfficeEdit) Render(ctx context.Context, src *os.File, dst string) error {
	if len(edit.Changes) == 0 {
		return os.ErrInvalid
	}
	z, ext, err := officeArchive(src)
	if err != nil {
		return err
	}
	touched := map[int]bool{}
	for key := range edit.Changes {
		i, _, err := runPosition(key)
		if err != nil || i >= len(z.File) || !officePart(ext, z.File[i].Name) {
			return os.ErrInvalid
		}
		touched[i] = true
	}
	return writeZIP(dst, z.Comment, func(w *zip.Writer) error {
		applied := 0
		for i, f := range z.File {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !touched[i] {
				if err := w.Copy(f); err != nil {
					return err
				}
				continue
			}
			header := f.FileHeader
			header.Extra = nil
			header.Method = zip.Deflate
			part, err := w.CreateHeader(&header)
			if err != nil {
				return err
			}
			if err = walkOfficeText(ctx, f, part, func(pos int64, _ string) (*string, error) {
				if value, found := edit.Changes[runKey(i, pos)]; found {
					applied++
					return &value, nil
				}
				return nil, nil
			}); err != nil {
				return err
			}
		}
		if applied != len(edit.Changes) {
			return os.ErrInvalid
		}
		return nil
	})
}
