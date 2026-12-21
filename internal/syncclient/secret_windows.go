//go:build windows

package syncclient

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/winsecret"
)

type protectedDeviceEnvelope struct {
	Format int    `json:"format"`
	DPAPI  string `json:"dpapi"`
}

// WindowsSecretStore protects device tokens and library login payloads using
// Windows DPAPI (CurrentUser scope). ProtectFunc and UnprotectFunc may be
// overridden in tests to verify migration and failure recovery without mutating
// OS DPAPI state.
type WindowsSecretStore struct {
	ProtectFunc   func([]byte) ([]byte, error)
	UnprotectFunc func([]byte) ([]byte, error)
}

// DefaultSecretStore returns the Windows DPAPI-backed SecretStore.
func DefaultSecretStore() SecretStore {
	return &WindowsSecretStore{}
}

func (s *WindowsSecretStore) protect(plain []byte) ([]byte, error) {
	if s != nil && s.ProtectFunc != nil {
		return s.ProtectFunc(plain)
	}
	return winsecret.Protect(plain)
}

func (s *WindowsSecretStore) unprotect(cipher []byte) ([]byte, error) {
	if s != nil && s.UnprotectFunc != nil {
		return s.UnprotectFunc(cipher)
	}
	return winsecret.Unprotect(cipher)
}

// Protect encrypts plain bytes using DPAPI (or the configured hook).
func (s *WindowsSecretStore) Protect(plain []byte) ([]byte, error) {
	return s.protect(plain)
}

// Unprotect decrypts DPAPI-protected bytes (or uses the configured hook).
func (s *WindowsSecretStore) Unprotect(cipher []byte) ([]byte, error) {
	return s.unprotect(cipher)
}

// SaveDevice writes d to dir/cloud-device.protected using DPAPI, verifies
// read-back decryption, and only then removes any legacy plaintext file.
func (s *WindowsSecretStore) SaveDevice(dir string, d cloud.Device) error {
	plain, err := json.Marshal(d)
	if err != nil {
		return err
	}
	cipher, err := s.protect(plain)
	if err != nil {
		return err
	}
	// Verify decryption round-trip BEFORE overwriting any existing protected file.
	roundTripPlain, err := s.unprotect(cipher)
	if err != nil {
		return errors.New("系统凭据保护回读校验失败，已保留原凭据文件")
	}
	var roundTrip cloud.Device
	if err := json.Unmarshal(roundTripPlain, &roundTrip); err != nil || roundTrip != d || roundTrip.Token == "" || roundTrip.Base == "" {
		return errors.New("系统凭据保护回读校验失败，已保留原凭据文件")
	}
	env := protectedDeviceEnvelope{Format: 1, DPAPI: base64.StdEncoding.EncodeToString(cipher)}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, ProtectedDeviceFile)
	if err := WriteFileAtomic(dst, raw, 0600); err != nil {
		return err
	}
	// Verify write + read-back decryption before touching any legacy plaintext file.
	got, ok, err := s.ReadProtectedDeviceOnly(dst)
	if err != nil || !ok || got != d {
		return errors.New("系统凭据保护回读校验失败，已保留原凭据文件")
	}
	_ = os.Remove(filepath.Join(dir, LegacyDeviceFile))
	return nil
}

// ReadProtectedDeviceOnly reads and decrypts a protected device envelope at path
// without falling back to the legacy plaintext file.
func (s *WindowsSecretStore) ReadProtectedDeviceOnly(path string) (cloud.Device, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cloud.Device{}, false, nil
		}
		return cloud.Device{}, false, err
	}
	var env protectedDeviceEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Format != 1 || env.DPAPI == "" {
		return cloud.Device{}, false, errors.New("受保护设备凭据格式无效")
	}
	cipher, err := base64.StdEncoding.DecodeString(env.DPAPI)
	if err != nil {
		return cloud.Device{}, false, errors.New("受保护设备凭据编码无效")
	}
	plain, err := s.unprotect(cipher)
	if err != nil {
		return cloud.Device{}, false, errors.New("无法解密当前 Windows 用户保护的设备凭据")
	}
	var d cloud.Device
	if err := json.Unmarshal(plain, &d); err != nil || d.Token == "" || d.Base == "" {
		return cloud.Device{}, false, errors.New("设备凭据内容损坏")
	}
	return d, true, nil
}

// LoadDevice reads dir/cloud-device.protected, or automatically migrates a
// legacy dir/cloud-device.json file into the protected format.
func (s *WindowsSecretStore) LoadDevice(dir string) (cloud.Device, bool, error) {
	dst := filepath.Join(dir, ProtectedDeviceFile)
	if d, ok, err := s.ReadProtectedDeviceOnly(dst); err != nil || ok {
		return d, ok, err
	}
	legacyPath := filepath.Join(dir, LegacyDeviceFile)
	raw, err := os.ReadFile(legacyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cloud.Device{}, false, nil
		}
		return cloud.Device{}, false, err
	}
	var d cloud.Device
	if err := json.Unmarshal(raw, &d); err != nil || d.Token == "" || d.Base == "" {
		return cloud.Device{}, false, errors.New("旧版设备凭据文件损坏")
	}
	if err := s.SaveDevice(dir, d); err != nil {
		return cloud.Device{}, false, err
	}
	return d, true, nil
}

// ClearDevice removes both the protected and legacy device credential files.
func (s *WindowsSecretStore) ClearDevice(dir string) {
	_ = os.Remove(filepath.Join(dir, ProtectedDeviceFile))
	_ = os.Remove(filepath.Join(dir, LegacyDeviceFile))
}
