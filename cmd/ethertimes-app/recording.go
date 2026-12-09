package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"sync"

	"ethertimes/engine"
)

// Screen recordings in Report a Problem. A walk through a problem says
// more than a screenshot, so a report takes the recordings the usual
// screen recorders make, within the same 10 MB a picture may have: MOV and
// MP4, which the Mac's own recorder, QuickTime, Windows, phones and OBS
// make, M4V, and WebM, which the GNOME and KDE recorders and browsers
// make.
//
// What a file is, is judged by its first bytes. Frame Fairy then read it
// with the ffmpeg it ships, copied it without what the file said about
// itself and took a still of its first frame. This app carries no ffmpeg,
// so a recording is attached byte for byte, as in Speaker Trail, and its
// tile shows a plain frame in its place.

// recordingEndings are the endings a recording is kept under.
var recordingEndings = []string{"mov", "mp4", "m4v", "mkv", "webm"}

// recordingPattern is recordingEndings as the filter of a file box.
func recordingPattern() string {
	return "*." + strings.Join(recordingEndings, ";*.")
}

// sniffRecording says what kind of recording data is, by its first
// bytes, "matroska" or "mov", or "" for none. A HEIC or AVIF picture is in
// the same box as a MOV and is no recording.
func sniffRecording(data []byte) string {
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		return "matroska"
	}
	if len(data) < 12 {
		return ""
	}
	switch string(data[4:8]) {
	case "ftyp":
		switch string(data[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1", "avif", "avis":
			return ""
		}
		return "mov"
	case "moov", "mdat", "wide", "free", "skip":
		return "mov"
	}
	return ""
}

// errNotKept is a file left out because it is neither a picture nor a
// recording the app can take.
var errNotKept = errors.New("is not a picture or a screen recording")

// recording keeps a screen recording handed to the report as it is, under
// the ending its name has when that is one of a recording, and the one
// its first bytes say otherwise. It gives the tile's plain frame as a PNG
// and the recording.
func (g handed) recording(_ *engine.Machine, reader string, decoding func()) (ReportPicture, []byte, []byte, error) {
	decoding()
	ending := strings.ToLower(strings.TrimPrefix(extOf(g.name), "."))
	if !isRecordingEnding(ending) {
		ending = "mov"
		if reader == "matroska" {
			ending = "webm"
		}
	}
	still := placeholderStill()
	return ReportPicture{Width: stillW, Height: stillH, Recording: ending}, still, g.data, nil
}

// extOf is the ending of a file name, with its dot.
func extOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 && !strings.ContainsAny(name[i:], "/\\") {
		return name[i:]
	}
	return ""
}

// The size of the plain frame a recording's tile shows.
const (
	stillW = 320
	stillH = 180
)

// placeholderStill is the plain frame, in the colour of the rail, made
// once.
var placeholderStill = sync.OnceValue(func() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, stillW, stillH))
	fill := color.NRGBA{0x17, 0x18, 0x1b, 0xff}
	for y := range stillH {
		for x := range stillW {
			img.SetNRGBA(x, y, fill)
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
})

// isRecordingEnding says whether a recording may be kept under ending.
func isRecordingEnding(ending string) bool {
	return slices.Contains(recordingEndings, ending)
}
