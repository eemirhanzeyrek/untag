package formats

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

func TestJPEGInspectCleanAndVerify(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "iphone_photo.jpg")

	// 1. Encode a tiny valid JPEG image.
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var baseJPG bytes.Buffer
	if err := jpeg.Encode(&baseJPG, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	// 2. Inject synthetic EXIF (Make, Model, Artist, Orientation=6, GPS) + ICC + COM after SOI.
	raw := baseJPG.Bytes()
	var withMeta bytes.Buffer
	withMeta.Write(raw[:2]) // SOI
	withMeta.Write(buildTestEXIFSegment())
	withMeta.Write(buildTestICCSegment())
	withMeta.Write(buildTestCOMSegment("Secret location note"))
	withMeta.Write(raw[2:])

	if err := os.WriteFile(src, withMeta.Bytes(), 0644); err != nil {
		t.Fatalf("write test jpeg: %v", err)
	}

	eng := DefaultEngine()
	report, err := eng.Inspect(src, metadata.ProfileSafe)
	if err != nil {
		t.Fatalf("inspect jpeg: %v", err)
	}
	if report.Format != "JPEG" {
		t.Fatalf("expected format JPEG, got %s", report.Format)
	}
	if report.HighRiskCount() < 2 {
		t.Fatalf("expected >= 2 high risk tags (Artist + GPS), got %d (tags: %+v)", report.HighRiskCount(), report.Tags)
	}
	if report.PreservedCount() < 2 {
		t.Fatalf("expected >= 2 preserved tags (Orientation + ICC), got %d", report.PreservedCount())
	}

	// 3. Clean with Safe profile (non-destructive copy).
	res, err := eng.Clean(src, metadata.DefaultCleanOptions())
	if err != nil {
		t.Fatalf("clean jpeg: %v", err)
	}
	if !res.VerifiedClean {
		t.Fatalf("expected VerifiedClean=true, remaining removable tags: %+v", res.After.Tags)
	}
	if res.After.PreservedCount() < 2 {
		t.Fatalf("expected Orientation and ICC to be preserved in safe profile, got %+v", res.After.Tags)
	}

	// Ensure output is still a valid decodable JPEG.
	outFile, err := os.Open(res.OutputPath)
	if err != nil {
		t.Fatalf("open cleaned jpeg: %v", err)
	}
	defer outFile.Close()
	if _, err := jpeg.Decode(outFile); err != nil {
		t.Fatalf("cleaned jpeg is not decodable: %v", err)
	}

	// 4. Clean with Strict profile: even Orientation and ICC should be removed.
	strictOpts := metadata.CleanOptions{
		Profile:    metadata.ProfileStrict,
		OutputPath: filepath.Join(tmp, "strict.jpg"),
		StripXattr: true,
	}
	strictRes, err := eng.Clean(src, strictOpts)
	if err != nil {
		t.Fatalf("strict clean jpeg: %v", err)
	}
	if len(strictRes.After.Tags) != 0 {
		t.Fatalf("expected 0 tags after strict clean, got %+v", strictRes.After.Tags)
	}
}

