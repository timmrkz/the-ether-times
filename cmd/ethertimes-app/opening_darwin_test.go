package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func init() { drawVeiled = drawOutOfSight }

// A window out of sight is up all the same, so WebKit gives its page a
// frame and draws it, and the app can bring it into sight with Today in
// it. Were it not so, every start would wait drawnWithin for its window.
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
	want := fmt.Sprintf("veiled %d\ndrawn %d\nup %d\n", veilOn, presentDone, veilTooLate)
	if err != nil || string(got) != want {
		t.Errorf("the window was\n%s%v, want\n%s", got, err, want)
	}
}

// drawOutOfSight is an app with one window, which it veils as the page
// first runs, the way opening.watch does. The page says when it is given a
// frame, which is before anything brings the window into sight.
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
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Width: 400, Height: 300, URL: "/"})
	over := func() int {
		return application.InvokeSyncWithResult(func() int { return veil(window.NativeWindow()) })
	}
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		fmt.Println("veiled", over())
		<-framed
		fmt.Println("drawn", nextPresented(window.NativeWindow(), time.Minute).done)
		// A window that is up is not veiled again.
		fmt.Println("up", over())
		os.Exit(0)
	})
	_ = app.Run()
}
