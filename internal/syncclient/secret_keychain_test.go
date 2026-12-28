//go:build !android && !ios

package syncclient

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// No platform library is loaded. The mock clears each returned buffer on
// free, just as the caller must assume Security.framework can do.
func TestKeychainDeviceSwitchAndCancel(t *testing.T) {
	var status int32
	var returned []byte
	keys := map[string][]byte{}
	api := keychainAPI{
		add: func(_ uintptr, ns uint32, service string, ni uint32, id string, n uint32, p *byte, _ uintptr) int32 {
			if service != keyringService || int(ns) != len(service) || int(ni) != len(id) || len(id) != 2*keyringIDSize || n != 32 || keys[id] != nil {
				t.Fatal("invalid keychain registration")
			}
			if status == 0 {
				keys[id] = bytes.Clone(unsafe.Slice(p, n))
			}
			return status
		},
		find: func(_ uintptr, ns uint32, service string, ni uint32, id string, n *uint32, p *unsafe.Pointer, _ uintptr) int32 {
			if service != keyringService || int(ns) != len(service) || int(ni) != len(id) || keys[id] == nil || returned != nil {
				t.Fatal("incorrect keychain lookup or unreleased buffer")
			}
			if status == 0 {
				returned = bytes.Clone(keys[id])
				*p = unsafe.Pointer(&returned[0])
				*n = uint32(len(returned))
			}
			return status
		},
		free: func(_ uintptr, p unsafe.Pointer) int32 {
			if returned == nil || p != unsafe.Pointer(&returned[0]) {
				t.Fatal("invalid buffer release")
			}
			clear(returned)
			returned = nil
			return 0
		},
	}
	dir := t.TempDir()
	a := cloud.Device{Base: "http://127.0.0.1:8080", Library: "fixture-A", Token: "synthetic-A"}
	b := cloud.Device{Base: a.Base, Library: "fixture-B", Token: "synthetic-B"}
	store := NewKeyringStore(api)
	status = -128
	if err := store.SaveDevice(dir, a); !errors.Is(err, ErrKeyringUnavailable) || !strings.Contains(err.Error(), "取消") || len(keys) != 0 {
		t.Fatal("unexpected cancelled add", err)
	}
	status = 0
	if err := store.SaveDevice(dir, a); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ProtectedDeviceFile)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, status = range []int32{-128, -25308, -25293, -25300} {
		if err := store.SaveDevice(dir, b); !errors.Is(err, ErrKeyringUnavailable) {
			t.Fatal("saved while locked or denied", err)
		}
		if d, ok, err := store.LoadDevice(dir); ok || d != (cloud.Device{}) || !errors.Is(err, ErrKeyringUnavailable) {
			t.Fatal("returned cached device on lookup failure", err)
		}
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(original, data) {
			t.Fatal("replaced previous protected file on failed switch")
		}
	}
	status = 0
	if err := store.ClearDevice(dir); err != nil {
		t.Fatal(err)
	}
	if d, ok, err := store.LoadDevice(dir); ok || d != (cloud.Device{}) || err != nil {
		t.Fatal("retained disconnected device")
	}
	if err := store.SaveDevice(dir, b); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := NewKeyringStore(api).LoadDevice(dir); !ok || err != nil || got != b || returned != nil {
		t.Fatal("wrong device or retained buffer after reopen", err)
	}
}

func TestKeychainMalformedResult(t *testing.T) {
	var freed int
	var key [32]byte
	api := keychainAPI{
		find: func(_ uintptr, _ uint32, _ string, _ uint32, _ string, n *uint32, p *unsafe.Pointer, _ uintptr) int32 {
			*n = 31
			*p = unsafe.Pointer(&key[0])
			return 0
		},
		free: func(uintptr, unsafe.Pointer) int32 { freed++; return 0 },
	}
	if data, err := api.LoadKey(strings.Repeat("1", 2*keyringIDSize)); data != nil || !errors.Is(err, ErrKeyringUnavailable) || freed != 1 {
		t.Fatal("invalid result used or leaked")
	}
	if _, err := api.LoadKey(""); !errors.Is(err, ErrKeyringUnavailable) || freed != 1 {
		t.Fatal("empty key identifier reached native API")
	}
}
