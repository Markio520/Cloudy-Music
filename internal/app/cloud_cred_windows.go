//go:build windows

package app

import (
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
	"github.com/Markio520/Cloudy-Music/internal/winsecret"
)

const protectedDeviceFile = syncclient.ProtectedDeviceFile
const legacyDeviceFile = syncclient.LegacyDeviceFile

// protectBytesHook / unprotectBytesHook allow isolated tests to verify
// migration failure recovery without corrupting Windows DPAPI state.
var (
	protectBytesHook   = winsecret.Protect
	unprotectBytesHook = winsecret.Unprotect
)

func windowsSecretStore() *syncclient.WindowsSecretStore {
	return &syncclient.WindowsSecretStore{
		ProtectFunc:   protectBytesHook,
		UnprotectFunc: unprotectBytesHook,
	}
}

func saveProtectedDevice(dir string, d cloud.Device) error {
	return windowsSecretStore().SaveDevice(dir, d)
}

func readProtectedDeviceOnly(path string) (cloud.Device, bool, error) {
	return windowsSecretStore().ReadProtectedDeviceOnly(path)
}

func loadProtectedDevice(dir string) (cloud.Device, bool, error) {
	return windowsSecretStore().LoadDevice(dir)
}

func clearProtectedDevice(dir string) error {
	return windowsSecretStore().ClearDevice(dir)
}

func encodeLibraryLogins(b []byte) ([]byte, error) { return syncclient.DefaultSecretStore().Protect(b) }
func decodeLibraryLogins(b []byte) ([]byte, error) {
	return syncclient.DefaultSecretStore().Unprotect(b)
}
