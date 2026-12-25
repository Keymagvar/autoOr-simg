// Package diskfree reports the free space of the filesystem holding a path.
package diskfree

import "os"

// Bytes returns the bytes available to this user on the filesystem that
// holds path.
func Bytes(path string) (uint64, error) { return bytesFree(path) }

// Allocated is the disk space a file takes: less than its size when it has
// holes. Where that can't be told it is the size.
func Allocated(fi os.FileInfo) int64 { return allocated(fi) }
