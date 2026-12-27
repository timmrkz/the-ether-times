package main

/*
#include <libproc.h>
#include <stdlib.h>
#include <string.h>

// compilerPids writes the processes called MTLCompilerService into pids, at
// most room of them, and answers how many, -1 where the system does not say.
// Metal has them compile what the graphics chip runs, for every program.
static int compilerPids(int *pids, int room) {
	int most = proc_listallpids(NULL, 0);
	if (most <= 0) {
		return -1;
	}
	// Some may start between the two questions.
	most += 64;
	pid_t *all = calloc((size_t)most, sizeof(pid_t));
	if (all == NULL) {
		return -1;
	}
	int got = proc_listallpids(all, most * (int)sizeof(pid_t));
	int found = 0;
	for (int i = 0; i < got && found < room; i++) {
		char name[2 * MAXCOMLEN + 1] = {0};
		if (proc_name(all[i], name, sizeof(name)) > 0 && strcmp(name, "MTLCompilerService") == 0) {
			pids[found++] = all[i];
		}
	}
	free(all);
	return got <= 0 ? -1 : found;
}
*/
import "C"

import (
	"context"
	"os/exec"
	"strconv"
	"time"
)

// graphicsCompiler is what the Mac's compilers for the graphics chip used so
// far, as far as the system says it.
func graphicsCompiler() compilerUse {
	var pids [32]C.int
	n := int(C.compilerPids(&pids[0], C.int(len(pids))))
	use := compilerUse{n: n}
	for i := range max(n, 0) {
		if cpu := useOf(int(pids[i])).cpu; cpu > 0 {
			use.cpu += cpu
		}
	}
	return use
}

// sample has macOS write down for two seconds where the process pid is, every
// 5 ms, into file. The names of the functions take it a few seconds more.
// Where macOS refuses it, there is no file, and the test goes without.
func sample(pid int, file string) {
	ctx, cancel := context.WithTimeout(context.Background(), triedWithin/2)
	defer cancel()
	_ = exec.CommandContext(ctx, "/usr/bin/sample", strconv.Itoa(pid), "2", "5", "-mayDie", "-file", file).Run()
}
