package hls

import (
	"strings"
	"testing"
)

const ytMaster = `#EXTM3U
#EXT-X-VERSION:6
#EXT-X-TARGETDURATION:10
#EXT-X-MEDIA:URI="https://example.com/aud233/index.m3u8",TYPE=AUDIO,GROUP-ID="233",NAME="Default",DEFAULT=YES,AUTOSELECT=YES
#EXT-X-MEDIA:URI="https://example.com/aud234/index.m3u8",TYPE=AUDIO,GROUP-ID="234",NAME="Default",DEFAULT=YES,AUTOSELECT=YES
#EXT-X-STREAM-INF:BANDWIDTH=507418,CODECS="avc1.4D4015,mp4a.40.5",RESOLUTION=426x240,FRAME-RATE=30,AUDIO="233",CLOSED-CAPTIONS=NONE
https://example.com/vid240/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=591418,CODECS="avc1.4D4015,mp4a.40.2",RESOLUTION=426x240,FRAME-RATE=30,AUDIO="234",CLOSED-CAPTIONS=NONE
https://example.com/vid240hi/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2922155,CODECS="avc1.4D4020,mp4a.40.2",RESOLUTION=1280x720,FRAME-RATE=60,AUDIO="234",CLOSED-CAPTIONS=NONE
https://example.com/vid720/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=5552610,CODECS="avc1.64002A,mp4a.40.2",RESOLUTION=1920x1080,FRAME-RATE=60,AUDIO="234",CLOSED-CAPTIONS=NONE
https://example.com/vid1080/index.m3u8
`

const dmMaster = `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="group_A1",NAME="und",DEFAULT=YES,CHANNELS="2",URI="https://cdn.example/live-aac-64.m3u8#cell=x"
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="group_A2",NAME="und",DEFAULT=YES,CHANNELS="2",URI="https://cdn.example/live-aac-128.m3u8#cell=x"
#EXT-X-STREAM-INF:BANDWIDTH=2691072,RESOLUTION=1280x720,CODECS="avc1.640020,mp4a.40.2",NAME="720@60",AUDIO="group_A2"
https://cdn.example/live-h264-720@60.m3u8#cell=x
#EXT-X-STREAM-INF:BANDWIDTH=475136,RESOLUTION=320x180,CODECS="avc1.42000c,mp4a.40.5",NAME="240",AUDIO="group_A1"
https://cdn.example/live-h264-240.m3u8#cell=x
`

func TestPickYouTube(t *testing.T) {
	audios, variants, err := ParseMaster(ytMaster)
	if err != nil {
		t.Fatal(err)
	}
	if len(audios) != 2 || len(variants) != 4 {
		t.Fatalf("got %d audios %d variants", len(audios), len(variants))
	}
	v, a, err := Pick(audios, variants, 720)
	if err != nil {
		t.Fatal(err)
	}
	if v.URI != "https://example.com/vid720/index.m3u8" {
		t.Errorf("picked %s", v.URI)
	}
	if a.URI != "https://example.com/aud234/index.m3u8" {
		t.Errorf("picked audio %s", a.URI)
	}
	v, _, err = Pick(audios, variants, 0)
	if err != nil || v.Height != 1080 {
		t.Errorf("no-limit pick: %v %v", v.Height, err)
	}
	v, _, err = Pick(audios, variants, 240)
	if err != nil || v.URI != "https://example.com/vid240hi/index.m3u8" {
		t.Errorf("240 tie-break: %s %v", v.URI, err)
	}
}

func TestPickDailymotion(t *testing.T) {
	audios, variants, err := ParseMaster(dmMaster)
	if err != nil {
		t.Fatal(err)
	}
	v, a, err := Pick(audios, variants, 720)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v.URI, "720") {
		t.Errorf("picked %s", v.URI)
	}
	if !strings.Contains(a.URI, "128") {
		t.Errorf("picked audio %s", a.URI)
	}
}

func TestRewrite(t *testing.T) {
	audios, variants, err := ParseMaster(ytMaster)
	if err != nil {
		t.Fatal(err)
	}
	v, a, err := Pick(audios, variants, 720)
	if err != nil {
		t.Fatal(err)
	}
	out := Rewrite(ytMaster, v, a)
	if strings.Count(out, "#EXT-X-STREAM-INF") != 1 {
		t.Errorf("want 1 variant, got:\n%s", out)
	}
	if strings.Count(out, "#EXT-X-MEDIA") != 1 {
		t.Errorf("want 1 audio, got:\n%s", out)
	}
	if !strings.Contains(out, "aud234") || !strings.Contains(out, "vid720") {
		t.Errorf("wrong content:\n%s", out)
	}
	if !strings.HasPrefix(out, "#EXTM3U") {
		t.Error("lost header")
	}
	// the rewritten playlist must still parse and pick the same pair
	audios2, variants2, err := ParseMaster(out)
	if err != nil {
		t.Fatal(err)
	}
	v2, a2, err := Pick(audios2, variants2, 0)
	if err != nil || v2.URI != v.URI || a2.URI != a.URI {
		t.Errorf("re-parse mismatch: %v %v", err, v2.URI)
	}
}

func TestParseMasterNoVariants(t *testing.T) {
	if _, _, err := ParseMaster("#EXTM3U\n"); err == nil {
		t.Error("want error for media playlist")
	}
}
