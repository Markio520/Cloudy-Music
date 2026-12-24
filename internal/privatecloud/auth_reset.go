//go:build !android

package privatecloud

import (
	"errors"
	"os"
	"path/filepath"
)

// ResetAdminTwoFactor is the lost-device recovery path. It needs local access to
// the data directory: it turns off TOTP, discards backup codes and forgets all
// trusted devices. A running server is asked over the local control channel.
func ResetAdminTwoFactor(dir string) error {
	if ok, err := callLocalControl(dir, "/control/reset-admin-2fa", nil, nil); ok {
		return err
	}
	if info, err := os.Stat(filepath.Join(dir, "server.sqlite")); err != nil || info.IsDir() {
		return errors.New("数据目录中未找到服务器数据库，请核对 -dir")
	}
	return (&adminStore{dir: dir}).reset()
}

func (s *Server) resetAdminTwoFactor() error {
	a := s.admin
	if a == nil {
		return (&adminStore{dir: s.dir}).reset()
	}
	if err := a.store.reset(); err != nil {
		return err
	}
	a.limiter.reset()
	a.mu.Lock()
	clear(a.sessions)
	a.pending = pendingTOTP{}
	a.mu.Unlock()
	s.logf("admin second factor reset from local console")
	return nil
}
