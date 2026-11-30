package formats

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

// exifParseResult holds discovered EXIF tags and the extracted Orientation value (1-8, 0 if absent).
type exifParseResult struct {
	Tags        []metadata.Tag
	Orientation uint16
}

// parseEXIF parses raw TIFF-encoded EXIF bytes (without the "Exif\x00\x00" prefix).
func parseEXIF(tiff []byte, profile metadata.Profile) exifParseResult {
	var res exifParseResult
	if len(tiff) < 8 {
		return res
	}

	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return res
	}

	if bo.Uint16(tiff[2:4]) != 42 {
		return res
	}

	ifd0Offset := int(bo.Uint32(tiff[4:8]))
	if ifd0Offset < 8 || ifd0Offset >= len(tiff) {
		return res
	}

	var exifSubIFD, gpsSubIFD int

	parseIFD(tiff, bo, ifd0Offset, func(tagID uint16, typ uint16, count uint32, valBytes []byte) {
		switch tagID {
		case 0x8769: // ExifIFDPointer
			if len(valBytes) >= 4 {
				exifSubIFD = int(bo.Uint32(valBytes[:4]))
			}
		case 0x8825: // GPSInfoIFDPointer
			if len(valBytes) >= 4 {
				gpsSubIFD = int(bo.Uint32(valBytes[:4]))
			}
		case 0x0112: // Orientation
			if len(valBytes) >= 2 {
				orient := bo.Uint16(valBytes[:2])
				res.Orientation = orient
				if orient >= 1 && orient <= 8 {
					preserved := profile == metadata.ProfileSafe
					risk := metadata.RiskLow
					if preserved {
						risk = metadata.RiskPreserved
					}
					res.Tags = append(res.Tags, metadata.Tag{
						Key:       "Orientation",
						Value:     orientationName(orient),
						Source:    "EXIF",
						Risk:      risk,
						Preserved: preserved,
					})
				}
			}
		case 0x010F: // Make
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Camera Make", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
			}
		case 0x0110: // Model
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Camera Model", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
			}
		case 0x0131: // Software
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Software", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
			}
		case 0x0132: // DateTime
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Modify Date", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
			}
		case 0x013B: // Artist
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Artist", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
			}
		case 0x8298: // Copyright
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Copyright", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
			}
		case 0x010E: // ImageDescription
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Image Description", Value: truncate(s, 80), Source: "EXIF", Risk: metadata.RiskHigh})
			}
		case 0x013C: // HostComputer
			if s := readASCII(valBytes); s != "" {
				res.Tags = append(res.Tags, metadata.Tag{Key: "Host Computer", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
			}
		}
	})

	if exifSubIFD > 0 && exifSubIFD < len(tiff) {
		parseIFD(tiff, bo, exifSubIFD, func(tagID uint16, typ uint16, count uint32, valBytes []byte) {
			switch tagID {
			case 0x9003: // DateTimeOriginal
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Date Taken", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
				}
			case 0x9004: // DateTimeDigitized
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Date Digitized", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
				}
			case 0xA430: // CameraOwnerName
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Camera Owner", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
				}
			case 0xA431: // BodySerialNumber
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Body Serial Number", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
				}
			case 0xA434: // LensModel
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Lens Model", Value: s, Source: "EXIF", Risk: metadata.RiskMedium})
				}
			case 0xA435: // LensSerialNumber
				if s := readASCII(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "Lens Serial Number", Value: s, Source: "EXIF", Risk: metadata.RiskHigh})
				}
			case 0x9286: // UserComment
				if s := readUserComment(valBytes); s != "" {
					res.Tags = append(res.Tags, metadata.Tag{Key: "User Comment", Value: truncate(s, 80), Source: "EXIF", Risk: metadata.RiskHigh})
				}
			}
		})
	}

	if gpsSubIFD > 0 && gpsSubIFD < len(tiff) {
		var latRef, lonRef string
		var latDeg, lonDeg float64
		var hasLat, hasLon, hasAnyGPS bool
		var altitude string

		parseIFD(tiff, bo, gpsSubIFD, func(tagID uint16, typ uint16, count uint32, valBytes []byte) {
			hasAnyGPS = true
			switch tagID {
			case 0x0001: // GPSLatitudeRef
				latRef = readASCII(valBytes)
			case 0x0002: // GPSLatitude (3 rationals)
				if deg, ok := parseGPSDMS(valBytes, bo); ok {
					latDeg = deg
					hasLat = true
				}
			case 0x0003: // GPSLongitudeRef
				lonRef = readASCII(valBytes)
			case 0x0004: // GPSLongitude (3 rationals)
				if deg, ok := parseGPSDMS(valBytes, bo); ok {
					lonDeg = deg
					hasLon = true
				}
			case 0x0006: // GPSAltitude
				if len(valBytes) >= 8 {
					num := bo.Uint32(valBytes[0:4])
					den := bo.Uint32(valBytes[4:8])
					if den != 0 {
						altitude = fmt.Sprintf("%.1f m", float64(num)/float64(den))
					}
				}
			}
		})

		if hasLat && hasLon {
			if latRef == "" {
				latRef = "N"
			}
			if lonRef == "" {
				lonRef = "E"
			}
			res.Tags = append(res.Tags, metadata.Tag{
				Key:    "GPS Coordinates",
				Value:  fmt.Sprintf("%.5f° %s, %.5f° %s", latDeg, latRef, lonDeg, lonRef),
				Source: "GPS",
				Risk:   metadata.RiskHigh,
			})
		} else if hasAnyGPS {
			res.Tags = append(res.Tags, metadata.Tag{
				Key:    "GPS Metadata",
				Value:  "present",
				Source: "GPS",
				Risk:   metadata.RiskHigh,
			})
		}
		if altitude != "" {
			res.Tags = append(res.Tags, metadata.Tag{
				Key:    "GPS Altitude",
				Value:  altitude,
				Source: "GPS",
				Risk:   metadata.RiskHigh,
			})
		}
	}

	return res
}

