//go:build linux

package formats

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
	"golang.org/x/sys/unix"
)

// LinuxXattrHandler inspects and removes privacy-sensitive Linux user.* extended attributes.
type LinuxXattrHandler struct{}

func NewXattrHandler() metadata.XattrHandler {
	return &LinuxXattrHandler{}
}

func (h *LinuxXattrHandler) Inspect(path string) ([]metadata.Tag, error) {
	names, err := listLinuxXattrs(path)
	if err != nil || len(names) == 0 {
		return nil, err
	}

	var tags []metadata.Tag
	for _, name := range names {
		tags = append(tags, metadata.Tag{
			Key:    name,
			Value:  readLinuxXattrPreview(path, name),
			Source: "xattr",
			Risk:   classifyLinuxXattrRisk(name),
		})
	}
	return tags, nil
}

func (h *LinuxXattrHandler) Clean(path string) error {
	names, err := listLinuxXattrs(path)
	if err != nil {
		return err
	}
	for _, name := range names {
		_ = unix.Removexattr(path, name)
	}
	return nil
}

func listLinuxXattrs(path string) ([]string, error) {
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
		if len(p) == 0 {
			continue
		}
		name := string(p)
		// Only inspect/remove user.* namespace attributes; never touch security.* (SELinux/AppArmor) or system.*.
		if strings.HasPrefix(name, "user.") {
			names = append(names, name)
		}
	}
	return names, nil
}

func readLinuxXattrPreview(path, name string) string {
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
	printable := extractPrintableStrings(buf[:n])
	if printable != "" {
		return truncate(printable, 80)
	}
	return fmt.Sprintf("%d bytes", n)
}

func classifyLinuxXattrRisk(name string) metadata.RiskLevel {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "origin.url"),
		strings.Contains(lower, "referrer.url"),
		strings.Contains(lower, "comment"),
		strings.Contains(lower, "author"),
		strings.Contains(lower, "dublincore"):
		return metadata.RiskHigh
	case strings.Contains(lower, "xdg."),
		strings.Contains(lower, "mime"),
		strings.Contains(lower, "baloo"):
		return metadata.RiskMedium
	default:
		return metadata.RiskLow
	}
}
