package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ethertimes/internal/lab"
)

// The Laboratory's test of the empty window, see emptyWindow in internal/lab.
// WebKit starts its processes once for a program, so a second window of the
// open app would find them warm. The test starts the program again, which opens
// one window the way main does, veiled and timed by opening.go, and ends. It
// reads and writes nothing of the app's folder.

// envTryWindow asks the program only for that window, and names the folder to
// leave its log and samples in.
const envTryWindow = "ETHERTIMES_TRY_WINDOW"

// triedWithin is the longest such a window is waited for, the time macOS takes
// to name what it sampled included.
const triedWithin = time.Minute

// triedLog is the log of the window tried, in its folder.
const triedLog = "app.log"

// tryWindow opens the window in a program of its own and says how it came up.
func tryWindow(ctx context.Context) (lab.Drawn, error) {
	exe, err := os.Executable()
	if err != nil {
		return lab.Drawn{}, err
	}
	dir, err := os.MkdirTemp("", "ethertimes-window-")
	if err != nil {
		return lab.Drawn{}, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, triedWithin)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), envTryWindow+"="+dir)
	before := graphicsCompiler()
	ran := cmd.Run()
	compiled := graphicsCompiler().since(before)
	log, err := os.ReadFile(filepath.Join(dir, triedLog))
	if err = errors.Join(ran, err); err != nil {
		return lab.Drawn{}, fmt.Errorf("the window did not open: %w", err)
	}
	d, err := triedDrawn(log, compiled)
	for _, of := range triedProcesses {
		if report, err := os.ReadFile(filepath.Join(dir, of+".txt")); err == nil {
			d.Trace = append(append(d.Trace, "What "+of+" did:"), triedStacks(string(report))...)
		}
	}
	return d, err
}

// compilerUse is the program that compiles for the graphics chip, one or
// several of them: how many run, and the ms of processor time they used.
type compilerUse struct {
	n   int
	cpu float64
}

// since is what was used from the earlier reading to this one, below zero
// where the system does not say or one of them ended between the two.
func (c compilerUse) since(before compilerUse) float64 {
	if c.n < 0 || before.n < 0 || c.cpu < before.cpu {
		return -1
	}
	return c.cpu - before.cpu
}

// triedDrawn reads how the window came up from its log, which holds the line
// every start of the app has.
func triedDrawn(log []byte, compiled float64) (lab.Drawn, error) {
	var d lab.Drawn
	found, whole := false, true
	var line struct {
		Msg    string `json:"msg"`
		Window string `json:"window"`
		Empty  int64  `json:"empty_ms"`
		Frame  int64  `json:"frame_ms"`
		Screen int64  `json:"screen_ms"`
	}
	for raw := range bytes.Lines(log) {
		next := line
		if json.Unmarshal(raw, &next) != nil {
			continue
		}
		switch next.Msg {
		case drawnSaid, notDrawnSaid:
			line, found = next, true
			d.Trace = append(d.Trace, strings.TrimSpace(string(raw)))
		case notWholeSaid:
			whole = false
			d.Trace = append(d.Trace, strings.TrimSpace(string(raw)))
		}
	}
	if !found {
		return d, errors.New("the window never said that it was drawn")
	}
	d.Hidden = whole && line.Window == veilSaid(veilOn)
	d.Said = fmt.Sprintf("%.1f s: %d ms for WebKit's first frame, %d ms for the screen", float64(line.Empty)/1000, line.Frame, line.Screen)
	if compiled >= 0 {
		d.Said += fmt.Sprintf(". macOS compiled for the graphics chip for %.0f ms", compiled)
	}
	return d, nil
}

// triedMost is the most lines kept of what one process did.
const triedMost = 400

var triedAddress = regexp.MustCompile(`\s+\[0x[0-9a-f,x. ]+\]\s*$`)

// triedStacks is the part of macOS's sample of a process that says where it
// was, function by function. What it says of files on the Mac is left out.
func triedStacks(report string) []string {
	_, graph, ok := strings.Cut(report, "Call graph:\n")
	if !ok {
		return []string{"macOS gave no sample of it"}
	}
	graph, _, _ = strings.Cut(graph, "\n\n")
	var out []string
	for line := range strings.Lines(graph) {
		if len(out) == triedMost {
			break
		}
		out = append(out, triedAddress.ReplaceAllString(strings.TrimRight(line, "\n"), ""))
	}
	return out
}

