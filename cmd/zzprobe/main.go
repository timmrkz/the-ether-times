//go:build darwin

// A measurement for one run on a Mac, taken out again with the next commit.
package main

/*
#include <libproc.h>
#include <sys/resource.h>
#include <unistd.h>
static long long footprint(void) {
	struct rusage_info_v2 use;
	if (proc_pid_rusage(getpid(), RUSAGE_INFO_V2, (rusage_info_t *)&use) != 0) return -1;
	return (long long)use.ri_phys_footprint;
}
*/
import "C"

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"time"

	"github.com/spf13/afero"

	"ethertimes/asr"
	"ethertimes/engine"
	"ethertimes/engine/runlog"
)

func mb() int { return int(C.footprint() >> 20) }

func main() {
	dir := engine.DefaultModelDir()
	b, err := os.ReadFile(dir + "/test_wavs/en.wav")
	if err != nil {
		panic(err)
	}
	b = b[44:]
	one := make([]float32, len(b)/2)
	for i := range one {
		one[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	var long []float32
	for len(long) < 25*16000 {
		long = append(long, one...)
	}
	e := engine.NewEngine(runlog.New(io.Discard, false, false), engine.NewMachine(afero.NewOsFs()))
	e.OpenRecognizer = asr.Open
	opts := engine.Options{ASRModel: dir}
	keep := func() time.Duration {
		t := time.Now()
		if _, err := e.KeepSpeech(context.Background(), opts); err != nil {
			panic(err)
		}
		return time.Since(t)
	}
	keep()
	loaded := mb()
	fmt.Printf("%s loaded %d MB\n", os.Args[1], loaded)
	random := rand.New(rand.NewPCG(1, 2))
	for i, passes := range []int{20, 200, 20} {
		rec, release, err := e.Speech(context.Background(), dir)
		if err != nil {
			panic(err)
		}
		var took []time.Duration
		for range passes {
			// A pass hears 5 s settled before and up to 12 s more.
			t := time.Now()
			rec.Recognize(long[:16000+random.IntN(165*1600)], 16000)
			took = append(took, time.Since(t))
		}
		t := time.Now()
		release()
		let := time.Since(t)
		slices.Sort(took)
		fmt.Printf("  dictate %d: %3d passes, middle %.2f s, let go in %d us, %+5d MB", i+1, passes, took[len(took)/2].Seconds(), let.Microseconds(), mb()-loaded)
		if os.Args[1] == "after" {
			d := keep()
			fmt.Printf(", kept again in %d ms, %+5d MB", d.Milliseconds(), mb()-loaded)
		}
		fmt.Println()
	}
}
