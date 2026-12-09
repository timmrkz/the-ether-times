package engine

import (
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
	if got := modelNeeds("/models/gemma-4-26B_q4_0-it.gguf", 32768); got != gemma.NeedsAt(32768) {
		t.Errorf("Gemma needs %d", got)
	}
	if got := modelNeeds("/nowhere/own.gguf", 32768); got != 0 {
		t.Errorf("a missing model needs %d", got)
	}
	if got := modelNeeds(os.Args[0], 4096); got <= workingAllowance {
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
