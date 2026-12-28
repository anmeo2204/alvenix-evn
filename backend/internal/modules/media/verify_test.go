package media

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
)

func checkFormat(t *testing.T, b []byte, name, mime string, want bool) {
	t.Helper()
	f, e := os.CreateTemp(t.TempDir(), "verify")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	_, _ = f.Write(b)
	_, _ = f.Seek(0, 0)
	_, _, e = verify(f, int64(len(b)), name, mime)
	if (e == nil) != want {
		t.Fatalf("%s accepted=%v want=%v err=%v", name, e == nil, want, e)
	}
}
func office(t *testing.T, ext string, extra map[string][]byte, symlink bool) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	main := map[string]string{"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml"}[ext]
	root := map[string]string{"docx": "document", "xlsx": "workbook", "pptx": "presentation"}[ext]
	ct := map[string]string{"docx": "wordprocessingml.document", "xlsx": "spreadsheetml.sheet", "pptx": "presentationml.presentation"}[ext]
	ns := map[string]string{"docx": "wordprocessingml", "xlsx": "spreadsheetml", "pptx": "presentationml"}[ext]
	entries := map[string][]byte{
		"[Content_Types].xml": []byte(fmt.Sprintf(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.%s.main+xml"/></Types>`, main, ct)),
		"_rels/.rels":         []byte(fmt.Sprintf(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="%s"/></Relationships>`, main)),
		main:                  []byte(fmt.Sprintf(`<%s xmlns="http://schemas.openxmlformats.org/%s/2006/main"/>`, root, ns)),
	}
	for k, v := range extra {
		entries[k] = v
	}
	for k, v := range entries {
		h := &zip.FileHeader{Name: k, Method: zip.Deflate}
		if symlink && k == "link" {
			h.SetMode(os.ModeSymlink | 0777)
		}
		f, e := w.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = f.Write(v)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestAllowlistAndSignatures(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.White)
	for _, tc := range []struct {
		ext, mime string
		encode    func(*bytes.Buffer) error
	}{{"png", "image/png", func(b *bytes.Buffer) error { return png.Encode(b, img) }}, {"jpg", "image/jpeg", func(b *bytes.Buffer) error { return jpeg.Encode(b, img, nil) }}, {"gif", "image/gif", func(b *bytes.Buffer) error { return gif.Encode(b, img, nil) }}} {
		t.Run(tc.ext, func(t *testing.T) {
			var b bytes.Buffer
			if e := tc.encode(&b); e != nil {
				t.Fatal(e)
			}
			checkFormat(t, b.Bytes(), "x."+tc.ext, tc.mime, true)
			checkFormat(t, b.Bytes()[:10], "x."+tc.ext, tc.mime, false)
			checkFormat(t, []byte("fake"), "x."+tc.ext, tc.mime, false)
		})
	}
	// Real lossless 1x1 WebP fixture.
	webp, e := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if e != nil {
		t.Fatal(e)
	}
	checkFormat(t, webp, "x.webp", "image/webp", true)
	checkFormat(t, []byte("hello UTF-8 世界\n"), "x.txt", "text/plain; charset=utf-8", true)
	checkFormat(t, []byte{255, 0}, "x.txt", "text/plain", false)
	checkFormat(t, []byte("hello"), "x.txt", "application/pdf", false)
	checkFormat(t, []byte("hello"), "x.exe", "text/plain", false)
	checkFormat(t, []byte("hello"), "x.png", "image/png", false)
	body := "%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"
	pdf := fmt.Sprintf("%sxref\n0 2\n0000000000 65535 f\n0000000009 00000 n\ntrailer\n<< /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", body, len(body))
	checkFormat(t, []byte(pdf), "x.pdf", "application/pdf", true)
	checkFormat(t, []byte("%PDF-1.7\n%%EOF"), "x.pdf", "application/pdf", false)
	for _, ext := range []string{"docx", "xlsx", "pptx"} {
		mime := map[string]string{"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation"}[ext]
		checkFormat(t, office(t, ext, nil, false), "x."+ext, mime, true)
	}
}
func TestZIPResourceAndStructureLimits(t *testing.T) {
	mime := "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	for _, tc := range []struct {
		name  string
		extra map[string][]byte
		link  bool
	}{{"traversal", map[string][]byte{"../evil": []byte("x")}, false}, {"absolute", map[string][]byte{"/evil": []byte("x")}, false}, {"backslash", map[string][]byte{"a\\evil": []byte("x")}, false}, {"symlink", map[string][]byte{"link": []byte("target")}, true}, {"ratio", map[string][]byte{"bomb": bytes.Repeat([]byte("0"), 100000)}, false}, {"macro", map[string][]byte{"word/vbaProject.bin": []byte("macro")}, false}, {"bad XML", map[string][]byte{"word/document.xml": []byte("<document>")}, false}, {"wrong type", map[string][]byte{"[Content_Types].xml": []byte("<Types/>")}, false}} {
		t.Run(tc.name, func(t *testing.T) { checkFormat(t, office(t, "docx", tc.extra, tc.link), "x.docx", mime, false) })
	}
	extra := map[string][]byte{}
	for i := 0; i < MaxZIPEntries; i++ {
		extra[fmt.Sprintf("f%d", i)] = []byte("x")
	}
	checkFormat(t, office(t, "docx", extra, false), "x.docx", mime, false)
	checkFormat(t, office(t, "xlsx", nil, false), "x.docx", mime, false)
	// Oversized metadata is rejected before allocation/decompression.
	b := office(t, "docx", nil, false)
	at := bytes.Index(b, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint32(b[at+24:at+28], uint32(MaxZIPBytes+1))
	checkFormat(t, b, "x.docx", mime, false)
}
func TestImageDimensionLimits(t *testing.T) {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	data := b.Bytes()
	binary.BigEndian.PutUint32(data[16:20], MaxImageDimension+1)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	checkFormat(t, data, "large.png", "image/png", false)
	if dimensions(10000, 10000) || dimensions(0, 10) {
		t.Fatal("pixel bound")
	}
}
func TestSafeName(t *testing.T) {
	if safeName("../private/hello\x00.txt") != "hello.txt" || safeName(strings.Repeat("a", 256)) != "" {
		t.Fatal("unsafe display name")
	}
}

// These readers reject oversized read requests, independently of the fixture's
// length. They exercise actual scanner buffer boundaries without whole-file reads.
type windowReaderAt struct {
	*bytes.Reader
	max int
}

func (r *windowReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if len(p) > r.max {
		return 0, fmt.Errorf("unbounded ReaderAt request: %d", len(p))
	}
	return r.Reader.ReadAt(p, off)
}

type windowReader struct {
	input *strings.Reader
	max   int
}

func (r *windowReader) Read(p []byte) (int, error) {
	if len(p) > r.max {
		return 0, fmt.Errorf("unbounded read: %d", len(p))
	}
	return r.input.Read(p)
}
func TestStreamingTextBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		valid      bool
	}{
		{"multibyte across buffer", strings.Repeat("a", (32<<10)-1) + "世界\uFFFD\n" + strings.Repeat("b", 100000), true},
		{"incomplete multibyte", strings.Repeat("a", (32<<10)-1) + "\xe4\xb8", false},
		{"invalid continuation", strings.Repeat("a", (32<<10)-1) + "\xe4A", false},
		{"late NUL", strings.Repeat("a", 100000) + "\x00", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyText(&windowReader{input: strings.NewReader(tc.text), max: 32 << 10})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}
func TestStreamingPDFWindows(t *testing.T) {
	body := "%PDF-1.7\n" + strings.Repeat(" ", (32<<10)-len("%PDF-1.7\n")-3) + "/Catalog\n" + strings.Repeat(" ", 100000)
	// /Root and /XRef lie far from the file tail; the xref stream header and
	// numeric trailer must still be validated without retaining that region.
	offset := len(body)
	body += "12 0 obj\n<< /Type /XRef /Root 1 0 R >>\nstream\n" + strings.Repeat("x", 100000) + "\nendstream\nendobj\n"
	pdf := fmt.Sprintf("%sstartxref\n%d\n%%%%EOF%s", body, offset, strings.Repeat(" \t\n", 40000))
	read := func(data string) error {
		return verifyPDF(&windowReaderAt{Reader: bytes.NewReader([]byte(data)), max: 32 << 10}, int64(len(data)))
	}
	if err := read(pdf); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(pdf, "/XRef", "/Nope", 1), strings.Replace(pdf, "/Root", "/Nope", 1), strings.Replace(pdf, "/Catalog", "/Missing", 1), strings.Replace(pdf, fmt.Sprintf("startxref\n%d", offset), "startxref\n9223372036854775808", 1), pdf + "junk"} {
		if err := read(bad); err == nil {
			t.Fatal("invalid PDF accepted")
		}
	}
}
func TestStreamingOfficeChecksCRCAndSize(t *testing.T) {
	mime := "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	for _, filename := range []string{"word/document.xml", "payload.bin"} {
		t.Run(filename, func(t *testing.T) {
			data := office(t, "docx", map[string][]byte{"payload.bin": []byte("binary payload")}, false)
			for at := 0; at+46 < len(data); {
				next := bytes.Index(data[at:], []byte{'P', 'K', 1, 2})
				if next < 0 {
					t.Fatal("central entry not found")
				}
				at += next
				nameLen := int(binary.LittleEndian.Uint16(data[at+28 : at+30]))
				if string(data[at+46:at+46+nameLen]) == filename {
					data[at+16] ^= 1
					break
				}
				at += 46 + nameLen
			}
			checkFormat(t, data, "x.docx", mime, false)
		})
	}
	// The CRC is reached even for an entry at the advertised size boundary.
	data := office(t, "docx", nil, false)
	at := bytes.Index(data, []byte{'P', 'K', 1, 2})
	n := binary.LittleEndian.Uint32(data[at+24 : at+28])
	binary.LittleEndian.PutUint32(data[at+24:at+28], n-1)
	checkFormat(t, data, "x.docx", mime, false)
}
func TestXMLTokenMemoryBound(t *testing.T) {
	input := strings.NewReader("<root>" + strings.Repeat("text", MaxXMLTokenBytes) + "</root>")
	budget := &xmlTokenReader{input: input}
	decoder := xml.NewDecoder(budget)
	for {
		budget.remaining = MaxXMLTokenBytes
		_, err := decoder.Token()
		if err == nil {
			continue
		}
		if err == io.EOF {
			t.Fatal("unbounded XML token accepted")
		}
		break
	}
	// A large document made of small tokens remains streamable.
	input = strings.NewReader("<root>" + strings.Repeat("<item>value</item>", 20000) + "</root>")
	budget = &xmlTokenReader{input: input}
	decoder = xml.NewDecoder(budget)
	for {
		budget.remaining = MaxXMLTokenBytes
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}
