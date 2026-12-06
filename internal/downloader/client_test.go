package downloader

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseDramaURLUsesAnyHTTPSDomain(t *testing.T) {
	parsed, err := ParseDramaURL("https://new-kiss-domain.example/drama/blossom-in-darkness/")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.BaseURL != "https://new-kiss-domain.example" || parsed.Slug != "blossom-in-darkness" || parsed.Referer == "" {
		t.Fatalf("unexpected page: %+v", parsed)
	}
}

func TestDownloadFileSendsBrowserContextHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() == "" || r.Referer() != "https://kissasia.be/drama/test" {
			http.Error(w, "missing browser context", http.StatusForbidden)
			return
		}
		w.Write([]byte("video"))
	}))
	defer server.Close()

	destination := filepath.Join(t.TempDir(), "video.mp4")
	if err := downloadFile(server.Client(), server.URL, destination, 1, "https://kissasia.be/drama/test", nil, context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadFileReportsProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("video"))
	}))
	defer server.Close()

	var last, total int64
	destination := filepath.Join(t.TempDir(), "video.mp4")
	if err := downloadFile(server.Client(), server.URL, destination, 1, "", func(done, size int64) {
		last, total = done, size
	}, context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if last != 5 || total != 5 {
		t.Fatalf("unexpected progress: %d/%d", last, total)
	}
}

func TestParseDramaURLRejectsNonHTTPS(t *testing.T) {
	if _, err := ParseDramaURL("http://kissasia.be/drama/test"); err == nil {
		t.Fatal("expected non-HTTPS URL to fail")
	}
}

func TestSelectEpisodesSupportsAllOrSpecificNumbers(t *testing.T) {
	all := []Episode{{Number: 1}, {Number: 2}, {Number: 3}}
	selected, err := SelectEpisodes(all, nil)
	if err != nil || len(selected) != 3 {
		t.Fatalf("all selection failed: %v %+v", err, selected)
	}

	selected, err = SelectEpisodes(all, []int{3, 1})
	if err != nil || len(selected) != 2 || selected[0].Number != 1 || selected[1].Number != 3 {
		t.Fatalf("specific selection failed: %v %+v", err, selected)
	}
}

func TestDramaFolderUsesDramaTitle(t *testing.T) {
	if got := DramaFolder("C:\\Downloads\\Dramas", "Blossom: In Darkness"); got != "C:\\Downloads\\Dramas\\Blossom In Darkness" {
		t.Fatalf("unexpected folder: %q", got)
	}
}

func TestPauseBlocksUntilResume(t *testing.T) {
	pause := NewPause()
	pause.Pause()
	done := make(chan error, 1)
	go func() { done <- pause.wait(context.Background()) }()
	select {
	case <-done:
		t.Fatal("wait returned while paused")
	case <-time.After(50 * time.Millisecond):
	}
	pause.Resume()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("wait did not return after resume")
	}
}

func TestPauseWaitReturnsOnCancel(t *testing.T) {
	pause := NewPause()
	pause.Pause()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := pause.wait(ctx); err == nil {
		t.Fatal("expected cancellation while paused")
	}
}

func TestDramaMetadataIncludesDescriptionAndThumbnail(t *testing.T) {
	var drama Drama
	err := json.Unmarshal([]byte(`{"title":"Example","description":"A story","thumbnail":"https://img.example/poster.jpg"}`), &drama)
	if err != nil {
		t.Fatal(err)
	}
	if drama.Description != "A story" || drama.Thumbnail != "https://img.example/poster.jpg" {
		t.Fatalf("metadata fields missing: %+v", drama)
	}
}

func TestDownloadFileUsesMultipleByteRanges(t *testing.T) {
	payload := []byte(strings.Repeat("0123456789", 100))
	var ranges int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.Header().Set("Accept-Ranges", "bytes")
			return
		}
		start, end := 0, len(payload)-1
		if value := r.Header.Get("Range"); value != "" {
			if _, err := fmt.Sscanf(value, "bytes=%d-%d", &start, &end); err != nil {
				t.Fatal(err)
			}
			ranges++
			w.WriteHeader(http.StatusPartialContent)
		}
		w.Write(payload[start : end+1])
	}))
	defer server.Close()

	destination := filepath.Join(t.TempDir(), "video.mp4")
	if err := downloadFile(server.Client(), server.URL, destination, 4, "", nil, context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) || ranges < 2 {
		t.Fatalf("unexpected download: bytes=%d ranges=%d", len(got), ranges)
	}
}
