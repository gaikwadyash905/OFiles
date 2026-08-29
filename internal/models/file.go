package models

import "time"

type FileInfo struct {
	Name      string
	IsDir     bool
	IsSymlink bool
	Mode      string // formatted string or mode
	Size      int64
	ModTime   time.Time
}

