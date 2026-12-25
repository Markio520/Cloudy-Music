//go:build !windows && !android

package privatecloud

import (
	"errors"
	"os"
)

// restrictPrivateKey refuses a key that other accounts could read.
func restrictPrivateKey(path string) error {
	if err := os.Chmod(path, 0600); err != nil && readableByOthers(path) {
		return err
	}
	if readableByOthers(path) {
		return errors.New("私钥文件可被其他账户读取")
	}
	return nil
}
