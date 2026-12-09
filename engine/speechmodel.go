package engine

import (
	"errors"
	"os"
	"path/filepath"

	"ethertimes/engine/tool"
)

// DefaultModelDir is the speech model's folder, ETHERTIMES_ASR_MODEL when
// set.
func DefaultModelDir() string {
	if dir := tool.Named("ETHERTIMES_ASR_MODEL"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ModelName
	}
	return filepath.Join(home, ".ethertimes", "models", ModelName)
}

// ModelName is the speech model this version is built and tested against.
const ModelName = "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8"

// ErrNoSpeechModel is a speech model folder that lacks a file the model
// needs, as the recogniser finds when it opens, see asr.Check.
var ErrNoSpeechModel = errors.New("no speech model")

// NoSpeechModelSaid is how the app says that the speech model is not
// there, for a dictation.
const NoSpeechModelSaid = "The speech model is not on this computer. Download it in the settings, under Speech model."

// noSpeechModel is the speech model in dir that would not open, err. One
// that is not there says so with the way to get it, the settings.
func noSpeechModel(dir string, err error) error {
	if !errors.Is(err, ErrNoSpeechModel) {
		return err
	}
	return twoWays(true, NoSpeechModelSaid, err.Error())
}
