//go:build (linux && !android) || (darwin && !ios)

package syncclient

import "os"

var nativeSecrets = NewKeyringStore(nativeKeyring{})

func DefaultSecretStore() SecretStore { return nativeSecrets }

// A development profile may use a disposable keyring supplied by its test
// harness. It must not prompt for or change the desktop user's real keyring.
func isolatedKeyring() bool {
	return os.Getenv("CLOUDY_MCP_PROFILE") != ""
}
