package formats

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

// WebPHandler inspects and losslessly strips EXIF, XMP, and (in strict mode) ICC chunks from WebP files.
type WebPHandler struct{}

func NewWebPHandler() *WebPHandler {
	return &WebPHandler{}
}

func (h *WebPHandler) Name() string {
	return "WebP"
}

func (h *WebPHandler) Supports(ext string, header []byte) bool {
	if len(header) >= 12 &&
		bytes.Equal(header[0:4], []byte("RIFF")) &&
		bytes.Equal(header[8:12], []byte("WEBP")) {
		return true
	}
	return ext == ".webp"
}

type webpChunk struct {
	fourCC string
	data   []byte
}

func parseWebPChunks(raw []byte) ([]webpChunk, error) {
	if len(raw) < 12 || !bytes.Equal(raw[0:4], []byte("RIFF")) || !bytes.Equal(raw[8:12], []byte("WEBP")) {
		return nil, errors.New("not a valid WebP file (missing RIFF/WEBP header)")
	}

	var chunks []webpChunk
	pos := 12
	for pos+8 <= len(raw) {
		fourCC := string(raw[pos : pos+4])
		size := binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
		dataStart := pos + 8
		if uint64(size) > uint64(len(raw)-dataStart) {
			return nil, fmt.Errorf("truncated WebP chunk %q", fourCC)
		}
		dataEnd := dataStart + int(size)
		chunks = append(chunks, webpChunk{
			fourCC: fourCC,
			data:   raw[dataStart:dataEnd],
		})
		pos = dataEnd
		// RIFF chunks are padded to even byte boundaries.
		if size%2 == 1 && pos < len(raw) {
			pos++
		}
	}
	return chunks, nil
}

func (h *WebPHandler) Inspect(path string, profile metadata.Profile) ([]metadata.Tag, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	chunks, err := parseWebPChunks(raw)
	if err != nil {
		return nil, err
	}

	var tags []metadata.Tag
	for _, c := range chunks {
		switch c.fourCC {
		case "EXIF":
			tiff := c.data
			if bytes.HasPrefix(tiff, []byte("Exif\x00\x00")) {
				tiff = tiff[6:]
			}
			res := parseEXIF(tiff, profile)
			if len(res.Tags) > 0 {
				// WebP viewers do not rely on EXIF Orientation; mark any Orientation tag removable.
				for i := range res.Tags {
					if res.Tags[i].Key == "Orientation" {
						res.Tags[i].Preserved = false
						res.Tags[i].Risk = metadata.RiskLow
					}
				}
				tags = append(tags, res.Tags...)
			} else {
				tags = append(tags, metadata.Tag{
					Key:    "EXIF Chunk",
					Value:  fmt.Sprintf("%d bytes", len(c.data)),
					Source: "EXIF",
					Risk:   metadata.RiskHigh,
				})
			}
		case "XMP ":
			tags = append(tags, metadata.Tag{
				Key:    "XMP Metadata Chunk",
				Value:  fmt.Sprintf("%d bytes", len(c.data)),
				Source: "XMP",
				Risk:   metadata.RiskMedium,
			})
		case "ICCP":
			preserved := profile == metadata.ProfileSafe
			risk := metadata.RiskLow
			if preserved {
				risk = metadata.RiskPreserved
			}
			tags = append(tags, metadata.Tag{
				Key:       "ICC Color Profile",
				Value:     fmt.Sprintf("%d bytes", len(c.data)),
				Source:    "ICC",
				Risk:      risk,
				Preserved: preserved,
			})
		}
	}
	return tags, nil
}

func (h *WebPHandler) Clean(srcPath, dstPath string, opts metadata.CleanOptions) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	chunks, err := parseWebPChunks(raw)
	if err != nil {
		return err
	}

	var body bytes.Buffer
	body.WriteString("WEBP")

	for _, c := range chunks {
		switch c.fourCC {
		case "EXIF", "XMP ":
			continue
		case "ICCP":
			if opts.Profile == metadata.ProfileStrict {
				continue
			}
		case "VP8X":
			// Clear EXIF (bit 3 = 0x08) and XMP (bit 2 = 0x04) flags in VP8X extended header.
			if len(c.data) >= 1 {
				cp := append([]byte(nil), c.data...)
				cp[0] &^= 0x08 // clear EXIF flag
				cp[0] &^= 0x04 // clear XMP flag
				if opts.Profile == metadata.ProfileStrict {
					cp[0] &^= 0x20 // clear ICCP flag
				}
				c.data = cp
			}
		}

		body.WriteString(c.fourCC)
		_ = binary.Write(&body, binary.LittleEndian, uint32(len(c.data)))
		body.Write(c.data)
		if len(c.data)%2 == 1 {
			body.WriteByte(0)
		}
	}

	var out bytes.Buffer
	out.Grow(8 + body.Len())
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(body.Len()))
	out.Write(body.Bytes())

	return os.WriteFile(dstPath, out.Bytes(), 0644)
}
