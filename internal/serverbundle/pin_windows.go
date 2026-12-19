package serverbundle

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Denying shared writes/deletes closes the verify-then-reopen gap. Open
// reparse points themselves so even links targeting identical files fail.
func pinDeployment(dir string) (func(), error) {
	var handles []windows.Handle
	release := func() {
		for i := len(handles) - 1; i >= 0; i-- {
			windows.CloseHandle(handles[i])
		}
	}
	pin := func(path string, directory bool) error {
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			return err
		}
		handles = append(handles, h)
		var info windows.ByHandleFileInformation
		if err = windows.GetFileInformationByHandle(h, &info); err != nil {
			return err
		}
		if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory || !directory && info.NumberOfLinks != 1 {
			return ErrIntegrity
		}
		return nil
	}
	if err := pin(dir, true); err != nil {
		release()
		return nil, err
	}
	for _, file := range FileNames() {
		if err := pin(filepath.Join(dir, file), false); err != nil {
			release()
			return nil, err
		}
	}
	return release, nil
}
