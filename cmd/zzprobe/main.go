//go:build darwin

// A measurement for one run on a Mac, taken out again with the next commit.
package main

/*
#include <libproc.h>
#include <malloc/malloc.h>
#include <sys/resource.h>
#include <unistd.h>
static long long footprint(void) {
	struct rusage_info_v2 use;
	if (proc_pid_rusage(getpid(), RUSAGE_INFO_V2, (rusage_info_t *)&use) != 0) return -1;
	return (long long)use.ri_phys_footprint;
}
static void relief(void) { malloc_zone_pressure_relief(NULL, 0); }
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"ethertimes/asr"
	"ethertimes/engine"
)

func mb() int { return int(C.footprint() >> 20) }

func open(conf string) *asr.Recognizer {
	f := os.TempDir() + "/probe.conf"
	if err := os.WriteFile(f, []byte(conf), 0o600); err != nil {
		panic(err)
	}
	r, err := asr.OpenWith(engine.DefaultModelDir(), asr.Options{Provider: "cpu:" + f, Threads: asr.Threads(asr.ThisMachine())})
	if err != nil {
		panic(err)
	}
	return r
}

func main() {
	mode := os.Args[1]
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
	for len(long) < 25*16000 {
		long = append(long, one...)
	}
	conf := "# as before\n"
	if strings.Contains(mode, "noarena") {
		conf += "EnableCpuMemArena=0\n"
	}
	if strings.Contains(mode, "nopattern") {
		conf += "EnableMemPattern=0\n"
	}
	r := open(conf)
	loaded := mb()
	fmt.Printf("%-32s loaded %d MB\n", mode, loaded)
	for round := 1; round <= 2; round++ {
		var took []time.Duration
		sum, top := time.Duration(0), 0
		for k := 6400 + round*777; k < 20*16000; k += 9600 + round*331 {
			t := time.Now()
			r.Recognize(long[:k], 16000)
			if strings.Contains(mode, "each") {
				C.relief()
			}
			d := time.Since(t)
			took, sum, top = append(took, d), sum+d, max(top, mb())
		}
		slices.Sort(took)
		fmt.Printf("  round %d: %d passes %6.2f s, middle %.2f, slowest %.2f, top %+5d MB, now %+5d MB", round, len(took), sum.Seconds(), took[len(took)/2].Seconds(), took[len(took)-1].Seconds(), top-loaded, mb()-loaded)
		if strings.Contains(mode, "end") {
			t := time.Now()
			C.relief()
			fmt.Printf(", relief %d ms, now %+5d MB", time.Since(t).Milliseconds(), mb()-loaded)
		}
		if strings.Contains(mode, "again") {
			t := time.Now()
			r.Close()
			C.relief()
			shut, less := time.Since(t), mb()-loaded
			r = open(conf)
			fmt.Printf(", closed %d ms %+d MB, open again %d ms, now %+5d MB", shut.Milliseconds(), less, (time.Since(t) - shut).Milliseconds(), mb()-loaded)
		}
		fmt.Println()
	}
}
