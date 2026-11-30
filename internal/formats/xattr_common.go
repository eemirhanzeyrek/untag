package formats

import (
	"bufio"
	"bytes"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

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

// parseZoneIdentifier parses the contents of a Windows NTFS ":Zone.Identifier" Alternate Data Stream.
func parseZoneIdentifier(data []byte) []metadata.Tag {
	var tags []metadata.Tag
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		switch strings.ToLower(k) {
		case "hosturl":
			tags = append(tags, metadata.Tag{
				Key:    "Download URL (HostUrl)",
				Value:  truncate(v, 80),
				Source: "ADS",
				Risk:   metadata.RiskHigh,
			})
		case "referrerurl":
			tags = append(tags, metadata.Tag{
				Key:    "Referrer URL",
				Value:  truncate(v, 80),
				Source: "ADS",
				Risk:   metadata.RiskHigh,
			})
		case "zoneid":
			tags = append(tags, metadata.Tag{
				Key:    "Zone.Identifier",
				Value:  zoneIDName(v),
				Source: "ADS",
				Risk:   metadata.RiskMedium,
			})
		default:
			tags = append(tags, metadata.Tag{
				Key:    "Zone." + k,
				Value:  truncate(v, 80),
				Source: "ADS",
				Risk:   metadata.RiskLow,
			})
		}
	}
	return tags
}

func zoneIDName(id string) string {
	switch id {
	case "0":
		return "0 (Local machine)"
	case "1":
		return "1 (Local intranet)"
	case "2":
		return "2 (Trusted sites)"
	case "3":
		return "3 (Internet)"
	case "4":
		return "4 (Restricted sites)"
	default:
		return id
	}
}
