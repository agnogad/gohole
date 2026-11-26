package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var httpClient = &http.Client{
	Timeout: 25 * time.Second,
}

func emitAnalyzeLog(rawURL, step string, progress float64) {
	AnalyzeLog.Broadcast(AnalyzeLogEvent{
		URL:      rawURL,
		Step:     step,
		Progress: progress,
	})
}

// Analyze inspects a URL and extracts all available download formats.
func (g *Gohole) Analyze(ctx context.Context, rawURL string) (AnalyzeResult, error) {
	u, err := normalizeURL(rawURL)
	if err != nil {
		return AnalyzeResult{}, err
	}

	platform := detectPlatform(u)
	emitAnalyzeLog(rawURL, "[+] Resolving "+platform+" event horizon...", 15)

	g.mu.Lock()
	ytDlpBin := g.resolveYtDlpLocked()
	cobaltAPI := g.settings.CobaltAPI
	g.mu.Unlock()

	// 1. Try yt-dlp on desktop when available (supports 1000+ sites: YouTube, TikTok, Instagram, X, etc.)
	if ytDlpBin != "" {
		emitAnalyzeLog(rawURL, "[+] Fetching metadata...", 38)
		res, err := g.analyzeWithYtDlp(ctx, ytDlpBin, u, platform)
		if err == nil && len(res.Formats) > 0 {
			emitAnalyzeLog(rawURL, "[+] Detecting media...", 78)
			emitAnalyzeLog(rawURL, "[+] Preparing download...", 100)
			return res, nil
		}
	}

	// 2. Try Cobalt API if configured (great for Android or when yt-dlp isn't installed)
	if cobaltAPI != "" {
		emitAnalyzeLog(rawURL, "[+] Querying Cobalt extractor...", 52)
		res, err := g.analyzeWithCobalt(ctx, cobaltAPI, u, platform)
		if err == nil && len(res.Formats) > 0 {
			emitAnalyzeLog(rawURL, "[+] Preparing download...", 100)
			return res, nil
		}
	}

	// 3. Built-in pure-Go extractor (direct media, Reddit JSON, HTML OpenGraph / video / audio / image)
	emitAnalyzeLog(rawURL, "[+] Fetching metadata...", 48)
	res, err := g.analyzePureGo(ctx, u, platform)
	if err != nil {
		return AnalyzeResult{}, err
	}
	emitAnalyzeLog(rawURL, "[+] Detecting media...", 82)
	emitAnalyzeLog(rawURL, "[+] Preparing download...", 100)
	return res, nil
}

func normalizeURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("please enter a valid URL")
	}
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		s = "https://" + s
	}
	parsed, err := url.ParseRequestURI(s)
	if err != nil || parsed.Host == "" {
		return "", errors.New("invalid URL format")
	}
	return parsed.String(), nil
}

func detectPlatform(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "Web"
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case strings.Contains(host, "youtube.com") || strings.Contains(host, "youtu.be"):
		return "YouTube"
	case strings.Contains(host, "tiktok.com"):
		return "TikTok"
	case strings.Contains(host, "instagram.com"):
		return "Instagram"
	case strings.Contains(host, "x.com") || strings.Contains(host, "twitter.com") || strings.Contains(host, "twimg.com"):
		return "X"
	case strings.Contains(host, "discord.com") || strings.Contains(host, "discordapp."):
		return "Discord"
	case strings.Contains(host, "reddit.com") || strings.Contains(host, "redd.it"):
		return "Reddit"
	case strings.Contains(host, "twitch.tv"):
		return "Twitch"
	case strings.Contains(host, "soundcloud.com"):
		return "SoundCloud"
	case strings.Contains(host, "vimeo.com"):
		return "Vimeo"
	case strings.Contains(host, "facebook.com") || strings.Contains(host, "fb.watch"):
		return "Facebook"
	case strings.Contains(host, "pinterest."):
		return "Pinterest"
	default:
		return "Web"
	}
}

type ytdlpJSON struct {
	Title     string  `json:"title"`
	Thumbnail string  `json:"thumbnail"`
	Duration  float64 `json:"duration"`
	Extractor string  `json:"extractor_key"`
	Formats   []struct {
		FormatID       string  `json:"format_id"`
		Ext            string  `json:"ext"`
		VCodec         string  `json:"vcodec"`
		ACodec         string  `json:"acodec"`
		Height         int     `json:"height"`
		ABR            float64 `json:"abr"`
		Filesize       int64   `json:"filesize"`
		FilesizeApprox int64   `json:"filesize_approx"`
		URL            string  `json:"url"`
	} `json:"formats"`
}

