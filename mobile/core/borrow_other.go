//go:build !unix

package core

import (
	"errors"
	"os"
)

func borrowFile(int) (*os.File, int64, error) {
	return nil, 0, errors.New("file descriptors are only shared on Android")
}
