//go:build !darwin && !linux

package terraformnav

import "io/fs"

func fileChangeTime(fs.FileInfo) diskTimestamp {
	return diskTimestamp{}
}
