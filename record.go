package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ffmpegArgs builds the one-ffmpeg-two-inputs command line for one segment.
// No -headers: the master playlist is fetched by us with the right headers
// and pinned to a local file; the child playlists and segments of both
// providers work with ffmpeg's default headers (verified live). ffmpeg
// 8.0.1 also mis-parses -headers together with -loglevel.
func ffmpegArgs(src *Source, mode, path string) []string {
	args := []string{"-hide_banner", "-nostdin", "-progress", "pipe:1",
		"-rw_timeout", "15000000"}
	if mode == "master" {
		args = append(args, "-protocol_whitelist", "file,http,https,tcp,tls,crypto",
			"-i", src.MasterFile,
			"-c", "copy", "-f", "mpegts", path)
	} else { // tracks: playlist URLs work with ffmpeg's default headers
		args = append(args, "-i", src.VideoURL, "-i", src.AudioURL,
			"-map", "0:v:0", "-map", "1:a:0",
			"-c", "copy", "-copyts", "-start_at_zero",
			"-f", "mpegts", path)
	}
	return args
}

// recordSegment runs one ffmpeg capture, killing it if the output stalls for
// stall, and stops it cleanly at maxDur. It returns the media duration
// recorded as reported by ffmpeg's progress output.
func recordSegment(ctx context.Context, src *Source, mode, path string, maxDur, stall time.Duration, logw io.Writer) (time.Duration, error) {
	cmd := exec.Command("ffmpeg", ffmpegArgs(src, mode, path)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	cmd.Stderr = logw

	type progress struct {
		outUS int64
		frame int64
	}
	lastProg := make(chan progress, 1024)
	go func() {
		defer close(lastProg)
		var p progress
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "out_time_us="); ok {
				if us, err := strconv.ParseInt(v, 10, 64); err == nil && us > p.outUS {
					p.outUS = us
				}
			} else if v, ok := strings.CutPrefix(line, "frame="); ok {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > p.frame {
					p.frame = n
				}
			}
			select {
			case lastProg <- p:
			default:
			}
		}
	}()

	if err := cmd.Start(); err != nil {
		return 0, err
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	var p progress
	lastAdvance := time.Now()

	watch := time.NewTicker(5 * time.Second)
	defer watch.Stop()
	maxTimer := time.NewTimer(maxDur)
	defer maxTimer.Stop()

	stopped := ""
	for {
		select {
		case <-ctx.Done():
			if stopped == "" {
				stopped = "interrupted"
				cmd.Process.Signal(os.Interrupt)
			}
		case <-maxTimer.C:
			if stopped == "" {
				stopped = "duration reached"
				cmd.Process.Signal(os.Interrupt)
			}
		case <-watch.C:
			// Stall on video frames, not out_time: with two inputs the audio
			// can keep advancing out_time while the video has frozen.
			if time.Since(lastAdvance) > stall {
				stopped = "stalled"
				cmd.Process.Kill()
			}
		case np := <-lastProg:
			if np.frame > p.frame {
				lastAdvance = time.Now()
			}
			if np.frame > p.frame || np.outUS > p.outUS {
				p = np
			}
		case err := <-exited:
			for np := range lastProg {
				if np.outUS > p.outUS {
					p = np
				}
			}
			rec := time.Duration(p.outUS) * time.Microsecond
			if stopped == "" {
				return rec, fmt.Errorf("ffmpeg exited early: %v", err)
			}
			if rec == 0 {
				return 0, fmt.Errorf("ffmpeg recorded nothing (%s)", stopped)
			}
			return rec, nil
		}
	}
}

// validateSegment checks with ffprobe that the streams start within maxDelta
// of each other, logging a warning otherwise.
func validateSegment(path string, maxDelta time.Duration) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "stream=start_time", "-of", "csv=p=0", path).Output()
	if err != nil {
		log.Printf("VALIDATE %s: ffprobe failed: %v", filepath.Base(path), err)
		return
	}
	var starts []float64
	for _, l := range strings.Fields(string(out)) {
		if f, err := strconv.ParseFloat(strings.TrimSpace(l), 64); err == nil {
			starts = append(starts, f)
		}
	}
	if len(starts) < 2 {
		log.Printf("VALIDATE %s: only %d streams found", filepath.Base(path), len(starts))
		return
	}
	d := starts[0] - starts[1]
	if d < 0 {
		d = -d
	}
	if time.Duration(d*float64(time.Second)) > maxDelta {
		log.Printf("VALIDATE %s: WARNING A/V start offset %.3fs", filepath.Base(path), d)
	} else {
		log.Printf("VALIDATE %s: ok, A/V start offset %.3fs", filepath.Base(path), d)
	}
}
