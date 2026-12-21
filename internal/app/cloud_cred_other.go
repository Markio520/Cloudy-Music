//go:build !windows

package app

import (
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

const legacyDeviceFile = syncclient.LegacyDeviceFile

func saveProtectedDevice(dir string, d cloud.Device) error {
	return syncclient.DefaultSecretStore().SaveDevice(dir, d)
}

func loadProtectedDevice(dir string) (cloud.Device, bool, error) {
	return syncclient.DefaultSecretStore().LoadDevice(dir)
}

func clearProtectedDevice(dir string) {
	syncclient.DefaultSecretStore().ClearDevice(dir)
}

// Never fall back to plaintext passwords on platforms without a key store.
func encodeLibraryLogins(b []byte) ([]byte, error) {
	return syncclient.DefaultSecretStore().Protect(b)
}

func decodeLibraryLogins(b []byte) ([]byte, error) {
	return syncclient.DefaultSecretStore().Unprotect(b)
}
