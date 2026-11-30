package tui

import (
	"reflect"
	"testing"
	"unicode/utf8"
)

func TestParseDroppedPathsUnix(t *testing.T) {
	input := `/Users/test/Desktop/my\ photo.jpg '/Users/test/Desktop/doc 1.pdf' /tmp/a.png`
	got := parseDroppedPathsForOS(input, false)
	want := []string{
		"/Users/test/Desktop/my photo.jpg",
		"/Users/test/Desktop/doc 1.pdf",
		"/tmp/a.png",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDroppedPathsForOS(unix) = %#v, want %#v", got, want)
	}
}

func TestParseDroppedPathsWindows(t *testing.T) {
	input := `"C:\Users\Alice\My Photos\pic 1.jpg" C:\Users\Alice\doc.pdf`
	got := parseDroppedPathsForOS(input, true)
	want := []string{
		`C:\Users\Alice\My Photos\pic 1.jpg`,
		`C:\Users\Alice\doc.pdf`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDroppedPathsForOS(windows) = %#v, want %#v", got, want)
	}
}

func TestTruncateRunesUTF8(t *testing.T) {
	got := truncateRunes("café_résumé_日本語_photo.jpg", 10)
	if !utf8.ValidString(got) {
		t.Fatalf("truncateRunes produced invalid UTF-8: %q", got)
	}
	if len([]rune(got)) != 10 {
		t.Fatalf("expected 10 runes, got %d (%q)", len([]rune(got)), got)
	}
}
