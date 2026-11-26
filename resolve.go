package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"liverec/internal/hls"
)

type ytFormat struct {
	FormatID    string            `json:"format_id"`
	VCodec      string            `json:"vcodec"`
	ACodec      string            `json:"acodec"`
	Height      *int              `json:"height"`
	TBR         *float64          `json:"tbr"`
	URL         string            `json:"url"`
	ManifestURL string            `json:"manifest_url"`
	Protocol    string            `json:"protocol"`
	HTTPHeaders map[string]string `json:"http_headers"`
}

type ytInfo struct {
	Formats     []ytFormat        `json:"formats"`
	HTTPHeaders map[string]string `json:"http_headers"`
}

// Source is everything the recorder needs for one segment.
type Source struct {
	MasterFile string // pinned master playlist (mode master)
	VideoURL   string // media playlists (mode tracks)
	AudioURL   string
	Headers    map[string]string
}

func ytResolve(url string) (*ytInfo, error) {
	cmd := exec.Command("yt-dlp", "-4", "-j", "--no-warnings", url)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("yt-dlp: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	var info ytInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, fmt.Errorf("parse yt-dlp json: %w", err)
	}
	return &info, nil
}

func pickVideo(info *ytInfo, maxHeight int) (*ytFormat, error) {
	var best *ytFormat
	for i := range info.Formats {
		f := &info.Formats[i]
		if f.VCodec == "none" || f.VCodec == "" || f.URL == "" {
			continue
		}
		h := 0
		if f.Height != nil {
			h = *f.Height
		}
		if maxHeight > 0 && h > maxHeight {
			continue
		}
		if best == nil || h > deref(best.Height) ||
			(h == deref(best.Height) && derefF(f.TBR) > derefF(best.TBR)) {
			best = f
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no video format at or below %d rows", maxHeight)
	}
	return best, nil
}

func pickAudio(info *ytInfo) (*ytFormat, error) {
	var best *ytFormat
	for i := range info.Formats {
		f := &info.Formats[i]
		if f.VCodec != "none" || f.ACodec == "none" || f.URL == "" {
			continue
		}
		if best == nil || derefF(f.TBR) > derefF(best.TBR) {
			best = f
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no audio-only format")
	}
	return best, nil
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func derefF(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// Resolve prepares a recording source for url in the given mode.
func Resolve(url, mode string, height int) (*Source, error) {
	info, err := ytResolve(url)
	if err != nil {
		return nil, err
	}
	vid, err := pickVideo(info, height)
	if err != nil {
		return nil, err
	}
	headers := vid.HTTPHeaders
	if len(headers) == 0 {
		headers = info.HTTPHeaders
	}
	if mode == "tracks" {
		aud, err := pickAudio(info)
		if err != nil {
			return nil, err
		}
		return &Source{VideoURL: vid.URL, AudioURL: aud.URL, Headers: headers}, nil
	}
	if vid.ManifestURL == "" {
		return nil, fmt.Errorf("format %s has no master manifest", vid.FormatID)
	}
	master, err := fetchMaster(vid.ManifestURL, headers)
	if err != nil {
		return nil, err
	}
	audios, variants, err := hls.ParseMaster(master)
	if err != nil {
		return nil, err
	}
	v, a, err := hls.Pick(audios, variants, height)
	if err != nil {
		return nil, err
	}
	f, err := writeTempMaster(hls.Rewrite(master, v, a))
	if err != nil {
		return nil, err
	}
	return &Source{MasterFile: f, Headers: headers}, nil
}

func fetchMaster(url string, headers map[string]string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("master playlist: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

func writeTempMaster(content string) (string, error) {
	f, err := os.CreateTemp("", "liverec-master-*.m3u8")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		return "", err
	}
	return f.Name(), nil
}

var reDur = regexp.MustCompile(`^(?:\d+s?|\d+[dhms](?:\d+[dhms])*)$`)
var reDurPart = regexp.MustCompile(`(\d+)([dhms]?)`)

// ParseDuration accepts 30s, 90, 23m, 2h, 1d, 1h30m… (bare number = seconds)
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" || !reDur.MatchString(s) {
		return 0, fmt.Errorf("bad duration %q", s)
	}
	var d time.Duration
	for _, m := range reDurPart.FindAllStringSubmatch(s, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, fmt.Errorf("bad duration %q", s)
		}
		switch m[2] {
		case "d":
			d += time.Duration(n) * 24 * time.Hour
		case "h":
			d += time.Duration(n) * time.Hour
		case "m":
			d += time.Duration(n) * time.Minute
		default:
			d += time.Duration(n) * time.Second
		}
	}
	if d == 0 {
		return 0, fmt.Errorf("bad duration %q", s)
	}
	return d, nil
}
