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
	"encoding/binary"
	"fmt"
	"os"
	"time"

	"ethertimes/asr"
	"ethertimes/engine"
)

func mb() int { return int(C.footprint() >> 20) }

func main() {
	b, err := os.ReadFile(engine.DefaultModelDir() + "/test_wavs/en.wav")
	if err != nil {
		panic(err)
	}
	b = b[44:]
	one := make([]float32, len(b)/2)
	for i := range one {
		one[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	var long []float32
	for len(long) < 20*16000 {
		long = append(long, one...)
	}
	r, err := asr.OpenWith(engine.DefaultModelDir(), asr.Options{Provider: os.Args[1], Threads: asr.Threads(asr.ThisMachine())})
	if err != nil {
		panic(err)
	}
	loaded := mb()
	fmt.Printf("%s: loaded %d MB, %d threads\n", os.Args[1], loaded, asr.Threads(asr.ThisMachine()))
	for round := 1; round <= 3; round++ {
		t0, worst := time.Now(), time.Duration(0)
		for k := 9600; k < 17*16000; k += 9600 {
			t := time.Now()
			r.Recognize(long[:k], 16000)
			worst = max(worst, time.Since(t))
		}
		fmt.Printf("  round %d: 28 passes %.2f s, slowest %.2f s, now %d MB, %+d since loaded\n", round, time.Since(t0).Seconds(), worst.Seconds(), mb(), mb()-loaded)
	}
	time.Sleep(3 * time.Second)
	fmt.Printf("  at rest: %+d MB since loaded\n", mb()-loaded)
}
