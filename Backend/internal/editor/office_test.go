package editor

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestOfficeSharedStrings(t *testing.T) {
	dir := t.TempDir()
	src, err := os.Create(filepath.Join(dir, "table.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	z := zip.NewWriter(src)
	const head = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`
	const formula = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><c><f>SUM(B2:B4)</f><v>7</v></c></worksheet>`
	body := head
	for i := 0; i < 88; i++ {
		body += "<si><t>文字 &amp; " + strconv.Itoa(i) + "</t></si>"
	}
	body += "</sst>"
	for name, v := range map[string]string{"xl/sharedStrings.xml": body, "xl/worksheets/sheet1.xml": formula, "xl/styles.xml": "unused"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := ReadOffice(ctx, src, "", "")
	if err != nil || p.Next == "" || len(p.Runs) != 60 {
		t.Fatal(err, p)
	}
	p2, err := ReadOffice(ctx, src, p.Next, "")
	if err != nil || p2.Next != "" || len(p2.Runs) != 28 || p2.Runs[0].Text != "文字 & 60" {
		t.Fatal(err, p2)
	}
	found, err := ReadOffice(ctx, src, "", "& 63")
	if err != nil || len(found.Runs) != 1 || found.Runs[0].ID != p2.Runs[3].ID {
		t.Fatal(err, found)
	}
	dst := filepath.Join(dir, "edited.xlsx")
	edit := OfficeEdit{Changes: map[string]string{p.Runs[0].ID: "标题 <new> & test", found.Runs[0].ID: "末组"}}
	if err := edit.Render(ctx, src, dst); err != nil {
		t.Fatal(err)
	}
	check, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	wantXML := strings.Replace(strings.Replace(body, "文字 &amp; 0", "标题 &lt;new&gt; &amp; test", 1), "文字 &amp; 63", "末组", 1)
	for part, want := range map[string]string{"xl/sharedStrings.xml": wantXML, "xl/worksheets/sheet1.xml": formula, "xl/styles.xml": "unused"} {
		r, err := check.Open(part)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(r)
		r.Close()
		if err != nil || string(raw) != want {
			t.Fatalf("Unexpected modification in %s: %v", part, err)
		}
	}
	bad := OfficeEdit{Changes: map[string]string{"0.0": "fake"}}
	if err := bad.Render(ctx, src, filepath.Join(dir, "bad.xlsx")); err == nil {
		t.Fatal("non-text offset accepted")
	}
}
