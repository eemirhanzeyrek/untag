package formats

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

const (
	emptyCorePropsXML   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"/>`
	emptyAppPropsXML    = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"/>`
	emptyCustomPropsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"/>`
)

// OfficeHandler inspects and strips metadata from OOXML documents (.docx, .xlsx, .pptx).
type OfficeHandler struct{}

func NewOfficeHandler() *OfficeHandler {
	return &OfficeHandler{}
}

func (h *OfficeHandler) Name() string {
	return "Office"
}

func (h *OfficeHandler) Supports(ext string, header []byte) bool {
	switch ext {
	case ".docx", ".xlsx", ".pptx":
		// OOXML documents are ZIP archives (PK\x03\x04).
		if len(header) >= 4 {
			return bytes.Equal(header[:4], []byte{0x50, 0x4B, 0x03, 0x04})
		}
		return true
	default:
		return false
	}
}

func (h *OfficeHandler) Inspect(path string, _ metadata.Profile) ([]metadata.Tag, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open office archive: %w", err)
	}
	defer zr.Close()

	srcLabel := strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
	if srcLabel == "" {
		srcLabel = "Office"
	}

	var tags []metadata.Tag
	for _, f := range zr.File {
		switch f.Name {
		case "docProps/core.xml":
			if data, err := readZipFileLimited(f, 1<<20); err == nil {
				tags = append(tags, parseOfficeXMLTags(data, srcLabel, true)...)
			}
		case "docProps/app.xml":
			if data, err := readZipFileLimited(f, 1<<20); err == nil {
				tags = append(tags, parseOfficeXMLTags(data, srcLabel, false)...)
			}
		case "docProps/custom.xml":
			if data, err := readZipFileLimited(f, 1<<20); err == nil {
				tags = append(tags, parseOfficeCustomXMLTags(data, srcLabel)...)
			}
		}
	}
	return tags, nil
}

func (h *OfficeHandler) Clean(srcPath, dstPath string, _ metadata.CleanOptions) error {
	zr, err := zip.OpenReader(srcPath)
	if err != nil {
		return fmt.Errorf("open office archive: %w", err)
	}
	defer zr.Close()

	outFile, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)

	for _, f := range zr.File {
		hdr := f.FileHeader
		switch f.Name {
		case "docProps/core.xml":
			if err := writeZipBytes(zw, hdr, []byte(emptyCorePropsXML)); err != nil {
				_ = zw.Close()
				return err
			}
		case "docProps/app.xml":
			if err := writeZipBytes(zw, hdr, []byte(emptyAppPropsXML)); err != nil {
				_ = zw.Close()
				return err
			}
		case "docProps/custom.xml":
			if err := writeZipBytes(zw, hdr, []byte(emptyCustomPropsXML)); err != nil {
				_ = zw.Close()
				return err
			}
		default:
			if err := copyZipEntry(zw, f); err != nil {
				_ = zw.Close()
				return err
			}
		}
	}

	return zw.Close()
}

func readZipFileLimited(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func writeZipBytes(zw *zip.Writer, hdr zip.FileHeader, content []byte) error {
	hdr.UncompressedSize64 = uint64(len(content))
	w, err := zw.CreateHeader(&hdr)
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}

func copyZipEntry(zw *zip.Writer, f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	hdr := f.FileHeader
	w, err := zw.CreateHeader(&hdr)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, rc)
	return err
}

func parseOfficeXMLTags(data []byte, src string, isCore bool) []metadata.Tag {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tags []metadata.Tag
	var currentElem string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			currentElem = t.Name.Local
		case xml.EndElement:
			currentElem = ""
		case xml.CharData:
			if currentElem == "" {
				continue
			}
			val := strings.TrimSpace(string(t))
			if val == "" {
				continue
			}
			if key, risk, ok := classifyOfficeField(currentElem, isCore); ok {
				tags = append(tags, metadata.Tag{
					Key:    key,
					Value:  truncate(val, 80),
					Source: src,
					Risk:   risk,
				})
			}
		}
	}
	return tags
}

func parseOfficeCustomXMLTags(data []byte, src string) []metadata.Tag {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tags []metadata.Tag
	var propName string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "property" {
				for _, attr := range t.Attr {
					if attr.Name.Local == "name" {
						propName = attr.Value
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "property" {
				propName = ""
			}
		case xml.CharData:
			if propName != "" {
				val := strings.TrimSpace(string(t))
				if val != "" {
					tags = append(tags, metadata.Tag{
						Key:    "Custom: " + propName,
						Value:  truncate(val, 80),
						Source: src,
						Risk:   metadata.RiskMedium,
					})
				}
			}
		}
	}
	return tags
}

func classifyOfficeField(localName string, isCore bool) (string, metadata.RiskLevel, bool) {
	if isCore {
		switch localName {
		case "creator":
			return "Author", metadata.RiskHigh, true
		case "lastModifiedBy":
			return "Last Modified By", metadata.RiskHigh, true
		case "created":
			return "Created Date", metadata.RiskMedium, true
		case "modified":
			return "Modified Date", metadata.RiskMedium, true
		case "revision":
			return "Revision", metadata.RiskMedium, true
		case "title":
			return "Title", metadata.RiskLow, true
		case "subject":
			return "Subject", metadata.RiskLow, true
		case "description":
			return "Description", metadata.RiskMedium, true
		case "keywords":
			return "Keywords", metadata.RiskLow, true
		case "category":
			return "Category", metadata.RiskLow, true
		default:
			return "", 0, false
		}
	}

	switch localName {
	case "Company":
		return "Company", metadata.RiskHigh, true
	case "Manager":
		return "Manager", metadata.RiskHigh, true
	case "Application":
		return "Application", metadata.RiskMedium, true
	case "AppVersion":
		return "App Version", metadata.RiskMedium, true
	case "Template":
		return "Template", metadata.RiskMedium, true
	case "TotalTime":
		return "Total Edit Time (min)", metadata.RiskMedium, true
	default:
		return "", 0, false
	}
}
