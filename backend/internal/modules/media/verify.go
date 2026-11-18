package media

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"mime"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

const MaxImageDimension = 10000
const MaxImagePixels = 40000000
const MaxZIPEntries = 256
const MaxZIPBytes uint64 = 64 << 20
const MaxZIPRatio uint64 = 100

// XML token work is bounded separately from the total uncompressed ZIP size.
const MaxXMLTokenBytes = 64 << 10

var invalid = errors.New("invalid media format")

func verify(f *os.File, size int64, name, declared string) (string, string, error) {
	ext := strings.ToLower(path.Ext(name))
	declared, _, err := mime.ParseMediaType(declared)
	if err != nil {
		return "", "", invalid
	}
	allowed := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".pdf": "application/pdf", ".txt": "text/plain", ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation"}
	expected, ok := allowed[ext]
	if !ok || expected != declared {
		return "", "", invalid
	}
	if strings.HasPrefix(expected, "image/") {
		if ext == ".webp" {
			h := make([]byte, 12)
			if _, e := f.ReadAt(h, 0); e != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WEBP" || int64(binary.LittleEndian.Uint32(h[4:8]))+8 != size {
				return "", "", invalid
			}
		}
		cfg, format, e := image.DecodeConfig(f)
		if e != nil || !dimensions(cfg.Width, cfg.Height) || "image/"+format != expected {
			return "", "", invalid
		}
		if _, e = f.Seek(0, 0); e != nil {
			return "", "", e
		}
		if _, _, e = image.Decode(f); e != nil {
			return "", "", invalid
		}

		return expected, "image", nil
	}
	if expected == "application/pdf" {
		if err := verifyPDF(f, size); err != nil {
			return "", "", err
		}

		return expected, "pdf", nil
	}
	if ext == ".txt" {
		if err := verifyText(io.NewSectionReader(f, 0, size)); err != nil {
			return "", "", err
		}

		return expected, "document", nil
	}
	if err := verifyOffice(f, size, ext); err != nil {
		return "", "", err
	}
	return expected, "document", nil
}
func dimensions(w, h int) bool {
	return w > 0 && h > 0 && w <= MaxImageDimension && h <= MaxImageDimension && int64(w)*int64(h) <= MaxImagePixels
}
func verifyOffice(f *os.File, size int64, ext string) error {
	z, e := zip.NewReader(f, size)
	if e != nil || len(z.File) == 0 || len(z.File) > MaxZIPEntries {
		return invalid
	}
	main := map[string]string{".docx": "word/document.xml", ".xlsx": "xl/workbook.xml", ".pptx": "ppt/presentation.xml"}[ext]
	contentType := map[string]string{".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml", ".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"}[ext]
	seen := map[string]bool{}
	var total uint64
	hasType := false
	hasMain := false
	hasRels := false
	for _, entry := range z.File {
		n := entry.Name
		if n == "" || strings.Contains(n, "\\") || strings.HasPrefix(n, "/") || strings.Contains(n, ":") || entry.Mode()&os.ModeSymlink != 0 || path.Clean(n) != strings.TrimSuffix(n, "/") || n == ".." || strings.HasPrefix(n, "../") || seen[n] {
			return invalid
		}
		seen[n] = true
		if entry.FileInfo().IsDir() {
			continue
		}
		if entry.UncompressedSize64 > MaxZIPBytes-total || entry.UncompressedSize64 > max(uint64(1), entry.CompressedSize64)*MaxZIPRatio {
			return invalid
		}
		total += entry.UncompressedSize64
		r, e := entry.Open()
		if e != nil {
			return invalid
		}
		// Decode directly from the decompressor. The extra byte detects a
		// dishonest size; reaching the ZIP reader's EOF also checks its CRC.
		limited := &io.LimitedReader{R: r, N: int64(entry.UncompressedSize64) + 1}
		entryErr := func() error {
			defer r.Close()

			if strings.HasSuffix(strings.ToLower(n), "vbaproject.bin") {
				return invalid
			}
			if strings.HasSuffix(n, ".xml") || strings.HasSuffix(n, ".rels") {
				budget := &xmlTokenReader{input: limited}
				d := xml.NewDecoder(budget)
				root := xml.Name{}
				depth := 0
				roots := 0
				officeRelationship := false
				for {
					budget.remaining = MaxXMLTokenBytes
					before := d.InputOffset()
					token, e := d.Token()
					if d.InputOffset()-before > MaxXMLTokenBytes {
						return invalid
					}
					if e == io.EOF {
						break
					}
					if e != nil {
						return invalid
					}
					if _, ok := token.(xml.EndElement); ok {
						depth--
					}
					if start, ok := token.(xml.StartElement); ok {
						if depth == 0 {
							roots++
							root = start.Name
						}
						depth++
						if depth > 256 || roots > 1 {
							return invalid
						}
						if n == "_rels/.rels" && start.Name.Local == "Relationship" {
							var target, typ, mode string
							for _, a := range start.Attr {
								switch a.Name.Local {
								case "Target":
									target = strings.TrimPrefix(a.Value, "/")
								case "Type":
									typ = a.Value
								case "TargetMode":
									mode = a.Value
								}
							}
							if target == main && strings.HasSuffix(typ, "/officeDocument") && mode != "External" {
								officeRelationship = true
							}
						}
						if n == "[Content_Types].xml" && start.Name.Local == "Override" {
							var part, ct string
							for _, a := range start.Attr {
								if a.Name.Local == "PartName" {
									part = a.Value
								}
								if a.Name.Local == "ContentType" {
									ct = a.Value
								}
							}
							if part == "/"+main && ct == contentType {
								hasType = true
							}
						}
					}
				}
				if roots != 1 {
					return invalid
				}
				if n == "[Content_Types].xml" && (root.Local != "Types" || root.Space != "http://schemas.openxmlformats.org/package/2006/content-types") {
					return invalid
				}
				if n == main {
					expected := map[string]string{".docx": "document", ".xlsx": "workbook", ".pptx": "presentation"}[ext]
					ns := map[string]string{".docx": "wordprocessingml", ".xlsx": "spreadsheetml", ".pptx": "presentationml"}[ext]
					hasMain = root.Local == expected && (root.Space == "http://schemas.openxmlformats.org/"+ns+"/2006/main" || root.Space == "http://purl.oclc.org/ooxml/"+ns+"/main")
				}
				if n == "_rels/.rels" {
					hasRels = root.Local == "Relationships" && root.Space == "http://schemas.openxmlformats.org/package/2006/relationships" && officeRelationship
				}
			}
			if _, err := io.Copy(io.Discard, limited); err != nil {
				return invalid
			}
			if int64(entry.UncompressedSize64)+1-limited.N != int64(entry.UncompressedSize64) {
				return invalid
			}
			return nil
		}()
		if entryErr != nil {
			return entryErr
		}
	}
	if !hasMain || !hasType || !hasRels {
		return invalid
	}
	return nil
}

