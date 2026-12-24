package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.CloudProgressExtra
import com.markio520.cloudymusic.core.CloudQueueExtra
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.cloud.AutoSyncScheduler
import com.markio520.cloudymusic.data.cloud.AutoSyncStatus
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.data.cloud.PersonalBackupPreferences
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.nio.file.Files
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class CloudSyncCoordinatorTest {

    private class InMemoryKvStore : KeyValueStore {
        private val map = mutableMapOf<String, String>()
        override fun get(key: String, default: String): String = map[key] ?: default
        override fun put(key: String, value: String) {
            map[key] = value
        }
    }

    private fun withTempDir(block: (File) -> Unit) {
        val dir = Files.createTempDirectory("cloudy_sync_test").toFile()
        try {
            block(dir)
        } finally {
            dir.deleteRecursively()
        }
    }

    // =========================================================================
    // C01: Sync Scope Privacy Defaults & Persistence
    // =========================================================================

    @Test
    fun syncScopePrefs_hasPrivacyFirstDefaultsAndRoundTrips() {
        val defaults = CloudSyncScopePrefs()
        assertTrue(defaults.syncFavorites)
        assertTrue(defaults.syncPlaylists)
        assertTrue(defaults.syncPlaylistOrder)
        assertFalse(defaults.syncHistory)
        assertFalse(defaults.syncProgress)
        assertFalse(defaults.syncQueue)
        assertFalse(defaults.syncLyricOffsets)
        assertFalse(defaults.syncSources)
        assertFalse(defaults.syncPreferences)
        assertTrue(defaults.autoSyncEnabled)
        assertFalse(defaults.wifiOnlySync)

        val store = InMemoryKvStore()
        assertEquals(defaults, CloudSyncCoordinator.loadScopePrefs(store))

        val customized = defaults.copy(
            syncHistory = true,
            syncProgress = true,
            wifiOnlySync = true,
            syncPreferences = true,
        )
        CloudSyncCoordinator.saveScopePrefs(store, customized)
        assertEquals(customized, CloudSyncCoordinator.loadScopePrefs(store))
    }

    // =========================================================================
    // C02: First-Connect Preview & Local Restore Point
    // =========================================================================

    @Test
    fun firstConnectPreview_buildsSummaryAndCreatesRestorePointFile() = withTempDir { tempDir ->
        val preview = CloudSyncCoordinator.buildFirstConnectPreview(
            localFavoritesCount = 12,
            cloudFavoritesCount = 18,
            localPlaylistsCount = 3,
            cloudPlaylistsCount = 5,
            localTracksCount = 240,
            cloudHistoryCount = 30,
        )
        assertEquals(12, preview.localFavoritesCount)
        assertEquals(18, preview.cloudFavoritesCount)
        assertEquals(3, preview.localPlaylistsCount)
        assertEquals(5, preview.cloudPlaylistsCount)
        assertTrue(preview.mergeHint.contains("恢复点"))

        val snapshotJson = """{"schemaVersion":1,"createdAtMs":1700000000000,"favoritesCount":12}"""
        val file = CloudSyncCoordinator.createLocalRestorePoint(
            filesDir = tempDir,
            snapshotJson = snapshotJson,
            label = "first_connect",
            nowMs = 1_700_000_000_000L,
        )
        assertTrue(file.isFile)
        assertEquals("backups", file.parentFile?.name)
        assertEquals(snapshotJson, file.readText(Charsets.UTF_8))
    }

    // =========================================================================
    // C03: Exponential Backoff, Status Recovery Hints & Coalescing Scheduler
    // =========================================================================

    @Test
    fun computeBackoffMs_growsExponentiallyAndCapsAtThirtyMinutes() {
        assertEquals(0L, CloudSyncCoordinator.computeBackoffMs(0))
        assertEquals(0L, CloudSyncCoordinator.computeBackoffMs(-2))
        assertEquals(5_000L, CloudSyncCoordinator.computeBackoffMs(1))
        assertEquals(10_000L, CloudSyncCoordinator.computeBackoffMs(2))
        assertEquals(20_000L, CloudSyncCoordinator.computeBackoffMs(3))
        assertEquals(40_000L, CloudSyncCoordinator.computeBackoffMs(4))
        assertEquals(1_800_000L, CloudSyncCoordinator.computeBackoffMs(20))
    }

    @Test
    fun autoSyncStatus_recordsFailuresRecoveryHintAndResetsOnSuccess() {
        val base = AutoSyncStatus(pendingCount = 3)
        val failed = CloudSyncCoordinator.recordSyncFailure(
            status = base,
            errorMessage = "network timeout",
            errorCode = "network_error",
            nowMs = 10_000L,
        )
        assertEquals(1, failed.consecutiveFailures)
        assertEquals(15_000L, failed.nextRetryAtMs)
        assertTrue(failed.recoveryHint.contains("网络"))

        val recovered = CloudSyncCoordinator.recordSyncSuccess(failed, nowMs = 20_000L)
        assertEquals(0, recovered.consecutiveFailures)
        assertEquals(0, recovered.pendingCount)
        assertEquals(0L, recovered.nextRetryAtMs)
        assertEquals("", recovered.lastError)
        assertEquals(20_000L, recovered.lastSyncAtMs)
    }

    @Test
    fun autoSyncScheduler_coalescesCommitsAndRespectsWifiOnly() = runTest {
        var syncRuns = 0
        var now = 100_000L
        val scheduler = AutoSyncScheduler(
            debounceMs = 1_000L,
            clock = { now },
            onTriggerSync = {
                syncRuns += 1
                true
            },
        )
        scheduler.scopePrefs = CloudSyncScopePrefs(autoSyncEnabled = true, wifiOnlySync = true)

        // Cellular network must not trigger sync when wifiOnlySync is enabled.
        scheduler.scheduleDebouncedCommit(this, isWifi = false, pendingDelta = 2)
        advanceTimeBy(2_000L)
        advanceUntilIdle()
        assertEquals(0, syncRuns)
        assertEquals(2, scheduler.status.pendingCount)

        // Multiple rapid edits on Wi-Fi coalesce into a single sync call.
        scheduler.scheduleDebouncedCommit(this, isWifi = true, pendingDelta = 1)
        scheduler.scheduleDebouncedCommit(this, isWifi = true, pendingDelta = 1)
        advanceTimeBy(1_500L)
        advanceUntilIdle()
        assertEquals(1, syncRuns)
        assertEquals(0, scheduler.status.pendingCount)

        // Foreground recovery triggers when pending work exists.
        scheduler.status = scheduler.status.copy(pendingCount = 1)
        now += 5_000L
        scheduler.onAppForeground(this, isWifi = true)
        advanceUntilIdle()
        assertEquals(2, syncRuns)
    }

    // =========================================================================
    // C04: Cross-Device Continuation Sanitization & Non-Hijacking Invariant
    // =========================================================================

    @Test
    fun sanitizeSongForCloud_stripsLocalPathsTempUrlsAndCredentials() {
        val localTrack = TrackItem(
            identityKey = "/storage/emulated/0/Music/secret_folder/song.flac",
            title = "晴天",
            artist = "周杰伦",
            album = "叶惠美",
            durationMs = 269_000L,
            uri = "file:///storage/emulated/0/Music/secret_folder/song.flac",
            sourceId = "local",
            sourceKey = "https://cdn.example.com/temp/stream.flac?token=secret123&sig=abc",
        )
        val cloudSong = CloudSyncCoordinator.sanitizeSongForCloud(localTrack)
        assertEquals("local", cloudSong.source)
        assertFalse(cloudSong.key.contains("/storage/"))
        assertFalse(cloudSong.key.contains("https://"))
        assertFalse(cloudSong.key.contains("secret123"))
        assertTrue(cloudSong.key.startsWith("meta:"))
        assertEquals("晴天", cloudSong.title)
        assertEquals("周杰伦", cloudSong.artist)
    }

    @Test
    fun resolveRemoteContinuation_matchesLocalLibraryOrMarksRematchAndNeverAutoPlays() {
        val localTrack = TrackItem(
            identityKey = "local:ms:42",
            title = "夜曲",
            artist = "周杰伦",
            album = "十一月的萧邦",
            durationMs = 226_000L,
            uri = "content://media/external/audio/media/42",
            sourceId = "local",
        )

        // Case 1: Foreign device sent a Windows path as key -> sanitized, matched by metadata to localTrack.
        val foreignProgress = CloudProgressExtra(
            song = CloudSong(
                source = "local",
                key = """C:\Users\Alice\Music\夜曲.flac""",
                title = "夜曲",
                artist = "周杰伦",
                album = "十一月的萧邦",
                duration = 226_000L,
            ),
            positionMs = 64_000L,
            updatedAt = 1_700_000_050_000L,
            deviceName = "Windows 台式机",
        )
        val queue = CloudQueueExtra(
            songs = listOf(foreignProgress.song),
            index = 0,
            positionMs = 64_000L,
            updatedAt = 1_700_000_050_000L,
        )

        val matchedInfo = CloudSyncCoordinator.resolveRemoteContinuation(
            progress = foreignProgress,
            queue = queue,
            localTracks = listOf(localTrack),
        )
        assertNotNull(matchedInfo)
        assertFalse(matchedInfo!!.autoStartPlayback)
        assertFalse(matchedInfo.needsRematch)
        assertEquals("local:ms:42", matchedInfo.matchedLocalTrack?.identityKey)
        assertFalse(matchedInfo.song.key.contains("C:\\"))

        // Case 2: Song not on this device -> matchedLocalTrack is null, never uses foreign path as playable URI.
        val missingInfo = CloudSyncCoordinator.resolveRemoteContinuation(
            progress = foreignProgress,
            queue = queue,
            localTracks = emptyList(),
        )
        assertNotNull(missingInfo)
        assertTrue(missingInfo!!.needsRematch)
        assertNull(missingInfo.matchedLocalTrack)
        assertFalse(missingInfo.autoStartPlayback)
    }

    // =========================================================================
    // C05: Sync Conflict Copy Save & Restore
    // =========================================================================

    @Test
    fun conflictCopy_savesListsRestoresAndDismisses() = withTempDir { tempDir ->
        val store = InMemoryKvStore()
        val record = ConflictCopyRecord(
            id = "conf_01",
            title = "工作歌单冲突",
            summary = "歌单在两台设备同时修改",
            detail = "已保留本地副本与云端版本",
            playlistId = "pl_work",
            localSnapshotJson = """{"name":"工作歌单(本地)","count":10}""",
            remoteSnapshotJson = """{"name":"工作歌单(云端)","count":12}""",
            createdAtMs = 1_700_000_100_000L,
        )

        val savedFile = CloudSyncCoordinator.saveConflictCopy(tempDir, store, record)
        assertTrue(savedFile.isFile)
        assertEquals(1, CloudSyncCoordinator.listConflictCopies(store).size)

        val restoredLocal = CloudSyncCoordinator.restoreConflictCopy(tempDir, store, "conf_01", preferLocal = true)
        assertEquals(record.localSnapshotJson, restoredLocal)
        assertTrue(CloudSyncCoordinator.listConflictCopies(store).first().resolved)

        assertTrue(CloudSyncCoordinator.dismissConflictCopy(tempDir, store, "conf_01"))
        assertTrue(CloudSyncCoordinator.listConflictCopies(store).isEmpty())
    }

    // =========================================================================
    // C06: Personal Backup Zero-Credential Assertion & Rollback Recovery
    // =========================================================================

    @Test
    fun personalBackup_containsZeroSensitiveCredentialsAndRejectsDirtyJson() = withTempDir { tempDir ->
        val sources = listOf(
            InstalledSourcePack(
                id = "official-signed-src",
                name = "示例签名音源",
                version = "1.0.0",
                origin = "https://example.com/source.json?token=should_not_leak",
                fingerprint = "sha256:abcdef1234567890",
                subscription = "https://example.com/sub?password=secret",
                sourcesJson = """[{"cookie":"SESSION=xyz"}]""",
                enabled = true,
            ),
        )
        val snapshot = CloudSyncCoordinator.createBackupSnapshot(
            preferences = PersonalBackupPreferences(appearance = "DARK", accentPreset = "BLUE"),
            syncScope = CloudSyncScopePrefs(syncFavorites = true, syncHistory = false),
            installedSources = sources,
            deviceName = "Pixel 9",
            favoritesCount = 25,
            playlistsCount = 4,
            nowMs = 1_700_000_200_000L,
        )

        val cleanJson = CloudSyncCoordinator.serializeBackupSnapshot(snapshot)
        val cleanValidation = CloudSyncCoordinator.validateBackupClean(cleanJson)
        assertTrue("Expected clean backup but got: ${cleanValidation.violations}", cleanValidation.isClean)
        assertFalse(cleanJson.contains("should_not_leak"))
        assertFalse(cleanJson.contains("SESSION=xyz"))
        assertFalse(cleanJson.contains("password"))

        // Dirty JSON with token / cookie / local path must be rejected.
        val dirtyJson = """
            {
              "schemaVersion": 1,
              "token": "abc123",
              "localPath": "/storage/emulated/0/Music/a.flac",
              "note": "Bearer eyJhbGciOiJIUzI1NiJ9"
            }
        """.trimIndent()
        val dirtyValidation = CloudSyncCoordinator.validateBackupClean(dirtyJson)
        assertFalse(dirtyValidation.isClean)
        assertTrue(dirtyValidation.violations.size >= 3)

        // Save and list local backups.
        val saved = CloudSyncCoordinator.saveLocalBackup(tempDir, snapshot, label = "manual")
        assertTrue(saved.isFile)
        val entries = CloudSyncCoordinator.listLocalBackups(tempDir)
        assertEquals(1, entries.size)
        assertEquals(saved.name, entries.first().fileName)
    }

    @Test
    fun restoreWithRollback_createsRollbackPointAndRevertsOnFailure() = withTempDir { tempDir ->
        val currentSnapshot = CloudSyncCoordinator.createBackupSnapshot(
            preferences = PersonalBackupPreferences(appearance = "LIGHT", accentPreset = "CLASSIC_RED"),
            syncScope = CloudSyncScopePrefs(syncHistory = false),
            deviceName = "Phone A",
            nowMs = 1_700_000_300_000L,
        )
        val targetSnapshot = CloudSyncCoordinator.createBackupSnapshot(
            preferences = PersonalBackupPreferences(appearance = "DARK", accentPreset = "TEAL"),
            syncScope = CloudSyncScopePrefs(syncHistory = true),
            deviceName = "Phone B",
            nowMs = 1_700_000_400_000L,
        )
        val targetJson = CloudSyncCoordinator.serializeBackupSnapshot(targetSnapshot)

        // 1. Failing apply triggers automatic rollback to currentSnapshot.
        var activeAppearance = currentSnapshot.preferences.appearance
        val failedResult = CloudSyncCoordinator.restoreWithRollback(
            filesDir = tempDir,
            currentSnapshot = currentSnapshot,
            targetBackupJson = targetJson,
            scope = BackupRestoreScope(),
            nowMs = 1_700_000_500_000L,
        ) { snap, _ ->
            activeAppearance = snap.preferences.appearance
            if (snap.preferences.appearance == "DARK") {
                throw IllegalStateException("simulated write failure")
            }
        }
        assertFalse(failedResult.ok)
        assertNotNull(failedResult.rollbackFile)
        assertTrue(failedResult.rollbackFile!!.isFile)
        assertEquals("LIGHT", activeAppearance)

        // 2. Successful apply updates state and still keeps a pre-restore rollback file.
        val okResult = CloudSyncCoordinator.restoreWithRollback(
            filesDir = tempDir,
            currentSnapshot = currentSnapshot,
            targetBackupJson = targetJson,
            scope = BackupRestoreScope(),
            nowMs = 1_700_000_600_000L,
        ) { snap, _ ->
            activeAppearance = snap.preferences.appearance
        }
        assertTrue(okResult.ok)
        assertNotNull(okResult.rollbackFile)
        assertTrue(okResult.rollbackFile!!.isFile)
        assertEquals("DARK", activeAppearance)
    }

    @Test
    fun syncHintsSayWhatTheUserCanDo() {
        fun hint(code: String) = CloudSyncCoordinator.buildRecoveryHint(code, "提示")
        assertTrue("管理员" in hint("storage_full"))
        assertTrue("重新开始同步" in hint("cursor_rollback"))
        val stopped = CloudSyncCoordinator.recordSyncFailure(AutoSyncStatus(), "提示", "cursor_rollback")
        assertTrue(AutoSyncStatus.fromJson(stopped.toJson()).needsRestart)
        assertFalse(CloudSyncCoordinator.recordSyncFailure(stopped, "提示", "server_busy").needsRestart)
        assertFalse(CloudSyncCoordinator.recordSyncSuccess(stopped).needsRestart)
        assertFalse("重新登录" in hint("server_busy"))
    }
}
