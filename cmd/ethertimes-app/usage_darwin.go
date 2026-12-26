package main

/*
#include <libproc.h>
#include <mach/mach_time.h>
#include <sys/resource.h>

struct useOut {
	double cpu;
	long long memory;
};

// useOf is the processor time a process has used since it started, in ms,
// and the memory it holds as Activity Monitor counts it, its physical
// footprint, in bytes, or -1 for both where the system does not say.
static struct useOut useOf(int pid) {
	struct useOut out = {-1, -1};
	struct rusage_info_v2 use;
	if (pid <= 0 || proc_pid_rusage(pid, RUSAGE_INFO_V2, (rusage_info_t *)&use) != 0) {
		return out;
	}
	// On Apple silicon the times are in ticks of the machine's clock, not
	// in nanoseconds.
	mach_timebase_info_data_t base;
	mach_timebase_info(&base);
	out.cpu = (double)(use.ri_user_time + use.ri_system_time) * base.numer / base.denom / 1e6;
	out.memory = (long long)use.ri_phys_footprint;
	return out;
}
*/
import "C"

// useOf is what the process pid has used so far.
func useOf(pid int) processUse {
	use := C.useOf(C.int(pid))
	return processUse{cpu: float64(use.cpu), memory: int64(use.memory)}
}