func (g *Gohole) analyzeWithYtDlp(ctx context.Context, bin, rawURL, platform string) (AnalyzeResult, error) {
	tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(tctx, bin,
		"--dump-single-json",
		"--no-warnings",
		"--no-playlist",
		rawURL,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return AnalyzeResult{}, fmt.Errorf("yt-dlp failed: %s", strings.TrimSpace(stderr.String()))
	}

	var info ytdlpJSON
	if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
		return AnalyzeResult{}, err
	}

	res := AnalyzeResult{
		URL:       rawURL,
		Title:     info.Title,
		Thumbnail: info.Thumbnail,
		Duration:  formatDuration(int(info.Duration)),
		Platform:  platform,
		Engine:    "yt-dlp",
	}
	if res.Title == "" {
		res.Title = platform + " Media"
	}

	// Collect best video resolutions (preferring mp4 / merged video+audio).
	videoByHeight := make(map[int]MediaFormat)
	var bestAudio MediaFormat

	for _, f := range info.Formats {
		sizeBytes := f.Filesize
		if sizeBytes == 0 {
			sizeBytes = f.FilesizeApprox
		}
		hasVideo := f.VCodec != "" && f.VCodec != "none"
		hasAudio := f.ACodec != "" && f.ACodec != "none"

		if hasVideo && f.Height > 0 {
			existing, ok := videoByHeight[f.Height]
			// Prefer mp4 or combined audio+video if available
			isBetter := !ok || (f.Ext == "mp4" && existing.Ext != "mp4") || (hasAudio && existing.FormatID == "")
			if isBetter {
				selector := fmt.Sprintf("bestvideo[height<=%d][ext=mp4]+bestaudio[ext=m4a]/best[height<=%d]/%s", f.Height, f.Height, f.FormatID)
				videoByHeight[f.Height] = MediaFormat{
					ID:        fmt.Sprintf("vid-%d", f.Height),
					Kind:      "video",
					Label:     "Video",
					Quality:   fmt.Sprintf("%dp", f.Height),
					Ext:       "mp4",
					Size:      formatBytes(sizeBytes),
					SizeBytes: sizeBytes,
					FormatID:  selector,
					Engine:    "yt-dlp",
				}
			}
		} else if hasAudio && !hasVideo {
			if bestAudio.ID == "" || f.ABR > 0 {
				abr := int(f.ABR)
				q := "Audio"
				if abr > 0 {
					q = fmt.Sprintf("%dkbps", abr)
				}
				bestAudio = MediaFormat{
					ID:        "aud-best",
					Kind:      "audio",
					Label:     "Audio",
					Quality:   q,
					Ext:       "mp3",
					Size:      formatBytes(sizeBytes),
					SizeBytes: sizeBytes,
					FormatID:  "bestaudio/best",
					Engine:    "yt-dlp",
				}
			}
		}
	}

	heights := make([]int, 0, len(videoByHeight))
	for h := range videoByHeight {
		heights = append(heights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))

	// Keep top 4 resolutions to match the clean card UI
	for i, h := range heights {
		if i >= 4 {
			break
		}
		res.Formats = append(res.Formats, videoByHeight[h])
	}

	if len(res.Formats) == 0 {
		res.Formats = append(res.Formats, MediaFormat{
			ID:       "vid-best",
			Kind:     "video",
			Label:    "Video",
			Quality:  "Best",
			Ext:      "mp4",
			FormatID: "bestvideo+bestaudio/best",
			Engine:   "yt-dlp",
		})
	}

	if bestAudio.ID != "" {
		res.Formats = append(res.Formats, bestAudio)
	} else {
		res.Formats = append(res.Formats, MediaFormat{
			ID:       "aud-best",
			Kind:     "audio",
			Label:    "Audio",
			Quality:  "192kbps",
			Ext:      "mp3",
			FormatID: "bestaudio/best",
			Engine:   "yt-dlp",
		})
	}

	if info.Thumbnail != "" {
		res.Formats = append(res.Formats, MediaFormat{
			ID:      "thumb-0",
			Kind:    "image",
			Label:   "Thumbnail",
			Quality: "Original",
			Ext:     "jpg",
			URL:     info.Thumbnail,
			Engine:  "direct",
		})
	}

	return res, nil
}

