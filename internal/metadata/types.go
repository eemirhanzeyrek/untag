package metadata

import (
	"fmt"
	"path/filepath"
	"strings"
)

// RiskLevel classifies the privacy sensitivity of a metadata tag.
type RiskLevel int

const (
	RiskHigh RiskLevel = iota
	RiskMedium
	RiskLow
	RiskPreserved
)

func (r RiskLevel) String() string {
	switch r {
	case RiskHigh:
		return "HIGH"
	case RiskMedium:
		return "MEDIUM"
	case RiskLow:
		return "LOW"
	case RiskPreserved:
		return "KEPT"
	default:
		return "UNKNOWN"
	}
}

// Profile controls how aggressively metadata is stripped.
type Profile string

const (
	// ProfileSafe removes privacy-sensitive metadata while preserving ICC color profiles and EXIF Orientation.
	ProfileSafe Profile = "safe"
	// ProfileStrict removes all non-essential metadata including Orientation and ICC color profiles.
	ProfileStrict Profile = "strict"
)

// Tag represents a single discovered metadata item.
type Tag struct {
	Key       string
	Value     string
	Source    string // EXIF, GPS, XMP, IPTC, PNG, PDF, xattr
	Risk      RiskLevel
	Preserved bool
}

// CleanOptions configures how a file should be cleaned.
type CleanOptions struct {
	Profile    Profile
	InPlace    bool
	OutputPath string
	StripXattr bool
}

// DefaultCleanOptions returns safe defaults (non-destructive copy, safe profile, strip xattr).
func DefaultCleanOptions() CleanOptions {
	return CleanOptions{
		Profile:    ProfileSafe,
		InPlace:    false,
		StripXattr: true,
	}
}

// Report contains the inspection results for a single file.
type Report struct {
	FilePath string
	Format   string
	FileSize int64
	Tags     []Tag
}

// HighRiskCount returns the number of high-risk tags.
func (r *Report) HighRiskCount() int {
	n := 0
	for _, t := range r.Tags {
		if t.Risk == RiskHigh && !t.Preserved {
			n++
		}
	}
	return n
}

// MediumRiskCount returns the number of medium-risk tags.
func (r *Report) MediumRiskCount() int {
	n := 0
	for _, t := range r.Tags {
		if t.Risk == RiskMedium && !t.Preserved {
			n++
		}
	}
	return n
}

// RemovableCount returns the number of tags that will be stripped.
func (r *Report) RemovableCount() int {
	n := 0
	for _, t := range r.Tags {
		if !t.Preserved {
			n++
		}
	}
	return n
}

// PreservedCount returns the number of tags intentionally preserved.
func (r *Report) PreservedCount() int {
	n := 0
	for _, t := range r.Tags {
		if t.Preserved {
			n++
		}
	}
	return n
}

// CleanResult summarizes a completed clean + verify operation.
type CleanResult struct {
	SourcePath    string
	OutputPath    string
	Before        *Report
	After         *Report
	RemovedCount  int
	VerifiedClean bool
	SizeBefore    int64
	SizeAfter     int64
}

// Handler defines the format-specific metadata inspector and cleaner.
type Handler interface {
	Name() string
	Supports(ext string, header []byte) bool
	Inspect(path string, profile Profile) ([]Tag, error)
	Clean(srcPath, dstPath string, opts CleanOptions) error
}

// XattrHandler inspects and removes OS-level extended attributes (e.g. macOS xattr).
type XattrHandler interface {
	Inspect(path string) ([]Tag, error)
	Clean(path string) error
}

// DefaultOutputPath generates "<dir>/<name>_clean<ext>" for non-destructive output.
func DefaultOutputPath(srcPath string) string {
	dir := filepath.Dir(srcPath)
	base := filepath.Base(srcPath)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	if strings.HasSuffix(name, "_clean") {
		return filepath.Join(dir, fmt.Sprintf("%s_2%s", name, ext))
	}
	return filepath.Join(dir, fmt.Sprintf("%s_clean%s", name, ext))
}
