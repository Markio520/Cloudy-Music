package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import android.database.sqlite.SQLiteException
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Sync
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import java.io.File
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishCloudCommitTest {
    @get:Rule val temp = TemporaryFolder()

    private fun phone(): CloudyRepository {
        val root = temp.newFolder()
        return CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String) = File(root, name)
            override fun getFilesDir() = root
            override fun getApplicationContext(): Context = this
        })
    }

    @Test fun commitFailureKeepsHistoryAndPendingContinuationUntilRetry() {
        val repo = phone()
        val db = repo.db
        try {
            val session = repo.cloud
            val song = CloudSong("demo", "a", "暂停的歌", "测试", "", 15_000)
            val offer = RemoteContinuationInfo(song, 3400, 1, "临时手机", listOf(song), 0, null)
            session.history.value = listOf(song)
            session.continuation.value = offer
            val version = session.connectionVersion
            val prefs = CloudSyncScopePrefs(syncHistory = true, syncQueue = true)
            Sync.saveScopePrefs(db, prefs)
            Sync.markFirstConnectConfirmed(db.asKeyValueStore())
            db.putState("cloud_member", "member-one")
            db.setSyncCursor(27)
            val sql = db.writableDatabase
            // A deferred constraint lets every write succeed, but rejects COMMIT itself.
            sql.execSQL("PRAGMA foreign_keys=ON")
            sql.execSQL("CREATE TEMP TABLE probe_parent(id INTEGER PRIMARY KEY)")
            sql.execSQL("CREATE TEMP TABLE probe_child(id INTEGER REFERENCES probe_parent(id) DEFERRABLE INITIALLY DEFERRED)")
            sql.execSQL("""CREATE TEMP TRIGGER fail_binding AFTER INSERT ON main.kv_state
                WHEN NEW.k = 'cloud_bound_at' BEGIN INSERT INTO probe_child VALUES(1); END""")
            val failure = runCatching { session.resetConnection() }.exceptionOrNull()
            assertTrue(failure is SQLiteException)
            assertEquals("COMMIT", sql.statements.last())
            // The sqlite3 test adapter leaves a rejected transaction open.
            sql.execSQL("ROLLBACK")
            assertEquals("member-one", db.getState("cloud_member"))
            assertEquals(27L, db.getSyncCursor())
            assertEquals(prefs, Sync.loadScopePrefs(db))
            assertTrue(session.confirmed)
            assertEquals(version, session.connectionVersion)
            assertEquals(listOf(song), session.history.value)
            assertSame(offer, session.continuation.value)
            sql.execSQL("DROP TRIGGER fail_binding")
            session.resetConnection()
            assertEquals(version + 1, session.connectionVersion)
            assertTrue(session.history.value.isEmpty())
            assertNull(session.continuation.value)
            assertFalse(session.confirmed)
            assertEquals(0L, db.getSyncCursor())
        } finally {
            db.close()
        }
    }

    @Test fun scopeWriteFailureCannotDismissTheOldMembersPendingOffer() {
        val repo = phone()
        val db = repo.db
        try {
            val session = repo.cloud
            val song = CloudSong("demo", "b", "测试", "歌手", "", 9000)
            val offer = RemoteContinuationInfo(song, 2400, 1, "平板", listOf(song), 0, null)
            session.history.value = listOf(song)
            session.continuation.value = offer
            val prefs = CloudSyncScopePrefs(syncHistory = true, syncProgress = true)
            Sync.saveScopePrefs(db, prefs)
            db.writableDatabase.beforeWrite = { sql ->
                if (Sync.KEY_SYNC_SCOPE_PREFS in sql) throw SQLiteException("disk full")
            }
            val next = CloudSyncScopePrefs()
            val failure = runCatching { session.updateScope(next, session.connectionVersion) }.exceptionOrNull()
            db.writableDatabase.beforeWrite = null
            assertTrue(failure is SQLiteException)
            assertEquals(prefs, Sync.loadScopePrefs(db))
            assertEquals(listOf(song), session.history.value)
            assertSame(offer, session.continuation.value)
            session.updateScope(next, session.connectionVersion)
            assertEquals(next, Sync.loadScopePrefs(db))
            assertTrue(session.history.value.isEmpty())
            assertNull(session.continuation.value)
        } finally {
            db.close()
        }
    }

    @Test fun failedRestoreAndFailedRollbackKeepTheRecoveryPointAndReportBothFailures() {
        val original = PersonalBackupSnapshot(createdAtMs = 10, deviceName = "原配置")
        val target = original.copy(createdAtMs = 20, deviceName = "目标配置")
        val attempted = mutableListOf<PersonalBackupSnapshot>()
        val result = Sync.restoreWithRollback(temp.root, original, Sync.serializeBackupSnapshot(target)) { snapshot, _ ->
            attempted += snapshot
            error("write failed")
        }
        assertEquals(listOf(target, original), attempted)
        assertFalse(result.ok)
        assertNull(result.restoredSnapshot)
        assertFalse(result.error.contains("已自动回滚"))
        assertTrue(result.error.contains("回滚失败"))
        assertTrue(result.error.contains("恢复点"))
        assertEquals(original, Sync.parseBackupSnapshot(requireNotNull(result.rollbackFile).readText()))
    }

    @Test fun successfulRollbackIsStillReportedWhenOnlyTheTargetFails() {
        val original = PersonalBackupSnapshot(createdAtMs = 10)
        val target = original.copy(createdAtMs = 20)
        var active = original
        val result = Sync.restoreWithRollback(temp.root, original, Sync.serializeBackupSnapshot(target)) { snapshot, _ ->
            active = snapshot
            if (snapshot == target) error("target write interrupted")
        }
        assertFalse(result.ok)
        assertTrue(result.error.contains("已自动回滚"))
        assertEquals(original, active)
    }
}
