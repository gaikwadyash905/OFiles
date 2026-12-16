//go:build darwin && cgo

package fs

/*
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
int ofiles_trash_item(const char *source, char **trashed_path, char **error_message);
int ofiles_trash_directory(const char *source, char **trash_path, char **error_message);
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

const nativeTrashEnabled = true

func nativeTrashItem(path string) (string, error) {
	source := C.CString(path)
	defer C.free(unsafe.Pointer(source))
	var trashedPath, errorMessage *C.char
	if C.ofiles_trash_item(source, &trashedPath, &errorMessage) == 0 {
		if errorMessage == nil {
			return "", errors.New("macOS could not move the item to Trash")
		}
		defer C.free(unsafe.Pointer(errorMessage))
		return "", fmt.Errorf("macOS could not move the item to Trash: %s", C.GoString(errorMessage))
	}
	if trashedPath == nil {
		return "", errors.New("macOS Trash API returned no resulting URL")
	}
	defer C.free(unsafe.Pointer(trashedPath))
	return C.GoString(trashedPath), nil
}

func nativeTrashDirectory(path string) (string, error) {
	source := C.CString(path)
	defer C.free(unsafe.Pointer(source))
	var trashPath, errorMessage *C.char
	if C.ofiles_trash_directory(source, &trashPath, &errorMessage) == 0 {
		if errorMessage == nil {
			return "", errors.New("macOS could not locate the volume Trash")
		}
		defer C.free(unsafe.Pointer(errorMessage))
		return "", fmt.Errorf("macOS could not locate the volume Trash: %s", C.GoString(errorMessage))
	}
	if trashPath == nil {
		return "", errors.New("macOS Trash API returned no directory URL")
	}
	defer C.free(unsafe.Pointer(trashPath))
	return C.GoString(trashPath), nil
}
