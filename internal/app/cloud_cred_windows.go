//go:build windows

package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

const protectedDeviceFile = "cloud-device.protected"
const legacyDeviceFile = "cloud-device.json"

type protectedDeviceEnvelope struct {
	Format int    `json:"format"`
	DPAPI  string `json:"dpapi"`
}

// protectBytesHook / unprotectBytesHook allow isolated tests to verify
// migration failure recovery without corrupting Windows DPAPI state.
var (
	protectBytesHook   = dpapiProtect
	unprotectBytesHook = dpapiUnprotect
)

func dpapiProtect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, errors.New("凭据内容为空")
	}
	in := windows.DataBlob{Size: uint32(len(plain)), Data: &plain[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	res := make([]byte, out.Size)
	copy(res, unsafe.Slice(out.Data, out.Size))
	return res, nil
}

func dpapiUnprotect(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, errors.New("受保护凭据为空")
	}
	in := windows.DataBlob{Size: uint32(len(cipher)), Data: &cipher[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	res := make([]byte, out.Size)
	copy(res, unsafe.Slice(out.Data, out.Size))
	return res, nil
}

func saveProtectedDevice(dir string, d cloud.Device) error {
	plain, err := json.Marshal(d)
	if err != nil {
		return err
	}
	cipher, err := protectBytesHook(plain)
	if err != nil {
		return err
	}
	env := protectedDeviceEnvelope{Format: 1, DPAPI: base64.StdEncoding.EncodeToString(cipher)}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, protectedDeviceFile)
	if err := writeFileAtomic(dst, raw, 0600); err != nil {
		return err
	}
	// Verify write + read-back decryption before touching any legacy plaintext file.
	got, ok, err := readProtectedDeviceOnly(dst)
	if err != nil || !ok || got != d {
		return errors.New("系统凭据保护回读校验失败，已保留原凭据文件")
	}
	_ = os.Remove(filepath.Join(dir, legacyDeviceFile))
	return nil
}

func readProtectedDeviceOnly(path string) (cloud.Device, bool, error) {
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
	plain, err := unprotectBytesHook(cipher)
	if err != nil {
		return cloud.Device{}, false, errors.New("无法解密当前 Windows 用户保护的设备凭据")
	}
	var d cloud.Device
	if err := json.Unmarshal(plain, &d); err != nil || d.Token == "" || d.Base == "" {
		return cloud.Device{}, false, errors.New("设备凭据内容损坏")
	}
	return d, true, nil
}

func loadProtectedDevice(dir string) (cloud.Device, bool, error) {
	dst := filepath.Join(dir, protectedDeviceFile)
	if d, ok, err := readProtectedDeviceOnly(dst); err != nil || ok {
		return d, ok, err
	}
	legacyPath := filepath.Join(dir, legacyDeviceFile)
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
	if err := saveProtectedDevice(dir, d); err != nil {
		return cloud.Device{}, false, err
	}
	return d, true, nil
}

func clearProtectedDevice(dir string) {
	_ = os.Remove(filepath.Join(dir, protectedDeviceFile))
	_ = os.Remove(filepath.Join(dir, legacyDeviceFile))
}
