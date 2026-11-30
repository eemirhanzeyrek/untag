package formats

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

var pngSignature = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

// PNGHandler inspects and losslessly strips metadata chunks from PNG files.
type PNGHandler struct{}

func NewPNGHandler() *PNGHandler {
	return &PNGHandler{}
}

func (h *PNGHandler) Name() string {
	return "PNG"
}

func (h *PNGHandler) Supports(ext string, header []byte) bool {
	if len(header) >= 8 && bytes.Equal(header[:8], pngSignature) {
		return true
	}
	return ext == ".png"
}

type pngChunk struct {
	chunkType string
	data      []byte
	crc       []byte
}

func parsePNGChunks(raw []byte) ([]pngChunk, error) {
	if len(raw) < 8 || !bytes.Equal(raw[:8], pngSignature) {
		return nil, errors.New("not a valid PNG (invalid signature)")
	}
	var chunks []pngChunk
	pos := 8
	for pos+12 <= len(raw) {
		rawLen := binary.BigEndian.Uint32(raw[pos : pos+4])
		chunkType := string(raw[pos+4 : pos+8])
		dataStart := pos + 8
		if uint64(rawLen)+4 > uint64(len(raw)-dataStart) {
			return nil, fmt.Errorf("truncated PNG chunk %q", chunkType)
		}
		dataEnd := dataStart + int(rawLen)
		crcEnd := dataEnd + 4
		chunks = append(chunks, pngChunk{
			chunkType: chunkType,
			data:      raw[dataStart:dataEnd],
			crc:       raw[dataEnd:crcEnd],
		})
		pos = crcEnd
		if chunkType == "IEND" {
			break
		}
	}
	return chunks, nil
}

func (h *PNGHandler) Inspect(path string, profile metadata.Profile) ([]metadata.Tag, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	chunks, err := parsePNGChunks(raw)
	if err != nil {
		return nil, err
	}

	var tags []metadata.Tag
	for _, c := range chunks {
		switch c.chunkType {
		case "eXIf":
			res := parseEXIF(c.data, profile)
			if len(res.Tags) > 0 {
				tags = append(tags, res.Tags...)
			} else {
				tags = append(tags, metadata.Tag{
					Key:    "EXIF Chunk",
					Value:  fmt.Sprintf("%d bytes", len(c.data)),
					Source: "PNG",
					Risk:   metadata.RiskHigh,
				})
			}
		case "tEXt":
			k, v := parsePNGText(c.data)
			tags = append(tags, metadata.Tag{
				Key:    k,
				Value:  truncate(v, 80),
				Source: "PNG",
				Risk:   classifyPNGTextRisk(k),
			})
		case "zTXt":
			k, v := parsePNGZText(c.data)
			tags = append(tags, metadata.Tag{
				Key:    k,
				Value:  truncate(v, 80),
				Source: "PNG",
				Risk:   classifyPNGTextRisk(k),
			})
		case "iTXt":
			k, v := parsePNGIText(c.data)
			tags = append(tags, metadata.Tag{
				Key:    k,
				Value:  truncate(v, 80),
				Source: "PNG",
				Risk:   classifyPNGTextRisk(k),
			})
		case "tIME":
			val := fmt.Sprintf("%d bytes", len(c.data))
			if len(c.data) == 7 {
				year := binary.BigEndian.Uint16(c.data[0:2])
				val = fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d",
					year, c.data[2], c.data[3], c.data[4], c.data[5], c.data[6])
			}
			tags = append(tags, metadata.Tag{
				Key:    "Last Modified Time",
				Value:  val,
				Source: "PNG",
				Risk:   metadata.RiskMedium,
			})
		case "iCCP":
			preserved := profile == metadata.ProfileSafe
			risk := metadata.RiskLow
			if preserved {
				risk = metadata.RiskPreserved
			}
			name := "ICC Color Profile"
			if idx := bytes.IndexByte(c.data, 0); idx > 0 {
				name = fmt.Sprintf("ICC Profile (%s)", string(c.data[:idx]))
			}
			tags = append(tags, metadata.Tag{
				Key:       name,
				Value:     fmt.Sprintf("%d bytes", len(c.data)),
				Source:    "ICC",
				Risk:      risk,
				Preserved: preserved,
			})
		}
	}
	return tags, nil
}

