# Short answer

Yes, there are existing solutions, and the desync is probably fixable without writing a recorder.

## Why yt-dlp desyncs

If yt-dlp downloads video and audio as two independent jobs, each starts at its own live edge (segment N for video, N+k for audio), and any retried or skipped fragment creates a gap in only one track. When it then merges the two with ffmpeg, each file is normalized to start at t=0, so the original offset is lost. That fits "desynchronized most of the time, but not always".

## Existing solutions, in the order I'd try them

**1. Let one ffmpeg process read both streams and keep the original timestamps**

```bash
V=$(yt-dlp -g -f "bv" "$URL")
A=$(yt-dlp -g -f "ba" "$URL")

ffmpeg -copyts \
  -reconnect 1 -reconnect_streamed 1 -reconnect_delay_max 5 -i "$V" \
  -reconnect 1 -reconnect_streamed 1 -reconnect_delay_max 5 -i "$A" \
  -map 0:v:0 -map 1:a:0 -c copy \
  -f segment -segment_time 3600 -reset_timestamps 1 \
  -strftime 1 "franceinter_%Y%m%d_%H%M%S.mkv"
```

The key is `-copyts`. By default ffmpeg shifts each input to start at 0, which reproduces the desync. With `-copyts`, the encoder's original PTS is preserved across both inputs, and since both renditions come from the same encoder, they stay aligned. If the manifest gives you one master playlist containing both renditions (Dailymotion usually does, with audio groups), open that single URL and use `-map 0:v:0 -map 0:a:0`. The HLS demuxer then synchronizes them for you.

