//go:build !windows

package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const legacyDeviceFile = "cloud-device.json"

func saveProtectedDevice(dir string, d cloud.Device) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, legacyDeviceFile), b, 0600)
}

func loadProtectedDevice(dir string) (cloud.Device, bool, error) {
	raw, err := os.ReadFile(filepath.Join(dir, legacyDeviceFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cloud.Device{}, false, nil
		}
		return cloud.Device{}, false, err
	}
	var d cloud.Device
	if err := json.Unmarshal(raw, &d); err != nil || d.Token == "" {
		return cloud.Device{}, false, errors.New("设备凭据无效")
	}
	return d, true, nil
}

func clearProtectedDevice(dir string) {
	_ = os.Remove(filepath.Join(dir, legacyDeviceFile))
}

// Never fall back to plaintext passwords on platforms without a key store.
func encodeLibraryLogins([]byte) ([]byte, error) {
	return nil, errors.New("本平台请使用系统环境凭据")
}
func decodeLibraryLogins(b []byte) ([]byte, error) { return encodeLibraryLogins(b) }
