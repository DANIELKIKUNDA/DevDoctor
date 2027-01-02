package architecture

import "testing"

func TestInventorySharedHeaderLanguage(t *testing.T) {
	for path, want := range map[string]string{
		"src/Widget.h": "C/C++", "inc/API.H": "C/C++",
		"src/engine.c": "C", "src/Widget.cpp": "C++", "inc/Widget.hpp": "C++",
	} {
		if got := SourceLanguage(path); got != want {
			t.Errorf("SourceLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}
