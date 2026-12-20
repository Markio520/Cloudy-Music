package app

import (
	"path/filepath"
	"testing"
)

func TestLocalRestoreReopenRequiresConfirmation(t *testing.T) {
	_, dev := round2Cloud(t)
	source, sourcePath := round2DB(t)
	repairSync(t, source, dev)
	round2Like(t, source, round2bTrack("await-confirmation"))
	integrationEdit(t, source, "create", 0, "keep local")
	snapshot, err := backupLibrary(filepath.Dir(sourcePath))
	repairCheck(t, err)
	repairCheck(t, source.Close())

	// The local database has no binding, but a previous install left both
	// a matching protected credential and a positive auto-sync preference.
	db, path := round2DB(t)
	dir := filepath.Dir(path)
	settingsPath := filepath.Join(dir, "settings.json")
	cfg := loadSettingsFrom(settingsPath)
	cfg.setAutoSyncChoice(true)
	cfg.CloudBoundLibraries = []string{dev.Library}
	repairCheck(t, cfg.save())
	repairCheck(t, saveProtectedDevice(dir, dev))
	_, err = restoreLocalBackupOnDB(db, dir, snapshot, "")
	repairCheck(t, err)
	repairCheck(t, db.Close())

	// Use the normal worker's load callback to decide whether to resume
	// automatic sync. Only paths and callback dispatch are test-local.
	reopen := func() (*app, func()) {
		t.Helper()
		a := newTestApp()
		a.pl.SetVolume(0)
		a.settings = loadSettingsFrom(settingsPath)
		a.privateCloud.dataDirOverride = dir
		replies := make(chan func(), 32)
		post := func(fn func()) { replies <- fn }
		a.privateCloud.postOverride = post
		a.library.restoreDeviceAfterLoad = true
		a.startLibrary(path, post)
		t.Cleanup(func() {
			a.privateCloud.cancelPending()
			a.flushLibrary()
		})
		next := func() { takeCloudReply(t, replies)() }
		next()
		if a.library.restoreDeviceAfterLoad || a.library.scopeLibrary != dev.Library || !a.settings.CloudAutoSync {
			t.Fatal("restart did not finish loading the matching library and settings")
		}
		return a, next
	}

	a, next := reopen()
	s := &a.privateCloud
	if !a.library.scopePending || s.device.Token != "" || s.canUpload() || s.autoPullTimer != nil {
		t.Fatal("startup resumed a restored library before confirmation")
	}
	s.mode = 1
	a.loadCloudDevice(dir)
	next()
	if s.busy || !s.pendingBind || s.libraryMismatch || s.restore == nil || s.canUpload() || len(round2Changes(t, dev)) != 0 {
		t.Fatal("manual credential load bypassed the read-only preview")
	}

	s.restore.scope, s.restore.dir = scopeLikes, dir
	a.startLibrarySync(dir, false)
	for s.busy {
		next()
	}
	if a.library.scopePending || s.pendingBind || !s.canUpload() || a.currentScope() != scopeLikes {
		t.Fatal("confirmed sync failed to release the restored library")
	}
	if !serverHasLiked(t, dev, "await-confirmation") || len(round2Changes(t, dev)) != 1 {
		t.Fatal("confirmation did not upload exactly the selected category")
	}
	s.cancelPending()
	a.flushLibrary()

	b, _ := reopen()
	if b.library.scopePending || b.privateCloud.device != dev || !b.privateCloud.canUpload() || b.currentScope() != scopeLikes || b.privateCloud.autoPullTimer == nil {
		t.Fatal("second restart did not resume the confirmed scope automatically")
	}
}
