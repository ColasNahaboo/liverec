**Existing solutions and workarounds exist, but none are perfect for continuous headless recording of these specific Radio France video livestreams (YouTube/Dailymotion) once the combined A/V formats disappeared.** The core problem is that modern YouTube (and similar) live streams often expose separate video-only and audio-only adaptive streams (DASH/HLS). Tools download the fragments independently, then rely on FFmpeg to mux them. Network jitter, different fragment arrival times, or timestamp handling frequently cause progressive or fixed desync on long continuous recordings.

### Practical existing options (Linux, headless-friendly)

1. **yt-dlp + FFmpeg (still the most common)**  
   - Use recent yt-dlp (nightly preferred).  
   - Force formats that work better together: `-f "bestvideo+bestaudio/best"` or specific IDs.  
   - Helpful flags for live:  
     `--hls-use-mpegts` (writes MPEG-TS so the file stays playable if interrupted),  
     `--live-from-start` (if you want from the beginning),  
     `--fragment-retries infinite`, `--retry-streams`, `--downloader ffmpeg`.  
   - Post-processor args to help timestamps:  
     `--postprocessor-args "Merger:-copyts"` or `-itsoffset` experiments if you observe a constant offset.  
   - Extractor args sometimes restore combined formats temporarily:  
     `--extractor-args "youtube:player_client=mweb"` or `tv` / `mediaconnect`. These change often because of YouTube’s PO-token / client restrictions.  
   Reliability for multi-hour continuous streams is still mediocre; desync remains common.

2. **streamlink**  
   Better designed for live streams than pure yt-dlp in some cases. It can pipe or record and uses FFmpeg internally for muxing when video and audio are separate.  
   Example pattern:  
   `streamlink --record "recording.ts" --hls-live-restart URL best`  
   or pipe to FFmpeg for more control. Still depends on the underlying mux.

3. **Direct FFmpeg on the manifests**  
   Once you have the separate video and audio m3u8/DASH URLs (via yt-dlp `-g` or browser dev tools), run:  
   ```bash
   ffmpeg -i video.m3u8 -i audio.m3u8 -c copy -copyts -f mpegts output.ts
   ```  
   or with `-itsoffset` / `-async` / `-vsync` experiments. For continuous recording you still need a supervisor that restarts on failure and rotates files.

4. **Higher-level recorders**  
   - yt-dvr and similar wrappers around yt-dlp (auto-detect live, record, optional chat).  
   - Custom scripts that poll the live status and launch yt-dlp/streamlink.  
   None magically solve the desync for these Radio France video feeds.

**Radio France also publishes excellent pure-audio streams** (Icecast AAC/HLS, e.g. `https://icecast.radiofrance.fr/franceinter-hifi.aac`). If video is not essential, record the official audio feed with FFmpeg or yt-dlp — it is far more reliable and higher quality than the YouTube audio track. The video livestreams on YouTube/Dailymotion are essentially a visual companion and do not offer official long-term replays, which is why people archive them.

### If you must code a robust solution (Go or Rust preferred)

Recommended architecture for a headless, long-running recorder that minimises desync:

```
┌─────────────────┐
│  Supervisor     │  (systemd service / Docker / your binary)
│  - health check │
│  - file rotate  │
│  - restart logic│
└────────┬────────┘
         │
┌────────▼────────┐     ┌──────────────────────┐
│  Stream Discover│────▶│  Concurrent Downloaders│
│  (yt-dlp -J or  │     │  (one for video, one  │
│   custom HTTP)  │     │   for audio)          │
└─────────────────┘     └──────────┬───────────┘
                                   │
                          ┌────────▼────────┐
                          │  Timestamp      │
                          │  Alignment &    │
                          │  Buffer Queue   │
                          └────────┬────────┘
                                   │
                          ┌────────▼────────┐
                          │  Muxer (FFmpeg  │
                          │  or pure Go/Rust│
                          │  TS/MP4 writer) │
                          └────────┬────────┘
                                   │
                          ┌────────▼────────┐
                          │  Segmented      │
                          │  Output + Index │
                          └─────────────────┘
```

**Key design points**

- **Discovery layer**: Periodically (or on start) use yt-dlp’s JSON output (`-J`) or a thin HTTP client to obtain the current live video-only and audio-only URLs / manifests. Cache them and refresh on 4xx/5xx.
- **Parallel downloaders**: Two independent fragment fetchers (or FFmpeg processes reading the manifests). Use a small ring buffer or channel of packets with their presentation timestamps (PTS).
- **Alignment**:  
  - Prefer containers that preserve original timestamps (`-copyts`).  
  - Maintain a sliding window and drop or pad the lagging stream so that A/V stay within a few hundred ms.  
  - For HLS, use the `#EXT-X-PROGRAM-DATE-TIME` tags when available.  
  - Optionally run a lightweight A/V sync check (cross-correlation on a short window) and apply a dynamic offset.
- **Muxer**: Call FFmpeg with carefully chosen flags, or implement a pure MPEG-TS / fragmented-MP4 writer in Go/Rust (libraries exist: `github.com/asticode/go-astits`, GStreamer bindings, or pure Rust crates). Writing MPEG-TS continuously is the most robust for interrupted live recordings.
- **Output strategy**:  
  - Rotate files every N minutes or on size (e.g. 30–60 min segments).  
  - Keep an index/playlist so you can later concatenate without gaps.  
  - Optional low-latency local preview via a second FFmpeg instance or UDP.
