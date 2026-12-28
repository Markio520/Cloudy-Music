package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudExtrasOutcome
import com.markio520.cloudymusic.core.CloudHistoryExtra
import com.markio520.cloudymusic.core.CloudProfile
import com.markio520.cloudymusic.core.CloudProfilePreferences
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CoreResult
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.IMPORTS_NOTICE
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Sync
import com.markio520.cloudymusic.data.cloud.CloudSyncFailure
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.data.cloud.syncPlayback
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishCloudRecoveryTest {
    @get:Rule val temp = TemporaryFolder()
    private val opened = mutableListOf<CloudyDatabase>()

    @After fun closeDatabases() = opened.forEach { it.close() }

    private fun phone(): CloudyRepository {
        val root = temp.newFolder()
        return CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(root, name)
            override fun getFilesDir() = root
            override fun getApplicationContext(): Context = this
        }).also { opened += it.db }
    }

    @Test fun brokenScopeRequiresConsentAgain() {
        val repo = phone()
        repo.db.let { db ->
            val store = db.asKeyValueStore()
            assertTrue(Sync.loadScopePrefs(store).syncFavorites)
            Sync.markFirstConnectConfirmed(store)
            val invalid = CloudSyncScopePrefs().toJson().put("autoSyncEnabled", "wrong").toString()
            for (damaged in listOf("", "{", "{}", invalid)) {
                store.put(Sync.KEY_SYNC_SCOPE_PREFS, damaged)
                assertFalse(repo.cloud.confirmed)
                val prefs = Sync.loadScopePrefs(store)
                assertFalse(prefs.autoSyncEnabled || prefs.syncFavorites || prefs.syncPlaylists || prefs.syncPlaylistOrder)
                assertFalse(prefs.hasAnyExtrasEnabled() || prefs.hasAnyProfileEnabled())
            }
            val original = CloudSyncScopePrefs(syncFavorites = false, wifiOnlySync = true, autoSyncEnabled = false)
            Sync.saveScopePrefs(store, original)
            assertTrue(repo.cloud.confirmed)
            assertEquals(original, Sync.loadScopePrefs(store))
        }
    }

    @Test fun previousMemberCannotRestoreFromStaleCardOrLoseAMissingSong() = runBlocking {
        val repo = phone()
        repo.db.let { db ->
            val record = ConflictCopyRecord("test", "临时歌单", "", "delete", "list", """{"keys":["gone"]}""", "{}", 1)
            Sync.saveConflictCopy(repo.cloud.filesDir, db, record)
            assertTrue(runCatching { repo.cloud.restoreConflict(record) }.exceptionOrNull() is CloudSyncFailure)
            assertEquals(listOf(record), Sync.listConflictCopies(db))
            val empty = record.copy(id = "test2", localSnapshotJson = """{"keys":[]}""")
            Sync.saveConflictCopy(repo.cloud.filesDir, db, empty)
            db.setSyncCursor(34)
            db.putState("order_cursor", "50")
            db.putState("last_sync_at", "654")
            db.putState(IMPORTS_NOTICE, "旧成员的提示")
            repo.cloud.resetConnection()
            assertEquals(0L, db.getSyncCursor())
            assertEquals("0", db.getState("order_cursor"))
            assertEquals("0", db.getState("last_sync_at"))
            assertTrue(db.getState(IMPORTS_NOTICE).isEmpty())
            assertTrue(runCatching { repo.cloud.restoreConflict(empty) }.exceptionOrNull() is CloudSyncFailure)
            assertFalse(repo.cloud.discardConflict(empty))
            assertTrue(db.getPlaylists().isEmpty())
        }
    }

    @Test fun interruptedResetKeepsConsentMemberAndCursorsTogether() {
        val repo = phone()
        val db = repo.db
        db.putState("cloud_member", "member-one")
        db.setSyncCursor(34)
        db.putState("likes_cursor", "21")
        db.putState("order_cursor", "50")
        Sync.saveScopePrefs(db, CloudSyncScopePrefs(syncHistory = true))
        Sync.markFirstConnectConfirmed(db.asKeyValueStore())
        var writes = 0
        db.writableDatabase.beforeWrite = { sql ->
            if ("kv_state" in sql && ++writes == 10) error("interrupted write")
        }
        assertTrue(runCatching { repo.cloud.resetConnection() }.isFailure)
        db.writableDatabase.beforeWrite = null
        assertEquals(10, writes)
        assertEquals("member-one", db.getState("cloud_member"))
        assertEquals(34L, db.getSyncCursor())
        assertEquals("21", db.getState("likes_cursor"))
        assertEquals("50", db.getState("order_cursor"))
        assertTrue(repo.cloud.confirmed)
        assertTrue(Sync.loadScopePrefs(db).syncHistory)
    }

    @Test fun localIdReusedForAnotherArtistOrEditionCannotReceiveThePosition() {
        val song = CloudSong("local", "ms:7", "同名", "原歌手", "", 40_000)
        val track = TrackItem("local:ms:7", song.title, song.artist, durationMs = song.duration,
            uri = "content://test/7", sourceId = song.source, sourceKey = song.key)
        assertNull(Sync.matchLocalTrack(song, listOf(track.copy(artist = "另一位"))))
        assertNull(Sync.matchLocalTrack(song, listOf(track.copy(durationMs = 90_000))))
        assertEquals(track, Sync.matchLocalTrack(song, listOf(track)))
    }

    @Test fun noticesFollowTheMemberWithoutDeletingOthersOrTrustingTheClock() {
        val repo = phone()
        val db = repo.db
        fun notices() = repo.cloud.currentConflictNotices().map { it.summary }
        db.putState("cloud_member", "one")
        db.addConflictNotice("第一位", "歌单一")
        assertEquals(listOf("第一位"), notices())
        repo.cloud.resetConnection()
        assertTrue(notices().isEmpty())
        db.putState("cloud_member", "two")
        db.addConflictNotice("第二位", "歌单二")
        db.writableDatabase.execSQL("UPDATE sync_conflicts SET created_at=1")
        assertEquals(listOf("第二位"), notices())
        repo.cloud.resetConnection()
        db.putState("cloud_member", "one")
        assertEquals(listOf("第一位"), notices())
        assertEquals(2, db.getConflictNotices().size)
        db.putState("cloud_notice_ranges", "[")
        assertTrue(notices().isEmpty())
        repo.cloud.resetConnection()
        assertEquals(2, db.getConflictNotices().size)
    }

    @Test fun oldRestoreAndScopeCannotApplyAfterRebindingEvenTheSameMember() {
        val repo = phone()
        val session = repo.cloud
        repo.db.putState("cloud_member", "one")
        val captured = session.connectionVersion
        session.resetConnection()
        repo.db.putState("cloud_member", "one")
        val prefs = CloudSyncScopePrefs(syncHistory = true, syncQueue = true)
        val before = repo.getThemePreference()
        val remote = CloudProfile(preferences = CloudProfilePreferences(appearance = "dark"))
        assertTrue(runCatching { session.restoreProfile(remote, BackupRestoreScope(), captured) }
            .exceptionOrNull() is CloudSyncFailure)
        assertTrue(runCatching { session.updateScope(prefs, captured) }.exceptionOrNull() is CloudSyncFailure)
        assertEquals(before, repo.getThemePreference())
        assertFalse(Sync.loadScopePrefs(repo.db).syncHistory)
        assertTrue(Sync.listLocalBackups(session.filesDir).isEmpty())
        session.updateScope(prefs, session.connectionVersion)
        assertEquals(prefs, Sync.loadScopePrefs(repo.db))
    }

    @Test fun queuedDismissCannotDeleteANoticeAfterSameDeviceRebind() = runBlocking {
        val repo = phone()
        val device = CloudDevice("https://example.invalid", "fixture", "one")
        val db = repo.db
        db.putState("cloud_member", device.library)
        db.addConflictNotice("保留的冲突", "临时歌单")
        val before = repo.getConflictNotices().single()
        val owner = CloudyRepository.Binding(device, repo.cloud.connectionVersion)
        val resume = CompletableDeferred<Unit>()
        val pending = launch(start = CoroutineStart.UNDISPATCHED) {
            resume.await()
            repo.dismissConflictNotice(before.id, owner)
        }
        repo.cloud.resetConnection()
        db.putState("cloud_member", device.library)
        val rebound = CloudyRepository.Binding(device, repo.cloud.connectionVersion)
        assertFalse(owner.matches(device, rebound.version))
        resume.complete(Unit)
        pending.join()
        assertEquals(listOf(before), repo.getConflictNotices())
        repo.dismissConflictNotice(before.id, rebound)
        assertTrue(repo.getConflictNotices().isEmpty())
    }

    @Test fun failedDisconnectDoesNotAssignLaterNoticesToTheNextMember() = runBlocking {
        val repo = phone()
        val db = repo.db
        db.putState("cloud_member", "one")
        db.addConflictNotice("第一条", "本机副本")
        val version = repo.cloud.connectionVersion
        db.writableDatabase.beforeWrite = { sql ->
            if ("cloud_bound_at" in sql) error("interrupted at final state write")
        }
        try {
            assertTrue(runCatching { repo.cloud.resetConnection() }.isFailure)
        } finally {
            db.writableDatabase.beforeWrite = null
        }
        assertEquals(version, repo.cloud.connectionVersion)
        assertEquals("one", db.getState("cloud_member"))
        assertEquals("", db.getState("cloud_notice_ranges"))
        db.addConflictNotice("第二条", "离线编辑")
        repo.cloud.resetConnection()
        db.putState("cloud_member", "two")
        assertTrue(repo.getConflictNotices().isEmpty())
        db.addConflictNotice("另一个成员", "本机副本")
        assertEquals(listOf("另一个成员"), repo.getConflictNotices().map { it.summary })
        repo.cloud.resetConnection()
        db.putState("cloud_member", "one")
        assertEquals(setOf("第一条", "第二条"), repo.getConflictNotices().map { it.summary }.toSet())
    }

    @Test fun delayedHistoryCannotResurfaceAfterRebinding() = runBlocking {
        val repo = phone()
        val device = CloudDevice("https://example.invalid", "fixture", "one")
        val prefs = CloudSyncScopePrefs(syncHistory = true)
        val song = CloudSong("demo", "one", "旧历史", "测试", "", 1000)
        repo.cloud.syncPlayback(repo, device, prefs, upload = false, connected = { true }) { _, _ ->
            // The device and scope compare equal again by the time this reply arrives.
            repo.cloud.resetConnection()
            repo.db.putState("cloud_member", device.library)
            Sync.saveScopePrefs(repo.db, prefs)
            CoreResult(true, CloudExtrasOutcome(true, 25, history = CloudHistoryExtra(listOf(song), 1)))
        }
        assertTrue(repo.cloud.history.value.isEmpty())
        assertEquals("{}", repo.db.getState("cloud_optional"))
    }

    @Test fun sameTimeAndLabelNeverOverwriteBackupsOrRestorePoints() {
        val old = PersonalBackupSnapshot(createdAtMs = 22, deviceName = "旧")
        val newer = old.copy(deviceName = "新")
        val a = Sync.saveLocalBackup(temp.root, old)
        val b = Sync.saveLocalBackup(temp.root, newer)
        assertEquals(old, Sync.parseBackupSnapshot(a.readText()))
        assertEquals(newer, Sync.parseBackupSnapshot(b.readText()))
        val before = Sync.createLocalRestorePoint(temp.root, a.readText(), nowMs = 99)
        val after = Sync.createLocalRestorePoint(temp.root, b.readText(), nowMs = 99)
        assertEquals(a.readText(), before.readText())
        assertEquals(b.readText(), after.readText())
        assertEquals(4, Sync.listLocalBackups(temp.root).size)
    }

    @Test fun noRestoreWithBrokenScopeOrUnwritableBackupDirectory() {
        val current = PersonalBackupSnapshot(createdAtMs = 42)
        val json = Sync.serializeBackupSnapshot(current)
        val invalid = JSONObject(json).put("syncScope", JSONObject.NULL).toString()
        var applied = false
        assertFalse(Sync.restoreWithRollback(temp.root, current, invalid) { _, _ -> applied = true }.ok)
        val blocked = temp.newFile("backups")
        assertFalse(Sync.restoreWithRollback(temp.root, current, json) { _, _ -> applied = true }.ok)
        assertTrue(blocked.isFile)
        assertFalse(applied)
    }
}
