package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"ethertimes/engine/fileio"
	"ethertimes/engine/runlog"
)

// The speech models somebody can install, and installing one.
//
// No model ships with the app. The speech model is 670 MB, which is not an
// installer, and the app fetches it from whoever published it on first run.
// See docs/PACKAGING.md.
//
// There is one model today and the list is written for more, because the
// moment there are two the question becomes a choice somebody has to make
// and the app has to ask it. One is not a choice, so the app says
// what it is about to do rather than asking.

// SpeechModel is one recogniser that can be installed.
type SpeechModel struct {
	// Name is the folder it is fetched into, under the models folder, and the
	// name the engine knows it by.
	Name string `json:"name"`
	// Title is what it is called in the app.
	Title string `json:"title"`
	// About is one line saying what it is for.
	About string `json:"about"`
	// Maker is who made it, the way a list of models says it.
	Maker string `json:"maker"`
	// Languages it covers, in words.
	Languages string `json:"languages"`
	// Download is the size of its files in bytes, Unpacked what they cost
	// on disk once they are there, the same now that nothing is unpacked. Both are said before anything starts,
	// because a download nobody agreed to is a download nobody wanted.
	Download int64 `json:"download"`
	Unpacked int64 `json:"unpacked"`
	// URL is the folder its files come from, whoever published it rather
	// than us, at one commit, so the bytes behind it can never change.
	// sherpa-onnx's own archive of the model, a release asset, was built
	// again under the same name on 7 November and on 14 December 2026,
	// and each time the app's sum no longer fitted, issue 15. Nothing is
	// redistributed, so its licence is between the user and whoever
	// published it.
	URL string `json:"url"`
	// Files are what the model is made of, each fetched from URL and held
	// to its size and sum.
	Files []ModelFile `json:"-"`
	// Recommended marks the one the app offers when nobody has chosen.
	Recommended bool `json:"recommended"`
}

// ModelFile is one file of a model, its size in bytes and its SHA-256.
// What arrives over a network is untrusted, and a file that is not what
// it claims to be is not kept.
type ModelFile struct {
	Name   string
	Size   int64
	SHA256 string
}

// SpeechModels is every model that can be installed, best first.
func SpeechModels() []SpeechModel {
	return []SpeechModel{{
		Name:      "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8",
		Title:     "Parakeet TDT 0.6B v3",
		About:     "NVIDIA's recogniser, quantised. Fast on any machine and accurate on speech.",
		Maker:     "NVIDIA",
		Languages: "25 European languages, German and English among them",
		// The files are what they are fetched as, so the download and
		// what it costs on disk are the same.
		Download: 671_607_391,
		Unpacked: 671_607_391,
		// The files sherpa-onnx's archive held on 17 December 2026, the
		// same bytes, at the commit of 14 December 2026.
		URL: "https://huggingface.co/csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8/resolve/47ae16ffe8296c615b38407145d645adf5f9e8c0/",
		Files: []ModelFile{
			{"tokens.txt", 93_939, "d58544679ea4bc6ac563d1f545eb7d474bd6cfa467f0a6e2c1dc1c7d37e3c35d"},
			{"joiner.int8.onnx", 6_355_277, "cbd02f3696e9944970111fb439d9c3fd365a80374565f13f2b9c7007d253fc98"},
			{"decoder.int8.onnx", 11_845_274, "0222a86147299d4dee90edf95b6d13827edb42ad8b7c9cf0b2582f030937c0b5"},
			{"encoder.int8.onnx", 653_312_901, "269c3819b33395c9a85b68afa6378d76cb52ccb2f38cb9e657285c23e0a1ebe8"},
		},
		Recommended: true,
	}}
}

// SpeechModelByName finds one by the name of its folder.
func SpeechModelByName(name string) (SpeechModel, bool) {
	for _, m := range SpeechModels() {
		if m.Name == name {
			return m, true
		}
	}
	return SpeechModel{}, false
}

// ModelsDir is where models live, ~/.ethertimes/models.
func ModelsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "models"
	}
	return filepath.Join(home, ".ethertimes", "models")
}

// Installed says whether this model is there and usable. A folder alone is
// not enough: a download interrupted half way leaves one, and the app would
// then start a transcription that fails on the first second of audio.
// tokens.txt is the file the recogniser opens first.
func (m SpeechModel) Installed(dir string) bool {
	if dir == "" {
		dir = ModelsDir()
	}
	return SpeechModelReady(filepath.Join(dir, m.Name))
}

// SpeechModelReady says whether the speech model in dir is there and
// usable: its tokens.txt, the file the recogniser opens first, is there
// and not empty.
func SpeechModelReady(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "tokens.txt"))
	return err == nil && !info.IsDir() && info.Size() > 0
}

