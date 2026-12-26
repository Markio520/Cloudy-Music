//go:build linux && !android

package syncclient

import (
	"bytes"
	"context"
	"encoding/base64"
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
		return nil, ErrKeyringUnavailable
	}
	return bytes.TrimSpace(out), nil
}

func (nativeKeyring) StoreKey(id string, key []byte) error {
	_, err := secretTool(id, []byte(base64.StdEncoding.EncodeToString(key)))
	return err
}

func (nativeKeyring) LoadKey(id string) ([]byte, error) {
	out, err := secretTool(id, nil)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(string(out))
	if err != nil || len(key) != 32 {
		return nil, ErrKeyringUnavailable
	}
	return key, nil
}
