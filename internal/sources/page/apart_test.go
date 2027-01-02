package page

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
)

// readsAPDF makes this test binary the process Apart starts, as the app
// is in main.
const readsAPDF = "PAGE_TEST_READS_A_PDF"

func TestMain(m *testing.M) {
	switch os.Getenv(readsAPDF) {
	case "1":
		os.Exit(ServePDF(os.Stdin, os.Stdout))
	case "its start":
		_, _ = os.Stdout.WriteString(`{"Title":"A report","Uncut":"Its start"}` + "\n" + `{"Title":"A rep`)
		os.Exit(tooMuch)
	case "badly":
		_, _ = os.Stdout.WriteString("{\"Text\":")
		os.Exit(0)
	case "at length":
		_, _ = os.Stdout.WriteString(`{"Text":"` + strings.Repeat("a", maxAnswer) + `"}`)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// aside is the process, ending at once under the race detector, which
// else holds each one a second.
func aside(how string) Apart {
	return Apart{Program: os.Args[0], Env: []string{readsAPDF + "=" + how, "GORACE=atexit_sleep_ms=0"}, For: time.Minute}
}

// What the process reads comes back whole, and so does why it reads
// nothing.
func TestAPDFIsReadApart(t *testing.T) {
	t.Parallel()
	l, err := aside("1").Read(context.Background(), fixture(t, "filing.pdf"))
	if err != nil || l.Title != "Submission 26-141" || !strings.Contains(l.Text, "“IFUS” or “Exchange”") {
		t.Errorf("the filing gave %+v, %v", l, err)
	}
	if _, err := aside("1").Read(context.Background(), fixture(t, "locked.pdf")); !errors.Is(err, errLocked) {
		t.Errorf("a locked one gave %v, want %v", err, errLocked)
	}
	for _, how := range []string{"badly", "at length"} {
		if _, err := aside(how).Read(context.Background(), fixture(t, "filing.pdf")); !errors.Is(err, errBroken) {
			t.Errorf("a process that answers %s gave %v, want %v", how, err, errBroken)
		}
	}
	// One ended while it read on gives what it had read.
	if l, err := aside("its start").Read(context.Background(), fixture(t, "filing.pdf")); err != nil || l.Title != "A report" || l.Text != "Its start" {
		t.Errorf("a PDF read in part gave %+v, %v", l, err)
	}
}

// A small file made to fill the memory ends its process and nothing
// else: numbers packed once, and packed twice into 3 KB.
func TestAPDFMadeToFillTheMemoryIsEnded(t *testing.T) {
	t.Parallel()
	ones := packed(strings.Repeat("1 ", 8<<20))
	for name, content := range map[string]string{
		"packed once":  stream("/Filter /FlateDecode", ones),
		"packed twice": stream("/Filter [/FlateDecode /FlateDecode]", packed(ones)),
	} {
		doc := made("", onePage("", content)...)
		if l, err := aside("1").Read(context.Background(), doc); !errors.Is(err, errHeavy) {
			t.Errorf("%s, %d bytes, gave %+v, %v, want %v", name, len(doc), l, err, errHeavy)
		}
	}
}

// One that takes longer than it may is ended, and so is one whose
// research was stopped.
func TestAPDFThatTakesTooLongIsEnded(t *testing.T) {
	t.Parallel()
	a := aside("1")
	a.For = time.Nanosecond
	if _, err := a.Read(context.Background(), fixture(t, "filing.pdf")); !errors.Is(err, errHeavy) {
		t.Errorf("past its time gave %v, want %v", err, errHeavy)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := aside("1").Read(ctx, fixture(t, "filing.pdf")); !errors.Is(err, context.Canceled) {
		t.Errorf("a research stopped gave %v", err)
	}
}

// A link that names a PDF may be larger than a page, as a report with
// its charts is, up to maxPDF, and any other link may not.
func TestAPDFMayBeLargerThanAPage(t *testing.T) {
	t.Parallel()
	large := made("", onePage("", stream("", draws("The filing")), stream("", strings.Repeat("chart ", sources.MaxAnswer/6)))...)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(large) }))
	defer srv.Close()
	r := Reader{Client: srv.Client(), PDF: aside("1").Read}
	if l, err := r.Follow(context.Background(), srv.URL+"/Filing.PDF?download=1", ""); err != nil || l.Text != "The filing" {
		t.Errorf("a large PDF gave %+v, %v", l, err)
	}
	if _, err := r.Follow(context.Background(), srv.URL+"/filing", ""); err == nil {
		t.Error("a page of 4 MiB and more was read")
	}
	if got := r.most(srv.URL + "/filing.pdf"); got != maxPDF {
		t.Errorf("a PDF may be %d bytes, want %d", got, maxPDF)
	}
}
