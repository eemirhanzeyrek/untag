//go:build darwin

package formats

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
	"golang.org/x/sys/unix"
)

// DarwinXattrHandler inspects and removes privacy-sensitive macOS extended attributes.
type DarwinXattrHandler struct{}

func NewXattrHandler() metadata.XattrHandler {
	return &DarwinXattrHandler{}
}

func (h *DarwinXattrHandler) Inspect(path string) ([]metadata.Tag, error) {
	names, err := listXattrs(path)
	if err != nil || len(names) == 0 {
		return nil, err
	}

	var tags []metadata.Tag
	for _, name := range names {
		val := readXattrPreview(path, name)
		risk := classifyXattrRisk(name)
		tags = append(tags, metadata.Tag{
			Key:    name,
			Value:  val,
			Source: "xattr",
			Risk:   risk,
		})
	}
	return tags, nil
}

func (h *DarwinXattrHandler) Clean(path string) error {
	names, err := listXattrs(path)
	if err != nil {
		return err
	}
	for _, name := range names {
		// Preserve macOS provenance/system-protected attributes if removal is denied.
		_ = unix.Removexattr(path, name)
	}
	return nil
}

func listXattrs(path string) ([]string, error) {
	sz, err := unix.Listxattr(path, nil)
	if err != nil || sz <= 0 {
		return nil, err
	}
	buf := make([]byte, sz)
	sz, err = unix.Listxattr(path, buf)
	if err != nil || sz <= 0 {
		return nil, err
	}
	parts := bytes.Split(buf[:sz], []byte{0})
	var names []string
	for _, p := range parts {
		if len(p) > 0 {
			name := string(p)
			// Skip system-protected provenance attribute that cannot be stripped without SIP changes.
			if name == "com.apple.provenance" {
				continue
			}
			names = append(names, name)
		}
	}
	return names, nil
}

func readXattrPreview(path, name string) string {
	sz, err := unix.Getxattr(path, name, nil)
	if err != nil || sz <= 0 {
		return "present"
	}
	if sz > 1024 {
		return fmt.Sprintf("%d bytes", sz)
	}
	buf := make([]byte, sz)
	n, err := unix.Getxattr(path, name, buf)
	if err != nil || n <= 0 {
		return "present"
	}
	data := buf[:n]
	// Extract printable ASCII strings (helpful for binary plist values like kMDItemWhereFroms).
	printable := extractPrintableStrings(data)
	if printable != "" {
		return truncate(printable, 80)
	}
	return fmt.Sprintf("%d bytes", n)
}

func extractPrintableStrings(b []byte) string {
	var parts []string
	var cur []byte
	for _, c := range b {
		if c >= 32 && c <= 126 {
			cur = append(cur, c)
		} else {
			if len(cur) >= 4 {
				s := string(cur)
				if !strings.HasPrefix(s, "bplist") {
					parts = append(parts, s)
				}
			}
			cur = cur[:0]
		}
	}
	if len(cur) >= 4 {
		s := string(cur)
		if !strings.HasPrefix(s, "bplist") {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " | ")
}

func classifyXattrRisk(name string) metadata.RiskLevel {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "wherefroms"),
		strings.Contains(lower, "author"),
		strings.Contains(lower, "comment"),
		strings.Contains(lower, "findercomment"):
		return metadata.RiskHigh
	case strings.Contains(lower, "quarantine"),
		strings.Contains(lower, "lastuseddate"),
		strings.Contains(lower, "screencapture"):
		return metadata.RiskMedium
	default:
		return metadata.RiskLow
	}
}
