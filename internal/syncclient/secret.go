// Package syncclient implements the platform-agnostic private cloud sync
// client state machine, scope rules, conflict handling, playlist-import
// manifest sync, profile/restore validation, and device secret storage.
package syncclient

import (
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// ProtectedDeviceFile is the DPAPI-protected device credential file on Windows.
const ProtectedDeviceFile = "cloud-device.protected"

// LegacyDeviceFile is the plaintext JSON device credential file (0600 on
// non-Windows, and legacy migration source on Windows).
const LegacyDeviceFile = "cloud-device.json"

// SecretStore abstracts local credential protection and private-cloud device
// token persistence across desktop platforms.
type SecretStore interface {
	LoadDevice(dir string) (cloud.Device, bool, error)
	SaveDevice(dir string, d cloud.Device) error
	ClearDevice(dir string)
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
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
