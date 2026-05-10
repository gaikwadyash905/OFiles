package models

import "os"

type FileInfo struct {
	Name      string
	IsDir     bool
	IsSymlink bool
	Mode      os.FileMode
}
