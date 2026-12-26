//go:build !windows

package app

import (
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

const legacyDeviceFile = syncclient.LegacyDeviceFile

var desktopSecrets = syncclient.DefaultSecretStore()

func saveProtectedDevice(dir string, d cloud.Device) error {
	return desktopSecrets.SaveDevice(dir, d)
}

func loadProtectedDevice(dir string) (cloud.Device, bool, error) {
	return desktopSecrets.LoadDevice(dir)
}

func clearProtectedDevice(dir string) error {
	return desktopSecrets.ClearDevice(dir)
}

// Never fall back to plaintext passwords on platforms without a key store.
func encodeLibraryLogins(b []byte) ([]byte, error) {
	return desktopSecrets.Protect(b)
}

func decodeLibraryLogins(b []byte) ([]byte, error) {
	return desktopSecrets.Unprotect(b)
}
