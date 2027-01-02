package page

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime/metrics"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Apart reads a PDF in a process of its own, a program that does nothing
// but ServePDF. A PDF comes from strangers and its parser is somebody
// else's code, and a file of a few hundred bytes can keep any parser
// going or have it fill the memory. Nothing stops a goroutine that does,
// so the process is ended instead, and the app never feels it. See the
// decision record 2026-12-23-a-pdf-read-in-a-process-of-its-own.md.
type Apart struct {
	// Program is started with nothing but Env, so what the app was
	// started with, a key among it, is not in its hands.
	Program string
	Env     []string
	// For is how long one PDF may take, with the start of the program.
	// A long report takes some milliseconds.
	For time.Duration
}

// maxHeld is the most memory reading a PDF may hold, in bytes, beside
// what the program started with. A long report holds some MiB.
const maxHeld = 256 << 20

// tooMuch is what the process ends with when it holds more than maxHeld.
const tooMuch = 3

// answer is what the process says of a PDF: what it reads, or why it
// gives nothing, in the words of one of whys.
type answer struct {
	Title, Uncut, Why string
}

// maxAnswer is the most of the process's answer that is read, in bytes:
// a title and a text, each letter written as six bytes at most, and its start
// before it, see readPDF.
const maxAnswer = 2 * 8 * (sources.MaxTitle + sources.MaxUncut)

// Read is what the PDF doc says. It ends with ctx, and the process with
// it.
func (a Apart) Read(ctx context.Context, doc []byte) (store.Linked, error) {
	in, cancel := context.WithTimeout(ctx, a.For)
	defer cancel()
	cmd := exec.CommandContext(in, a.Program)
	cmd.Env = a.Env
	cmd.Stdin = bytes.NewReader(doc)
	cmd.WaitDelay = time.Second
	var out capped
	cmd.Stdout = &out
	err := cmd.Run()
	// The last answer that came whole: the start of a PDF, where the process was
	// ended before it read the rest.
	var said answer
	answered := false
	for d := json.NewDecoder(bytes.NewReader(out.kept)); ; answered = true {
		var a answer
		if d.Decode(&a) != nil || answered && a.Why != "" {
			break
		}
		said = a
	}
	var ended *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return store.Linked{}, ctx.Err()
	case answered:
	case in.Err() != nil, errors.As(err, &ended) && ended.ExitCode() == tooMuch:
		return store.Linked{}, errHeavy
	}
	if !answered {
		return store.Linked{}, errBroken
	}
	for _, why := range whys {
		if said.Why == why.Error() {
			return store.Linked{}, why
		}
	}
	l := pdfSaid(said.Title, said.Uncut)
	if l.Text == "" {
		return store.Linked{}, errBroken
	}
	return l, nil
}

// capped keeps what is written to it, up to maxAnswer.
type capped struct{ kept []byte }

func (c *capped) Write(p []byte) (int, error) {
	if len(c.kept)+len(p) > maxAnswer {
		return 0, io.ErrShortWrite
	}
	c.kept = append(c.kept, p...)
	return len(p), nil
}

// ServePDF is the whole of the process Apart starts: it reads one PDF
// from in, writes what it says to out, and gives what to end with.
func ServePDF(in io.Reader, out io.Writer) int {
	// No recover: this process is not the app, and its end is no harm to it.
	go watch()
	doc, err := io.ReadAll(io.LimitReader(in, maxPDF))
	if err != nil {
		return 1
	}
	said := json.NewEncoder(out)
	a := answer{}
	l, err := readPDF(doc, func(start store.Linked) { _ = said.Encode(answer{Title: start.Title, Uncut: start.Uncut}) })
	if err != nil {
		a.Why = err.Error()
	} else {
		a.Title, a.Uncut = l.Title, l.Uncut
	}
	if err := said.Encode(a); err != nil {
		return 1
	}
	return 0
}

// watch ends the process once it holds more than maxHeld. It looks often,
// because a parser gone wrong fills 1 GB in a second.
func watch() {
	held := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	for range time.Tick(5 * time.Millisecond) {
		metrics.Read(held)
		if held[0].Value.Uint64() > maxHeld {
			os.Exit(tooMuch)
		}
	}
}
