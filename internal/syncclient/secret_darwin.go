//go:build darwin && !ios

package syncclient

import (
	"sync"

	"github.com/ebitengine/purego"
)

// Use the user's default login keychain. No shell arguments, signing
// identities, keychain files or Apple development account are involved.
type nativeKeyring struct{}

var keychain = sync.OnceValues(func() (keychainAPI, error) {
	var api keychainAPI
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return api, ErrKeyringUnavailable
	}
	for name, dest := range map[string]any{
		"SecKeychainAddGenericPassword":  &api.add,
		"SecKeychainFindGenericPassword": &api.find,
		"SecKeychainItemFreeContent":     &api.free,
	} {
		symbol, err := purego.Dlsym(lib, name)
		if err != nil {
			_ = purego.Dlclose(lib)
			return keychainAPI{}, ErrKeyringUnavailable
		}
		purego.RegisterFunc(dest, symbol)
	}
	return api, nil
})

func (nativeKeyring) StoreKey(id string, key []byte) error {
	if isolatedKeyring() {
		return ErrKeyringUnavailable
	}
	api, err := keychain()
	if err != nil {
		return err
	}
	return api.StoreKey(id, key)
}

func (nativeKeyring) LoadKey(id string) ([]byte, error) {
	if isolatedKeyring() {
		return nil, ErrKeyringUnavailable
	}
	api, err := keychain()
	if err != nil {
		return nil, err
	}
	return api.LoadKey(id)
}
