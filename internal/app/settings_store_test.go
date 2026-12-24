package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// SYNC-08：设置文件存在但读不到时，这次运行的保存不能用默认值盖掉它。
func TestUnreadableSettingsAreNotOverwritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions that deny the owner")
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettingsFrom(path)
	s.Volume, s.CloudBoundLibraries = 0.37, []string{"lib"}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	broken := loadSettingsFrom(path)
	if broken.readErr == nil || broken.save() == nil || broken.saveNow() == nil {
		t.Fatal("saved the defaults over an unreadable file")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadSettingsFrom(path); got.Volume != 0.37 || len(got.CloudBoundLibraries) != 1 {
		t.Fatalf("settings lost: volume %v libraries %v", got.Volume, got.CloudBoundLibraries)
	}
	// 只是短暂读不到时会重试成功。
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		os.Chmod(path, 0o600)
	}()
	if got := loadSettingsFrom(path); got.readErr != nil || got.Volume != 0.37 {
		t.Fatalf("did not retry: %v", got.readErr)
	}
}

// SYNC-13：后台写入时保存不等写盘，多次保存只留最后一次，退出时补写。
func TestSettingsWriterKeepsLatestAndDoesNotBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettingsFrom(path)
	s.writer = &settingsWriter{}
	s.writer.file.Lock() // 相当于文件被占用，正在写的一次卡住
	start := time.Now()
	for i := 1; i <= 20; i++ {
		s.Volume = float64(i) / 100
		if err := s.save(); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("save waited for the disk: %v", took)
	}
	s.writer.file.Unlock()
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil && loadSettingsFrom(path).Volume == 0.2 {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("the last save never reached the disk")
		}
	}
	s.Volume = 0.3
	s.save()
	s.Volume = 0.4
	if err := s.saveNow(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if got := loadSettingsFrom(path).Volume; got != 0.4 {
		t.Fatalf("an older save landed last: %v", got)
	}
}
