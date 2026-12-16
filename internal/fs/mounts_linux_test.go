//go:build linux

package fs

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseLinuxMountsDecodesPathsAndFiltersVirtualMounts(t *testing.T) {
	input := strings.NewReader("" +
		"/dev/root / ext4 rw 0 0\n" +
		"server /mnt/Media\\040Drive fuse.sshfs rw 0 0\n" +
		"proc /proc proc rw 0 0\n" +
		"server /procure ext4 rw 0 0\n" +
		"tmpfs /run/user/1000 tmpfs rw 0 0\n" +
		"/dev/sdb1 /run/media/user/USB vfat rw 0 0\n")
	got, err := parseLinuxMounts(input)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/", "/mnt/Media Drive", "/procure", "/run/media/user/USB"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mounts = %q, want %q", got, want)
	}
}

func TestMountFieldDecodesAllKernelEscapes(t *testing.T) {
	got := decodeMountField(`space\040tab\011line\012slash\134path`)
	if want := "space tab\tline\nslash\\path"; got != want {
		t.Fatalf("decoded mount field = %q, want %q", got, want)
	}
}
