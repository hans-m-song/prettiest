package terraformnav

import (
	"io/fs"
	"syscall"
)

func fileChangeTime(info fs.FileInfo) diskTimestamp {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return diskTimestamp{}
	}
	seconds, nanoseconds := stat.Ctimespec.Unix()
	return diskTimestamp{seconds: seconds, nanoseconds: nanoseconds}
}