func (g *Gohole) analyzeWithCobalt(ctx context.Context, endpoint, rawURL, platform string) (AnalyzeResult, error) {
	payload, _ := json.Marshal(map[string]any{
		"url":          rawURL,
		"videoQuality": "1080",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/", bytes.NewReader(payload))
	if err != nil {
		return AnalyzeResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return AnalyzeResult{}, err
	}
	defer resp.Body.Close()

	var body struct {
		Status   string `json:"status"`
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Picker   []struct {
			Type  string `json:"type"`
			URL   string `json:"url"`
			Thumb string `json:"thumb"`
		} `json:"picker"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return AnalyzeResult{}, err
	}

	res := AnalyzeResult{
		URL:      rawURL,
		Title:    body.Filename,
		Platform: platform,
		Engine:   "cobalt",
	}
	if res.Title == "" {
		res.Title = platform + " Media"
	}

	if body.URL != "" {
		ext := extFromURL(body.URL, "mp4")
		kind := kindFromExt(ext)
		res.Formats = append(res.Formats, MediaFormat{
			ID:      "cobalt-0",
			Kind:    kind,
			Label:   strings.Title(kind),
			Quality: "Best",
			Ext:     ext,
			URL:     body.URL,
			Engine:  "direct",
		})
	}
	for i, p := range body.Picker {
		ext := extFromURL(p.URL, "mp4")
		kind := p.Type
		if kind == "" {
			kind = kindFromExt(ext)
		}
		if res.Thumbnail == "" && p.Thumb != "" {
			res.Thumbnail = p.Thumb
		}
		res.Formats = append(res.Formats, MediaFormat{
			ID:      fmt.Sprintf("cobalt-p-%d", i),
			Kind:    kind,
			Label:   strings.Title(kind),
			Quality: fmt.Sprintf("Item %d", i+1),
			Ext:     ext,
			URL:     p.URL,
			Engine:  "direct",
		})
	}
	if len(res.Formats) == 0 {
		return AnalyzeResult{}, errors.New("cobalt returned no media")
	}
	return res, nil
}

func (g *Gohole) analyzePureGo(ctx context.Context, rawURL, platform string) (AnalyzeResult, error) {
	if platform == "Reddit" {
		if res, err := analyzeRedditJSON(ctx, rawURL); err == nil && len(res.Formats) > 0 {
			return res, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return AnalyzeResult{}, err
	}
	req.Header.Set("User-Agent", browserUA)

	resp, err := httpClient.Do(req)
	if err != nil {
		return AnalyzeResult{}, fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return AnalyzeResult{}, fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "audio/") || strings.HasPrefix(ct, "image/") {
		ext := extFromContentType(ct, rawURL)
		kind := kindFromExt(ext)
		size := resp.ContentLength
		if size < 0 {
			size = 0
		}
		name := path.Base(resp.Request.URL.Path)
		if name == "" || name == "/" || name == "." {
			name = platform + " " + kind
		}
		thumb := ""
		if kind == "image" {
			thumb = rawURL
		}
		return AnalyzeResult{
			URL:       rawURL,
			Title:     name,
			Thumbnail: thumb,
			Platform:  platform,
			Engine:    "direct",
			Formats: []MediaFormat{
				{
					ID:        "direct-0",
					Kind:      kind,
					Label:     strings.Title(kind),
					Quality:   "Original",
					Ext:       ext,
					Size:      formatBytes(size),
					SizeBytes: size,
					URL:       resp.Request.URL.String(),
					Engine:    "direct",
				},
			},
		}, nil
	}

	// Parse HTML up to 1.5MB
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1536*1024))
	if err != nil {
		return AnalyzeResult{}, err
	}
	doc := string(bodyBytes)

	title := firstNonEmpty(
		extractMeta(doc, "og:title"),
		extractMeta(doc, "twitter:title"),
		extractTitle(doc),
		platform+" Media",
	)
	thumb := resolveRelativeURL(resp.Request.URL, firstNonEmpty(
		extractMeta(doc, "og:image"),
		extractMeta(doc, "twitter:image"),
	))

	res := AnalyzeResult{
		URL:       rawURL,
		Title:     html.UnescapeString(strings.TrimSpace(title)),
		Thumbnail: thumb,
		Platform:  platform,
		Engine:    "direct",
	}

	seen := map[string]bool{}
	addFormat := func(kind, label, quality, mediaURL string) {
		mediaURL = resolveRelativeURL(resp.Request.URL, html.UnescapeString(strings.TrimSpace(mediaURL)))
		if mediaURL == "" || seen[mediaURL] {
			return
		}
		seen[mediaURL] = true
		ext := extFromURL(mediaURL, defaultExtForKind(kind))
		res.Formats = append(res.Formats, MediaFormat{
			ID:      fmt.Sprintf("og-%d", len(res.Formats)),
			Kind:    kind,
			Label:   label,
			Quality: quality,
			Ext:     ext,
			URL:     mediaURL,
			Engine:  "direct",
		})
	}

	for _, key := range []string{"og:video:secure_url", "og:video:url", "og:video", "twitter:player:stream"} {
		if v := extractMeta(doc, key); v != "" {
			addFormat("video", "Video", "Stream", v)
		}
	}
	for _, m := range reVideoSrc.FindAllStringSubmatch(doc, 5) {
		addFormat("video", "Video", "Direct", m[1])
	}
	for _, key := range []string{"og:audio:secure_url", "og:audio:url", "og:audio"} {
		if v := extractMeta(doc, key); v != "" {
			addFormat("audio", "Audio", "Stream", v)
		}
	}
	for _, m := range reAudioSrc.FindAllStringSubmatch(doc, 3) {
		addFormat("audio", "Audio", "Direct", m[1])
	}
	if thumb != "" {
		addFormat("image", "Thumbnail", "Original", thumb)
	}

	if len(res.Formats) == 0 {
		return AnalyzeResult{}, errors.New("no downloadable media found; install yt-dlp in Settings for full social media support")
	}
	return res, nil
}

func analyzeRedditJSON(ctx context.Context, rawURL string) (AnalyzeResult, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return AnalyzeResult{}, err
	}
	u.RawQuery = ""
	jsonURL := strings.TrimRight(u.String(), "/") + ".json"

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, jsonURL, nil)
	req.Header.Set("User-Agent", "Gohole/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return AnalyzeResult{}, err
	}
	defer resp.Body.Close()

	var listings []struct {
		Data struct {
			Children []struct {
				Data struct {
					Title     string `json:"title"`
					Thumbnail string `json:"thumbnail"`
					URL       string `json:"url"`
					Media     *struct {
						RedditVideo *struct {
							FallbackURL string `json:"fallback_url"`
							Height      int    `json:"height"`
							Duration    int    `json:"duration"`
						} `json:"reddit_video"`
					} `json:"media"`
				} `json:"data"`
			} `json:"children"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listings); err != nil || len(listings) == 0 || len(listings[0].Data.Children) == 0 {
		return AnalyzeResult{}, errors.New("not a reddit post")
	}

	post := listings[0].Data.Children[0].Data
	res := AnalyzeResult{
		URL:       rawURL,
		Title:     post.Title,
		Thumbnail: post.Thumbnail,
		Platform:  "Reddit",
		Engine:    "direct",
	}
	if post.Media != nil && post.Media.RedditVideo != nil && post.Media.RedditVideo.FallbackURL != "" {
		rv := post.Media.RedditVideo
		res.Duration = formatDuration(rv.Duration)
		q := "Video"
		if rv.Height > 0 {
			q = fmt.Sprintf("%dp", rv.Height)
		}
		res.Formats = append(res.Formats, MediaFormat{
			ID:      "reddit-vid",
			Kind:    "video",
			Label:   "Video",
			Quality: q,
			Ext:     "mp4",
			URL:     rv.FallbackURL,
			Engine:  "direct",
		})
	}
	if strings.HasSuffix(strings.ToLower(post.URL), ".jpg") ||
		strings.HasSuffix(strings.ToLower(post.URL), ".png") ||
		strings.HasSuffix(strings.ToLower(post.URL), ".gif") {
		ext := extFromURL(post.URL, "jpg")
		res.Formats = append(res.Formats, MediaFormat{
			ID:      "reddit-img",
			Kind:    "image",
			Label:   "Image",
			Quality: "Original",
			Ext:     ext,
			URL:     post.URL,
			Engine:  "direct",
		})
	}
	return res, nil
}

// InstallYtDlp downloads the official yt-dlp standalone binary into app data dir (Desktop).
func (g *Gohole) InstallYtDlp(ctx context.Context) (AppSettings, error) {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return g.GetSettings(), errors.New("yt-dlp binary installation is only supported on desktop; use Cobalt API in Settings on mobile")
	}

	var dlURL, binName string
	switch runtime.GOOS {
	case "linux":
		dlURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_linux"
		binName = "yt-dlp"
	case "darwin":
		dlURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos"
		binName = "yt-dlp"
	case "windows":
		dlURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe"
		binName = "yt-dlp.exe"
	default:
		return g.GetSettings(), fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}

	binDir := filepath.Join(g.dataDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return g.GetSettings(), err
	}
	target := filepath.Join(binDir, binName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return g.GetSettings(), err
	}
	req.Header.Set("User-Agent", browserUA)
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return g.GetSettings(), err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return g.GetSettings(), fmt.Errorf("failed to download yt-dlp: HTTP %d", resp.StatusCode)
	}

	tmp := target + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return g.GetSettings(), err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return g.GetSettings(), err
	}
	f.Close()

	if err := os.Rename(tmp, target); err != nil {
		return g.GetSettings(), err
	}

	g.mu.Lock()
	g.settings.YtDlpPath = target
	g.refreshYtDlpStatusLocked()
	_ = g.saveSettingsLocked()
	out := g.settings
	g.mu.Unlock()
	return out, nil
}

