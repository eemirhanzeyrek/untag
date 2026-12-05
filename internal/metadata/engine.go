package metadata

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var ErrUnsupportedFormat = errors.New("unsupported file format")

// Engine coordinates format handlers, xattr handling, and verify passes.
type Engine struct {
	handlers []Handler
	xattr    XattrHandler
}

// NewEngine creates a new metadata engine with the given format handlers and optional xattr handler.
func NewEngine(xattr XattrHandler, handlers ...Handler) *Engine {
	return &Engine{
		handlers: handlers,
		xattr:    xattr,
	}
}

// DetectHandler finds the handler matching the file's extension and magic header bytes.
func (e *Engine) DetectHandler(path string) (Handler, error) {
	ext := strings.ToLower(filepath.Ext(path))
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	header := make([]byte, 32)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	header = header[:n]

	for _, h := range e.handlers {
		if h.Supports(ext, header) {
			return h, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, filepath.Base(path))
}

// IsSupported reports whether the engine has a handler for path.
func (e *Engine) IsSupported(path string) bool {
	_, err := e.DetectHandler(path)
	return err == nil
}

// Inspect reads all metadata tags from path (format-level + OS xattr).
func (e *Engine) Inspect(path string, profile Profile) (*Report, error) {
	if profile == "" {
		profile = ProfileSafe
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}

	h, err := e.DetectHandler(path)
	if err != nil {
		return nil, err
	}

	tags, err := h.Inspect(path, profile)
	if err != nil {
		return nil, fmt.Errorf("inspect %s (%s): %w", filepath.Base(path), h.Name(), err)
	}

	if e.xattr != nil {
		xtags, xerr := e.xattr.Inspect(path)
		if xerr == nil {
			tags = append(tags, xtags...)
		}
	}

	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].Risk != tags[j].Risk {
			return tags[i].Risk < tags[j].Risk
		}
		if tags[i].Source != tags[j].Source {
			return tags[i].Source < tags[j].Source
		}
		return tags[i].Key < tags[j].Key
	})

	return &Report{
		FilePath: path,
		Format:   h.Name(),
		FileSize: info.Size(),
		Tags:     tags,
	}, nil
}

// Clean strips metadata from path, writes safely via a temporary file, and runs a verification pass.
func (e *Engine) Clean(path string, opts CleanOptions) (*CleanResult, error) {
	if opts.Profile == "" {
		opts.Profile = ProfileSafe
	}

	before, err := e.Inspect(path, opts.Profile)
	if err != nil {
		return nil, err
	}

	h, err := e.DetectHandler(path)
	if err != nil {
		return nil, err
	}

	srcInfo, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	dstPath := opts.OutputPath
	if opts.InPlace {
		dstPath = path
	} else if dstPath == "" {
		dstPath = DefaultOutputPath(path)
	}

	// Write to a temporary file in the target directory for atomic replacement.
	dstDir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return nil, fmt.Errorf("create output directory: %w", err)
	}
	tmpFile, err := os.CreateTemp(dstDir, ".untag-*"+filepath.Ext(dstPath))
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer func() {
		// Clean up temp file if anything failed before rename.
		if _, statErr := os.Stat(tmpPath); statErr == nil {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := h.Clean(path, tmpPath, opts); err != nil {
		return nil, fmt.Errorf("clean %s (%s): %w", filepath.Base(path), h.Name(), err)
	}

	_ = os.Chmod(tmpPath, srcInfo.Mode())

	if err := os.Rename(tmpPath, dstPath); err != nil {
		return nil, fmt.Errorf("finalize output file: %w", err)
	}

	if opts.StripXattr && e.xattr != nil {
		_ = e.xattr.Clean(dstPath)
	}

	// Verification pass: re-inspect the cleaned output file.
	after, err := e.Inspect(dstPath, opts.Profile)
	if err != nil {
		return nil, fmt.Errorf("verify output: %w", err)
	}

	removed := before.RemovableCount() - after.RemovableCount()
	if removed < 0 {
		removed = 0
	}

	return &CleanResult{
		SourcePath:    path,
		OutputPath:    dstPath,
		Before:        before,
		After:         after,
		RemovedCount:  removed,
		VerifiedClean: after.RemovableCount() == 0,
		SizeBefore:    before.FileSize,
		SizeAfter:     after.FileSize,
	}, nil
}

// ScanPaths expands files and directories into a deduplicated list of supported file paths.
func (e *Engine) ScanPaths(inputs []string) ([]string, error) {
	seen := make(map[string]struct{})
	var files []string

	for _, raw := range inputs {
		cleaned := strings.TrimSpace(raw)
		if cleaned == "" {
			continue
		}
		abs, err := filepath.Abs(cleaned)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() {
			if e.IsSupported(abs) {
				if _, ok := seen[abs]; !ok {
					seen[abs] = struct{}{}
					files = append(files, abs)
				}
			}
			continue
		}

		err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil // skip unreadable entries gracefully
			}
			if d.IsDir() {
				name := d.Name()
				if strings.HasPrefix(name, ".") && p != abs {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			if e.IsSupported(p) {
				if _, ok := seen[p]; !ok {
					seen[p] = struct{}{}
					files = append(files, p)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	sort.Strings(files)
	return files, nil
}
