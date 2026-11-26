package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GetDownloads returns all tracked download items (newest first).
func (g *Gohole) GetDownloads() []DownloadItem {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]DownloadItem, 0, len(g.downloads))
	for i := len(g.downloads) - 1; i >= 0; i-- {
		out = append(out, *g.downloads[i])
	}
	return out
}

// StartDownload queues and starts downloading the selected format in the background.
func (g *Gohole) StartDownload(req DownloadRequest) (DownloadItem, error) {
	g.mu.Lock()
	dlDir := g.settings.DownloadDir
	ytDlpBin := g.resolveYtDlpLocked()
	g.mu.Unlock()

	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		return DownloadItem{}, fmt.Errorf("cannot create download dir: %w", err)
	}

	ext := req.Ext
	if ext == "" {
		ext = defaultExtForKind(req.Kind)
	}
	safeTitle := sanitizeFilename(req.Title)
	if safeTitle == "" {
		safeTitle = "gohole_media"
	}
	id := fmt.Sprintf("dl-%d", time.Now().UnixNano())
	filename := fmt.Sprintf("%s.%s", safeTitle, ext)
	targetPath := uniquePath(filepath.Join(dlDir, filename))
	filename = filepath.Base(targetPath)

	item := &DownloadItem{
		ID:        id,
		URL:       req.URL,
		Title:     req.Title,
		Filename:  filename,
		Thumbnail: req.Thumbnail,
		Kind:      req.Kind,
		Quality:   req.Quality,
		Ext:       ext,
		Status:    "downloading",
		FilePath:  targetPath,
		CreatedAt: time.Now().Unix(),
	}

	ctx, cancel := context.WithCancel(context.Background())

	g.mu.Lock()
	g.downloads = append(g.downloads, item)
	g.cancels[id] = cancel
	g.mu.Unlock()

	DownloadUpdated.Broadcast(*item)

	go func() {
		defer func() {
			g.mu.Lock()
			delete(g.cancels, id)
			g.mu.Unlock()
		}()

		var err error
		if req.Engine == "yt-dlp" && ytDlpBin != "" {
			err = g.runYtDlpDownload(ctx, ytDlpBin, item, req)
		} else {
			dlURL := req.DirectURL
			if dlURL == "" {
				dlURL = req.URL
			}
			err = g.runDirectDownload(ctx, item, dlURL)
		}

		g.mu.Lock()
		if ctx.Err() != nil {
			item.Status = "cancelled"
			item.Speed = ""
		} else if err != nil {
			item.Status = "failed"
			item.Error = err.Error()
			item.Speed = ""
		} else {
			item.Status = "completed"
			item.Progress = 100
			item.Speed = ""
			if info, statErr := os.Stat(item.FilePath); statErr == nil {
				item.TotalBytes = info.Size()
				item.DownloadedBytes = info.Size()
			}
		}
		snapshot := *item
		g.mu.Unlock()

		DownloadUpdated.Broadcast(snapshot)
	}()

	return *item, nil
}

// CancelDownload cancels an active download.
func (g *Gohole) CancelDownload(id string) error {
	g.mu.Lock()
	cancel, ok := g.cancels[id]
	g.mu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	return nil
}

// RemoveDownload removes a download entry from the list (cancelling if active).
func (g *Gohole) RemoveDownload(id string) {
	_ = g.CancelDownload(id)
	g.mu.Lock()
	defer g.mu.Unlock()
	filtered := g.downloads[:0]
	for _, d := range g.downloads {
		if d.ID != id {
			filtered = append(filtered, d)
		}
	}
	g.downloads = filtered
}

// ClearCompleted removes all non-active downloads from the list.
func (g *Gohole) ClearCompleted() {
	g.mu.Lock()
	defer g.mu.Unlock()
	filtered := g.downloads[:0]
	for _, d := range g.downloads {
		if d.Status == "downloading" || d.Status == "queued" {
			filtered = append(filtered, d)
		}
	}
	g.downloads = filtered
}

var reYtDlpProgress = regexp.MustCompile(`\[download\]\s+([\d.]+)%\s+of\s+~?([\d.]+\w+)(?:\s+at\s+([\d.]+\w+/s))?`)

