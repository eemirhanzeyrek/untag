package formats

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

// JPEGHandler inspects and losslessly strips metadata segments from JPEG files.
type JPEGHandler struct{}

func NewJPEGHandler() *JPEGHandler {
	return &JPEGHandler{}
}

func (h *JPEGHandler) Name() string {
	return "JPEG"
}

func (h *JPEGHandler) Supports(ext string, header []byte) bool {
	if len(header) >= 2 && header[0] == 0xFF && header[1] == 0xD8 {
		return true
	}
	return ext == ".jpg" || ext == ".jpeg"
}

type jpegSegment struct {
	marker byte
	data   []byte // payload without marker and 2-byte length
}

func parseJPEGSegments(raw []byte) ([]jpegSegment, []byte, error) {
	if len(raw) < 2 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return nil, nil, errors.New("not a valid JPEG (missing SOI marker)")
	}

	var segments []jpegSegment
	pos := 2
	for pos < len(raw) {
		if raw[pos] != 0xFF {
			return nil, nil, fmt.Errorf("unexpected byte 0x%02X at offset %d", raw[pos], pos)
		}
		// Skip fill 0xFF bytes.
		for pos < len(raw) && raw[pos] == 0xFF {
			pos++
		}
		if pos >= len(raw) {
			break
		}
		marker := raw[pos]
		pos++

		// Standalone markers without length.
		if marker == 0xD8 || marker == 0xD9 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			segments = append(segments, jpegSegment{marker: marker})
			if marker == 0xD9 {
				return segments, nil, nil
			}
			continue
		}

		// Start of Scan (SOS): everything from here to EOF is scan data + EOI.
		if marker == 0xDA {
			return segments, raw[pos-2:], nil
		}

		if pos+2 > len(raw) {
			return nil, nil, errors.New("truncated JPEG segment length")
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return nil, nil, fmt.Errorf("invalid JPEG segment length %d at marker 0xFF%02X", segLen, marker)
		}
		payload := raw[pos+2 : pos+segLen]
		segments = append(segments, jpegSegment{marker: marker, data: payload})
		pos += segLen
	}

	return segments, nil, nil
}

func (h *JPEGHandler) Inspect(path string, profile metadata.Profile) ([]metadata.Tag, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	segments, _, err := parseJPEGSegments(raw)
	if err != nil {
		return nil, err
	}

	var tags []metadata.Tag
	iccCount := 0
	iccBytes := 0

	for _, seg := range segments {
		switch seg.marker {
		case 0xE1: // APP1 (EXIF or XMP)
			if bytes.HasPrefix(seg.data, []byte("Exif\x00\x00")) {
				res := parseEXIF(seg.data[6:], profile)
				if len(res.Tags) > 0 {
					tags = append(tags, res.Tags...)
				} else {
					tags = append(tags, metadata.Tag{
						Key:    "EXIF Segment",
						Value:  fmt.Sprintf("%d bytes", len(seg.data)),
						Source: "EXIF",
						Risk:   metadata.RiskLow,
					})
				}
			} else if bytes.HasPrefix(seg.data, []byte("http://ns.adobe.com/xap/1.0/\x00")) {
				tags = append(tags, metadata.Tag{
					Key:    "XMP Metadata Packet",
					Value:  fmt.Sprintf("%d bytes", len(seg.data)),
					Source: "XMP",
					Risk:   metadata.RiskMedium,
				})
			} else {
				tags = append(tags, metadata.Tag{
					Key:    "APP1 Data",
					Value:  fmt.Sprintf("%d bytes", len(seg.data)),
					Source: "JPEG",
					Risk:   metadata.RiskLow,
				})
			}
		case 0xE2: // APP2 (ICC Profile)
			if bytes.HasPrefix(seg.data, []byte("ICC_PROFILE\x00")) {
				iccCount++
				iccBytes += len(seg.data)
			} else {
				tags = append(tags, metadata.Tag{
					Key:    "APP2 Data",
					Value:  fmt.Sprintf("%d bytes", len(seg.data)),
					Source: "JPEG",
					Risk:   metadata.RiskLow,
				})
			}
		case 0xED: // APP13 (IPTC / Photoshop)
			tags = append(tags, metadata.Tag{
				Key:    "IPTC / Photoshop Metadata",
				Value:  fmt.Sprintf("%d bytes", len(seg.data)),
				Source: "IPTC",
				Risk:   metadata.RiskMedium,
			})
		case 0xFE: // COM (Comment)
			comment := truncate(readASCII(seg.data), 80)
			if comment == "" {
				comment = fmt.Sprintf("%d bytes", len(seg.data))
			}
			tags = append(tags, metadata.Tag{
				Key:    "JPEG Comment",
				Value:  comment,
				Source: "JPEG",
				Risk:   metadata.RiskMedium,
			})
		default:
			// Other APP3-APP15 segments (excluding APP0 JFIF, APP1, APP2, APP13, APP14 Adobe color transform)
			if seg.marker >= 0xE3 && seg.marker <= 0xEF && seg.marker != 0xEE {
				tags = append(tags, metadata.Tag{
					Key:    fmt.Sprintf("APP%d Metadata", seg.marker-0xE0),
					Value:  fmt.Sprintf("%d bytes", len(seg.data)),
					Source: "JPEG",
					Risk:   metadata.RiskLow,
				})
			}
		}
	}

	if iccCount > 0 {
		preserved := profile == metadata.ProfileSafe
		risk := metadata.RiskLow
		if preserved {
			risk = metadata.RiskPreserved
		}
		tags = append(tags, metadata.Tag{
			Key:       "ICC Color Profile",
			Value:     fmt.Sprintf("%d bytes", iccBytes),
			Source:    "ICC",
			Risk:      risk,
			Preserved: preserved,
		})
	}

	return tags, nil
}

