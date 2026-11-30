//go:build !darwin

package formats

import "github.com/eemirhanzeyrek/untag/internal/metadata"

// NewXattrHandler returns nil on platforms without macOS extended attributes.
func NewXattrHandler() metadata.XattrHandler {
	return nil
}
