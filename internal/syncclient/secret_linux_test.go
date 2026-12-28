//go:build linux && !android

package syncclient

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestLinuxSecretToolErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		hint string
	}{
		{&os.PathError{Path: "private-session", Err: os.ErrNotExist}, "secret-tool"},
		{errors.New("private-session"), "Secret Service"},
	} {
		got := secretToolFailure(tc.err)
		if !errors.Is(got, ErrKeyringUnavailable) || !strings.Contains(got.Error(), tc.hint) || strings.Contains(got.Error(), "private-session") {
			t.Fatal("missing recovery hint or included helper output")
		}
	}
}

func TestLinuxSecretToolOutput(t *testing.T) {
	input := bytes.Repeat([]byte{3}, 32)
	valid := []byte(base64.StdEncoding.EncodeToString(input))
	if got, err := decodeSecretToolKey(valid); err != nil || !bytes.Equal(got, input) {
		t.Fatal("valid output rejected")
	}
	for _, bad := range [][]byte{nil, valid[:43], bytes.Repeat([]byte{'?'}, 44), append(bytes.Clone(valid), 'x')} {
		if key, err := decodeSecretToolKey(bad); !errors.Is(err, ErrKeyringUnavailable) || key != nil {
			t.Fatal("accepted malformed output")
		}
	}
}