func (h *PNGHandler) Clean(srcPath, dstPath string, opts metadata.CleanOptions) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	chunks, err := parsePNGChunks(raw)
	if err != nil {
		return err
	}

	var out bytes.Buffer
	out.Grow(len(raw))
	out.Write(pngSignature)

	for _, c := range chunks {
		if shouldDropPNGChunk(c.chunkType, opts.Profile) {
			continue
		}
		_ = binary.Write(&out, binary.BigEndian, uint32(len(c.data)))
		out.WriteString(c.chunkType)
		out.Write(c.data)
		out.Write(c.crc)
	}

	return os.WriteFile(dstPath, out.Bytes(), 0644)
}

func shouldDropPNGChunk(chunkType string, profile metadata.Profile) bool {
	switch chunkType {
	case "eXIf", "tEXt", "zTXt", "iTXt", "tIME":
		return true
	case "iCCP", "pHYs", "bKGD", "gAMA", "cHRM":
		return profile == metadata.ProfileStrict
	default:
		return false
	}
}

func parsePNGText(data []byte) (string, string) {
	idx := bytes.IndexByte(data, 0)
	if idx < 0 {
		return "Text", string(data)
	}
	return string(data[:idx]), string(data[idx+1:])
}

func parsePNGZText(data []byte) (string, string) {
	idx := bytes.IndexByte(data, 0)
	if idx < 0 || idx+2 >= len(data) {
		return "Compressed Text", fmt.Sprintf("%d bytes", len(data))
	}
	key := string(data[:idx])
	zr, err := zlib.NewReader(bytes.NewReader(data[idx+2:]))
	if err != nil {
		return key, fmt.Sprintf("%d bytes (compressed)", len(data))
	}
	defer zr.Close()
	decoded, err := io.ReadAll(io.LimitReader(zr, 4096))
	if err != nil {
		return key, fmt.Sprintf("%d bytes (compressed)", len(data))
	}
	return key, string(decoded)
}

func parsePNGIText(data []byte) (string, string) {
	idx := bytes.IndexByte(data, 0)
	if idx < 0 || idx+3 >= len(data) {
		return "International Text", fmt.Sprintf("%d bytes", len(data))
	}
	key := string(data[:idx])
	compFlag := data[idx+1]
	rest := data[idx+3:] // skip compFlag and compMethod
	// Skip language tag + NUL
	if l := bytes.IndexByte(rest, 0); l >= 0 {
		rest = rest[l+1:]
	}
	// Skip translated keyword + NUL
	if t := bytes.IndexByte(rest, 0); t >= 0 {
		rest = rest[t+1:]
	}
	if compFlag == 1 {
		zr, err := zlib.NewReader(bytes.NewReader(rest))
		if err == nil {
			defer zr.Close()
			if decoded, err := io.ReadAll(io.LimitReader(zr, 4096)); err == nil {
				return key, string(decoded)
			}
		}
	}
	return key, string(rest)
}

func classifyPNGTextRisk(key string) metadata.RiskLevel {
	k := strings.ToLower(key)
	switch {
	case strings.Contains(k, "author"),
		strings.Contains(k, "copyright"),
		strings.Contains(k, "gps"),
		strings.Contains(k, "comment"),
		strings.Contains(k, "description"),
		strings.Contains(k, "owner"),
		strings.Contains(k, "xmp"):
		return metadata.RiskHigh
	case strings.Contains(k, "software"),
		strings.Contains(k, "creation"),
		strings.Contains(k, "date"),
		strings.Contains(k, "source"),
		strings.Contains(k, "title"):
		return metadata.RiskMedium
	default:
		return metadata.RiskLow
	}
}
