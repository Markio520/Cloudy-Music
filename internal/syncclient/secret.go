// Package syncclient implements the platform-agnostic private cloud sync
// client state machine, scope rules, conflict handling, playlist-import
// manifest sync, profile/restore validation, and device secret storage.
package syncclient

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// ProtectedDeviceFile contains the platform-protected device credential.
const ProtectedDeviceFile = "cloud-device.protected"

// LegacyDeviceFile is the former plaintext JSON device credential file.
const LegacyDeviceFile = "cloud-device.json"

// SecretStore abstracts local credential protection and private-cloud device
// token persistence across desktop platforms.
type SecretStore interface {
	LoadDevice(dir string) (cloud.Device, bool, error)
	SaveDevice(dir string, d cloud.Device) error
	ClearDevice(dir string) error
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
}

// ErrLegacyDevice indicates that the new protected file is intact but the
// old copy still requires cleanup. It is unsafe to report a full migration.
var ErrLegacyDevice = errors.New("设备授权已保护，旧凭据文件未能移除，请检查目录权限")

func removeLegacyDevice(dir string) error {
	if err := os.Remove(filepath.Join(dir, LegacyDeviceFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrLegacyDevice
	}
	return nil
}

// Remove the legacy copy first. Otherwise a failed disconnect could restore
// an old authorization from it the next time the player opens.
func removeDeviceFiles(dir string) error {
	for _, name := range []string{LegacyDeviceFile, ProtectedDeviceFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// WriteFileAtomic writes data to a temporary file in the same directory,
// fsyncs it, and atomically replaces path.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	if err := atomicfile.Replace(tmp, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
