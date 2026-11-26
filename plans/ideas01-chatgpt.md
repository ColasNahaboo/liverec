Your problem is a fairly interesting live-streaming engineering problem. In particular, **synchronizing two independently delivered live streams is fundamentally different from downloading two files and merging them afterwards.**

I would approach it as a live media ingestion and synchronization system, rather than trying to make `yt-dlp` do something it wasn't primarily designed for.

There are existing tools worth testing, but if you want something reliable enough to run unattended on a headless Linux server, I would seriously consider a small Go or Rust application built around FFmpeg.

## **1. Existing solutions**

Here are the tools I would investigate, in order of relevance.

### **A. FFmpeg**

[FFmpeg | エンジニアブログ | T-CREATOR](https://images.openai.com/static-rsc-4/4coaWO57tTsK-OQ4GBFFMNYn__3JKs57AL0IutZUCYP__FWiPJOOUQU2LDtaCFaVmqs5gkNODOO4XCqmdkey1SkzKs4fGjlenuodIHIaEQdQ3dRDWJCQpzxfrdVUd8YqoxkFjbb0CSaoB-fhnTAz74WJVFR-GphdTr6xBh1FOJ8?purpose=inline)

**FFmpeg**

[Official website](https://ffmpeg.org/?utm_source=chatgpt.com) · [Documentation](https://ffmpeg.org/documentation.html?utm_source=chatgpt.com)

My first choice for the media engine

FFmpeg can:

- Read separate HLS audio and video playlists.
- Demultiplex MPEG-TS and fragmented MP4.
- Preserve timestamps.
- Synchronize audio and video using presentation timestamps.
- Remux without re-encoding.
- Record to MKV, MPEG-TS or MP4.

It is important to distinguish two things:

- FFmpeg can synchronize streams when their timestamps represent a common timeline.
- FFmpeg cannot reliably infer the correct synchronization when two independent inputs have unrelated or incorrectly initialized timestamps.

That distinction is probably at the heart of your current problem.

### **B. N_m3u8DL-RE**

[Build Latest · nilaoda/N_m3u8DL-RE@acb3632 · GitHub](https://images.openai.com/static-rsc-4/EzSz42h4YKs0fLrmbDbr1gQWUfVZ3YxzQh3D0K_XNurIzanCui1QTZkDm5jU-6SEJfPfRO2Eqbl0450wH54z3KvfIV_qeNYoxJr-jm-2k7OwRVP6nVoodJMC1yssrxScyLD3HOYrkk19q0JQ7K5ev8Vjt2ZmCKSJV-VwDHgpW3U?purpose=inline)

**N_m3u8DL-RE**

[GitHub repository](https://github.com/nilaoda/N_m3u8DL-RE?utm_source=chatgpt.com)

A sophisticated HLS/DASH downloader.

It supports:

- Separate audio and video tracks.
- Live stream downloading.
- Track selection.
- Muxing through FFmpeg.
- Handling different streaming formats and segment structures.

This would be one of my first experiments, particularly if Radio France is exposing standard HLS or MPEG-DASH streams.

However, I would test its synchronization over several hours before trusting it for unattended recording.

### **C. Streamlink**

[streamlink/src/streamlink/utils/formatter.py at master · streamlink/streamlink · GitHub](https://images.openai.com/static-rsc-4/lXTwDMcIX5loBy-MX274ziihXOS4__HwIUAninZvOyJ3ODQXhf3mKXIh-XEtq1TQYBDxhFUbry7Xhe5dV0xUXV3MSJy9F9PS4bxGp5KXqN13dyRVHeHWG7YVuhe9Y1bfpOuJnOLi_qGKo6hLjO2nHMvWkLcXbqtJVuHK1CPs9Lo?purpose=inline)

**Streamlink**

[Official documentation](https://streamlink.github.io/?utm_source=chatgpt.com)

Streamlink is useful for extracting and recording supported live streams.

It is particularly convenient for continuous recording and can work with FFmpeg.

Its limitation for your specific problem is that it is not primarily a sophisticated multi-track synchronization engine.

### **D. yt-dlp**

[yt-dlp for Windows - Download it from Uptodown for free](https://images.openai.com/static-rsc-4/mGcmkxFek1ZsSNn4A1V41__cPINBXYZlzKr6b_aUwKCX9wwVKrfZrVjT0BCw6uAfi9fdjwJL1O9BhKEZfj1ZZrhM9Y0zmEjMU8DXh3bbHK6GWpwHJpmdVDArGcjE82yfBiIR3NgqVmxd9kcJV6tqKbx5TcfEKgs2rF-GeG8PU40?purpose=inline)

**yt-dlp**

[GitHub repository](https://github.com/yt-dlp/yt-dlp?utm_source=chatgpt.com)

I wouldn't necessarily abandon it.

It is very good at discovering the available formats and extracting the actual media URLs. You could retain it as the extraction layer and delegate recording to another component.

In other words, use yt-dlp to discover streams, not necessarily to manage the entire recording process.

## **2. Recommended architecture**

I would separate the application into four independent responsibilities:

1. Stream discovery.
2. Stream ingestion.
3. Audio/video synchronization.
4. Recording and file management.

The important design decision is to make synchronization explicit, instead of relying on FFmpeg's default handling of two independent inputs.

### **Proposed architecture**

**Stream discovery**

yt-dlp or custom extractor

Extract video URL, audio URL, playlist metadata, codecs

Video

**Video ingestion**

HLS/DASH client

Segment downloader

Timestamp extraction

Audio

**Audio ingestion**

HLS/DASH client

Segment downloader

Timestamp extraction

Critical component

**Synchronization engine**

Common timeline · Timestamp normalization · Buffering · Drift detection

**Muxer**

FFmpeg / libavformat · Audio + Video

**Continuous recording**

Segmented MKV or MPEG-TS files · Rotation · Recovery

Let's examine the most important components.

### **A. Stream discovery**

You don't necessarily need to implement this yourself.

I would initially retain yt-dlp and have it return the actual media URLs and metadata.

For example, conceptually:

```
yt-dlp -F "STREAM_URL"
```

You want to identify:

- Video-only format.
- Audio-only format.
- Actual manifest URLs.
- Whether the source is HLS or DASH.
- Whether the streams share a common timeline.
- Whether timestamps are provided in the media segments.

One particularly important question: are these two streams actually separate representations of the same live presentation, or are they independently published live feeds?

That makes a significant difference to the synchronization strategy.

### **B. Stream ingestion**

This is where I would consider implementing custom code.

Rather than downloading arbitrary chunks of audio and video and then trying to merge them, ingest the underlying media segments while retaining their timing information.

For HLS, for example, you might have:

```
video.m3u8
  video_segment_001.ts
  video_segment_002.ts
  video_segment_003.ts

audio.m3u8
  audio_segment_001.ts
  audio_segment_002.ts
  audio_segment_003.ts
```

The segment numbers are not necessarily corresponding timestamps!

You need to inspect:

- `EXT-X-MEDIA-SEQUENCE`
- `EXT-X-DISCONTINUITY`
- `EXT-X-PROGRAM-DATE-TIME`
- `EXTINF`
- `EXT-X-MAP` (for fragmented MP4)
- MPEG-TS PTS/DTS timestamps
- MP4 `tfdt` decode timestamps

The most useful synchronization information is generally `EXT-X-PROGRAM-DATE-TIME`, when present and consistent.

It gives you a wall-clock reference for media segments.

### **C. Synchronization engine**

This is the part I would spend the most engineering effort on.

There are several possible synchronization strategies, in descending order of preference.

**Strategy 1: Common presentation timestamps**

If the audio and video have a shared media timeline, use their timestamps directly.

For example:

| Stream | Timestamp |
| ------ | --------- |
| Video  | 125.000 s |
| Audio  | 125.021 s |

A 21 ms difference is generally unproblematic.

You can feed both streams into a muxer while preserving their relative timestamps.

**Strategy 2: Synchronization through program date/time**

If the media timestamps are independent, but both HLS playlists contain reliable program date/time information, use that as the common reference.

For example:

| Segment | Video start  | Audio start  |
| ------- | ------------ | ------------ |
| 001     | 10:00:00.000 | 10:00:00.040 |
| 002     | 10:00:06.000 | 10:00:06.040 |
| 003     | 10:00:12.000 | 10:00:12.040 |

The synchronization engine can calculate the offset and normalize both timelines.

**Strategy 3: Segment alignment**

If there are no reliable wall-clock timestamps, you can use segment boundaries and durations.

This is less reliable, particularly when:

- Audio and video segment durations differ.
- Segments arrive at different times.
- One playlist skips segments.
- The streams experience independent discontinuities.

I would treat this as a fallback, not the primary strategy.

### **D. Buffering and drift management**

Don't immediately mux a video segment as soon as it arrives.

Instead, maintain a small buffer for each stream.

For example:

```
Video buffer:
  [10:00:00] [10:00:06] [10:00:12]

Audio buffer:
  [10:00:00] [10:00:06] [10:00:12]
```

The synchronization engine should:

1. Determine the common timeline.
2. Identify the earliest timestamp that is available in both streams.
3. Ensure the corresponding media is ready.
4. Send the packets to the muxer in timestamp order.
5. Monitor timestamp discontinuities and missing segments.

I would also maintain metrics for:

- Current audio/video offset.
- Buffer depth.
- Segment download latency.
- Missing segments.
- Timestamp discontinuities.
- Last successfully recorded timestamp.

This will make it much easier to diagnose synchronization problems.

## **3. Go or Rust?**

Both are reasonable choices.

My preference would be **Go for the orchestration and Rust if you intend to build the complete media pipeline yourself.**

| Aspect                  | Go                         | Rust           |
| ----------------------- | -------------------------- | -------------- |
| HTTP/HLS ingestion      | Excellent                  | Excellent      |
| Concurrent downloads    | Very convenient            | Excellent      |
| FFmpeg integration      | Via subprocess or bindings | Via bindings   |
| Media packet processing | Less convenient            | Better control |
| Operational simplicity  | Excellent                  | Good           |
| Development speed       | Faster                     | Slower         |
| Memory safety           | Good                       | Excellent      |

### **Option A: Go + FFmpeg**

This would be my recommended starting point.

Use Go for:

- HTTP requests.
- Playlist polling.
- Segment downloading.
- Scheduling.
- Synchronization calculations.
- Monitoring and logging.
- Process supervision.

Use FFmpeg for:

- Demuxing.
- Timestamp handling.
- Muxing.
- Output generation.

You can initially invoke FFmpeg as a subprocess, which is considerably simpler than integrating libavformat directly.

An example of a conceptual FFmpeg command:

```
ffmpeg \
  -i video.m3u8 \
  -i audio.m3u8 \
  -map 0:v:0 \
  -map 1:a:0 \
  -c copy \
  -f matroska \
  recording.mkv
```

**Important:** This command alone does not solve independent timestamp alignment. You must first establish that the inputs have compatible timestamps or calculate and apply the appropriate offset. Otherwise, you may reproduce your current synchronization problem.

### **Option B: Rust + FFmpeg**

If you want more control, investigate:

- [rust-ffmpeg](https://github.com/zmwangx/rust-ffmpeg?utm_source=chatgpt.com) — FFmpeg bindings.
- [ffmpeg-sys](https://github.com/streamingfast/ffmpeg-sys?utm_source=chatgpt.com) — lower-level FFmpeg bindings.
- [hls_m3u8](https://github.com/sile/hls_m3u8?utm_source=chatgpt.com) — HLS playlist parsing.

Rust gives you more control over packet-level processing and buffering.

However, I wouldn't start by implementing a complete HLS client, MPEG-TS demuxer and MP4 parser in Rust. That is a substantial amount of unnecessary work when FFmpeg already handles much of it.

## **4. An alternative architecture: record first, synchronize afterwards**

There is another approach worth considering, especially if perfect real-time synchronization isn't necessary.

Instead of continuously muxing the two streams:

**Video**

video.mkv

**Audio**

audio.mka

**Timestamp analysis**

Determine common timeline and offsets

**Final synchronized MKV**

You could record the streams independently while preserving their original timestamps, then perform a remux afterwards.

Advantages:

- Recording is independent of muxing.
- A muxer failure doesn't necessarily interrupt acquisition.
- You can retry synchronization without downloading everything again.
- You can inspect problematic recordings.
- You can potentially correct small initial offsets.

Disadvantages:

- Requires additional disk space.
- You need to preserve timestamps correctly.
- You don't immediately get a playable combined recording.

For your use case, I actually like this approach. You could even make it configurable:

- `live`: continuously mux.
- `deferred`: record separate tracks and mux when the recording finishes.

One warning: simply recording two files independently isn't sufficient. Make sure the recording process preserves the original media timestamps rather than resetting both tracks to zero.

## **5. Operational considerations for continuous recording**

For a service that runs unattended for days, I would also implement the following.

| Feature              | Recommendation                             |
| -------------------- | ------------------------------------------ |
| Output container     | MKV                                        |
| Video/audio encoding | Stream copy (`-c copy`)                    |
| File rotation        | Every 1–2 hours                            |
| Process supervision  | systemd                                    |
| Retry policy         | Exponential backoff                        |
| Stream interruption  | Resume automatically                       |
| Logging              | Structured JSON                            |
| Health checks        | HTTP endpoint or local metrics             |
| Disk management      | Retention policy and free-space monitoring |

MKV is particularly convenient because it is relatively resilient to interruptions and supports separate audio/video streams without re-encoding.

I would avoid writing one enormous MP4 file for an indefinitely running recording. MP4 finalization can be problematic if the process terminates unexpectedly.

For long-running streams, short recording intervals also make recovery much easier.

## **6. What I would actually implement**

My proposed development roadmap:

1. **Phase 1 — Investigate the streams**

   Capture the actual audio and video playlist URLs and download a few segments from each.

   Determine:
   - HLS or DASH?
   - MPEG-TS or fragmented MP4?
   - Are `PROGRAM-DATE-TIME` values present?
   - Do both streams share timestamps?
   - Are there discontinuities?
2. **Phase 2 — Build a minimal prototype**

   Use Go and FFmpeg.

   Try to record both streams while preserving timestamps. Compare the resulting synchronization at the beginning, after 30 minutes, and after several hours.
3. **Phase 3 — Implement synchronization**

   If FFmpeg cannot reliably handle the streams directly, implement a synchronization layer based on common timestamps and buffered segment ingestion.
4. **Phase 4 — Productionize**

   Add automatic reconnection, recording rotation, error recovery, logging, and monitoring.

## **7. A few questions that would substantially influence the design**

There are three things I'd particularly like to establish before recommending a concrete implementation.

**1. Where are you extracting the streams?**

YouTube live pages

Dailymotion live pages

Both, with the same application

Direct Radio France media URLs

**2. Do you know the underlying streaming protocol?**

HLS (.m3u8)

MPEG-DASH (.mpd)

I don't know / yt-dlp extracts it

**3. Do you need a playable recording while the stream is running?**

Yes, real-time combined recording

No, synchronization after recording is fine

Both would be useful

**Additional technical information (optional)**

Submit answers

**One final thought:** If you can provide me with the output of `yt-dlp -F` for a Radio France live stream (and ideally the relevant manifest information, with any sensitive tokens removed), I can go considerably further. I would be interested in determining whether the synchronization issue is caused by independent timestamp origins, segment alignment, or discontinuities. Those are three quite different problems, and each has a different solution.

Also, make sure your recordings comply with the applicable broadcasting rights and platform terms. Public accessibility does not automatically grant permission to make or redistribute recordings.

## Followup 1

This is very useful. Your `yt-dlp -F` output tells us quite a lot, and it changes my recommendation slightly.

**Both platforms expose separate HLS audio and video representations, with no combined representation.** The interesting thing is that both expose what appears to be a conventional HLS-based live stream, rather than some unusual proprietary format.

There is no reason at this stage to implement your own media downloader or muxer.

I would first investigate whether the problem is caused by the way FFmpeg receives the two HLS inputs, rather than by the streams themselves.

## **1. What your output tells us**

### **YouTube**

You have:

| Type  | Format IDs   | Characteristics     |
| ----- | ------------ | ------------------- |
| Audio | 233, 234     | HLS, MP4, low/high  |
| Video | 269, 229–231 | HLS, AVC, 15–30 fps |
| Video | 311, 312     | HLS, AVC, 60 fps    |

### **Dailymotion**

Similarly:

| Type  | Format IDs           | Characteristics    |
| ----- | -------------------- | ------------------ |
| Audio | hls-group_A1-und, A2 | HLS, MP4, low/high |
| Video | hls-0 through hls-4  | HLS, AVC           |

A particularly important observation: these are HLS streams with MP4 media representations. They are likely fragmented MP4 (fMP4), although we should verify that by inspecting the actual segments.

This matters because HLS can provide timing information through both its playlist metadata and its media fragments.

## **2. My first experiment: bypass yt-dlp's merger**

I would try downloading the two selected formats independently through yt-dlp, but let FFmpeg handle their synchronization and muxing.

For YouTube, for example:

```
yt-dlp \
  -f "311+234" \
  --live-from-start \
  --merge-output-format mkv \
  --downloader ffmpeg \
  "https://www.youtube.com/watch?v=AL9R3GSsfEI"
```

This is an experiment, not a claim that it will fix the problem. It is useful to establish whether the issue is in yt-dlp's downloader/merger or already present in the source timestamps.

I would also test the opposite quality combination, such as `230+234`, to eliminate bandwidth and segment-download timing as variables.

One important distinction: yt-dlp's format selection and FFmpeg's HLS handling are not necessarily equivalent to using the two manifest URLs directly.

## **3. The most important diagnostic: inspect the timestamps**

Before writing any code, I would like to see what timestamps the actual media contains.

First, extract the direct URLs:

```
yt-dlp -g -f 311 "https://www.youtube.com/watch?v=AL9R3GSsfEI"
yt-dlp -g -f 234 "https://www.youtube.com/watch?v=AL9R3GSsfEI"
```

These commands will return the video and audio media URLs, respectively. Treat the URLs as private because they may contain temporary authorization tokens.

Then inspect the media using FFprobe.

For example:

```
ffprobe -v error \
  -show_entries format=start_time,duration \
  -show_entries stream=codec_name,time_base,start_time,duration \
  -of json \
  "MEDIA_URL"
```

You should do this for both tracks.

Then inspect individual packets:

```
ffprobe -v error \
  -select_streams v:0 \
  -show_packets \
  -show_entries packet=pts_time,dts_time,duration_time \
  -of csv=p=0 \
  "VIDEO_URL"
```

And similarly for audio:

```
ffprobe -v error \
  -select_streams a:0 \
  -show_packets \
  -show_entries packet=pts_time,dts_time,duration_time \
  -of csv=p=0 \
  "AUDIO_URL"
```

Note that a direct HLS URL may require HTTP headers obtained by yt-dlp, so you may need to pass the appropriate headers to FFprobe using `-headers`.

What we want to establish is:

- Do both tracks start at approximately the same timestamp?
- Does their relative timestamp difference remain constant?
- Does the difference grow over time?
- Do either of them experience timestamp discontinuities?

These answers determine the architecture.

## **4. What I would build in Go**

Assuming the timestamp investigation shows that the streams can be synchronized, this is the architecture I would settle on:

**Go controller**

yt-dlp JSON extraction · Quality selection · Retry management

**FFmpeg process**

Two HLS inputs · Timestamp-aware muxing · Stream copy

**MKV recording segments**

Recording rotation · Recovery · Retention

**Monitoring**

A/V timestamp offset · Download failures · Recording health

I would avoid implementing HLS parsing initially. Let FFmpeg manage playlist refreshes, segment retrieval and demuxing.

Go should supervise FFmpeg, not duplicate its media functionality.

Only if the experiments demonstrate that the streams have incompatible timestamps would I introduce a custom synchronization component.

## **5. One particularly important distinction**

There are three possible failure modes, and they require different solutions.

| Observed problem                                | Likely cause                          | Solution                            |
| ----------------------------------------------- | ------------------------------------- | ----------------------------------- |
| Audio is always 500 ms late                     | Initial timestamp offset              | Timestamp normalization             |
| Audio starts correctly but drifts progressively | Clock/timestamp mismatch              | Clock correction or resampling      |
| Audio suddenly jumps after 20 minutes           | HLS discontinuity or missing segments | Discontinuity handling and recovery |

For example, if the audio is consistently 300 ms late, that is relatively easy to correct.

If it starts correctly but becomes 2 seconds late after an hour, simply applying `-itsoffset` will not solve it.

## **6. What I would like to know next**

There is one question that is particularly important:

**When you say the streams desynchronize, what exactly happens?**

- **A:** Audio is already out of sync when recording starts, but the offset stays constant.
- **B:** Audio and video start synchronized, but progressively drift apart.
- **C:** They are synchronized for a while, then suddenly jump out of sync.
- **D:** It varies: sometimes A, sometimes B or C.

Also, if possible, run the following and share the first few lines of output for each stream:

```
yt-dlp -g -f 311 "https://www.youtube.com/watch?v=AL9R3GSsfEI"
yt-dlp -g -f 234 "https://www.youtube.com/watch?v=AL9R3GSsfEI"
```

You don't need to share the actual URLs: their structure (hostname, path and manifest type, with tokens redacted) is enough initially.

**My current recommendation:** Go + FFmpeg, with no custom media processing initially. I suspect we can get considerably closer to a reliable solution by understanding the timestamp behavior before writing a synchronization engine.
