package asr

import (
	"os"
	"strings"
	"testing"
)

// The speech model gives the memory of a pass back, where it held up to 1 GB
// more after the first Dictate until the app closed, issue 631.
//
// On the real disk: sherpa-onnx opens the file itself, by its path.
func TestTheSpeechModelIsToldToKeepNoMemory(t *testing.T) {
	provider, loaded := givesBack("cpu")
	name, path, _ := strings.Cut(provider, ":")
	if name != "cpu" {
		t.Errorf("it runs on %q, not on cpu", name)
	}
	said, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("sherpa-onnx ends the app when it cannot open the file it is given: %v", err)
	}
	if string(said) != "EnableCpuMemArena=0\n" {
		t.Errorf("the file says %q", said)
	}
	loaded()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file is still there once the model is loaded: %v", err)
	}
}

// With nowhere to write the file the model still loads, as it did before.
//
// On the real disk: the system's folder for such files is one that is not
// there. Not in parallel, since it is an environment variable.
func TestWithNoRoomForTheFileTheSpeechModelStillLoads(t *testing.T) {
	gone := t.TempDir() + "/gone"
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, gone)
	}
	provider, loaded := givesBack("cpu")
	defer loaded()
	if provider != "cpu" {
		t.Errorf("it names %q, which is not there", provider)
	}
}

// A provider somebody gave a file of their own keeps it.
func TestAProviderWithItsOwnFileKeepsIt(t *testing.T) {
	provider, loaded := givesBack("cpu:/mine.conf")
	defer loaded()
	if provider != "cpu:/mine.conf" {
		t.Errorf("it is %q", provider)
	}
}