// verifyText validates UTF-8 across buffer boundaries, retaining only the reader's
// fixed buffer and the current rune. A literal U+FFFD remains valid UTF-8.
func verifyText(input io.Reader) error {
	reader := bufio.NewReaderSize(input, 32<<10)
	for {
		r, n, err := reader.ReadRune()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return invalid
		}
		if r == utf8.RuneError && n == 1 || r < 32 && r != '\n' && r != '\r' && r != '\t' {
			return invalid
		}
	}
}

// verifyPDF scans the spool with a fixed-size buffered reader. It retains only
// marker offsets, a nine-byte rolling window and the last non-space position.
// Header/xref probes use ReaderAt and the numeric trailer is parsed incrementally.
func verifyPDF(input io.ReaderAt, size int64) error {
	var header [9]byte
	if _, err := input.ReadAt(header[:], 0); err != nil || !regexp.MustCompile(`^%PDF-[12]\.[0-9][\r\n]`).Match(header[:]) {
		return invalid
	}
	reader := bufio.NewReaderSize(io.NewSectionReader(input, 0, size), 32<<10)
	var window [9]byte
	used := 0
	var position, end int64
	markers := []string{"startxref", "/Root", "/Catalog", "/XRef"}
	offsets := []int64{-1, -1, -1, -1}
	for {
		r, n, err := reader.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalid
		}
		position += int64(n)
		if !unicode.IsSpace(r) {
			end = position
		}
		if r > 127 {
			used = 0
			continue
		}
		if used == len(window) {
			copy(window[:], window[1:])
			used--
		}
		window[used] = byte(r)
		used++
		for i, marker := range markers {
			if bytes.HasSuffix(window[:used], []byte(marker)) {
				offsets[i] = position - int64(len(marker))
			}
		}
	}
	var eof [5]byte
	if end < 5 {
		return invalid
	}
	if _, err := input.ReadAt(eof[:], end-5); err != nil || string(eof[:]) != "%%EOF" {
		return invalid
	}
	marker := offsets[0]
	if marker < 0 || marker+9 > end-5 {
		return invalid
	}
	offset, err := pdfOffset(io.NewSectionReader(input, marker+9, end-5-marker-9))
	if err != nil || offset < 8 || offset >= marker {
		return invalid
	}
	var prefix [4]byte
	if _, err := input.ReadAt(prefix[:], offset); err != nil {
		return invalid
	}
	if string(prefix[:]) != "xref" {
		object := regexp.MustCompile(`^[0-9]+ [0-9]+ obj`)
		if !object.MatchReader(bufio.NewReader(io.NewSectionReader(input, offset, marker-offset))) || offsets[3] < offset || offsets[3] >= marker {
			return invalid
		}
	}
	if offsets[1] < 0 || offsets[1] >= marker || offsets[2] < 0 || offsets[2] >= marker {
		return invalid
	}
	return nil
}
func pdfOffset(input io.Reader) (int64, error) {
	reader := bufio.NewReader(input)
	var value int64
	started, digits, ended := false, false, false
	for {
		r, _, err := reader.ReadRune()
		if err == io.EOF {
			if !digits {
				return 0, invalid
			}
			return value, nil
		}
		if err != nil {
			return 0, invalid
		}
		if unicode.IsSpace(r) {
			if digits {
				ended = true
			} else if started {
				return 0, invalid
			}
			continue
		}
		if ended {
			return 0, invalid
		}
		if !started && r == '+' {
			started = true
			continue
		}
		started = true
		if r < '0' || r > '9' {
			return 0, invalid
		}
		digit := int64(r - '0')
		if value > (math.MaxInt64-digit)/10 {
			return 0, invalid
		}
		value = value*10 + digit
		digits = true
	}
}

// A decoder may otherwise allocate an entire entry for a single text/attribute
// token. Reset this read budget before each Token call; exhaustion is an error,
// never a synthetic EOF that could hide truncated XML or bypass its CRC check.
type xmlTokenReader struct {
	input     io.Reader
	remaining int
}

func (r *xmlTokenReader) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, invalid
	}
	if len(p) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.input.Read(p)
	r.remaining -= n
	return n, err
}
