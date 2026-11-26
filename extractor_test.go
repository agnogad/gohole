package main

import (
	"net/url"
	"testing"
)

func TestNormalizeURLAndPlatform(t *testing.T) {
	u, err := normalizeURL("youtube.com/watch?v=dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u != "https://youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Fatalf("got %q", u)
	}
	if p := detectPlatform(u); p != "YouTube" {
		t.Fatalf("expected YouTube, got %q", p)
	}
	if p := detectPlatform("https://x.com/user/status/123"); p != "X" {
		t.Fatalf("expected X, got %q", p)
	}
	if p := detectPlatform("https://www.tiktok.com/@u/video/1"); p != "TikTok" {
		t.Fatalf("expected TikTok, got %q", p)
	}
}

func TestExtractMetaAndSanitize(t *testing.T) {
	doc := `<html><head>
		<meta property="og:title" content="Test Video" />
		<meta property="og:video" content="/media/clip.mp4" />
	</head></html>`
	if got := extractMeta(doc, "og:title"); got != "Test Video" {
		t.Fatalf("expected Test Video, got %q", got)
	}
	base, _ := url.Parse("https://example.com/post/1")
	if got := resolveRelativeURL(base, extractMeta(doc, "og:video")); got != "https://example.com/media/clip.mp4" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeFilename(`hello: "world"/test?`); got != "hello_ _world_test_" {
		t.Fatalf("got %q", got)
	}
}
