package engine

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

// ps lists a process a line, its number and its program, a full path on
// macOS. Only llama-server is picked, wherever it lives.
func TestTheLlamaServersRunning(t *testing.T) {
	listing := "  1 /sbin/launchd\n4534 /Users/tim/ethertimes/bin/llama-server\n 77 /bin/zsh\n" +
		"901 /Users/a b/bin/llama-server\n902 llama-server-helper\n"
	got := llamaServers(listing)
	if strings.Join(got, ",") != "4534,901" {
		t.Errorf("found %v", got)
	}
}

// A model the engine knows needs what it is judged by at that context.
// One it does not know needs its file at least, and one that is not there
// is not judged.
func TestWhatAModelNeeds(t *testing.T) {
	gemma, _ := LanguageModelByName("gemma-4-26B_q4_0-it.gguf")
	if got := modelNeedsWith("/models/gemma-4-26B_q4_0-it.gguf", 32768, 1); got != gemma.NeedsAt(32768) {
		t.Errorf("Gemma needs %d", got)
	}
	if got := modelNeedsWith("/nowhere/own.gguf", 32768, 1); got != 0 {
		t.Errorf("a missing model needs %d", got)
	}
	if got := modelNeedsWith(os.Args[0], 4096, 1); got <= workingAllowance {
		t.Errorf("a file of its own needs %d", got)
	}
}

// What is free is asked of the machine the tests run on, never more than
// it has. On Linux and macOS it says.
func TestTheMemoryFreeNow(t *testing.T) {
	free := FreeMemory()
	if total := MachineMemory(); free < 0 || (total > 0 && free > total) {
		t.Errorf("%d free of %d", free, total)
	}
	// Windows will not say, macOS and Linux do.
	if runtime.GOOS != "windows" && free == 0 {
		t.Error("the machine did not say what is free")
	}
	t.Logf("%s free", inGB(free))
}

// Every failure about the language model that sends the person to
// Settings names the place Settings has, Language model, and never the
// clip model of the video app this one began as, which it does not have.
func TestAModelThatDoesNotFitSaysWhereSettingsPicksOne(t *testing.T) {
	_, none := onlyModel("/models", nil)
	_, several := onlyModel("/models", []string{"/models/a.gguf", "/models/b.gguf"})
	cases := map[string]error{
		"no model":        none,
		"several models":  several,
		"too little room": tooLittleMemory(20<<30, 8<<30, nil),
		"killed loading":  stoppedLoading("llama-server", errors.New("signal: killed"), ""),
	}
	for name, err := range cases {
		said := err.Error()
		if strings.Contains(strings.ToLower(said), "clip") {
			t.Errorf("%s: says %q", name, said)
		}
		if !strings.Contains(said, "Settings, under Language model") {
			t.Errorf("%s: does not say where Settings picks the model: %q", name, said)
		}
	}
}
