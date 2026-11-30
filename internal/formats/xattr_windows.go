//go:build windows

package formats

import (
	"errors"
	"os"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

const zoneIdentifierStream = ":Zone.Identifier"

// WindowsADSHandler inspects and removes the Windows NTFS Zone.Identifier Alternate Data Stream
// (which stores HostUrl and ReferrerUrl for downloaded files).
type WindowsADSHandler struct{}

func NewXattrHandler() metadata.XattrHandler {
	return &WindowsADSHandler{}
}

func (h *WindowsADSHandler) Inspect(path string) ([]metadata.Tag, error) {
	data, err := os.ReadFile(path + zoneIdentifierStream)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, nil
	}
	return parseZoneIdentifier(data), nil
}

func (h *WindowsADSHandler) Clean(path string) error {
	err := os.Remove(path + zoneIdentifierStream)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
