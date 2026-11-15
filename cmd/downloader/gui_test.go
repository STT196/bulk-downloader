package main

import (
	"testing"

	"bulkdownloader/internal/downloader"
)

func TestGUIRequestRejectsNoEpisodes(t *testing.T) {
	req := downloadRequest{Page: downloader.DramaPage{}, Drama: downloader.Drama{}, Episodes: nil}
	if err := req.validate(); err == nil {
		t.Fatal("expected empty episode selection to fail")
	}
}

func TestNoArgumentsOpenGUI(t *testing.T) {
	if got := modeForArgs(nil); got != "gui" {
		t.Fatalf("expected gui mode, got %q", got)
	}
}

func TestGUIStartsWithoutExampleURL(t *testing.T) {
	if defaultDramaURL != "" {
		t.Fatalf("unexpected hardcoded URL: %q", defaultDramaURL)
	}
}

func TestEmptyPresentationIsHidden(t *testing.T) {
	if presentationVisible("", "") {
		t.Fatal("empty presentation should be hidden")
	}
	if !presentationVisible("Synopsis", "") || !presentationVisible("", "poster.jpg") {
		t.Fatal("non-empty presentation should be visible")
	}
}

func TestEmptyEpisodeMessageIsActionable(t *testing.T) {
	if emptyEpisodeMessage == "" {
		t.Fatal("empty episode state needs an instruction")
	}
}
