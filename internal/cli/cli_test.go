package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/eemirhanzeyrek/untag/internal/formats"
	"github.com/eemirhanzeyrek/untag/internal/metadata"
)

func TestCheckAndJSONModes(t *testing.T) {
	tmp := t.TempDir()
	cleanPNG := filepath.Join(tmp, "clean.png")

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(cleanPNG, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write clean png: %v", err)
	}

	eng := formats.DefaultEngine()

	// 1. Clean file passes --check --json with exit nil and clean=true.
	var out bytes.Buffer
	err := Run(&out, eng, Config{
		Paths:   []string{cleanPNG},
		Check:   true,
		JSON:    true,
		Profile: metadata.ProfileSafe,
	})
	if err != nil {
		t.Fatalf("expected nil error for clean file, got %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid JSON output, got error %v\noutput:\n%s", err, out.String())
	}

	// 2. Dirty PNG with a tEXt chunk fails --check with ErrMetadataFound.
	dirtyPNG := filepath.Join(tmp, "dirty.png")
	rawPNG := buf.Bytes()
	iendIdx := bytes.Index(rawPNG, []byte("IEND")) - 4
	var dirtyBuf bytes.Buffer
	dirtyBuf.Write(rawPNG[:iendIdx])
	// Write a minimal tEXt chunk ("Author\x00Jane Doe") with valid length and CRC placeholder (PNGHandler reads length/type/data).
	payload := []byte("Author\x00Jane Doe")
	dirtyBuf.Write([]byte{0, 0, 0, byte(len(payload))})
	dirtyBuf.WriteString("tEXt")
	dirtyBuf.Write(payload)
	dirtyBuf.Write([]byte{0, 0, 0, 0})
	dirtyBuf.Write(rawPNG[iendIdx:])
	if err := os.WriteFile(dirtyPNG, dirtyBuf.Bytes(), 0644); err != nil {
		t.Fatalf("write dirty png: %v", err)
	}

	out.Reset()
	err = Run(&out, eng, Config{
		Paths:   []string{dirtyPNG},
		Check:   true,
		JSON:    true,
		Profile: metadata.ProfileSafe,
	})
	if !errors.Is(err, ErrMetadataFound) {
		t.Fatalf("expected ErrMetadataFound for dirty file, got %v\noutput:\n%s", err, out.String())
	}
}