// InstallSpeechModel fetches a model's files through the machine's
// network, each held to its size and sum, reporting as it goes.
//
// It is written to be interrupted. The files land in a folder beside the
// model's under a part name, each under a part name of its own until its
// sum is checked, and only a complete model is moved into place, so a
// machine that loses power or a person who presses cancel is left with no
// model rather than half of one. A second try keeps the files checked
// and carries on with the one that stopped.
func (mc *Machine) InstallSpeechModel(ctx context.Context, log *runlog.Log, m SpeechModel, dir string) error {
	if dir == "" {
		dir = ModelsDir()
	}
	if m.Installed(dir) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	part := filepath.Join(dir, m.Name+".part")
	final := filepath.Join(dir, m.Name)
	// What a build that fetched the model as one archive left: the
	// archive, under the name the folder now has, and half an unpacking.
	// Neither is anything to carry on from.
	if info, err := os.Lstat(part); err == nil && !info.IsDir() {
		os.Remove(part)
	}
	os.RemoveAll(filepath.Join(dir, m.Name+".unpacking"))
	// A folder with nothing fetched in it is nothing to keep. One with a
	// file in it stays, for a second try to carry on from.
	defer os.Remove(part)

	return log.Step("speech model", func() error {
		if err := os.MkdirAll(part, 0o755); err != nil {
			return err
		}
		before := int64(0)
		for _, f := range m.Files {
			into, err := fileio.SafeChild(part, f.Name)
			if err != nil {
				return err
			}
			// A file under its own name is one whose sum was checked.
			if info, err := os.Stat(into); err == nil && info.Size() == f.Size {
				before += f.Size
				continue
			}
			sum, err := mc.download(ctx, log, m.URL+f.Name, f.Size, into+".part", m.Title, span{before, m.Download})
			if err != nil {
				return err
			}
			if !strings.EqualFold(sum, f.SHA256) {
				// Bytes that turned out to be the wrong ones go, so a
				// second try does not carry on from them for ever.
				os.Remove(into + ".part")
				return renderErr("%s did not arrive as expected. Its %s should be %s and came to %s.",
					m.Title, f.Name, f.SHA256, sum)
			}
			if err := os.Rename(into+".part", into); err != nil {
				return err
			}
			before += f.Size
		}
		if !SpeechModelReady(part) {
			return renderErr("%s came without a tokens.txt, so it is not the model it claims to be.", m.Title)
		}
		if err := os.RemoveAll(final); err != nil {
			return err
		}
		if err := os.Rename(part, final); err != nil {
			return err
		}
		log.ClearProgress()
		return nil
	})
}

