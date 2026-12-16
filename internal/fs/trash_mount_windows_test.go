//go:build windows

package fs

import (
	"errors"
	iofs "io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsTestDirEntry struct {
	name string
	mode os.FileMode
}

func (entry windowsTestDirEntry) Name() string               { return entry.name }
func (entry windowsTestDirEntry) IsDir() bool                { return entry.mode.IsDir() }
func (entry windowsTestDirEntry) Type() os.FileMode          { return entry.mode.Type() }
func (entry windowsTestDirEntry) Info() (os.FileInfo, error) { return nil, nil }

func TestWindowsPermanentDeleteRefusesNestedMountedVolume(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "mounted-volume")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(nested, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := isVolumeMountPointFunc
	isVolumeMountPointFunc = func(path string) (bool, error) { return filepath.Clean(path) == filepath.Clean(nested), nil }
	originalVolumePath := volumePathForFunc
	rootVolume := filepath.VolumeName(root) + string(filepath.Separator)
	volumePathForFunc = func(path string) (string, error) {
		relative, err := filepath.Rel(nested, path)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return filepath.Join(root, "mounted-volume-root"), nil
		}
		return rootVolume, nil
	}
	originalWalk := walkVolumeTree
	walkVolumeTree = func(path string, walkFn iofs.WalkDirFunc) error {
		if err := walkFn(path, windowsTestDirEntry{name: filepath.Base(path), mode: iofs.ModeDir}, nil); err != nil {
			return err
		}
		err := walkFn(nested, windowsTestDirEntry{name: filepath.Base(nested), mode: iofs.ModeSymlink}, nil)
		if errors.Is(err, iofs.SkipAll) {
			return nil
		}
		return err
	}
	t.Cleanup(func() {
		isVolumeMountPointFunc = original
		volumePathForFunc = originalVolumePath
		walkVolumeTree = originalWalk
	})

	err := PermanentDelete(root)
	if err == nil || !strings.Contains(err.Error(), "contains a mounted filesystem") {
		t.Fatalf("PermanentDelete(%q) error = %v; want nested-volume refusal", root, err)
	}
	if got, err := os.ReadFile(protected); err != nil || string(got) != "keep" {
		t.Fatalf("mounted-volume item changed: %q, %v", got, err)
	}
}

func TestWindowsSameVolumeJunctionDoesNotBlockPermanentDelete(t *testing.T) {
	root := t.TempDir()
	junction := filepath.Join(root, "junction")
	originalMountPoint := isVolumeMountPointFunc
	isVolumeMountPointFunc = func(string) (bool, error) { return true, nil }
	originalVolumePath := volumePathForFunc
	rootVolume := filepath.VolumeName(root) + string(filepath.Separator)
	volumePathForFunc = func(string) (string, error) { return rootVolume, nil }
	originalWalk := walkVolumeTree
	walkVolumeTree = func(path string, walkFn iofs.WalkDirFunc) error {
		if err := walkFn(path, windowsTestDirEntry{name: filepath.Base(path), mode: iofs.ModeDir}, nil); err != nil {
			return err
		}
		err := walkFn(junction, windowsTestDirEntry{name: filepath.Base(junction), mode: iofs.ModeSymlink}, nil)
		if errors.Is(err, iofs.SkipAll) {
			return nil
		}
		return err
	}
	t.Cleanup(func() {
		isVolumeMountPointFunc = originalMountPoint
		volumePathForFunc = originalVolumePath
		walkVolumeTree = originalWalk
	})

	contains, err := containsNestedMountedFilesystem(root)
	if err != nil {
		t.Fatal(err)
	}
	if contains {
		t.Fatal("same-volume junction was treated as a mounted filesystem")
	}
}

func TestWindowsMountedFilesystemRootDetection(t *testing.T) {
	root := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	original := volumePathForFunc
	volumePathForFunc = func(string) (string, error) { return root, nil }
	t.Cleanup(func() { volumePathForFunc = original })

	isRoot, err := isMountedFilesystemRoot(root)
	if err != nil || !isRoot {
		t.Fatalf("mounted root detection = %v, %v; want true", isRoot, err)
	}
	isRoot, err = isMountedFilesystemRoot(filepath.Join(root, "child"))
	if err != nil || isRoot {
		t.Fatalf("child root detection = %v, %v; want false", isRoot, err)
	}
}