func TestPNGInspectCleanAndVerify(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "screenshot.png")

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var basePNG bytes.Buffer
	if err := png.Encode(&basePNG, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	// Inject tEXt (Author, Software) and tIME chunks before IEND.
	raw := basePNG.Bytes()
	iendIdx := bytes.Index(raw, []byte("IEND")) - 4
	var withMeta bytes.Buffer
	withMeta.Write(raw[:iendIdx])
	withMeta.Write(buildPNGChunk("tEXt", []byte("Author\x00Jane Doe")))
	withMeta.Write(buildPNGChunk("tEXt", []byte("Software\x00macOS Screenshot")))
	withMeta.Write(buildPNGChunk("tIME", []byte{0x07, 0xEA, 11, 30, 16, 45, 0}))
	withMeta.Write(raw[iendIdx:])

	if err := os.WriteFile(src, withMeta.Bytes(), 0644); err != nil {
		t.Fatalf("write test png: %v", err)
	}

	eng := DefaultEngine()
	report, err := eng.Inspect(src, metadata.ProfileSafe)
	if err != nil {
		t.Fatalf("inspect png: %v", err)
	}
	if report.RemovableCount() != 3 {
		t.Fatalf("expected 3 removable PNG tags, got %d (%+v)", report.RemovableCount(), report.Tags)
	}

	res, err := eng.Clean(src, metadata.DefaultCleanOptions())
	if err != nil {
		t.Fatalf("clean png: %v", err)
	}
	if !res.VerifiedClean {
		t.Fatalf("expected VerifiedClean=true, got remaining tags: %+v", res.After.Tags)
	}

	// Ensure output is still a valid decodable PNG.
	outFile, err := os.Open(res.OutputPath)
	if err != nil {
		t.Fatalf("open cleaned png: %v", err)
	}
	defer outFile.Close()
	if _, err := png.Decode(outFile); err != nil {
		t.Fatalf("cleaned png is not decodable: %v", err)
	}
}

func TestPDFInspectCleanAndVerify(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "secret.pdf")

	// Minimal valid PDF 1.4 with an Info dictionary containing Author, Creator, Producer, Title.
	minimalPDF := `%PDF-1.4
1 0 obj
<< /Type /Catalog /Pages 2 0 R >>
endobj
2 0 obj
<< /Type /Pages /Kids [3 0 R] /Count 1 >>
endobj
3 0 obj
<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>
endobj
4 0 obj
<< /Author (Jane Doe) /Creator (Microsoft Word) /Producer (macOS Quartz PDFContext) /Title (Confidential) >>
endobj
xref
0 5
0000000000 65535 f 
0000000009 00000 n 
0000000058 00000 n 
0000000115 00000 n 
0000000183 00000 n 
trailer
<< /Size 5 /Root 1 0 R /Info 4 0 R >>
startxref
300
%%EOF
`
	if err := os.WriteFile(src, []byte(minimalPDF), 0644); err != nil {
		t.Fatalf("write test pdf: %v", err)
	}

	eng := DefaultEngine()
	before, err := eng.Inspect(src, metadata.ProfileSafe)
	if err != nil {
		t.Fatalf("inspect pdf: %v", err)
	}
	if before.HighRiskCount() < 1 {
		t.Fatalf("expected Author high risk tag, got %+v", before.Tags)
	}

	res, err := eng.Clean(src, metadata.DefaultCleanOptions())
	if err != nil {
		t.Fatalf("clean pdf: %v", err)
	}
	if !res.VerifiedClean {
		t.Fatalf("expected PDF VerifiedClean=true, remaining tags: %+v", res.After.Tags)
	}
}

func TestParseZoneIdentifier(t *testing.T) {
	raw := `[ZoneTransfer]
ZoneId=3
ReferrerUrl=https://mail.example.com/inbox
HostUrl=https://cdn.example.com/private/document.pdf
`
	tags := parseZoneIdentifier([]byte(raw))
	if len(tags) != 3 {
		t.Fatalf("expected 3 Zone.Identifier tags, got %d (%+v)", len(tags), tags)
	}
	highCount := 0
	for _, tag := range tags {
		if tag.Risk == metadata.RiskHigh {
			highCount++
		}
	}
	if highCount != 2 {
		t.Fatalf("expected 2 high-risk tags (HostUrl + ReferrerUrl), got %d", highCount)
	}
}