// download writes what is at url to path and returns its checksum. The
// checksum is taken as the bytes go past rather than by reading the file
// again afterwards.
//
// It carries on where a stopped download left off. A language model is up
// to fifteen gigabytes, and one that drops at nine tenths of that should
// not begin again at nothing. What is already in path is what was already
// fetched, so the rest is asked for with a range and the bytes on disk go
// through the checksum first, in order, which leaves the same sum at the
// end as fetching the whole thing in one go.
//
// A server that will not do ranges answers with the whole file instead,
// and then the file is written again from the start. So resuming is an
// improvement where it works and never a way of going wrong.
//
// expect is how big it should be, used to report how far the download has
// come when the server does not say, to know a download that stopped early
// from one that finished, and to stop one that goes on past it, see
// downloadRoom. what is the name to say it by. of is where the file
// stands in a download of several, so the share it reports is of the
// whole and only ever moves forward. Its zero value is a file that is the
// whole download.
func (mc *Machine) download(ctx context.Context, log *runlog.Log, url string, expect int64, path, what string, of span) (string, error) {
	have := int64(0)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		have = info.Size()
	}
	// A part file as big as the whole thing is a download that finished and
	// was never checked. Ask for the lot rather than for nothing, so there
	// is always a request to answer and always a sum to compare.
	if expect > 0 && have >= expect {
		have = 0
	}

	// A connection can go quiet without closing, and a download on it
	// would wait for the next byte until Cancel. Every byte that arrives
	// puts the watch back, and one that stays quiet for downloadStall
	// ends the download, with what came kept to carry on from.
	outer := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var quiet atomic.Bool
	// No recover: it sets a flag and calls the download off.
	watch := time.AfterFunc(downloadStall, func() {
		quiet.Store(true)
		cancel()
	})
	defer watch.Stop()
	stalled := func(err error) error {
		if quiet.Load() && outer.Err() == nil {
			return renderErr("%s stopped arriving for %s. What came is kept, so trying again carries on from there.",
				what, downloadStall)
		}
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	res, err := (&http.Client{Transport: mc.transport()}).Do(req)
	if err != nil {
		if e := stalled(nil); e != nil {
			return "", e
		}
		return "", renderErr("could not reach %s: %s", what, err)
	}
	defer res.Body.Close()
	body := watchedReader{res.Body, func() { watch.Reset(downloadStall) }}
	switch res.StatusCode {
	case http.StatusPartialContent:
		// Carrying on.
	case http.StatusOK:
		// The range was not honoured, so this is the whole file again.
		have = 0
	default:
		return "", renderErr("%s answered %s", url, res.Status)
	}
	// Never more than the model is known to weigh, and a little room. The
	// checksum would refuse anything else in the end, but only after all of
	// it had been written, and a server that never stops sending would have
	// filled the disk first.
	limit := int64(-1)
	if expect > 0 {
		limit = expect + downloadRoom(expect)
		if res.ContentLength > 0 && have+res.ContentLength > limit {
			return "", renderErr("%s is %s, more than the %s it should be, so it was not fetched.",
				what, inMB(have+res.ContentLength), inMB(expect))
		}
		body.Reader = io.LimitReader(body.Reader, limit-have+1)
	}

	sum := sha256.New()
	var file *os.File
	if have > 0 {
		if file, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644); err != nil {
			return "", err
		}
		// The sum is of the whole file, so what is already on disk goes
		// through it before anything new does.
		if err := hashInto(sum, path, have); err != nil {
			file.Close()
			return "", err
		}
		log.Progress(fmt.Sprintf("carrying on with %s from %s", what, inMB(have)))
	} else if file, err = os.Create(path); err != nil {
		return "", err
	}
	defer file.Close()

	total := res.ContentLength + have
	if res.ContentLength <= 0 {
		total = expect
	}
	whole := total
	if of.whole > 0 {
		whole = of.whole
	}
	done, err := copyWithProgress(ctx, log, io.MultiWriter(file, sum), body, of.before+have, whole, "fetching")
	done -= of.before
	if err != nil {
		return "", stalled(err)
	}
	if limit >= 0 && done > limit {
		file.Close()
		os.Remove(path)
		return "", renderErr("%s went on past the %s it should be, so it was stopped and thrown away.",
			what, inMB(expect))
	}
	if total > 0 && done < total {
		return "", renderErr("%s stopped after %s of %s.", what, inMB(done), inMB(total))
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// span is where one file stands in a download of several: the bytes of
// the files before it and of them all.
type span struct{ before, whole int64 }

// downloadRoom is how far past its known size a download may go: a hundredth
// of it, and never less than a megabyte. The checksum decides whether it is
// the right file. This only stops one that is plainly not.
func downloadRoom(expect int64) int64 {
	return max(expect/100, 1<<20)
}

// downloadStall is how long a download may go without a byte before it is
// taken for dead. Long enough for a server that is slow to begin, short
// enough that nobody sits in front of a bar that no longer moves.
const downloadStall = time.Minute

// watchedReader calls arrived each time bytes come.
type watchedReader struct {
	io.Reader
	arrived func()
}

func (r watchedReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n > 0 {
		r.arrived()
	}
	return n, err
}

// hashInto feeds the first n bytes of a file to a checksum.
func hashInto(sum io.Writer, path string, n int64) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(sum, io.LimitReader(file, n))
	return err
}

// copyWithProgress is io.Copy that says how far it has got, about once a
// second. More often than that is a job event a second for no reason, and
// the app redraws for every one of them.
//
// done starts at what was already there, so a download carrying on shows
// how far the file has come rather than how far this attempt has.
func copyWithProgress(ctx context.Context, log *runlog.Log, dst io.Writer, src io.Reader,
	already, total int64, what string) (int64, error) {
	buf := make([]byte, 256*1024)
	done := already
	began := time.Now()
	last := began
	for {
		if err := ctx.Err(); err != nil {
			return done, ErrCancelled
		}
		n, err := src.Read(buf)
		if n > 0 {
			written, werr := dst.Write(buf[:n])
			done += int64(written)
			if werr != nil {
				return done, werr
			}
		}
		if time.Since(last) > time.Second {
			last = time.Now()
			if total > 0 {
				share := float64(done) / float64(total)
				left := runlog.Unknown
				// How fast it arrives is said too: a download that has
				// slowed to a crawl is the one thing a person can do
				// something about, by moving closer to the router.
				speed := ""
				if rate := float64(done-already) / time.Since(began).Seconds(); rate > 0 {
					left = float64(total-done) / rate
					speed = fmt.Sprintf(" at %s a second", inMB(int64(rate)))
				}
				log.ProgressOf(fmt.Sprintf("%s %s of %s%s", what, inMB(done), inMB(total), speed),
					share, left)
			} else {
				log.Progress(fmt.Sprintf("%s, %s", what, inMB(done)))
			}
		}
		if err == io.EOF {
			return done, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return done, ErrCancelled
			}
			return done, err
		}
	}
}

// inMB says how much has been fetched the way the app says how big a
// download is, in thousands rather than in powers of two, so the numbers
// in one row agree: a model said to be 5.2 GB to fetch arrives as 5.2 GB
// of 5.2 GB, and not 4.8.
func inMB(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%d MB", n/1e6)
	}
	return fmt.Sprintf("%d KB", n/1e3)
}