func (g *Gohole) runYtDlpDownload(ctx context.Context, bin string, item *DownloadItem, req DownloadRequest) error {
	outTmpl := strings.TrimSuffix(item.FilePath, filepath.Ext(item.FilePath)) + ".%(ext)s"
	args := []string{
		"--newline",
		"--no-warnings",
		"--no-playlist",
		"-o", outTmpl,
		"--print", "after_move:filepath",
	}

	if req.Kind == "audio" {
		args = append(args, "-x", "--audio-format", item.Ext)
		if req.FormatID != "" {
			args = append(args, "-f", req.FormatID)
		}
	} else {
		if req.FormatID != "" {
			args = append(args, "-f", req.FormatID)
		}
		args = append(args, "--merge-output-format", item.Ext)
	}
	args = append(args, req.URL)

	cmd := exec.CommandContext(ctx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	scanner := bufio.NewScanner(stdout)
	lastEmit := time.Now()
	var lastLine string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lastLine = line

		if m := reYtDlpProgress.FindStringSubmatch(line); len(m) >= 3 {
			pct, _ := strconv.ParseFloat(m[1], 64)
			total := parseHumanSize(m[2])
			speed := ""
			if len(m) >= 4 {
				speed = m[3]
			}
			g.mu.Lock()
			item.Progress = pct
			if total > 0 {
				item.TotalBytes = total
				item.DownloadedBytes = int64(float64(total) * pct / 100.0)
			}
			item.Speed = speed
			snapshot := *item
			g.mu.Unlock()

			if time.Since(lastEmit) > 120*time.Millisecond {
				DownloadUpdated.Broadcast(snapshot)
				lastEmit = time.Now()
			}
		} else if filepath.IsAbs(line) {
			if _, statErr := os.Stat(line); statErr == nil {
				g.mu.Lock()
				item.FilePath = line
				item.Filename = filepath.Base(line)
				g.mu.Unlock()
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("yt-dlp error: %s", lastLine)
	}
	return nil
}

func (g *Gohole) runDirectDownload(ctx context.Context, item *DownloadItem, dlURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", browserUA)

	resp, err := (&http.Client{Timeout: 0}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(item.FilePath)
	if err != nil {
		return err
	}
	defer f.Close()

	total := resp.ContentLength
	if total > 0 {
		g.mu.Lock()
		item.TotalBytes = total
		g.mu.Unlock()
	}

	buf := make([]byte, 32*1024)
	var downloaded int64
	lastEmit := time.Now()
	lastBytes := int64(0)
	lastTick := time.Now()

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return wErr
			}
			downloaded += int64(n)

			if time.Since(lastEmit) > 120*time.Millisecond {
				dt := time.Since(lastTick).Seconds()
				speedStr := ""
				if dt > 0 {
					bps := float64(downloaded-lastBytes) / dt
					speedStr = formatBytes(int64(bps)) + "/s"
				}
				lastBytes = downloaded
				lastTick = time.Now()

				g.mu.Lock()
				item.DownloadedBytes = downloaded
				if total > 0 {
					item.Progress = (float64(downloaded) / float64(total)) * 100.0
				} else {
					item.Progress = 50 // indeterminate
				}
				item.Speed = speedStr
				snapshot := *item
				g.mu.Unlock()

				DownloadUpdated.Broadcast(snapshot)
				lastEmit = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = os.Remove(item.FilePath)
			return readErr
		}
	}
	return nil
}

var reInvalidFile = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func sanitizeFilename(name string) string {
	s := reInvalidFile.ReplaceAllString(strings.TrimSpace(name), "_")
	s = strings.Trim(s, ". ")
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func uniquePath(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 1; i < 1000; i++ {
		cand := fmt.Sprintf("%s_%d%s", base, i, ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return p
}

func parseHumanSize(s string) int64 {
	s = strings.TrimSpace(s)
	mult := float64(1)
	switch {
	case strings.HasSuffix(s, "GiB"):
		mult = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "GiB")
	case strings.HasSuffix(s, "MiB"):
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "MiB")
	case strings.HasSuffix(s, "KiB"):
		mult = 1024
		s = strings.TrimSuffix(s, "KiB")
	case strings.HasSuffix(s, "GB"):
		mult = 1000 * 1000 * 1000
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MB"):
		mult = 1000 * 1000
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "KB"):
		mult = 1000
		s = strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return int64(v * mult)
}
