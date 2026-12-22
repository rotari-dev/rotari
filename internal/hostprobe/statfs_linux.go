//go:build linux

package hostprobe

import (
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix"
)

// linuxFSTypes names common file system magic numbers from statfs(2).
var linuxFSTypes = map[uint32]string{
	0xEF53:     "ext4",
	0x58465342: "xfs",
	0x9123683E: "btrfs",
	0x2FC12FC1: "zfs",
	0x01021994: "tmpfs",
	0x6969:     "nfs",
	0xFF534D42: "cifs",
	0xFE534D42: "smb2",
	0x0BD00BD0: "lustre",
	0x47504653: "gpfs",
	0x19830326: "beegfs",
	0x00C36400: "ceph",
	0x794C7630: "overlay",
	0x65735546: "fuse",
	0x858458F6: "ramfs",
	0x5346544E: "ntfs",
	0x4D44:     "vfat",
	0xAAD7AAEA: "panfs",
	0x9FA0:     "proc",
	0x62656572: "sysfs",
}

func statfs(path string) (FSStat, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return FSStat{}, &fs.PathError{Op: "statfs", Path: path, Err: err}
	}
	blockSize := uint64(stat.Frsize)
	if blockSize == 0 {
		blockSize = uint64(stat.Bsize)
	}
	fsType, known := linuxFSTypes[uint32(stat.Type)]
	if !known {
		fsType = fmt.Sprintf("0x%x", uint32(stat.Type))
	}
	return FSStat{
		Type:       fsType,
		FreeBytes:  uint64(stat.Bavail) * blockSize,
		TotalBytes: uint64(stat.Blocks) * blockSize,
		FreeInodes: uint64(stat.Ffree),
		ReadOnly:   stat.Flags&unix.ST_RDONLY != 0,
	}, nil
}

func hostMemory() (uint64, error) {
	return 0, errUnsupported
}
