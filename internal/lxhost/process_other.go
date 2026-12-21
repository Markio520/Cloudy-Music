//go:build !windows

package lxhost

import (
	"context"
	"io"
)

type workerProcess struct {
	In  io.WriteCloser
	Out io.ReadCloser
}

func startWorker(context.Context) (*workerProcess, error) {
	return nil, ErrUnsupported
}
func (*workerProcess) Close() error { return nil }

func WorkerRestricted() bool { return false }
