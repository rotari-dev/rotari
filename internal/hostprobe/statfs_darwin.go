//go:build darwin

package hostprobe

import (
	"io/fs"

	"golang.org/x/sys/unix"
)

func statfs(path string) (FSStat, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return FSStat{}, &fs.PathError{Op: "statfs", Path: path, Err: err}
	}
	blockSize := uint64(stat.Bsize)
	return FSStat{
		Type:       unix.ByteSliceToString(stat.Fstypename[:]),
		FreeBytes:  stat.Bavail * blockSize,
		TotalBytes: stat.Blocks * blockSize,
		FreeInodes: stat.Ffree,
		ReadOnly:   stat.Flags&unix.MNT_RDONLY != 0,
	}, nil
}

func hostMemory() (uint64, error) {
	return unix.SysctlUint64("hw.memsize")
}