func TestWindowsMountPointInspectionAcceptsOrdinaryDirectory(t *testing.T) {
	mountPoint, err := isVolumeMountPoint(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if mountPoint {
		t.Fatal("ordinary temporary directory was identified as a volume mount point")
	}
}

func TestWindowsMountPointInspectionRecognizesJunction(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(parent, "junction")
	output, err := exec.Command("cmd.exe", "/c", "mklink", "/J", junction, target).CombinedOutput()
	if err != nil {
		t.Skipf("cannot create directory junction on this runner: %v: %s", err, output)
	}
	t.Cleanup(func() { _ = os.Remove(junction) })

	mountPoint, err := isVolumeMountPoint(junction)
	if err != nil {
		t.Fatal(err)
	}
	if !mountPoint {
		t.Fatal("directory junction was not identified as a mount-point reparse entry")
	}
}

func TestWindowsPermanentDeleteFailsClosedOnVolumeInspectionError(t *testing.T) {
	root := t.TempDir()
	protected := filepath.Join(root, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := volumePathForFunc
	volumePathForFunc = func(string) (string, error) { return "", errors.New("volume lookup failed") }
	t.Cleanup(func() { volumePathForFunc = original })

	if err := PermanentDelete(root); err == nil || !strings.Contains(err.Error(), "volume lookup failed") {
		t.Fatalf("PermanentDelete error = %v; want inspection error", err)
	}
	if got, err := os.ReadFile(protected); err != nil || string(got) != "keep" {
		t.Fatalf("item changed after inspection failure: %q, %v", got, err)
	}
}

func TestWindowsTrashFallsBackToPrivatePerVolumeStorage(t *testing.T) {
	appData := t.TempDir()
	localAppData := filepath.Join(appData, "Local")
	if err := os.MkdirAll(localAppData, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("XDG_DATA_HOME", "")

	volume := t.TempDir()
	originalVolumePath := volumePathForFunc
	volumePathForFunc = func(string) (string, error) { return volume, nil }
	t.Cleanup(func() { volumePathForFunc = originalVolumePath })

	source := filepath.Join(t.TempDir(), "external-drive-file.txt")
	if err := os.WriteFile(source, []byte("volume contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	homeFiles := filepath.Join(localAppData, "OFiles", "Trash", "files")
	originalRename := renameFileNoReplace
	firstMove := true
	renameFileNoReplace = func(src, dst string) error {
		if firstMove && filepath.Dir(dst) == homeFiles {
			firstMove = false
			return syscall.EXDEV
		}
		return originalRename(src, dst)
	}
	t.Cleanup(func() { renameFileNoReplace = originalRename })

	entry, err := TrashWithResult(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after per-volume trash: %v", err)
	}
	if !strings.HasPrefix(entry.TrashedPath, filepath.Join(volume, ".OFiles-Trash-")) {
		t.Fatalf("trashed path %q is not in private per-volume storage under %q", entry.TrashedPath, volume)
	}
	for _, dir := range []string{filepath.Dir(filepath.Dir(entry.TrashedPath)), filepath.Dir(entry.TrashedPath), filepath.Dir(entry.InfoPath)} {
		descriptor, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatalf("read Trash ACL for %q: %v", dir, err)
		}
		control, _, err := descriptor.Control()
		if err != nil {
			t.Fatalf("read Trash security descriptor for %q: %v", dir, err)
		}
		if control&windows.SE_DACL_PROTECTED == 0 {
			t.Errorf("Trash ACL for %q is inheriting permissions", dir)
		}
		acl, _, err := descriptor.DACL()
		if err != nil {
			t.Fatalf("read Trash DACL for %q: %v", dir, err)
		}
		if acl == nil {
			t.Errorf("Trash DACL for %q is missing", dir)
		} else if acl.AceCount != 1 {
			t.Errorf("Trash DACL for %q has %d access entries, want only the current user", dir, acl.AceCount)
		} else {
			var ace *windows.ACCESS_ALLOWED_ACE
			if err := windows.GetAce(acl, 0, &ace); err != nil {
				t.Fatalf("read Trash access entry for %q: %v", dir, err)
			}
			currentUser, err := windows.GetCurrentProcessToken().GetTokenUser()
			if err != nil {
				t.Fatal(err)
			}
			aceUser := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !aceUser.Equals(currentUser.User.Sid) {
				t.Errorf("Trash DACL for %q does not grant access only to the current user", dir)
			}
		}
	}
	if got, err := os.ReadFile(entry.TrashedPath); err != nil || string(got) != "volume contents" {
		t.Fatalf("per-volume trash content = %q, %v", got, err)
	}
	if _, err := os.Stat(entry.InfoPath); err != nil {
		t.Fatalf("per-volume trash metadata missing: %v", err)
	}
	if err := RestoreTrashEntry(entry.TrashedPath); err != nil {
		t.Fatalf("restore per-volume trash entry: %v", err)
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "volume contents" {
		t.Fatalf("restored source content = %q, %v", got, err)
	}
	if _, err := os.Lstat(entry.InfoPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash metadata remains after restore: %v", err)
	}
}

func TestWindowsTrashBrowserUsesCurrentVolume(t *testing.T) {
	localAppData := t.TempDir()
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("XDG_DATA_HOME", "")
	home := t.TempDir()
	volume := t.TempDir()
	work := filepath.Join(volume, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	original := volumePathForFunc
	volumePathForFunc = func(path string) (string, error) {
		clean := filepath.Clean(path)
		if clean == volume || strings.HasPrefix(clean, volume+string(filepath.Separator)) {
			return volume, nil
		}
		return `C:\`, nil
	}
	t.Cleanup(func() { volumePathForFunc = original })

	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(volume, ".OFiles-Trash-"+tokenUser.User.Sid.String(), "files")
	for _, current := range []string{work, volume} {
		got, err := EnsureTrashForPath(current)
		if err != nil || !strings.EqualFold(got, want) {
			t.Fatalf("EnsureTrashForPath(%q) = %q, %v; want %q", current, got, err, want)
		}
	}

	got, err := EnsureTrashForPath(home)
	if err != nil || !strings.EqualFold(got, filepath.Join(localAppData, "OFiles", "Trash", "files")) {
		t.Fatalf("home-volume Trash = %q, %v", got, err)
	}
}
