package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
	"github.com/egoist/mygo"
)

var errServerUpdate = errors.New("请停止 Cloudy Server 后台并关闭管理窗口，确认 Server 目录只有原版部署文件。请先备份并移出个人数据。")

func installWithServer(ctx context.Context, up *mygo.Update, progress func(int64, int64)) error {
	install := func() error { return up.Install(ctx, progress) }
	if runtime.GOOS != "windows" {
		return install()
	}
	dir, err := serverDir()
	if err != nil {
		return errServerUpdate
	}
	return protectServerUpdate(dir, install)
}

// MyGo swaps whole directories and restores only pre-existing entries.
// Create an empty rollback target for player-only installations.
func protectServerUpdate(dir string, install func() error) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if os.Mkdir(dir, 0700) != nil {
			return errServerUpdate
		}
		// Only remove an empty directory, never recurse into new user data.
		defer func() {
			if fi, e := os.Lstat(dir); e == nil && fi.IsDir() {
				_ = os.Remove(dir)
			}
		}()
		return install()
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errServerUpdate
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return errServerUpdate
	}
	// An interrupted player-only upgrade can leave the empty rollback
	// directory behind. Reuse it, but don't remove a directory we didn't create.
	if len(entries) == 0 {
		return install()
	}
	if len(entries) != len(serverbundle.FileNames()) || serverbundle.Verify(dir) != nil {
		return errServerUpdate
	}
	for _, entry := range entries {
		// No truncation or writes. Windows denies write access to running images.
		f, e := os.OpenFile(filepath.Join(dir, entry.Name()), os.O_WRONLY, 0)
		if e != nil {
			return errServerUpdate
		}
		if f.Close() != nil {
			return errServerUpdate
		}
	}
	return install()
}
