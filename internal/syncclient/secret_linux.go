//go:build linux && !android

package syncclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// secret-tool talks to the session's Secret Service. A missing or locked
// keyring is a visible error; credentials are never written in plaintext.
type nativeKeyring struct{}

func secretTool(id string, input []byte) ([]byte, error) {
	if isolatedKeyring() {
		return nil, ErrKeyringUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	args := []string{"lookup"}
	if input != nil {
		args = []string{"store", "--label=Cloudy"}
	}
	args = append(args, "application", keyringService, "key-id", id)
	cmd := exec.CommandContext(ctx, "/usr/bin/secret-tool", args...)
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	for _, k := range []string{"HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "LANG"} {
		if val, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+val)
		}
	}
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, secretToolFailure(err)
	}
	return bytes.TrimSpace(out), nil
}

// Do not expose the helper's diagnostics or user-specific session paths.
func secretToolFailure(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w。请安装提供 secret-tool 的 libsecret 工具后重试", ErrKeyringUnavailable)
	}
	return fmt.Errorf("%w。请检查桌面会话的 D-Bus 和 Secret Service 后重试", ErrKeyringUnavailable)
}

func (nativeKeyring) StoreKey(id string, key []byte) error {
	if len(key) != 32 {
		return ErrKeyringUnavailable
	}
	_, err := secretTool(id, []byte(base64.StdEncoding.EncodeToString(key)))
	return err
}

func (nativeKeyring) LoadKey(id string) ([]byte, error) {
	out, err := secretTool(id, nil)
	if err != nil {
		return nil, err
	}
	return decodeSecretToolKey(out)
}

func decodeSecretToolKey(out []byte) ([]byte, error) {
	if len(out) != base64.StdEncoding.EncodedLen(32) {
		return nil, ErrKeyringUnavailable
	}
	key, err := base64.StdEncoding.Strict().DecodeString(string(out))
	if err != nil || len(key) != 32 {
		return nil, ErrKeyringUnavailable
	}
	return key, nil
}
