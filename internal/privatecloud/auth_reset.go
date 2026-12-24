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

// unlockAdminLogin forgets failed admin sign-ins. Passwords, the second factor,
// trusted devices and sessions stay as they are.
func (s *Server) unlockAdminLogin() error {
	if s.admin == nil {
		return errors.New("管理页未开启")
	}
	s.admin.limiter.reset()
	s.logf("admin sign-in lock cleared from local console")
	return nil
}

// UnlockAdminLogin clears the admin sign-in lock of the server running for dir.
func UnlockAdminLogin(dir string) error {
	ok, err := callLocalControl(dir, "/control/unlock-admin", nil, nil)
	if err == nil && !ok {
		err = errors.New("未发现正在运行的本机实例；登录锁定只在运行期间有效，启动后自动清除")
	}
	return err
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
