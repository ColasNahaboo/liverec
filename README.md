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

## Why not patch yt-dlp

Yt-dlp refuses to accept any issue or patch that has been made with the help of AI, even only brainstorming with it. It is their right, so I just made this small dedicated program instead of submitting a bug report or even a patch to them.

## License

MIT License, 
AI co-written: don't like, don't use.
