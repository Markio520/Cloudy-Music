//go:build !windows

package serverbundle

// The bundled launcher and its exporter are Windows-only.
func pinDeployment(string) (func(), error) { return func() {}, nil }
