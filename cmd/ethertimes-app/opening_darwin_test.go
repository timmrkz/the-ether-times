package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() { drawVeiled = drawOutOfSight }

// The app's window is veiled before Wails puts it up, WebKit gives its page
// a frame and draws it all the same, and then the window is in sight, whole
// and taking clicks. Were it not so, every start would wait drawnWithin for
// its window, or show it empty.
//
// The test binary is the app, since a window needs the main thread.
func TestTheMacDrawsAWindowOutOfSight(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = append(os.Environ(), drawsVeiled+"=1")
	cmd.Stderr = os.Stderr
	got, err := cmd.Output()
	want := fmt.Sprintf("%s, drawn: %s, in sight whole: true\n", veilSaid(veilOn), presentSaid(presentDone))
	if err != nil || string(got) != want {
		t.Errorf("the window was %q, %v, want %q", got, err, want)
	}
}

// drawOutOfSight is an app with the app's own window, watched the way main
// has it watched. Its page says when it is given a frame, and nothing
// brings the window into sight before that.
func drawOutOfSight() {
	const page = `<!DOCTYPE html><title>A page</title><body>Today<script>
webkit.messageHandlers.external.postMessage("wails:runtime:ready");
addEventListener("load", () => requestAnimationFrame(() => fetch("/frame")));
</script></body>`
	framed := make(chan struct{}, 1)
	app := application.New(application.Options{
		Name: "A window out of sight",
		Mac:  application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		Assets: application.AssetOptions{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/frame" {
				framed <- struct{}{}
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, page)
		})},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Width: 400, Height: 300, URL: "/", BackgroundColour: behindThePage(), Mac: macWindow(),
	})
	now := time.Now()
	o := newOpening(context.Background(), time.Now, now, now, false)
	o.watch(window)
	show, present := o.show, o.present
	drawn := presentNotAsked
	o.present = func() presented {
		p := present()
		drawn = p.done
		return p
	}
	whole := false
	o.show = func() bool {
		whole = show()
		return whole
	}
	go func() {
		<-framed
		o.opened(PageOpened{})
		fmt.Printf("%s, drawn: %s, in sight whole: %v\n", veilSaid(o.veiled), presentSaid(drawn), whole && !window.IsIgnoreMouseEvents())
		os.Exit(0)
	}()
	_ = app.Run()
}
