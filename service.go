package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

// MediaFormat represents a single downloadable variant extracted from a URL.
type MediaFormat struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // "video" | "audio" | "image"
	Label     string `json:"label"`
	Quality   string `json:"quality"`
	Ext       string `json:"ext"`
	Size      string `json:"size"`
	SizeBytes int64  `json:"sizeBytes"`
	URL       string `json:"url"`
	FormatID  string `json:"formatId"`
	Engine    string `json:"engine"` // "yt-dlp" | "cobalt" | "direct"
}

// AnalyzeResult is returned by Analyze when media options are found.
type AnalyzeResult struct {
	URL       string        `json:"url"`
	Title     string        `json:"title"`
	Thumbnail string        `json:"thumbnail"`
	Duration  string        `json:"duration"`
	Platform  string        `json:"platform"`
	Formats   []MediaFormat `json:"formats"`
	Engine    string        `json:"engine"`
}

// DownloadRequest starts a download for a chosen format.
type DownloadRequest struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	Thumbnail string `json:"thumbnail"`
	Kind      string `json:"kind"`
	Quality   string `json:"quality"`
	Ext       string `json:"ext"`
	DirectURL string `json:"directUrl"`
	FormatID  string `json:"formatId"`
	Engine    string `json:"engine"`
}

// DownloadItem tracks an active or completed download.
type DownloadItem struct {
	ID              string  `json:"id"`
	URL             string  `json:"url"`
	Title           string  `json:"title"`
	Filename        string  `json:"filename"`
	Thumbnail       string  `json:"thumbnail"`
	Kind            string  `json:"kind"`
	Quality         string  `json:"quality"`
	Ext             string  `json:"ext"`
	Status          string  `json:"status"` // "queued" | "downloading" | "completed" | "failed" | "cancelled"
	Progress        float64 `json:"progress"`
	DownloadedBytes int64   `json:"downloadedBytes"`
	TotalBytes      int64   `json:"totalBytes"`
	Speed           string  `json:"speed"`
	FilePath        string  `json:"filePath"`
	Error           string  `json:"error"`
	CreatedAt       int64   `json:"createdAt"`
}

// AppSettings stores user configuration and runtime capabilities.
type AppSettings struct {
	DownloadDir    string `json:"downloadDir"`
	YtDlpPath      string `json:"ytDlpPath"`
	CobaltAPI      string `json:"cobaltApi"`
	DefaultQuality string `json:"defaultQuality"`
	Platform       string `json:"platform"`
	HasYtDlp       bool   `json:"hasYtDlp"`
	YtDlpVersion   string `json:"ytDlpVersion"`
}

// AnalyzeLogEvent streams extraction steps to the frontend.
type AnalyzeLogEvent struct {
	URL      string  `json:"url"`
	Step     string  `json:"step"`
	Progress float64 `json:"progress"`
}

// AnalyzeLog is emitted during link analysis.
var AnalyzeLog = mygo.NewEvent[AnalyzeLogEvent]("analyzeLog")

// DownloadUpdated is emitted whenever a download item's state changes.
var DownloadUpdated = mygo.NewEvent[DownloadItem]("downloadUpdated")

// Gohole is the bound backend service exposed to the frontend.
type Gohole struct {
	mu        sync.Mutex
	settings  AppSettings
	downloads []*DownloadItem
	cancels   map[string]context.CancelFunc
}

func NewGohole() *Gohole {
	g := &Gohole{
		cancels: make(map[string]context.CancelFunc),
	}
	g.loadSettings()
	return g
}

func (g *Gohole) dataDir() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".gohole")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func (g *Gohole) defaultDownloadDir() string {
	if dir, err := mygo.App.Path(mygo.PathDownloads); err == nil && dir != "" {
		out := filepath.Join(dir, "Gohole")
		_ = os.MkdirAll(out, 0o755)
		return out
	}
	home, _ := os.UserHomeDir()
	out := filepath.Join(home, "Downloads", "Gohole")
	_ = os.MkdirAll(out, 0o755)
	return out
}