func TestWebPInspectCleanAndVerify(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "sample.webp")

	// Construct a valid extended WebP container: VP8X (ICCP+EXIF+XMP flags) + ICCP + VP8  + EXIF + XMP .
	var body bytes.Buffer
	body.WriteString("WEBP")

	// VP8X chunk: flags = 0x20 (ICCP) | 0x08 (EXIF) | 0x04 (XMP) = 0x2C
	vp8x := []byte{0x2C, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	writeRIFFChunk(&body, "VP8X", vp8x)
	writeRIFFChunk(&body, "ICCP", []byte("FAKE_ICC_PROFILE_DATA"))
	writeRIFFChunk(&body, "VP8 ", []byte{0x30, 0x01, 0x00, 0x9D, 0x01, 0x2A, 0x01, 0x00, 0x01, 0x00})
	// Reuse our test EXIF segment payload (skipping 4-byte JPEG APP1 marker+len).
	exifPayload := buildTestEXIFSegment()[4:]
	writeRIFFChunk(&body, "EXIF", exifPayload)
	writeRIFFChunk(&body, "XMP ", []byte("<x:xmpmeta>secret</x:xmpmeta>"))

	var webp bytes.Buffer
	webp.WriteString("RIFF")
	_ = binary.Write(&webp, binary.LittleEndian, uint32(body.Len()))
	webp.Write(body.Bytes())

	if err := os.WriteFile(src, webp.Bytes(), 0644); err != nil {
		t.Fatalf("write test webp: %v", err)
	}

	eng := DefaultEngine()
	before, err := eng.Inspect(src, metadata.ProfileSafe)
	if err != nil {
		t.Fatalf("inspect webp: %v", err)
	}
	if before.Format != "WebP" {
		t.Fatalf("expected WebP format, got %s", before.Format)
	}
	if before.HighRiskCount() < 2 {
		t.Fatalf("expected >= 2 high risk tags (Artist + GPS), got %d (%+v)", before.HighRiskCount(), before.Tags)
	}
	if before.PreservedCount() != 1 {
		t.Fatalf("expected 1 preserved tag (ICC), got %d", before.PreservedCount())
	}

	// Clean in safe mode: strips EXIF & XMP, keeps ICCP, clears EXIF/XMP flags in VP8X.
	res, err := eng.Clean(src, metadata.DefaultCleanOptions())
	if err != nil {
		t.Fatalf("clean webp: %v", err)
	}
	if !res.VerifiedClean {
		t.Fatalf("expected WebP VerifiedClean=true, remaining: %+v", res.After.Tags)
	}
	if res.After.PreservedCount() != 1 {
		t.Fatalf("expected ICCP preserved in safe mode, got %+v", res.After.Tags)
	}

	// Verify VP8X flags cleared EXIF (0x08) and XMP (0x04) while keeping ICCP (0x20).
	cleanedRaw, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatalf("read cleaned webp: %v", err)
	}
	chunks, err := parseWebPChunks(cleanedRaw)
	if err != nil {
		t.Fatalf("parse cleaned webp: %v", err)
	}
	if len(chunks) == 0 || chunks[0].fourCC != "VP8X" {
		t.Fatalf("expected VP8X first chunk")
	}
	if chunks[0].data[0]&0x0C != 0 {
		t.Fatalf("expected EXIF/XMP flags cleared in VP8X, got 0x%02X", chunks[0].data[0])
	}
	if chunks[0].data[0]&0x20 == 0 {
		t.Fatalf("expected ICCP flag preserved in safe mode, got 0x%02X", chunks[0].data[0])
	}
}

