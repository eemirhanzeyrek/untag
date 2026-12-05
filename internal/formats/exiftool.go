package formats

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

var exifToolExtensions = map[string]string{
	".heic": "HEIC",
	".heif": "HEIF",
	".avif": "AVIF",
	".mp4":  "MP4",
	".mov":  "MOV",
	".m4v":  "M4V",
	".tif":  "TIFF",
	".tiff": "TIFF",
	".dng":  "DNG",
	".cr2":  "CR2",
	".nef":  "NEF",
	".arw":  "ARW",
	".mp3":  "MP3",
	".m4a":  "M4A",
	".flac": "FLAC",
}

// ExifToolHandler provides optional fallback support for extended media formats (HEIC, MOV, MP4, RAW, Audio)
// whenever exiftool is available on the user's PATH.
type ExifToolHandler struct {
	binPath string
}

// NewExifToolHandler returns an ExifToolHandler if exiftool is installed on PATH, or nil otherwise.
func NewExifToolHandler() *ExifToolHandler {
	p, err := exec.LookPath("exiftool")
	if err != nil {
		return nil
	}
	return &ExifToolHandler{binPath: p}
}

func (h *ExifToolHandler) Name() string {
	return "Media (exiftool)"
}

func (h *ExifToolHandler) Supports(ext string, _ []byte) bool {
	if h == nil || h.binPath == "" {
		return false
	}
	_, ok := exifToolExtensions[strings.ToLower(ext)]
	return ok
}

func (h *ExifToolHandler) Inspect(path string, profile metadata.Profile) ([]metadata.Tag, error) {
	cmd := exec.Command(h.binPath, "-json", "-G1", "-s", path)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("exiftool inspect failed: %w", err)
	}
	return parseExifToolJSON(out, profile, strings.ToLower(filepath.Ext(path)))
}

func (h *ExifToolHandler) Clean(srcPath, dstPath string, opts metadata.CleanOptions) error {
	// exiftool -o refuses to overwrite an existing file (engine.Clean pre-creates an empty temp file).
	_ = os.Remove(dstPath)

	ext := strings.ToLower(filepath.Ext(srcPath))
	isImage := ext != ".mp4" && ext != ".mov" && ext != ".m4v" && ext != ".mp3" && ext != ".m4a" && ext != ".flac"

	args := []string{"-all="}
	if opts.Profile == metadata.ProfileSafe && isImage {
		// Preserve ICC color profile and orientation for images under safe profile.
		args = append(args, "-TagsFromFile", "@", "-ICC_Profile", "-Orientation")
	}
	args = append(args, "-o", dstPath, srcPath)

	cmd := exec.Command(h.binPath, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("exiftool clean failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// parseExifToolJSON parses `exiftool -json -G1 -s` output into risk-classified metadata.Tags.
func parseExifToolJSON(raw []byte, profile metadata.Profile, ext string) ([]metadata.Tag, error) {
	var records []map[string]any
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("parse exiftool json: %w", err)
	}
	if len(records) == 0 {
		return nil, nil
	}

	rec := records[0]
	keys := make([]string, 0, len(rec))
	for k := range rec {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	isVideo := ext == ".mp4" || ext == ".mov" || ext == ".m4v"
	var tags []metadata.Tag

	for _, fullKey := range keys {
		group, name, hasGroup := strings.Cut(fullKey, ":")
		if !hasGroup {
			continue
		}
		// Skip structural / filesystem / composite fields that are not embedded removable metadata.
		switch group {
		case "System", "File", "Composite", "ExifTool", "SourceFile", "QuickTime", "Track1", "Track2", "Track3", "MPEG", "FLAC":
			// For QuickTime, still flag GPS/Location/Author/Make/Model/CreateDate tags.
			if group != "QuickTime" {
				continue
			}
			if !isSensitiveQuickTimeKey(name) {
				continue
			}
		}

		val := strings.TrimSpace(fmt.Sprintf("%v", rec[fullKey]))
		if val == "" || val == "<nil>" {
			continue
		}

		// Handle Orientation & ICC Profile preservation under Safe profile (for images).
		lowerName := strings.ToLower(name)
		if !isVideo && (lowerName == "orientation" || strings.Contains(lowerName, "icc_profile") || group == "ICC_Profile") {
			if group == "ICC_Profile" && lowerName != "profiledescription" {
				continue // summarize ICC via ProfileDescription rather than listing 20 subfields
			}
			preserved := profile == metadata.ProfileSafe
			risk := metadata.RiskLow
			if preserved {
				risk = metadata.RiskPreserved
			}
			tags = append(tags, metadata.Tag{
				Key:       name,
				Value:     truncate(val, 80),
				Source:    group,
				Risk:      risk,
				Preserved: preserved,
			})
			continue
		}

		risk := classifyExifToolRisk(group, name)
		tags = append(tags, metadata.Tag{
			Key:    name,
			Value:  truncate(val, 80),
			Source: group,
			Risk:   risk,
		})
	}
	return tags, nil
}

func isSensitiveQuickTimeKey(name string) bool {
	l := strings.ToLower(name)
	for _, kw := range []string{"gps", "location", "make", "model", "author", "artist", "creator", "software", "comment", "owner", "serial", "createdate", "modifydate", "creationdate"} {
		if strings.Contains(l, kw) {
			return true
		}
	}
	return false
}

func classifyExifToolRisk(group, name string) metadata.RiskLevel {
	lg := strings.ToLower(group)
	ln := strings.ToLower(name)
	switch {
	case strings.Contains(lg, "gps"),
		strings.Contains(ln, "gps"),
		strings.Contains(ln, "location"),
		strings.Contains(ln, "author"),
		strings.Contains(ln, "artist"),
		strings.Contains(ln, "owner"),
		strings.Contains(ln, "serial"),
		strings.Contains(ln, "copyright"),
		strings.Contains(ln, "comment"):
		return metadata.RiskHigh
	case strings.Contains(ln, "make"),
		strings.Contains(ln, "model"),
		strings.Contains(ln, "lens"),
		strings.Contains(ln, "software"),
		strings.Contains(ln, "creator"),
		strings.Contains(ln, "date"),
		strings.Contains(ln, "time"):
		return metadata.RiskMedium
	default:
		return metadata.RiskLow
	}
}
