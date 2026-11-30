//go:build !darwin && !linux && !windows

package formats

import "github.com/eemirhanzeyrek/untag/internal/metadata"

// NewXattrHandler returns nil on platforms without supported OS-level file metadata attributes.
func NewXattrHandler() metadata.XattrHandler {
	return nil
}
