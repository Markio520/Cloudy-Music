//go:build !android && !ios

package syncclient

import (
	"fmt"
	"unsafe"
)

// Only secret_darwin.go binds these functions to Security.framework.
// The adapter can be exercised on the build host with in-memory callbacks.
type keychainAPI struct {
	add  func(uintptr, uint32, string, uint32, string, uint32, *byte, uintptr) int32
	find func(uintptr, uint32, string, uint32, string, *uint32, *unsafe.Pointer, uintptr) int32
	free func(uintptr, unsafe.Pointer) int32
}

func keychainError(status int32) error {
	if status == -128 { // errSecUserCanceled
		return fmt.Errorf("已取消钥匙串授权。%w", ErrKeyringUnavailable)
	}
	return ErrKeyringUnavailable
}

func (api keychainAPI) StoreKey(id string, key []byte) error {
	if len(id) != 2*keyringIDSize || len(key) != 32 {
		return ErrKeyringUnavailable
	}
	if status := api.add(0, uint32(len(keyringService)), keyringService, uint32(len(id)), id, uint32(len(key)), &key[0], 0); status != 0 {
		return keychainError(status)
	}
	return nil
}

func (api keychainAPI) LoadKey(id string) ([]byte, error) {
	if len(id) != 2*keyringIDSize {
		return nil, ErrKeyringUnavailable
	}
	var n uint32
	var p unsafe.Pointer
	if status := api.find(0, uint32(len(keyringService)), keyringService, uint32(len(id)), id, &n, &p, 0); status != 0 {
		return nil, keychainError(status)
	}
	if p == nil {
		return nil, ErrKeyringUnavailable
	}
	defer api.free(0, p)
	if n != 32 {
		return nil, ErrKeyringUnavailable
	}
	return append([]byte(nil), unsafe.Slice((*byte)(p), int(n))...), nil
}
