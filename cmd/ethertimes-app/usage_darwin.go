package main

/*
#include <libproc.h>
#include <mach/mach_time.h>
#include <sys/resource.h>
#include <sys/sysctl.h>
#include <time.h>
#include <unistd.h>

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

// awakeMs is how long the Mac was awake since it started, in ms. This
// clock stands still while it sleeps.
static long long awakeMs(void) {
	return (long long)(clock_gettime_nsec_np(CLOCK_UPTIME_RAW) / 1000000);
}

// startedAt is when macOS started this program, in microseconds since
// 1970, 0 where it does not say.
static long long startedAt(void) {
	struct proc_bsdinfo info;
	if (proc_pidinfo(getpid(), PROC_PIDTBSDINFO, 0, &info, sizeof(info)) != (int)sizeof(info)) {
		return 0;
	}
	return (long long)info.pbi_start_tvsec * 1000000 + (long long)info.pbi_start_tvusec;
}

// memoryPressure is how short of memory macOS says the Mac is, 1 for not
// at all, 2 for a warning and 4 for critical, -1 where it does not say.
static int memoryPressure(void) {
	int level = 0;
	size_t size = sizeof(level);
	if (sysctlbyname("kern.memorystatus_vm_pressure_level", &level, &size, NULL, 0) != 0) {
		return -1;
	}
	return level;
}
*/
import "C"

import "time"

// useOf is what the process pid has used so far.
func useOf(pid int) processUse {
	use := C.useOf(C.int(pid))
	return processUse{cpu: float64(use.cpu), memory: int64(use.memory)}
}

// awake is how long the Mac was awake since it started, in ms.
func awake() int64 { return int64(C.awakeMs()) }

// programStarted is when macOS started this program, zero where it does
// not say.
func programStarted() time.Time {
	if at := int64(C.startedAt()); at > 0 {
		return time.UnixMicro(at)
	}
	return time.Time{}
}

// memoryPressure is how short of memory the Mac is, see openUse.
func memoryPressure() int { return int(C.memoryPressure()) }