func (h *JPEGHandler) Clean(srcPath, dstPath string, opts metadata.CleanOptions) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	segments, scanData, err := parseJPEGSegments(raw)
	if err != nil {
		return err
	}

	// Extract Orientation before stripping EXIF so Safe profile can preserve upright rotation.
	var orientation uint16
	if opts.Profile == metadata.ProfileSafe {
		for _, seg := range segments {
			if seg.marker == 0xE1 && bytes.HasPrefix(seg.data, []byte("Exif\x00\x00")) {
				res := parseEXIF(seg.data[6:], opts.Profile)
				if res.Orientation >= 2 && res.Orientation <= 8 {
					orientation = res.Orientation
					break
				}
			}
		}
	}

	var out bytes.Buffer
	out.Grow(len(raw))
	// SOI
	out.Write([]byte{0xFF, 0xD8})

	wroteOrientation := false
	for _, seg := range segments {
		// Drop metadata segments.
		if seg.marker == 0xFE { // COM
			continue
		}
		if seg.marker == 0xE1 { // APP1 (EXIF, XMP)
			continue
		}
		if seg.marker == 0xE2 { // APP2
			if opts.Profile == metadata.ProfileSafe && bytes.HasPrefix(seg.data, []byte("ICC_PROFILE\x00")) {
				writeJPEGSegment(&out, seg)
			}
			continue
		}
		if seg.marker >= 0xE3 && seg.marker <= 0xEF && seg.marker != 0xEE {
			// Drop APP3..APP15 (keep APP14 Adobe color transform for CMYK/YCCK safety).
			continue
		}

		writeJPEGSegment(&out, seg)

		// Inject minimal Orientation-only EXIF right after APP0 (JFIF) if needed.
		if seg.marker == 0xE0 && orientation >= 2 && orientation <= 8 && !wroteOrientation {
			out.Write(buildMinimalOrientationAPP1(orientation))
			wroteOrientation = true
		}
	}

	// If there was no APP0 segment, still write Orientation before SOS.
	if orientation >= 2 && orientation <= 8 && !wroteOrientation {
		out.Write(buildMinimalOrientationAPP1(orientation))
	}

	if scanData != nil {
		out.Write(scanData)
	}

	return os.WriteFile(dstPath, out.Bytes(), 0644)
}

func writeJPEGSegment(out *bytes.Buffer, seg jpegSegment) {
	out.WriteByte(0xFF)
	out.WriteByte(seg.marker)
	if seg.data != nil {
		_ = binary.Write(out, binary.BigEndian, uint16(len(seg.data)+2))
		out.Write(seg.data)
	}
}
