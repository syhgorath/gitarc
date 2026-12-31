//go:build windows

package gitengine

func readProcessCPUMs() (selfMs int64, childrenMs int64, ok bool) {
	return 0, 0, false
}