func (g *Gohole) settingsPath() string {
	return filepath.Join(g.dataDir(), "settings.json")
}

func (g *Gohole) loadSettings() {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.settings = AppSettings{
		DownloadDir:    g.defaultDownloadDir(),
		DefaultQuality: "best",
		Platform:       runtime.GOOS,
	}

	if data, err := os.ReadFile(g.settingsPath()); err == nil {
		_ = json.Unmarshal(data, &g.settings)
	}
	if g.settings.DownloadDir == "" {
		g.settings.DownloadDir = g.defaultDownloadDir()
	}
	if g.settings.DefaultQuality == "" {
		g.settings.DefaultQuality = "best"
	}
	g.settings.Platform = runtime.GOOS
	g.refreshYtDlpStatusLocked()
}

func (g *Gohole) saveSettingsLocked() error {
	data, err := json.MarshalIndent(g.settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(g.settingsPath(), data, 0o644)
}

func (g *Gohole) resolveYtDlpLocked() string {
	if g.settings.YtDlpPath != "" {
		if _, err := os.Stat(g.settings.YtDlpPath); err == nil {
			return g.settings.YtDlpPath
		}
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p
	}
	binName := "yt-dlp"
	if runtime.GOOS == "windows" {
		binName = "yt-dlp.exe"
	}
	local := filepath.Join(g.dataDir(), "bin", binName)
	if _, err := os.Stat(local); err == nil {
		return local
	}
	return ""
}

func (g *Gohole) refreshYtDlpStatusLocked() {
	bin := g.resolveYtDlpLocked()
	if bin == "" {
		g.settings.HasYtDlp = false
		g.settings.YtDlpVersion = ""
		return
	}
	g.settings.HasYtDlp = true
	out, err := exec.Command(bin, "--version").Output()
	if err == nil {
		g.settings.YtDlpVersion = strings.TrimSpace(string(out))
	}
}

// GetSettings returns the current application settings.
func (g *Gohole) GetSettings() AppSettings {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refreshYtDlpStatusLocked()
	return g.settings
}

// SaveSettings updates and persists user settings.
func (g *Gohole) SaveSettings(s AppSettings) (AppSettings, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if s.DownloadDir != "" {
		if err := os.MkdirAll(s.DownloadDir, 0o755); err != nil {
			return g.settings, fmt.Errorf("invalid download directory: %w", err)
		}
		g.settings.DownloadDir = s.DownloadDir
	}
	g.settings.YtDlpPath = strings.TrimSpace(s.YtDlpPath)
	g.settings.CobaltAPI = strings.TrimSpace(strings.TrimRight(s.CobaltAPI, "/"))
	if s.DefaultQuality != "" {
		g.settings.DefaultQuality = s.DefaultQuality
	}
	g.refreshYtDlpStatusLocked()
	if err := g.saveSettingsLocked(); err != nil {
		return g.settings, err
	}
	return g.settings, nil
}

// PickDownloadDir opens a native folder picker dialog.
func (g *Gohole) PickDownloadDir() (string, error) {
	g.mu.Lock()
	current := g.settings.DownloadDir
	g.mu.Unlock()

	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:             "Choose Download Folder",
		DefaultPath:       current,
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// OpenInBrowser opens a URL in the system's default browser.
func (g *Gohole) OpenInBrowser(rawURL string) error {
	return mygo.Shell.OpenExternal(rawURL)
}

// OpenFile opens a downloaded file with the default system application.
func (g *Gohole) OpenFile(path string) error {
	return mygo.Shell.OpenPath(path)
}

// ShowInFolder reveals a downloaded file in the system file manager.
func (g *Gohole) ShowInFolder(path string) {
	mygo.Shell.ShowItemInFolder(path)
}

// OpenDownloadFolder opens the configured downloads directory.
func (g *Gohole) OpenDownloadFolder() error {
	g.mu.Lock()
	dir := g.settings.DownloadDir
	g.mu.Unlock()
	_ = os.MkdirAll(dir, 0o755)
	return mygo.Shell.OpenPath(dir)
}