func TestOfficeDocxInspectCleanAndVerify(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "proposal.docx")

	// Create a minimal valid DOCX zip archive with core.xml, app.xml, custom.xml, and document.xml.
	f, err := os.Create(src)
	if err != nil {
		t.Fatalf("create docx: %v", err)
	}
	zw := zip.NewWriter(f)
	addZip := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		_, _ = w.Write([]byte(content))
	}
	docBody := `<w:document><w:body><w:p><w:r><w:t>Hello World</w:t></w:r></w:p></w:body></w:document>`
	addZip("word/document.xml", docBody)
	addZip("docProps/core.xml", `<?xml version="1.0" encoding="UTF-8"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:creator>Jane Doe</dc:creator><cp:lastModifiedBy>John Smith</cp:lastModifiedBy><dc:title>Secret Deal</dc:title></cp:coreProperties>`)
	addZip("docProps/app.xml", `<?xml version="1.0" encoding="UTF-8"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Microsoft Word</Application><Company>Acme Corp</Company></Properties>`)
	addZip("docProps/custom.xml", `<?xml version="1.0" encoding="UTF-8"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"><property name="ClientID"><vt:lpwstr>CL-9941</vt:lpwstr></property></Properties>`)
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	_ = f.Close()

	eng := DefaultEngine()
	before, err := eng.Inspect(src, metadata.ProfileSafe)
	if err != nil {
		t.Fatalf("inspect docx: %v", err)
	}
	if before.HighRiskCount() < 3 {
		t.Fatalf("expected >= 3 high risk tags (Author, LastModifiedBy, Company), got %d (%+v)", before.HighRiskCount(), before.Tags)
	}

	res, err := eng.Clean(src, metadata.DefaultCleanOptions())
	if err != nil {
		t.Fatalf("clean docx: %v", err)
	}
	if !res.VerifiedClean {
		t.Fatalf("expected DOCX VerifiedClean=true, remaining: %+v", res.After.Tags)
	}

	// Verify document body is completely intact.
	zr, err := zip.OpenReader(res.OutputPath)
	if err != nil {
		t.Fatalf("open cleaned docx: %v", err)
	}
	defer zr.Close()
	foundBody := false
	for _, entry := range zr.File {
		if entry.Name == "word/document.xml" {
			rc, _ := entry.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if string(b) == docBody {
				foundBody = true
			}
		}
	}
	if !foundBody {
		t.Fatalf("cleaned docx did not preserve word/document.xml")
	}
}

func writeRIFFChunk(buf *bytes.Buffer, fourCC string, data []byte) {
	buf.WriteString(fourCC)
	_ = binary.Write(buf, binary.LittleEndian, uint32(len(data)))
	buf.Write(data)
	if len(data)%2 == 1 {
		buf.WriteByte(0)
	}
}

func TestParseExifToolJSON(t *testing.T) {
	sampleJSON := `[{
		"SourceFile": "iphone.heic",
		"System:FileName": "iphone.heic",
		"GPS:GPSLatitude": "41 deg 0' 30.00\" N",
		"GPS:GPSLongitude": "28 deg 58' 42.00\" E",
		"IFD0:Make": "Apple",
		"IFD0:Model": "iPhone 15 Pro",
		"IFD0:Orientation": "Rotate 90 CW",
		"ICC_Profile:ProfileDescription": "Display P3",
		"QuickTime:GPSCoordinates": "41.0083 N, 28.9783 E",
		"QuickTime:ImageWidth": 4032
	}]`

	tags, err := parseExifToolJSON([]byte(sampleJSON), metadata.ProfileSafe, ".heic")
	if err != nil {
		t.Fatalf("parseExifToolJSON: %v", err)
	}

	var high, med, kept int
	for _, tg := range tags {
		switch tg.Risk {
		case metadata.RiskHigh:
			high++
		case metadata.RiskMedium:
			med++
		case metadata.RiskPreserved:
			kept++
		}
	}
	if high != 3 {
		t.Fatalf("expected 3 high-risk GPS tags, got %d (%+v)", high, tags)
	}
	if med != 2 {
		t.Fatalf("expected 2 medium-risk camera tags, got %d (%+v)", med, tags)
	}
	if kept != 2 {
		t.Fatalf("expected 2 preserved tags (Orientation + ICC), got %d (%+v)", kept, tags)
	}
}

// --- Test helpers ---

