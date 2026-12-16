package util

import "io"

// WritePathList writes each path followed by delimiter. A NUL delimiter is
// suitable for shell pipelines because valid filesystem paths cannot contain it.
func WritePathList(w io.Writer, paths []string, delimiter byte) error {
	for _, path := range paths {
		if _, err := io.WriteString(w, path); err != nil {
			return err
		}
		if _, err := w.Write([]byte{delimiter}); err != nil {
			return err
		}
	}
	return nil
}
