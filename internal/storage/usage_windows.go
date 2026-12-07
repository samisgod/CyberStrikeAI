//go:build windows

package storage

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func filesystemUsage(path string) (Filesystem, error) {
	path = filepath.Clean(path)
	if path == "" {
		path = "."
	}
	// Descend to an existing ancestor: the caller may report usage for a
	// directory that has not been created yet (first run).
	probe := path
	for {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	ptr, err := windows.UTF16PtrFromString(probe)
	if err != nil {
		return Filesystem{Path: path}, err
	}
	var freeAvailable, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeAvailable, &total, &totalFree); err != nil {
		return Filesystem{Path: path}, err
	}
	used := int64(total) - int64(totalFree)
	if used < 0 {
		used = 0
	}
	fs := Filesystem{
		Path:       path,
		TotalBytes: int64(total),
		FreeBytes:  int64(freeAvailable),
		UsedBytes:  used,
		Available:  true,
	}
	if denom := used + int64(freeAvailable); denom > 0 {
		fs.UsedPercent = float64(used) / float64(denom) * 100
	}
	return fs, nil
}
