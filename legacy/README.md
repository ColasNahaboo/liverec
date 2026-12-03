# youtube-streaming-record (legacy)

The bash script `youtube-dl-live` that liverec replaces. Kept for reference.

Record a live stream for a fixed duration with `yt-dlp`, in consecutive
segments when the connection drops, from Dailymotion (France Inter preset) or
YouTube.

## Usage

```bash
youtube-dl-live [format] DURATION Filename URL
```

- `DURATION`: `30s`, `1m`, `2h`, `1d`, and so on.
- `Filename`: with a `.mp4` extension the script produces a normal faststart
  MP4. A name without an extension gets `.ts`.
- `URL`: any live URL that yt-dlp supports. The shortcut `fi` means
  `https://www.dailymotion.com/video/x17qw0a` (France Inter).
- Optional `format`: a yt-dlp format selector. The default is `bv*+ba/b`.
- With only a URL (`youtube-dl-live URL`), the script lists the available
  formats and exits.

Examples:

```bash
youtube-dl-live 1m /0/Magnetoscope/TEST.mp4 fi
youtube-dl-live 2h ./show.mp4 https://www.youtube.com/watch?v=AL9R3GSsfEI
youtube-dl-live fi
```

If a capture ends before the requested duration, the script starts a new
segment named `-next1`, `-next2`, and so on, for the remaining time. Logs are
written to `/tmp/youtube-dl-live.log`.

## Requirements

- bash and curl
- [yt-dlp](https://github.com/yt-dlp/yt-dlp)
- ffmpeg (merges the separate video and audio tracks)

Install with:

```bash
cp youtube-dl-live /usr/local/bin/
```

## The November 2026 breakage

Live streams from both Dailymotion and YouTube stopped providing a single
combined stream. They now publish video-only and audio-only HLS tracks, side by
side. On 25 November 2026 the France Inter live on Dailymotion offered only:

| Format | Resolution | Bitrate | Content |
| --- | --- | --- | --- |
| `hls-group_A1-und` | audio only | 64 kbps | AAC |
| `hls-group_A2-und` | audio only | 128 kbps | AAC |
| `hls-0` | 320x180 | 475 kbps | H.264 |
| `hls-1` | 512x288 | 782 kbps | H.264 |

The script asked yt-dlp for `-f best`, and `best` means "best single file with
video and audio". That format no longer exists, so every capture failed with:

```
ERROR: [dailymotion] x17qw0a: Requested format is not available
```

## The fix

- The default format is now `bv*+ba/b`: best video plus best audio, falling
  back to a combined file if a site still offers one. ffmpeg merges the two
  tracks.
- For `.mp4` targets, the script asks ffmpeg for a normal faststart MP4.
  Without this, yt-dlp writes MPEG-TS into the `.mp4` file. The audio bitstream
  filter `aac_adtstoasc` converts YouTube's ADTS audio into the format MP4
  requires, and is harmless for Dailymotion.
- The `fi` shortcut and the three-argument command form are unchanged.

## Verification

Tested on 25 November 2026 with yt-dlp 2026.10.26 and ffmpeg 8.0.1.

- France Inter through Dailymotion, 1 minute: 512x288 H.264, 128 kbps AAC, a
  real `mov,mp4` file with the moov atom at the start, like the older
  recordings.
- The same script against the YouTube live: 1920x1080 at 60 fps, valid MP4.
- 512x288 is not a regression. Recordings from 19 and 21 November 2026 are also
  512x288, because Dailymotion does not offer more for this live. Audio improves
  from 64 to 128 kbps.
- The latest yt-dlp at the time was 2026.11.23. Updating is safe but was not
  required for this fix.

## Superseded by liverec

The independent-track downloads still drift apart on long captures (video
freezes while audio continues, A/V offset grows). `liverec` at the repository
root records the same streams with a single ffmpeg process per segment.
