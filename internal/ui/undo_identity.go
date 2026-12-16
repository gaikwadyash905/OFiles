package ui

import (
	"fmt"
	"os"
	"runtime"
)

type fileIdentity struct {
	Size    int64  `json:"size"`
	ModTime int64  `json:"mod_time_ns"`
	Mode    uint32 `json:"mode"`
	Device  uint64 `json:"device"`
	FileID  uint64 `json:"file_id"`
	Strong  bool   `json:"strong"`
}

func identityForPath(path string, info os.FileInfo) (fileIdentity, error) {
	device, fileID, strong, err := platformFileIdentity(path, info)
	if err != nil {
		return fileIdentity{}, err
	}
	return fileIdentity{
		Size: info.Size(), ModTime: info.ModTime().UTC().Round(0).UnixNano(),
		Mode: uint32(info.Mode()), Device: device, FileID: fileID, Strong: strong,
	}, nil
}

func (identity fileIdentity) matches(other fileIdentity) bool {
	return identity.Strong && other.Strong && identity.Device == other.Device && identity.FileID == other.FileID
}

func lstatForUndo(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	// On Windows, Lstat defers reading the file ID until SameFile is called.
	// Load it while this path still names the captured file, before a move or
	// a later replacement can make that deferred lookup describe another item.
	if runtime.GOOS == "windows" && !os.SameFile(info, info) {
		return nil, fmt.Errorf("cannot capture file identity for %q", path)
	}
	return info, nil
}
