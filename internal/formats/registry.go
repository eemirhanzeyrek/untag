package formats

import "github.com/eemirhanzeyrek/untag/internal/metadata"

// DefaultEngine returns a metadata.Engine configured with all built-in pure-Go handlers.
func DefaultEngine() *metadata.Engine {
	return metadata.NewEngine(
		NewXattrHandler(),
		NewJPEGHandler(),
		NewPNGHandler(),
		NewWebPHandler(),
		NewPDFHandler(),
		NewOfficeHandler(),
	)
}
