# liverec

Record split-track live streams (Dailymotion, YouTube) with **one ffmpeg
process per segment** (two HLS inputs muxed by PTS), which avoids the desync
that yt-dlp's independent-track downloader introduces. It resolves URLs with
yt-dlp, rotates hourly, restarts on stalls, validates each segment's A/V
offset with ffprobe, and can fail over to a backup URL.

## Usage

```bash
go build -o liverec .

./liverec -mode master -failover dmfi 2h /0/FranceInter/show.mp4 fi
./liverec -mode tracks -height 1080 1h show.ts dmfi
```

- `-mode master` (default, recommended): fetches the master playlist, pins
  the chosen variant (≤ `-height`, default 720) and the best audio rendition
  to a local file, and lets ffmpeg's HLS demuxer keep the tracks aligned.
  In 1-hour tests, tracks mode on Dailymotion once froze the video while the
  audio continued; master mode had no failure.
- `-mode tracks`: gives ffmpeg the two media-playlist URLs directly with
  `-copyts -start_at_zero`.
- Flags must come before DURATION. Presets: `dmfi` (dailymotion France
  Inter), `fi` or `ytfi` (youtube France Inter).
- Output `.ts`: crash-safe MPEG-TS segments (`name-YYYYMMDD-HHMMSS.ts`).
  Output `.mp4`: segments are captured as `.ts`, then concatenated into one
  faststart MP4 and the `.ts` removed.
- Silent by default (progress only in the log); `-v` also prints to stderr.
- The stall watchdog watches video frames, so a frozen video with running
  audio triggers a restart.
- Logs: `/tmp/liverec-logs/liverec.log`.

## Requirements

- [yt-dlp](https://github.com/yt-dlp/yt-dlp) (URL resolution only)
- ffmpeg / ffprobe

## Why

Since November 2026, Dailymotion and YouTube live streams publish video-only
and audio-only HLS tracks instead of one combined stream. Downloading the two
tracks independently (what `yt-dlp -f bv*+ba` does) lets them drift apart on
long captures. Giving both HLS playlists to a single ffmpeg process keeps
them aligned. See `legacy/README.md` for the bash script this replaces.

Tested 2026-11-26 on both France Inter streams: 720p60 + 130 kbps AAC,
A/V start offset ≤ 50 ms; four 1-hour runs (2 modes × 2 sites).
