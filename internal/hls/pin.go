// Package hls parses and rewrites HLS master playlists.
package hls

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type AudioRendition struct {
	GroupID string
	URI     string
}

type Variant struct {
	Attrs    string // raw attribute list after "#EXT-X-STREAM-INF:"
	Height   int
	Bitrate  int    // BANDWIDTH, bits/s
	AudioRef string // AUDIO="..." group id
	URI      string
}

var (
	reHeight  = regexp.MustCompile(`RESOLUTION=\d+x(\d+)`)
	reBitrate = regexp.MustCompile(`BANDWIDTH=(\d+)`)
	reAudio   = regexp.MustCompile(`AUDIO="([^"]+)"`)
	reGroup   = regexp.MustCompile(`GROUP-ID="([^"]+)"`)
	reURI     = regexp.MustCompile(`URI="([^"]+)"`)
)

// ParseMaster extracts audio renditions and video variants from a master
// playlist. Lines that are neither are kept verbatim by Rewrite.
func ParseMaster(content string) ([]AudioRendition, []Variant, error) {
	lines := strings.Split(content, "\n")
	var audios []AudioRendition
	var variants []Variant
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		switch {
		case strings.HasPrefix(line, "#EXT-X-MEDIA:"):
			if !strings.Contains(line, "TYPE=AUDIO") {
				continue
			}
			g := reGroup.FindStringSubmatch(line)
			u := reURI.FindStringSubmatch(line)
			if g == nil || u == nil {
				continue
			}
			audios = append(audios, AudioRendition{GroupID: g[1], URI: u[1]})
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF:"):
			if i+1 >= len(lines) {
				return nil, nil, fmt.Errorf("STREAM-INF at end of playlist")
			}
			attrs := strings.TrimPrefix(line, "#EXT-X-STREAM-INF:")
			v := Variant{Attrs: attrs, URI: strings.TrimSpace(lines[i+1])}
			if h := reHeight.FindStringSubmatch(attrs); h != nil {
				v.Height, _ = strconv.Atoi(h[1])
			}
			if b := reBitrate.FindStringSubmatch(attrs); b != nil {
				v.Bitrate, _ = strconv.Atoi(b[1])
			}
			if a := reAudio.FindStringSubmatch(attrs); a != nil {
				v.AudioRef = a[1]
			}
			variants = append(variants, v)
			i++
		}
	}
	if len(variants) == 0 {
		return nil, nil, fmt.Errorf("no video variant in master playlist")
	}
	return audios, variants, nil
}

// Pick selects the variant with the greatest height not exceeding maxHeight
// (ties broken by bandwidth), preferring the audio rendition whose URI looks
// highest quality (largest number of kbps found in it, e.g. "aac-128").
// maxHeight <= 0 means no limit.
func Pick(audios []AudioRendition, variants []Variant, maxHeight int) (Variant, AudioRendition, error) {
	best := -1
	for i, v := range variants {
		if maxHeight > 0 && v.Height > maxHeight {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		if v.Height > variants[best].Height ||
			(v.Height == variants[best].Height && v.Bitrate > variants[best].Bitrate) {
			best = i
		}
	}
	if best < 0 {
		return Variant{}, AudioRendition{}, fmt.Errorf("no variant at or below %d rows", maxHeight)
	}
	v := variants[best]
	var pick AudioRendition
	found := false
	for _, a := range audios {
		if a.GroupID != v.AudioRef {
			continue
		}
		if !found || uriQuality(a.URI) > uriQuality(pick.URI) {
			pick = a
			found = true
		}
	}
	if !found {
		return Variant{}, AudioRendition{}, fmt.Errorf("variant %dx%d references unknown audio group %q", v.Height, v.Height, v.AudioRef)
	}
	return v, pick, nil
}

var reKbps = regexp.MustCompile(`(\d+)\s*(?:k|kbps)?`)

// uriQuality extracts the largest number in the URI as a quality hint
// ("live-aac-128.m3u8" -> 128, "itag/234" -> 234).
func uriQuality(uri string) int {
	best := -1
	for _, m := range reKbps.FindAllStringSubmatch(uri, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > best {
			best = n
		}
	}
	return best
}

// Rewrite returns a master playlist containing only the chosen variant and
// audio rendition, keeping every other directive line (EXTM3U, VERSION, …).
func Rewrite(content string, v Variant, a AudioRendition) string {
	lines := strings.Split(content, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		switch {
		case strings.HasPrefix(line, "#EXT-X-MEDIA:"):
			if strings.Contains(line, "TYPE=AUDIO") {
				if g := reGroup.FindStringSubmatch(line); g != nil && g[1] == a.GroupID {
					if u := reURI.FindStringSubmatch(line); u != nil && u[1] == a.URI {
						out = append(out, lines[i])
					}
				}
				continue
			}
			out = append(out, lines[i])
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF:"):
			attrs := strings.TrimPrefix(line, "#EXT-X-STREAM-INF:")
			uri := ""
			if i+1 < len(lines) {
				uri = strings.TrimSpace(lines[i+1])
			}
			if attrs == v.Attrs && uri == v.URI {
				out = append(out, lines[i], lines[i+1])
				i++
			} else if i+1 < len(lines) && lines[i+1] != "" && !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "#") {
				i++
			}
		default:
			out = append(out, lines[i])
		}
	}
	return strings.Join(out, "\n")
}