Caveats: the `-g` URLs expire (YouTube's after a few hours), so you need a loop that re-resolves and restarts, with a small overlap between runs.

**2. Other tools**
- **Streamlink** supports YouTube and Dailymotion and muxes separate audio and video through ffmpeg, so it may handle the new layout. Try `streamlink --ffmpeg-copyts` or similar.
- **ytarchive** is built for YouTube lives with separate tracks, but it's YouTube-only and not very actively maintained.
- **yt-dlp `--live-from-start`** for YouTube downloads by fragment sequence number, which keeps both tracks aligned, but it's heavier and the merge happens at the end.

**3. Skip YouTube and Dailymotion entirely**
Radio France publishes its own audio streams (Icecast/HLS), and the filmed-radio player on their website uses HLS. Inspect the player's network requests in your browser's dev tools. If you find a muxed HLS URL on their own infrastructure, a plain `ffmpeg -i <url> -c copy` is the most robust option, with no platform extractor to break every few weeks.

## If you write your own: architecture

I'd avoid reimplementing extraction (it breaks constantly) and avoid reimplementing muxing. Go or Rust works well as the supervisor:

```
Scheduler/Poller ──► Resolver ──► Recorder ──► Segment store ──► Post-processor
       ▲                                           │
       └────────────── Watchdog ◄──────────────────┘
```

- **Resolver**: runs `yt-dlp -J` (or `-g`) as a subprocess and parses the JSON. It returns manifest URLs plus an expiry time, and is re-invoked on expiry or failure.
- **Recorder**: spawns ffmpeg as above and reads `-progress pipe:1` for liveness.
- **Watchdog**: if output size or `out_time` stops advancing for ~20 s, kill and restart with a fresh resolve. Start the new process before the old one ends to get an overlap, so no audio is lost.
- **Segment store**: rotate files hourly or by program, and write to `.part` then rename on completion.
- **Post-processor**: stitch the segments, remux to mp4 or mka, deduplicate the overlaps, and optionally cut by program schedule.
- **Scheduler**: poll the channel's live status, so you only record while it's actually live.

**Pure-native alternative** (only if you want to drop ffmpeg): fetch both media playlists, download fragments for each track and store them by sequence number (YouTube's `sq` is consistent across renditions), detect and log missing sequence numbers per track, and mux at the end by concatenating init segment plus fragments per track. This is what `--live-from-start` and ytarchive do. It's more work and mostly buys you finer-grained gap handling.

I'd start with option 1 wrapped in a restart loop. It's about 30 lines of shell, and if it holds up you may not need Go or Rust at all. If you want, I can write that supervisor loop in Go for you.

## Followup 1

Both sites expose HLS with the audio as a separate rendition, so you can't get a muxed stream any more. The desync comes from how the two tracks are fetched, so the fix is to fetch them inside a single process.

## Option A: let yt-dlp use one ffmpeg process for both

When you ask for `video+audio` with the native HLS downloader, yt-dlp fetches the two tracks as independent jobs, each starting at its own live edge. If you force the ffmpeg downloader instead, yt-dlp launches one ffmpeg with two inputs:

```bash
# YouTube (720p60 is plenty for radio; 312 = 1080p60 is 5.5 Mb/s)
yt-dlp -f "311+234" --downloader ffmpeg --hls-use-mpegts \
  -o "franceinter_%(epoch>%Y%m%d_%H%M%S)s.ts" \
  "https://www.youtube.com/watch?v=AL9R3GSsfEI"

# Dailymotion
yt-dlp -f "hls-3+hls-group_A2-und" --downloader ffmpeg --hls-use-mpegts \
  -o "franceinter_dm_%(epoch>%Y%m%d_%H%M%S)s.ts" \
  "https://www.dailymotion.com/video/x17qw0a"
```

MPEG-TS is a good container for live recording, because a crash or a cut doesn't corrupt the file. Remux to mp4 or mkv afterwards. This is the quickest thing to test, but I can't promise it fixes the desync. If it doesn't, use option B.

## Option B: give ffmpeg the master playlist

A single HLS demuxer reading the master playlist keeps the video variant and the audio group aligned itself.

```bash
# 1. Get the master playlist URL (same for every format of the stream)
M=$(yt-dlp -f 311 --print manifest_url "https://www.youtube.com/watch?v=AL9R3GSsfEI")

# 2. Inspect how ffmpeg sees it
ffprobe -hide_banner "$M" 2>&1 | grep -E "Program|Stream"
```

You'll see one "Program" per variant, each with its video plus the audio renditions. Pick the program you want (e.g. the 720p one) and record it:

```bash
ffmpeg -hide_banner -i "$M" \
  -map 0:p:N:v -map 0:p:N:a:1 -c copy \
  -f segment -segment_time 3600 -reset_timestamps 1 -strftime 1 \
  "franceinter_%Y%m%d_%H%M%S.ts"
```

Replace `N` with the program number from ffprobe. `a:1` is the "high" audio rendition, so adjust it to whichever audio stream ffprobe shows as the better one. I haven't seen your exact manifest, so check the stream and program numbering on your side. The same approach works for Dailymotion: its master playlist is the `manifest_url` of `hls-3`.

## Things to handle in any case

- **Expiry**: YouTube manifest URLs expire after a few hours, so re-resolve and restart with a short overlap. Wrap everything in a loop and, if you like, add a watchdog that restarts when the output file stops growing for about 20 s.
- **Fallback**: try YouTube, and if the resolve or the recording fails within a few seconds, switch to Dailymotion. That's easy in shell or in a small Go or Rust supervisor.
- **Checking sync**: record 2-3 minutes and look at a speaker's lips, or compare `ffprobe -show_entries stream=start_time` for the two streams.

## If you do write the Go/Rust supervisor

Keep it thin: resolve with `yt-dlp --print manifest_url`, spawn ffmpeg as in option B, parse `-progress pipe:1` for liveness, restart with overlap on stall or expiry, and fail over to the backup source. Don't reimplement HLS muxing yourself unless the ffmpeg approach turns out to be unreliable.

If you paste the output of the `ffprobe` command, I can give you the exact `-map` arguments, or write the supervisor loop in Go.
