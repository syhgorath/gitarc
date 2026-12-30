//go:build !windows

package gitengine

import "syscall"

func tvToMs(tv syscall.Timeval) int64 {
	return int64(tv.Sec)*1000 + int64(tv.Usec)/1000
}

func readProcessCPUMs() (selfMs int64, childrenMs int64, ok bool) {
	var self, child syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &self); err != nil {
		return 0, 0, false
	}
	selfMs = tvToMs(self.Utime) + tvToMs(self.Stime)
	if err := syscall.Getrusage(syscall.RUSAGE_CHILDREN, &child); err == nil {
		childrenMs = tvToMs(child.Utime) + tvToMs(child.Stime)
	}
	return selfMs, childrenMs, true
}