func buildTestEXIFSegment() []byte {
	// Big-endian TIFF with IFD0 (Make, Model, Orientation=6, Artist, GPSInfoIFDPointer) + GPS SubIFD.
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))

	// IFD0: 5 entries -> size = 2 + 5*12 + 4 = 66 bytes -> ends at offset 74.
	makeStr := []byte("Apple\x00")
	modelStr := []byte("iPhone 15 Pro\x00")
	artistStr := []byte("Jane Doe\x00")

	makeOff := uint32(74)
	modelOff := makeOff + uint32(len(makeStr))
	artistOff := modelOff + uint32(len(modelStr))
	gpsIFDOff := artistOff + uint32(len(artistStr))

	_ = binary.Write(&tiff, binary.BigEndian, uint16(5))
	writeIFDEntry(&tiff, 0x010F, 2, uint32(len(makeStr)), makeOff)     // Make
	writeIFDEntry(&tiff, 0x0110, 2, uint32(len(modelStr)), modelOff)   // Model
	writeIFDEntry(&tiff, 0x0112, 3, 1, uint32(6)<<16)                  // Orientation = 6 (big-endian SHORT in 4-byte field)
	writeIFDEntry(&tiff, 0x013B, 2, uint32(len(artistStr)), artistOff) // Artist
	writeIFDEntry(&tiff, 0x8825, 4, 1, gpsIFDOff)                      // GPSInfoIFDPointer
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0))               // next IFD

	tiff.Write(makeStr)
	tiff.Write(modelStr)
	tiff.Write(artistStr)

	// GPS SubIFD: 4 entries (LatRef, Lat, LonRef, Lon) -> 2 + 4*12 + 4 = 54 bytes.
	latValOff := gpsIFDOff + 54
	lonValOff := latValOff + 24

	_ = binary.Write(&tiff, binary.BigEndian, uint16(4))
	writeIFDEntry(&tiff, 0x0001, 2, 2, uint32('N')<<24) // GPSLatitudeRef = "N\0"
	writeIFDEntry(&tiff, 0x0002, 5, 3, latValOff)       // GPSLatitude
	writeIFDEntry(&tiff, 0x0003, 2, 2, uint32('E')<<24) // GPSLongitudeRef = "E\0"
	writeIFDEntry(&tiff, 0x0004, 5, 3, lonValOff)       // GPSLongitude
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0))

	// 41° 0' 30" N
	writeRational(&tiff, 41, 1)
	writeRational(&tiff, 0, 1)
	writeRational(&tiff, 30, 1)
	// 28° 58' 42" E
	writeRational(&tiff, 28, 1)
	writeRational(&tiff, 58, 1)
	writeRational(&tiff, 42, 1)

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var seg bytes.Buffer
	seg.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&seg, binary.BigEndian, uint16(len(payload)+2))
	seg.Write(payload)
	return seg.Bytes()
}

func writeIFDEntry(buf *bytes.Buffer, tag, typ uint16, count, valOrOff uint32) {
	_ = binary.Write(buf, binary.BigEndian, tag)
	_ = binary.Write(buf, binary.BigEndian, typ)
	_ = binary.Write(buf, binary.BigEndian, count)
	_ = binary.Write(buf, binary.BigEndian, valOrOff)
}

func writeRational(buf *bytes.Buffer, num, den uint32) {
	_ = binary.Write(buf, binary.BigEndian, num)
	_ = binary.Write(buf, binary.BigEndian, den)
}

func buildTestICCSegment() []byte {
	payload := append([]byte("ICC_PROFILE\x00\x01\x01"), bytes.Repeat([]byte{0x42}, 32)...)
	var seg bytes.Buffer
	seg.Write([]byte{0xFF, 0xE2})
	_ = binary.Write(&seg, binary.BigEndian, uint16(len(payload)+2))
	seg.Write(payload)
	return seg.Bytes()
}

func buildTestCOMSegment(comment string) []byte {
	payload := []byte(comment)
	var seg bytes.Buffer
	seg.Write([]byte{0xFF, 0xFE})
	_ = binary.Write(&seg, binary.BigEndian, uint16(len(payload)+2))
	seg.Write(payload)
	return seg.Bytes()
}

func buildPNGChunk(chunkType string, data []byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(data)))
	buf.WriteString(chunkType)
	buf.Write(data)
	crc := crc32.ChecksumIEEE(append([]byte(chunkType), data...))
	_ = binary.Write(&buf, binary.BigEndian, crc)
	return buf.Bytes()
}