- **Resilience**: Automatic restart of downloaders on network blips, exponential back-off, disk-space monitoring, graceful shutdown that finalises the current segment.
- **Language choice**:  
  - **Go**: excellent concurrency (goroutines + channels), easy process management (`os/exec` for FFmpeg), solid HTTP and JSON libraries. Fast to write a reliable supervisor.  
  - **Rust**: better performance and memory safety if you want to parse HLS/DASH or write a custom muxer yourself; use `tokio`, `reqwest`, and crates such as `m3u8-rs` or GStreamer bindings. Slightly more work for process orchestration.

**Minimal viable path**  
Start with a Go binary that:
1. Calls `yt-dlp -J --live-from-start …` to get format URLs.
2. Spawns two FFmpeg processes (or one FFmpeg with two inputs) writing to named pipes / Unix sockets.
3. A third FFmpeg (or pure Go TS writer) reads both pipes, applies `-copyts` / small offset, and writes rotating `.ts` files.

This already beats plain yt-dlp for continuous use because you control the buffering and restart logic.

**Alternative if video quality is secondary**  
Record the official Radio France high-quality AAC audio stream with a simple FFmpeg loop and optionally overlay a static image or low-resolution video later. That eliminates the desync problem entirely.

If you share the exact YouTube/Dailymotion URLs you are currently using and a short sample of the desync behaviour (constant offset vs. progressive drift), more precise command lines or architecture tweaks can be suggested.

## Followup 1

**Confirmed with your format lists.** Both YouTube (`AL9R3GSsfEI`) and Dailymotion (`x17qw0a`) now only expose separate audio-only and video-only HLS streams. There are no combined formats left, which is why the old single-stream yt-dlp approach stopped working and why merging often drifts.

### Best practical commands right now (headless Linux)

**YouTube – recommended starting point**

```bash
yt-dlp \
  -f "312+234" \
  --hls-use-mpegts \
  --fragment-retries infinite \
  --retry-streams 10 \
  --concurrent-fragments 4 \
  -o "franceinter_%(upload_date)s_%(epoch)s.ts" \
  "https://www.youtube.com/watch?v=AL9R3GSsfEI"
```

- `312` = 1080p60 video  
- `234` = high-quality audio  
- `--hls-use-mpegts` writes a continuous MPEG-TS file that stays playable even if the process is killed. This is the single most important flag for long continuous recordings.  
- You can swap `312` for `311` (720p60) if bandwidth or CPU is tight.

**Dailymotion fallback**

```bash
yt-dlp \
  -f "hls-4+hls-group_A2-und" \
  --hls-use-mpegts \
  --fragment-retries infinite \
  --retry-streams 10 \
  -o "franceinter_dm_%(epoch)s.ts" \
  "https://www.dailymotion.com/video/x17qw0a"
```

**More resilient version (recommended for 24/7)**

```bash
yt-dlp \
  -f "bv*+ba/b" \
  --hls-use-mpegts \
  --downloader ffmpeg \
  --downloader-args "ffmpeg:-copyts -avoid_negative_ts make_zero" \
  --fragment-retries infinite \
  --retry-streams infinite \
  --concurrent-fragments 5 \
  -o "franceinter_%(epoch)s.ts" \
  "https://www.youtube.com/watch?v=AL9R3GSsfEI"
```

The `--downloader ffmpeg` + `-copyts` combination often reduces (but does not completely eliminate) progressive desync on long runs.

### Why desync still happens and what actually helps

yt-dlp downloads the two adaptive streams independently. Their fragment arrival times and internal timestamps can drift under network jitter. FFmpeg then muxes whatever it receives. Over many hours the drift becomes noticeable.

Mitigations that work in practice:

1. Always use `--hls-use-mpegts` (or force MPEG-TS output).
2. Prefer FFmpeg as the external downloader with `-copyts`.
3. Rotate files every 30–60 minutes instead of one multi-hour file (easier to recover and less cumulative drift).
4. If you observe a *constant* offset, you can later correct it with:
   ```bash
   ffmpeg -i input.ts -itsoffset 0.3 -i input.ts -map 0:v -map 1:a -c copy fixed.ts
   ```

### Cleaner architecture if you want to code (Go preferred for speed of development)

For reliable continuous recording the best approach is no longer “let yt-dlp do everything”:

1. **Discovery** – call `yt-dlp -J` (or parse the m3u8 yourself) to get the current video and audio playlist URLs.
2. **Two parallel downloaders** – one for video, one for audio (either two FFmpeg processes or pure Go HLS clients).
3. **Timestamp-aware queue** – keep a short ring buffer of packets keyed by PTS / program-date-time.
4. **Muxer** – feed both streams into a single FFmpeg process (or a pure Go MPEG-TS writer) with `-copyts`. Write rotating `.ts` segments.
5. **Supervisor** – systemd service or a small Go binary that restarts the downloaders on failure, monitors disk space, and rotates files.

This gives you full control over buffering and restart logic and usually produces better A/V alignment than plain yt-dlp on multi-hour streams.

### Quick alternative if video quality is secondary

Radio France’s official high-quality audio streams are rock-solid:

```bash
ffmpeg -i "https://icecast.radiofrance.fr/franceinter-hifi.aac" -c copy franceinter_audio.aac
```

You can later add a static image or low-resolution video track if needed. This completely avoids the desync problem.

Would you like a ready-to-use shell wrapper that rotates files every hour and falls back to Dailymotion automatically, or a minimal Go skeleton for the parallel-downloader + muxer approach?
