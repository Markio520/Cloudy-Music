//go:build !windows && (!linux || android) && (!darwin || ios)

package syncclient

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// FileSecretStore persists private-cloud device credentials with 0600 file
// permissions on platforms outside the three desktop builds.
type FileSecretStore struct{}

// DefaultSecretStore returns the non-Windows FileSecretStore.
func DefaultSecretStore() SecretStore {
	return &FileSecretStore{}
}

// SaveDevice writes d atomically to dir/cloud-device.json with 0600 permissions.
func (s *FileSecretStore) SaveDevice(dir string, d cloud.Device) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, LegacyDeviceFile), b, 0600)
}

// LoadDevice reads dir/cloud-device.json on non-Windows platforms.
func (s *FileSecretStore) LoadDevice(dir string) (cloud.Device, bool, error) {
	raw, err := os.ReadFile(filepath.Join(dir, LegacyDeviceFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cloud.Device{}, false, nil
		}
		return cloud.Device{}, false, err
	}
	var d cloud.Device
	if err := json.Unmarshal(raw, &d); err != nil || d.Token == "" || d.Base == "" || d.Library == "" {
		return cloud.Device{}, false, errors.New("设备凭据无效")
	}
	return d, true, nil
}

// ClearDevice removes dir/cloud-device.json.
func (s *FileSecretStore) ClearDevice(dir string) error {
	return removeDeviceFiles(dir)
}

// Protect refuses to fall back to plaintext on platforms without a key store.
func (s *FileSecretStore) Protect([]byte) ([]byte, error) {
	return nil, errors.New("本平台请使用系统环境凭据")
}

// Unprotect refuses to fall back to plaintext on platforms without a key store.
func (s *FileSecretStore) Unprotect(b []byte) ([]byte, error) {
	return s.Protect(b)
}
