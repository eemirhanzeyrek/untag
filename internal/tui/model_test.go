package tui

import (
	"reflect"
	"testing"
)

func TestParseDroppedPaths(t *testing.T) {
	input := `/Users/test/Desktop/my\ photo.jpg '/Users/test/Desktop/doc 1.pdf' /tmp/a.png`
	got := parseDroppedPaths(input)
	want := []string{
		"/Users/test/Desktop/my photo.jpg",
		"/Users/test/Desktop/doc 1.pdf",
		"/tmp/a.png",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDroppedPaths() = %#v, want %#v", got, want)
	}
}
