//go:build !linux && !darwin

package hostprobe

func statfs(string) (FSStat, error) {
	return FSStat{}, errUnsupported
}

func hostMemory() (uint64, error) {
	return 0, errUnsupported
}