func parseIFD(tiff []byte, bo binary.ByteOrder, offset int, fn func(tagID uint16, typ uint16, count uint32, valBytes []byte)) {
	if offset < 0 || offset+2 > len(tiff) {
		return
	}
	numEntries := int(bo.Uint16(tiff[offset : offset+2]))
	entryStart := offset + 2
	for i := 0; i < numEntries; i++ {
		pos := entryStart + i*12
		if pos+12 > len(tiff) {
			break
		}
		tagID := bo.Uint16(tiff[pos : pos+2])
		typ := bo.Uint16(tiff[pos+2 : pos+4])
		count := bo.Uint32(tiff[pos+4 : pos+8])
		unitSize := tiffTypeSize(typ)
		if unitSize == 0 || count == 0 || count > uint32(len(tiff)) {
			continue
		}
		totalBytes := int(count) * unitSize
		if totalBytes <= 0 || totalBytes > len(tiff) {
			continue
		}

		var valBytes []byte
		if totalBytes <= 4 {
			valBytes = tiff[pos+8 : pos+8+totalBytes]
		} else {
			valOffset := int(bo.Uint32(tiff[pos+8 : pos+12]))
			if valOffset < 0 || valOffset > len(tiff) || totalBytes > len(tiff)-valOffset {
				continue
			}
			valBytes = tiff[valOffset : valOffset+totalBytes]
		}
		fn(tagID, typ, count, valBytes)
	}
}

func tiffTypeSize(typ uint16) int {
	switch typ {
	case 1, 2, 6, 7: // BYTE, ASCII, SBYTE, UNDEFINED
		return 1
	case 3, 8: // SHORT, SSHORT
		return 2
	case 4, 9, 11: // LONG, SLONG, FLOAT
		return 4
	case 5, 10, 12: // RATIONAL, SRATIONAL, DOUBLE
		return 8
	default:
		return 0
	}
}

func parseGPSDMS(b []byte, bo binary.ByteOrder) (float64, bool) {
	if len(b) < 24 {
		return 0, false
	}
	readRat := func(off int) (float64, bool) {
		num := bo.Uint32(b[off : off+4])
		den := bo.Uint32(b[off+4 : off+8])
		if den == 0 {
			return 0, false
		}
		return float64(num) / float64(den), true
	}
	d, ok1 := readRat(0)
	m, ok2 := readRat(8)
	s, ok3 := readRat(16)
	if !ok1 || !ok2 || !ok3 {
		return 0, false
	}
	val := d + m/60.0 + s/3600.0
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return val, true
}

func readASCII(b []byte) string {
	b = bytes.TrimRight(b, "\x00 ")
	return strings.TrimSpace(string(b))
}

func readUserComment(b []byte) string {
	if len(b) > 8 && bytes.HasPrefix(b, []byte("ASCII\x00\x00\x00")) {
		return readASCII(b[8:])
	}
	return readASCII(b)
}

func orientationName(v uint16) string {
	names := map[uint16]string{
		1: "1 (Normal)",
		2: "2 (Mirror horizontal)",
		3: "3 (Rotate 180°)",
		4: "4 (Mirror vertical)",
		5: "5 (Mirror horizontal + 270° CW)",
		6: "6 (Rotate 90° CW)",
		7: "7 (Mirror horizontal + 90° CW)",
		8: "8 (Rotate 270° CW)",
	}
	if s, ok := names[v]; ok {
		return s
	}
	return fmt.Sprintf("%d", v)
}

func truncate(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

// buildMinimalOrientationAPP1 constructs a tiny JPEG APP1 EXIF segment containing ONLY Orientation.
func buildMinimalOrientationAPP1(orientation uint16) []byte {
	var tiff bytes.Buffer
	// Big-endian TIFF header ("MM", 42, IFD0 offset = 8)
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	// IFD0: 1 entry (Orientation = 0x0112, type SHORT = 3, count = 1, value = orientation)
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))
	_ = binary.Write(&tiff, binary.BigEndian, orientation)
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0)) // padding
	// Next IFD offset = 0
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	segLen := uint16(len(payload) + 2)

	var seg bytes.Buffer
	seg.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&seg, binary.BigEndian, segLen)
	seg.Write(payload)
	return seg.Bytes()
}
