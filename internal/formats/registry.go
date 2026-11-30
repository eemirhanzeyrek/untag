package formats

import "github.com/eemirhanzeyrek/untag/internal/metadata"

// DefaultEngine returns a metadata.Engine configured with all built-in pure-Go handlers,
// plus optional exiftool fallback support (HEIC, MOV, MP4, RAW, Audio) if exiftool is installed.
func DefaultEngine() *metadata.Engine {
	handlers := []metadata.Handler{
		NewJPEGHandler(),
		NewPNGHandler(),
		NewWebPHandler(),
		NewPDFHandler(),
		NewOfficeHandler(),
	}
	if et := NewExifToolHandler(); et != nil {
		handlers = append(handlers, et)
	}
	return metadata.NewEngine(NewXattrHandler(), handlers...)
}
