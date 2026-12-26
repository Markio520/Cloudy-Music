//go:build darwin && !ios

package syncclient

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Use the user's default login keychain. No shell arguments, signing
// identities, keychain files or Apple development account are involved.
type nativeKeyring struct{}

type keychainAPI struct {
	add  func(uintptr, uint32, string, uint32, string, uint32, *byte, uintptr) int32
	find func(uintptr, uint32, string, uint32, string, *uint32, *unsafe.Pointer, uintptr) int32
	free func(uintptr, unsafe.Pointer) int32
}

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
	if isolatedKeyring() || len(key) != 32 {
		return ErrKeyringUnavailable
	}
	api, err := keychain()
	if err != nil || api.add(0, uint32(len(keyringService)), keyringService, uint32(len(id)), id, uint32(len(key)), &key[0], 0) != 0 {
		return ErrKeyringUnavailable
	}
	return nil
}

func (nativeKeyring) LoadKey(id string) ([]byte, error) {
	if isolatedKeyring() {
		return nil, ErrKeyringUnavailable
	}
	api, err := keychain()
	var n uint32
	var p unsafe.Pointer
	if err != nil || api.find(0, uint32(len(keyringService)), keyringService, uint32(len(id)), id, &n, &p, 0) != 0 || p == nil {
		return nil, ErrKeyringUnavailable
	}
	defer api.free(0, p)
	if n != 32 {
		return nil, ErrKeyringUnavailable
	}
	return append([]byte(nil), unsafe.Slice((*byte)(p), int(n))...), nil
}
