//go:build !android && !ios

package syncclient

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// Keyring stores 32-byte keys under opaque identifiers. Login and device
// records stay in the profile. Tests supply a disposable keyring.
type Keyring interface {
	StoreKey(id string, key []byte) error
	LoadKey(id string) ([]byte, error)
}

type keyringStore struct {
	vault Keyring
	files sync.Mutex
	mu    sync.Mutex
	id    string
}

// NewKeyringStore protects desktop credentials using the given keyring.
func NewKeyringStore(vault Keyring) SecretStore {
	return &keyringStore{vault: vault}
}

const (
	keyringService = "com.markio520.cloudymusic"
	keyringHeader  = "CloudyKeyring1:"
	keyringIDSize  = 16
)

// ErrKeyringUnavailable is safe to display without exposing helper output.
var ErrKeyringUnavailable = errors.New("无法使用系统密钥环，请确认已安装并解锁。离线播放仍可使用")

// Never replace a key on lookup failure. New keys get fresh random IDs,
// including after a locked or lost keyring has been replaced.
func (s *keyringStore) writingKey() (string, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != "" {
		key, err := s.vault.LoadKey(s.id)
		return s.id, key, err
	}
	idBytes, key := make([]byte, keyringIDSize), make([]byte, 32)
	rand.Read(idBytes)
	rand.Read(key)
	id := hex.EncodeToString(idBytes)
	if err := s.vault.StoreKey(id, key); err != nil {
		return "", nil, err
	}
	check, err := s.vault.LoadKey(id)
	if err != nil || !bytes.Equal(check, key) {
		return "", nil, ErrKeyringUnavailable
	}
	s.id = id
	return id, key, nil
}

func keyringCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, ErrKeyringUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *keyringStore) seal(plain []byte, purpose string) ([]byte, error) {
	id, key, err := s.writingKey()
	if err != nil {
		return nil, err
	}
	gcm, err := keyringCipher(key)
	if err != nil {
		return nil, err
	}
	header := keyringHeader + id
	return gcm.Seal([]byte(header), nil, plain, []byte(header+purpose)), nil
}

func (s *keyringStore) open(data []byte, purpose string) ([]byte, error) {
	const n = len(keyringHeader) + keyringIDSize*2
	if len(data) <= n || !bytes.HasPrefix(data, []byte(keyringHeader)) {
		return nil, errors.New("系统凭据文件格式无效")
	}
	id := string(data[len(keyringHeader):n])
	if _, err := hex.DecodeString(id); err != nil {
		return nil, errors.New("系统凭据标识无效")
	}
	key, err := s.vault.LoadKey(id)
	if err != nil {
		return nil, err
	}
	gcm, err := keyringCipher(key)
	if err != nil {
		return nil, err
	}
	raw, err := gcm.Open(nil, nil, data[n:], []byte(string(data[:n])+purpose))
	if err != nil {
		return nil, errors.New("系统凭据无法验证，请重新连接")
	}
	s.mu.Lock()
	if s.id == "" {
		s.id = id
	}
	s.mu.Unlock()
	return raw, nil
}

func (s *keyringStore) Protect(b []byte) ([]byte, error)   { return s.seal(b, "source-logins") }
func (s *keyringStore) Unprotect(b []byte) ([]byte, error) { return s.open(b, "source-logins") }

func (s *keyringStore) ClearDevice(dir string) error {
	s.files.Lock()
	defer s.files.Unlock()
	return removeDeviceFiles(dir)
}

func (s *keyringStore) SaveDevice(dir string, d cloud.Device) error {
	s.files.Lock()
	defer s.files.Unlock()
	return s.saveDevice(dir, d)
}

func (s *keyringStore) saveDevice(dir string, d cloud.Device) error {
	if d.Token == "" || d.Base == "" || d.Library == "" {
		return errors.New("设备凭据不完整")
	}
	plain, err := json.Marshal(d)
	if err != nil {
		return err
	}
	sealed, err := s.seal(plain, "device")
	if err != nil {
		return err
	}
	check, err := s.open(sealed, "device")
	if err != nil || !bytes.Equal(plain, check) {
		return ErrKeyringUnavailable
	}
	dst := filepath.Join(dir, ProtectedDeviceFile)
	if err := WriteFileAtomic(dst, sealed, 0600); err != nil {
		return err
	}
	if written, err := os.ReadFile(dst); err != nil || !bytes.Equal(sealed, written) {
		return errors.New("设备凭据回读失败，已保留旧凭据")
	}
	return removeLegacyDevice(dir)
}

func (s *keyringStore) LoadDevice(dir string) (cloud.Device, bool, error) {
	s.files.Lock()
	defer s.files.Unlock()
	var d cloud.Device
	raw, err := os.ReadFile(filepath.Join(dir, ProtectedDeviceFile))
	legacy := os.IsNotExist(err)
	if legacy {
		raw, err = os.ReadFile(filepath.Join(dir, LegacyDeviceFile))
		if os.IsNotExist(err) {
			return d, false, nil
		}
	} else if err == nil {
		raw, err = s.open(raw, "device")
	}
	if err != nil {
		return d, false, err
	}
	if json.Unmarshal(raw, &d) != nil || d.Base == "" || d.Token == "" || d.Library == "" {
		return cloud.Device{}, false, errors.New("设备凭据内容损坏")
	}
	if legacy {
		if err := s.saveDevice(dir, d); err != nil {
			return cloud.Device{}, false, err
		}
	}
	return d, true, nil
}
