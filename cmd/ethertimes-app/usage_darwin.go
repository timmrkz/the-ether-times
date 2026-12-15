package main

/*
#include <libproc.h>
#include <sys/resource.h>
#include <unistd.h>

// ownFootprint is the memory the process holds as Activity Monitor
// counts it, its physical footprint, in bytes, or -1.
static long long ownFootprint(void) {
	struct rusage_info_v2 use;
	if (proc_pid_rusage(getpid(), RUSAGE_INFO_V2, (rusage_info_t *)&use) != 0) {
		return -1;
	}
	return (long long)use.ri_phys_footprint;
}
*/
import "C"

// ownMemory is the memory the app's own process holds, in bytes, the
// number Activity Monitor shows for it, or -1.
func ownMemory() int64 { return int64(C.ownFootprint()) }
