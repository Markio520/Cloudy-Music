//go:build windows

package player

import (
	"errors"
	"syscall"
	"testing"
	"unsafe"
)

func TestMFGoStreamReadFaultAndEmptyReadLimit(t *testing.T) {
	// 1. goStream IStream::Read returns STG_E_READFAULT on download network error.
	dl := &download{done: true, err: errors.New("connection reset"), cancel: func() {}, users: 1}
	dl.cond.L = &dl.mu
	gs := &goStream{
		vtbl: goStreamVtbl(),
		refs: 1,
		dl:   dl,
		r:    downloadReader{d: dl, rebuffer: dl.parent == nil},
	}
	if !gs.r.rebuffer {
		t.Fatal("root goStream downloadReader should enable rebuffer")
	}
	var buf [16]byte
	var read uint32
	hr, _, _ := syscall.SyscallN(
		gs.vtbl[3],
		uintptr(unsafe.Pointer(gs)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&read)),
	)
	if hr != stgEReadFault {
		t.Fatalf("goStream Read on download error returned %#x, want STG_E_READFAULT (%#x)", hr, stgEReadFault)
	}

	// 2. mfStream.Read stops with error after mfMaxEmptyReads consecutive S_OK/nil/flags==0 responses.
	var calls int
	readSampleCb := syscall.NewCallback(func(this, streamIdx, ctrlFlags uintptr, actualIdx, flags *uint32, ts *int64, sample **comObject) uintptr {
		calls++
		*actualIdx = 0
		*flags = 0
		*ts = 0
		*sample = nil
		return 0 // S_OK
	})
	var vtbl [64]uintptr
	vtbl[9] = readSampleCb
	fakeReader := &comObject{vtbl: &vtbl}
	ms := &mfStream{reader: fakeReader, rate: 44100, channels: 2}
	var dst [64]float32
	if _, err := ms.Read(dst[:]); err == nil {
		t.Fatal("mfStream.Read should error after repeated empty S_OK reads")
	}
	if calls != mfMaxEmptyReads {
		t.Fatalf("empty read calls = %d, want %d", calls, mfMaxEmptyReads)
	}
}
