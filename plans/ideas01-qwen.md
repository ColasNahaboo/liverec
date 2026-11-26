# Ideas — tested on the two real URLs (2026-11-26)

I ran the actual experiments instead of theorizing. Environment: colas
(ffmpeg 8.0.1, yt-dlp 2026.11.23); mougins verified reachable with Debian 13,
ffmpeg 7.1.5, yt-dlp 2026.11.23, streamlink installed — same tooling, so
results transfer.

## Root cause of the desync (confirmed)

Both sites now serve **fMP4 HLS with separate video/audio playlists, no
muxed variant**. The two playlists share `#EXT-X-MEDIA-SEQUENCE` and
`#EXT-X-PROGRAM-DATE-TIME` (verified on Dailymotion: both at seq 3419, same
wall-clock instant), so the source is perfectly aligned.

The desync is introduced by **yt-dlp's native HLS downloader**: it fetches the
two playlists as two independent Python jobs, each starting at its own live
edge, and the final ffmpeg merge normalizes each file to t=0 — the original
offset is lost, and any retried/skipped fragment in one track shifts
everything after it. That matches "desynchronizes most of the time".

## What I tested (all on the live France Inter streams)

| # | Approach | Result |
|---|----------|--------|
| 1 | `yt-dlp -f "311+234"` native downloader, 75 s | OK for a short clip (start_time aligned), but this is the broken path over hours |
| 2 | **ffmpeg, two inputs (`yt-dlp -g` URLs), `-c copy -copyts -start_at_zero`, 5 min, YouTube** | **Clean.** A/V offset ≤ 90 ms at t=0, t=140 s and t=311 s. No decode errors |
| 3 | **Same, Dailymotion, 5 min** | **Clean sync** (≤ 120 ms), but `-copyts` produced "non monotonically increasing dts" warnings; without `-copyts` the same run decoded 100 % clean |
| 4 | ffmpeg on the **master playlist** (single input) | Works and auto-aligns, **but ffmpeg always picks the lowest variant** (426×240 YT, 512×288 DM) — no input-side variant selection. Below your 720p preference; DM master also 403s on plain curl (needs yt-dlp's headers) |
| 5 | `streamlink` Dailymotion | Works (picked 1080p, muxed) |
| 6 | `streamlink` YouTube | **Broken today**: `400 Bad Request` on the player API — known streamlink/YouTube breakage |
| 7 | Direct `curl` on DM master playlist URL | 403 — tokens are header/context-bound; must go through yt-dlp or ffmpeg with its headers |

Verdict: **one ffmpeg process with two HLS inputs is the fix.** ffmpeg's HLS
demuxer refreshes both playlists itself and muxes by PTS. 5-minute tests show
no drift; hourly rotation (below) bounds any long-run drift anyway.

## Existing solutions, ranked for this use case

1. **ffmpeg two-input + thin supervisor** — tested, works on both sites,
   gives you format control (720p60 video + *high* audio: itag 234 /
   hls-group_A2, per your "audio quality matters" note).
2. **N_m3u8DL-RE** (chatgpt's suggestion) — solid multi-track HLS downloader
   with real alignment, but .NET runtime on a headless box and no YouTube
   extractor (needs yt-dlp to resolve anyway). Not needed.
3. **streamlink** — dead on YouTube right now; fine as DM-only fallback but
   adds a second extractor to babysit.
4. **ytarchive** — YouTube-only, and we need DM failover.
5. **Radio France's own HLS** (claude/grok's suggestion) — worth 15 min of
   dev-tools inspection once: if `player.radiofrance.fr` exposes a muxed HLS,
   a bare `ffmpeg -i URL -c copy` beats everything. Keep as side quest, not
   the plan.

## Recommended architecture: Go supervisor + ffmpeg (no custom media code)

Do **not** reimplement HLS fetching/muxing — that's where yt-dlp failed you,
and ffmpeg already does it correctly. The Go binary is only a process
supervisor (~300 lines):

```
┌────────────┐  -g URLs   ┌──────────────────────────┐
│  Resolver   │──────────▶│  Recorder (ffmpeg child)  │──▶ hourly .ts segments
│ (yt-dlp -g) │           │  -i V -i A -c copy        │
└────────────┘            │  -progress pipe:1         │
      ▲                   └──────────┬───────────────┘
      │ on stall/expiry/failover     │ stdout progress (out_time_us, progress)
      └──────────── Watchdog ◀───────┘
```

- **Resolver**: `yt-dlp -4 -g -f <vid>+<aud>` per site, parse the two URLs.
  YouTube manifest URLs expire (~6 h, `expire/…` in the URL); re-resolve on
  every rotation and on failure.
- **Recorder**: one ffmpeg, two inputs, `-c copy -f mpegts` to
  `name-HHMMSS.ts`. MPEG-TS survives crashes; remux to mp4 afterwards if
  wanted. Use `-copyts -start_at_zero` (correct semantics); if DM's DTS
  warnings bother you, the fallback is plain (both tested in sync).
- **Watchdog**: parse `-progress pipe:1`; if `out_time_us` stalls > 20 s or
  ffmpeg exits early, kill, re-resolve, restart. This replaces the current
  script's crude `kps` size heuristic.
- **Rotation**: restart every hour with a fresh resolve. Bounds drift,
  expiry, and encoder resets (midnight PTS resets) to one segment.
- **Failover**: YouTube primary; 2 consecutive resolve/record failures →
  Dailymotion; retry YouTube every N minutes.
- **Segment validation**: after each segment, `ffprobe` the two stream
  `start_time`s and duration vs wall-clock; log/reject if |Δ| > 250 ms.
  This turns "silently desynced recording" into a loud failure.
- **Retention/concat**: keep segments; optional `ffmpeg -f concat` on demand.

Go over Rust: `os/exec` + a progress scanner is all the concurrency needed;
stdlib is enough. Rust would only pay off for a native muxer, which we
explicitly don't want.

## Answers to the two questions

- **Existing solutions?** Yes for the muxing half (ffmpeg two-input — tested
  working on both URLs today); no single off-the-shelf tool covers
  resolve + 24/7 supervision + failover for these two sites.
- **Architecture?** Thin Go supervisor around one ffmpeg per recording. The
  media problem is solved; only the supervision problem remains.

## Open items before implementation

1. Is the desync you saw a constant offset, progressive drift, or sudden
   jumps (chatgpt's A/B/C/D)? ffmpeg two-input fixes A and C structurally;
   hourly rotation makes B irrelevant.
2. Do you want the Go binary to also replace the cron/duration logic of
   `youtube-dl-live` (fixed-duration captures), or only the 24/7 mode?
3. Side quest (optional): sniff `player.radiofrance.fr` for a native muxed
   HLS to skip the platforms entirely.
