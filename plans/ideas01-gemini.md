## 1. Existing Solutions

YouTube and Dailymotion increasingly serve live broadcasts via separated MPEG-DASH / HLS adaptive tracks rather than muxed MPEG-TS streams. `yt-dlp` struggles here because it often starts downloading the two independent segment playlists at slightly different sequence numbers, causing a permanent offset or drift.

Before writing code, test these three approaches—two dedicated tools and a direct `yt-dlp` + `ffmpeg` workaround:

* **Streamlink (Best for both YouTube & Dailymotion):** Built specifically for live streams rather than VODs. It supports both YouTube and Dailymotion natively, aligns separate DASH/HLS audio and video segment sequences properly, and pipes them through FFmpeg into a single `.ts` or `.mkv` file:
```bash
streamlink "https://www.dailymotion.com/video/..." best -o output.ts

```


* **ytarchive (Best for YouTube-only, written in Go):** A lightweight, single-binary Go tool designed specifically to record YouTube livestreams. It tracks fragment sequence numbers explicitly, retries dropped chunks cleanly, and muxes audio/video via FFmpeg without drift.
* **yt-dlp URL extraction + FFmpeg `-copyts`:** Use `yt-dlp` strictly to resolve the raw manifest URLs (`-g`), then let FFmpeg align them using the stream's internal PTS rather than wall-clock arrival time:
```bash
readarray -t URLS < <(yt-dlp -f "bv+ba" -g "https://www.youtube.com/watch?v=...")
ffmpeg -copyts -i "${URLS[0]}" -i "${URLS[1]}" -c copy -f matroska output.mkv

```