var (
	reTitle    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reVideoSrc = regexp.MustCompile(`(?is)<(?:video|source)[^>]+src=["']([^"']+\.(?:mp4|webm|m4v|mov)[^"']*)["']`)
	reAudioSrc = regexp.MustCompile(`(?is)<(?:audio|source)[^>]+src=["']([^"']+\.(?:mp3|m4a|ogg|wav)[^"']*)["']`)
)

func extractTitle(doc string) string {
	m := reTitle.FindStringSubmatch(doc)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

func extractMeta(doc, prop string) string {
	p := regexp.QuoteMeta(prop)
	re1 := regexp.MustCompile(fmt.Sprintf(`(?is)<meta[^>]+(?:property|name)=["']%s["'][^>]+content=["']([^"']+)["']`, p))
	if m := re1.FindStringSubmatch(doc); len(m) > 1 {
		return m[1]
	}
	re2 := regexp.MustCompile(fmt.Sprintf(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']%s["']`, p))
	if m := re2.FindStringSubmatch(doc); len(m) > 1 {
		return m[1]
	}
	return ""
}

func resolveRelativeURL(base *url.URL, raw string) string {
	if raw == "" || base == nil {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(u).String()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func extFromURL(rawURL, fallback string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fallback
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
	if ext == "" || len(ext) > 5 {
		return fallback
	}
	return ext
}

func extFromContentType(ct, rawURL string) string {
	switch {
	case strings.Contains(ct, "mp4"):
		return "mp4"
	case strings.Contains(ct, "webm"):
		return "webm"
	case strings.Contains(ct, "mpeg") || strings.Contains(ct, "mp3"):
		return "mp3"
	case strings.Contains(ct, "ogg"):
		return "ogg"
	case strings.Contains(ct, "png"):
		return "png"
	case strings.Contains(ct, "webp"):
		return "webp"
	case strings.Contains(ct, "gif"):
		return "gif"
	case strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg"):
		return "jpg"
	default:
		return extFromURL(rawURL, "bin")
	}
}

func kindFromExt(ext string) string {
	switch strings.ToLower(ext) {
	case "mp4", "webm", "mkv", "mov", "avi", "m4v":
		return "video"
	case "mp3", "m4a", "ogg", "wav", "flac", "aac":
		return "audio"
	case "jpg", "jpeg", "png", "webp", "gif", "avif":
		return "image"
	default:
		return "video"
	}
}

func defaultExtForKind(kind string) string {
	switch kind {
	case "audio":
		return "mp3"
	case "image":
		return "jpg"
	default:
		return "mp4"
	}
}

func formatDuration(sec int) string {
	if sec <= 0 {
		return ""
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func formatBytes(b int64) string {
	if b <= 0 {
		return ""
	}
	const unit = 1024
	if b < unit {
		return strconv.FormatInt(b, 10) + " B"
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