// The processes a sample is taken of while the window waits, by the names of
// their files.
var triedProcesses = []string{"the app", "WebKit's page", "WebKit's drawing"}

// openTried is the program that was started for one window: it opens it, keeps
// it out of sight until its page is drawn, and ends.
func openTried(dir string) {
	theLog.open(filepath.Join(dir, triedLog))
	var o *opening
	drawn := make(chan struct{})
	var once sync.Once
	app := application.New(application.Options{
		Name: "The Ether Times",
		// No second icon in the Dock, and no menu.
		Mac: application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		Assets: application.AssetOptions{Handler: triedPage(dist, func(p PageOpened) {
			once.Do(func() {
				o.opened(p)
				close(drawn)
			})
		})},
		Logger:       theLog.slog("wails", zerolog.InfoLevel),
		PanicHandler: wailsPanicked,
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "The Ether Times", Width: 1280, Height: 820, URL: "/", BackgroundColour: behindThePage(), Mac: macWindow(),
	})
	freeRefresh(window)
	keepDrawing(window)
	o = newOpening(context.Background(), time.Now, programStarted(), time.Now(), false)
	o.watch(window)
	go o.waitAtMost(time.After(drawnWithin))
	sampled := make(chan struct{})
	var ready sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		ready.Do(func() {
			defer close(sampled)
			var web, gpu int
			application.InvokeSync(func() { web, gpu = webProcesses(window.NativeWindow()) })
			var all sync.WaitGroup
			for i, pid := range []int{os.Getpid(), web, gpu} {
				if pid > 0 {
					all.Go(func() { sample(pid, filepath.Join(dir, triedProcesses[i]+".txt")) })
				}
			}
			all.Wait()
		})
	})
	go func() {
		<-drawn
		<-sampled
		os.Exit(0)
	}()
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}

var triedStyles = regexp.MustCompile(`<link[^>]+rel="stylesheet"[^>]*>`)

// triedPage serves the page of the window tried, and hears from it when it was
// drawn. It is a page like Today, in the app's own fonts and colours, with
// headlines made up, and says its moments the way lib/opening.ts does.
func triedPage(dist fs.FS, opened func(PageOpened)) http.Handler {
	var files http.Handler = http.NotFoundHandler()
	styles := ""
	if built, err := fs.Sub(dist, "dist/app"); err == nil {
		if index, err := fs.ReadFile(built, "index.html"); err == nil {
			files, styles = application.AssetFileServerFS(built), triedStyles.FindString(string(index))
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, triedHTML(styles))
		case "/opened":
			var p PageOpened
			if err := json.Unmarshal([]byte(r.URL.Query().Get("at")), &p); err != nil {
				http.Error(w, "no moments", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			go opened(p)
		default:
			files.ServeHTTP(w, r)
		}
	})
}

// triedHTML is the page, with the link to the app's styles.
func triedHTML(styles string) string {
	var rows strings.Builder
	for i := range 14 {
		fmt.Fprintf(&rows, `<li style="display:flex;gap:12px;align-items:center;padding:12px 18px;border-radius:10px;background:var(--ink-2)"><svg width="18" height="18" viewBox="0 0 18 18"><circle cx="9" cy="9" r="7" fill="none" stroke="currentColor" stroke-width="1.5"/></svg><span style="font-family:'Libre Caslon Text Variable','Libre Caslon Text',serif;font-weight:700">%s %d</span></li>`,
			html.EscapeString("A story of the Laboratory, number"), i+1)
	}
	return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>The Ether Times</title>` + styles + `</head>
<body><ul style="display:grid;gap:8px;padding:40px;list-style:none">` + rows.String() + `</ul><script>
const now = () => performance.timeOrigin + performance.now();
let seen = 0;
const look = () => { if (!seen && document.visibilityState === "visible") seen = now(); };
look();
document.addEventListener("visibilitychange", look);
webkit.messageHandlers.external.postMessage("wails:runtime:ready");
addEventListener("load", () => {
  const loaded = now();
  requestAnimationFrame(() => {
    const first = performance.getEntriesByName("first-contentful-paint")[0];
    const at = { asked: performance.timeOrigin, loaded, seen, painted: first ? performance.timeOrigin + first.startTime : 0, today: loaded, frame: now() };
    fetch("/opened?at=" + encodeURIComponent(JSON.stringify(at)));
  });
});
</script></body></html>`
}
