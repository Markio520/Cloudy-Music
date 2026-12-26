//go:build (linux && !android) || (darwin && !ios)

package app

import (
	"bytes"
	"errors"
	"sync"

	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

// Even a developer running the full suite on their desktop must never
// receive OS prompts or leave synthetic test keys in their login keyring.
type testKeyring struct{ keys sync.Map }

func (k *testKeyring) StoreKey(id string, key []byte) error {
	k.keys.Store(id, bytes.Clone(key))
	return nil
}

func (k *testKeyring) LoadKey(id string) ([]byte, error) {
	key, ok := k.keys.Load(id)
	if !ok {
		return nil, errors.New("missing test key")
	}
	return bytes.Clone(key.([]byte)), nil
}

func init() { desktopSecrets = syncclient.NewKeyringStore(&testKeyring{}) }
