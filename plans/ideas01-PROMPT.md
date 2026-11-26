I want to record on my headless linux live streamings on youtube and dailymotion. Specifically, the continuous public free live streams of Radio France (e.g. France Inter) that broadcast video and audio but do not provide a replay of these streams.

I was using a script based on yt-dlp on the audio+video flux, but since this week the combined streams do not exist anymore, only separate video and audio. Trying to get both and merge them via yt-dlp is not reliable, they de synchronize most of the time.

My questions: 
- are there existing solutions?
- if I must code (preferably in Go or Rust) a solution, what could be the architecture?

## Followup 1

These are for my private personal use only.
I use youtube pages such as https://www.youtube.com/watch?v=AL9R3GSsfEI
or dailymotion as a backup when it doesnt'work =https://www.youtube.com/watch?v=AL9R3GSsfEI

$ yt-dlp -F https://www.youtube.com/watch?v=AL9R3GSsfEI
[youtube] Extracting URL: https://www.youtube.com/watch?v=AL9R3GSsfEI
[youtube] AL9R3GSsfEI: Downloading webpage
[youtube] AL9R3GSsfEI: Downloading tv samsung player API JSON
[youtube] AL9R3GSsfEI: Downloading visionos player API JSON
[youtube] AL9R3GSsfEI: Downloading m3u8 information
[info] Available formats for AL9R3GSsfEI:
ID  EXT RESOLUTION FPS │   TBR PROTO │ VCODEC        VBR ACODEC     MORE INFO
─────────────────────────────────────────────────────────────────────────────────
233 mp4 audio only     │       m3u8  │ audio only        unknown    Default, low
234 mp4 audio only     │       m3u8  │ audio only        unknown    Default, high
269 mp4 256x144     15 │  269k m3u8  │ avc1.42C00B  269k video only
229 mp4 426x240     30 │  507k m3u8  │ avc1.4D4015  507k video only
230 mp4 640x360     30 │  962k m3u8  │ avc1.4D401E  962k video only
231 mp4 854x480     30 │ 1283k m3u8  │ avc1.4D401F 1283k video only
311 mp4 1280x720    60 │ 2922k m3u8  │ avc1.4D4020 2922k video only
312 mp4 1920x1080   60 │ 5553k m3u8  │ avc1.64002A 5553k video only


 yt-dlp -F https://www.dailymotion.com/video/x17qw0a
[dailymotion] Extracting URL: https://www.dailymotion.com/video/x17qw0a
[dailymotion] Downloading Access Token
[dailymotion] x17qw0a: Downloading media JSON metadata
[dailymotion] x17qw0a: Downloading metadata JSON
[dailymotion] x17qw0a: Downloading m3u8 information with randomized headers
[info] Available formats for x17qw0a:
ID               EXT RESOLUTION │   TBR PROTO │ VCODEC        VBR ACODEC     MORE INFO
──────────────────────────────────────────────────────────────────────────────────────
hls-group_A1-und mp4 audio only │       m3u8  │ audio only        unknown    und, low
hls-group_A2-und mp4 audio only │       m3u8  │ audio only        unknown    und, high
hls-0            mp4 320x180    │  475k m3u8  │ avc1.42000c  475k video only
hls-1            mp4 512x288    │  782k m3u8  │ avc1.420015  782k video only
hls-2            mp4 848x477    │ 1667k m3u8  │ avc1.64001f 1667k video only
hls-3            mp4 1280x720   │ 2691k m3u8  │ avc1.640020 2691k video only
hls-4            mp4 1920x1080  │ 7811k m3u8  │ avc1.64002a 7811k video only

