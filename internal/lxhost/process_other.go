//go:build !windows

package lxhost

import (
	"context"
	"errors"
	"io"
)

type workerProcess struct {
	In  io.WriteCloser
	Out io.ReadCloser
}

func startWorker(context.Context) (*workerProcess, error) {
	return nil, errors.New("当前系统不支持隔离运行 LX 脚本")
}
func (*workerProcess) Close() error { return nil }

func WorkerRestricted() bool { return false }
