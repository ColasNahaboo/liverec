package main

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	ok := map[string]time.Duration{
		"30s": 30 * time.Second, "90": 90 * time.Second, "23m": 23 * time.Minute,
		"2h": 2 * time.Hour, "1d": 24 * time.Hour, "1h30m": 90 * time.Minute,
		"2h30m45s": 2*time.Hour + 30*time.Minute + 45*time.Second, "10": 10 * time.Second,
	}
	for in, want := range ok {
		got, err := ParseDuration(in)
		if err != nil || got != want {
			t.Errorf("ParseDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "0", "1x", "1h2"} {
		if _, err := ParseDuration(in); err == nil {
			t.Errorf("ParseDuration(%q): want error", in)
		}
	}
}

func TestFFmpegArgs(t *testing.T) {
	src := &Source{
		MasterFile: "/tmp/m.m3u8", VideoURL: "https://v", AudioURL: "https://a",
		Headers: map[string]string{"User-Agent": "UA"},
	}
	m := ffmpegArgs(src, "master", "/tmp/o.ts")
	joined := ""
	for _, a := range m {
		joined += a + " "
	}
	for _, want := range []string{"-protocol_whitelist", "-i /tmp/m.m3u8"} {
		if !contains(joined, want) {
			t.Errorf("master args missing %q:\n%s", want, joined)
		}
	}
	tr := ffmpegArgs(src, "tracks", "/tmp/o.ts")
	joined = ""
	for _, a := range tr {
		joined += a + " "
	}
	for _, want := range []string{"-i https://v", "-i https://a", "-copyts", "-start_at_zero", "-map 0:v:0", "-map 1:a:0"} {
		if !contains(joined, want) {
			t.Errorf("tracks args missing %q:\n%s", want, joined)
		}
	}
	if contains(joined, "-loglevel") {
		t.Error("must never pass -loglevel (ffmpeg 8.0.1 -headers bug)")
	}
}

func contains(h, n string) bool {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return true
		}
	}
	return false
}