*(Note: Dailymotion's HLS manifests frequently already contain muxed audio+video variants when queried directly via `yt-dlp -F` or Streamlink, which avoids split-track drift altogether.)*

---

## 2. Custom Architecture in Go or Rust

If you decide to build a dedicated daemon (for example, to handle 24/7 Radio France streams with automatic segment rotation and network-drop recovery), avoid piping raw bytes blindly into a container. Instead, synchronize at the **segment sequence** and **media timestamp** level.

### Core Pipeline Components

1. **Manifest Resolver (Thin Wrapper):**
Don't reimplement YouTube's signature deciphering or Dailymotion's token rotation—they break every few weeks. Shell out to `yt-dlp -J <url>` on startup (and whenever HTTP `403` responses occur) to parse the JSON metadata and extract the separate `video_url` and `audio_url` HLS/DASH manifests.
2. **Sequence-Locked Dual Poller:**
Run two concurrent workers (Go goroutines or Rust `tokio` tasks) polling the audio and video playlists independently.
* **The Sync Rule:** Parse the `#EXT-X-MEDIA-SEQUENCE` (HLS) or segment `Number` / `t` attribute (DASH). Discard initial chunks until both workers lock onto the exact same timestamp window or matching sequence index before writing to disk.
* **Gap Handling:** Track downloaded sequence numbers in a small ring buffer. If a chunk fails with a transient 5xx/timeout, retry that specific sequence number with exponential backoff rather than skipping ahead.


3. **Timestamp-Aware Muxer (`ffmpeg` subprocess or `libavformat`):**
* **Pragmatic approach:** Feed the aligned chunks into two named pipes (FIFOs) or local HTTP/TCP sockets read by a supervised `ffmpeg` process running with `-copyts -start_at_zero -c copy -f segment -segment_time 3600` (which splits continuous 24/7 broadcasts into clean hourly `.mkv` or `.ts` files without re-encoding).
* **Native library approach:** Use `astiav` (Go) or `ffmpeg-next` (Rust) to inspect the raw `AVPacket.pts` and `AVPacket.dts` values from both demuxers, dropping leading packets from whichever stream starts earlier until $\Delta\text{PTS} < 40\text{ ms}$, then remuxing directly into Matroska (`.mkv`), which tolerates variable frame rates and minor live stream discontinuities far better than `.mp4`.


4. **Watchdog & Re-auth Loop:**
Radio France streams occasionally reset their encoder at midnight or during technical maintenance, resetting PTS counters to zero. Monitor the byte rate and PTS monotonicity; if PTS jumps backward or stalls for >15 seconds, finalize the current `.mkv` file cleanly, re-run `yt-dlp -J` for fresh manifest URLs, and seamlessly start a new output file.

## Followup 1

Look closely at the `PROTO` column in both outputs: every single audio and video track is served via **`m3u8` (HLS)**, not raw DASH fragments.

Both platforms now expose a **master `.m3u8` playlist** where the audio (`#EXT-X-MEDIA:TYPE=AUDIO`) and video (`#EXT-X-STREAM-INF`) variant playlists are linked together and share identical segment sequence numbers and `#EXT-X-PROGRAM-DATE-TIME` tags.

### 1. Immediate One-Liner Fix (No Custom Code Needed)

Because both are standard HLS multi-variant streams, **Streamlink** (or `ffmpeg` directly on the master manifest) will synchronize them natively without drift, unlike `yt-dlp`'s internal downloader:

```bash
# Works identically on both YouTube and Dailymotion URLs:
streamlink "https://www.youtube.com/watch?v=AL9R3GSsfEI" best -o france_inter.ts
streamlink "https://www.dailymotion.com/video/x17qw0a" best -o france_inter.ts

```

If you prefer sticking strictly to `yt-dlp` + `ffmpeg` without installing Streamlink, extract the single **master manifest URL** (which `yt-dlp` hides when splitting formats, or pass `-f 311+234` with `-g` to get both variant `.m3u8` URLs) and let FFmpeg's HLS demuxer align their `#EXT-X-PROGRAM-DATE-TIME` / sequence numbers:

```bash
# YouTube (720p60 + high audio):
readarray -t U < <(yt-dlp -f "311+234" -g "https://www.youtube.com/watch?v=AL9R3GSsfEI")
ffmpeg -fflags +genpts -i "${U[0]}" -i "${U[1]}" -c copy -f matroska out.mkv

# Dailymotion (720p + high audio):
readarray -t U < <(yt-dlp -f "hls-3+hls-group_A2-und" -g "https://www.dailymotion.com/video/x17qw0a")
ffmpeg -fflags +genpts -i "${U[0]}" -i "${U[1]}" -c copy -f matroska out.mkv

```

*(Notice why `yt-dlp` alone failed you: `yt-dlp`'s built-in `hlsnative` downloader fetches the two `.m3u8` playlists asynchronously in Python and hands two raw streams to FFmpeg without syncing their initial `#EXT-X-MEDIA-SEQUENCE`. Passing the `.m3u8` URLs directly to FFmpeg lets FFmpeg's C-level HLS demuxer align them via `#EXT-X-PROGRAM-DATE-TIME`.)*

---

### 2. Why Coding a Go Wrapper Still Makes Sense for 24/7 Recording

Even with Streamlink or FFmpeg, unattended recording of Radio France streams hits three operational snags:

1. **Token / URL expiration:** YouTube's signed `m3u8` URLs expire after ~6 hours; Dailymotion's access tokens expire even faster if a connection drops.
2. **Automatic YouTube $\rightarrow$ Dailymotion failover:** If the YouTube stream stalls or returns HTTP 403/404, a shell script usually hangs or exits instead of immediately pivoting to `x17qw0a`.
3. **Clean segmentation:** Recording a 12-hour continuous file risks corruption if power or network drops; splitting on segment boundaries into hourly `.mkv` files avoids data loss.

If you write a small Go daemon (`<300` lines), you don't need to parse `.ts` or `.mp4` media containers yourself—you only need to manage **HLS playlist synchronization** and **process supervision**:

* **Resolver step:** Execute `yt-dlp -f "311+234" -g <youtube_url>` (falling back to `yt-dlp -f "hls-3+hls-group_A2-und" -g <dailymotion_url>` on non-zero exit) to obtain `video.m3u8` and `audio.m3u8`.
* **Sequence alignment in Go:** Fetch both `.m3u8` text files over HTTP every 2 seconds. Both playlists contain `#EXT-X-MEDIA-SEQUENCE:<N>` and `#EXT-X-PROGRAM-DATE-TIME:<ISO8601>`. Your Go poller simply matches segments by exact `PROGRAM-DATE-TIME` (within $\pm 500\text{ ms}$) or `MEDIA-SEQUENCE`, downloads the paired `.ts`/`.m4s` chunks concurrently into memory, and writes them sequentially into two Unix FIFOs (`/tmp/vid.pipe`, `/tmp/aud.pipe`).
* **Muxing & Rotation:** Spawn a single child process:
```bash
ffmpeg -i /tmp/vid.pipe -i /tmp/aud.pipe -c copy -f segment -segment_time 3600 -reset_timestamps 1 "france_inter_%Y%m%d_%H%M%S.mkv"

```


* **Failover trigger:** If either playlist stops advancing `#EXT-X-MEDIA-SEQUENCE` for 15 seconds or returns `403 Forbidden`, kill FFmpeg cleanly (sending `q` to its stdin so it flushes the Matroska index), re-run `yt-dlp -g` (switching to Dailymotion if YouTube fails twice), and restart the pipeline.
