// Command liverec records live HLS streams (YouTube / Dailymotion) that only
// offer separate video and audio tracks, using a single ffmpeg process per
// segment so the two tracks stay in sync.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	presetDMFI = "https://www.dailymotion.com/video/x17qw0a"
	presetYTFI = "https://www.youtube.com/watch?v=AL9R3GSsfEI"
)

func expandPreset(url string) string {
	switch url {
	case "dmfi":
		return presetDMFI
	case "fi", "ytfi":
		return presetYTFI
	}
	return url
}

func main() {
	mode := flag.String("mode", "master", "master (pinned master playlist) or tracks (two media playlists)")
	height := flag.Int("height", 720, "max video rows (0 = no limit)")
	segment := flag.Duration("segment", time.Hour, "restart ffmpeg (and re-resolve) every segment")
	stall := flag.Duration("stall", 30*time.Second, "kill ffmpeg when video frames stall this long")
	failover := flag.String("failover", "", "backup URL when the primary keeps failing")
	verbose := flag.Bool("v", false, "log progress to stderr (always logged to the log file)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `USAGE: liverec [flags] DURATION FILE URL
(all flags must come before DURATION)

DURATION  30s, 23m, 2h, 1d ...
FILE      .ts base name (segments keep -YYYYMMDD-HHMMSS suffixes) or .mp4
          (segments are captured as .ts, then concatenated into the mp4)
URL       live URL, or: dmfi (dailymotion France Inter), fi or ytfi (youtube)

flags:
`)
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 3 {
		flag.Usage()
		os.Exit(1)
	}
	total, err := ParseDuration(flag.Arg(0))
	if err != nil {
		log.Fatalf("liverec: %v", err)
	}
	base := flag.Arg(1)
	if !strings.Contains(filepath.Base(base), ".") {
		base += ".ts"
	}
	mp4 := strings.HasSuffix(base, ".mp4")
	if !mp4 && !strings.HasSuffix(base, ".ts") {
		log.Fatalf("liverec: output must be .ts or .mp4; got %s", base)
	}
	url := expandPreset(flag.Arg(2))
	*failover = expandPreset(*failover)
	if *mode != "master" && *mode != "tracks" {
		log.Fatalf("liverec: -mode must be master or tracks")
	}

	logDir := filepath.Join(os.TempDir(), "liverec-logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		log.Fatalf("liverec: log dir: %v", err)
	}
	logf, err := os.OpenFile(filepath.Join(logDir, "liverec.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatalf("liverec: log: %v", err)
	}
	defer logf.Close()
	if *verbose {
		log.SetOutput(io.MultiWriter(os.Stderr, logf))
	} else {
		log.SetOutput(logf)
	}
	log.SetFlags(0)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	segments, err := run(ctx, url, *failover, *mode, *height, base, total, *segment, *stall, logf)
	if mp4 && len(segments) > 0 {
		if err := remuxMP4(segments, base); err != nil {
			log.Printf("REMUX failed: %v (segments kept)", err)
		}
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("liverec: %v", err)
	}
}

// remuxMP4 concatenates the .ts segments into a single faststart mp4 and
// removes them on success.
func remuxMP4(segments []string, out string) error {
	list, err := os.CreateTemp("", "liverec-concat-*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(list.Name())
	for _, s := range segments {
		fmt.Fprintf(list, "file '%s'\n", filepath.Clean(s))
	}
	list.Close()
	if err := exec.Command("ffmpeg", "-hide_banner", "-y",
		"-f", "concat", "-safe", "0", "-i", list.Name(),
		"-c", "copy", "-movflags", "+faststart", out).Run(); err != nil {
		return err
	}
	for _, s := range segments {
		os.Remove(s)
	}
	log.Printf("REMUX %d segment(s) -> %s", len(segments), out)
	return nil
}

func run(ctx context.Context, url, failover, mode string, height int, base string, total, segment, stall time.Duration, logw io.Writer) ([]string, error) {
	radix, ok := strings.CutSuffix(base, ".ts")
	if !ok {
		radix, _ = strings.CutSuffix(base, ".mp4")
	}
	var segments []string
	deadline := time.Now().Add(total)
	sources := []string{url}
	if failover != "" {
		sources = append(sources, failover)
	}
	current := 0
	consecFails := 0

	for time.Now().Before(deadline) && ctx.Err() == nil {
		src, err := Resolve(sources[current], mode, height)
		if err != nil {
			log.Printf("RESOLVE %s failed: %v", sources[current], err)
			consecFails++
			if consecFails >= 2 && len(sources) > 1 {
				current = (current + 1) % len(sources)
				consecFails = 0
				log.Printf("FAILOVER -> %s", sources[current])
			}
			if !sleepCtx(ctx, 5*time.Second) {
				return segments, ctx.Err()
			}
			continue
		}
		consecFails = 0

		maxDur := min(segment, time.Until(deadline))
		path := fmt.Sprintf("%s-%s.ts", radix, time.Now().Format("20060102-150405"))
		log.Printf("RECORD %s mode=%s -> %s (max %s)", sources[current], mode, path, maxDur)
		rec, err := recordSegment(ctx, src, mode, path, maxDur, stall, logw)
		if src.MasterFile != "" {
			os.Remove(src.MasterFile)
		}
		if err != nil {
			log.Printf("SEGMENT %s: %v (%.0fs recorded)", path, err, rec.Seconds())
		}
		if rec < min(10*time.Second, maxDur/2) {
			os.Remove(path)
			consecFails++
			if consecFails >= 2 && len(sources) > 1 {
				current = (current + 1) % len(sources)
				consecFails = 0
				log.Printf("FAILOVER -> %s", sources[current])
			}
			if !sleepCtx(ctx, 5*time.Second) {
				return segments, ctx.Err()
			}
			continue
		}
		validateSegment(path, 250*time.Millisecond)
		log.Printf("SEGMENT %s done, %.0fs recorded", path, rec.Seconds())
		segments = append(segments, path)
		if consecFails >= 2 && len(sources) > 1 {
			current = (current + 1) % len(sources)
			consecFails = 0
			log.Printf("FAILOVER -> %s", sources[current])
		}
	}
	log.Printf("ENDED %s", time.Now().Format(time.RFC3339))
	return segments, ctx.Err()
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
