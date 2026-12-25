//go:build windows

package diskfree

import (
	"os"

	"golang.org/x/sys/windows"
)

func bytesFree(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return 0, err
	}
	return avail, nil
}

func allocated(fi os.FileInfo) int64 { return fi.Size() }
