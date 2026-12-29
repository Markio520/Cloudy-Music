package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.CloudProgressExtra
import com.markio520.cloudymusic.core.CloudQueueExtra
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.data.cloud.AutoSyncStatus
import com.markio520.cloudymusic.data.cloud.BackupList
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.ConflictCopyRecord
import com.markio520.cloudymusic.data.cloud.PersonalBackupPreferences
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.data.local.KeyValueStore
import com.markio520.cloudymusic.model.InstalledSourcePack
import com.markio520.cloudymusic.model.TrackItem
import java.io.File
import java.nio.file.Files
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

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
    fun aNetworkThatIsBackEndsTheWaitButNotForWhatNeedsTheUser() {
        val waiting = AutoSyncStatus(consecutiveFailures = 9, nextRetryAtMs = 2_000_000L, errorCode = "error")
        val back = CloudSyncCoordinator.afterReconnect(waiting, nowMs = 100_000L)
        assertEquals(103_000L, back.nextRetryAtMs)
        // The next failure starts from a short wait again.
        assertEquals(110_000L, CloudSyncCoordinator.recordSyncFailure(back, "断开", "error", 100_000L).nextRetryAtMs)

        for (code in listOf("unauthorized", "credential_error", "cursor_rollback", "unsupported")) {
            val stopped = waiting.copy(errorCode = code)
            assertTrue(code, stopped.isStopped)
            assertEquals(stopped, CloudSyncCoordinator.afterReconnect(stopped, 100_000L))
        }
        // Full storage keeps its slow retry.
        val full = waiting.copy(errorCode = "storage_full")
        assertFalse(full.isStopped)
        assertEquals(full, CloudSyncCoordinator.afterReconnect(full, 100_000L))
        assertEquals(AutoSyncStatus(), CloudSyncCoordinator.afterReconnect(AutoSyncStatus(), 100_000L))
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
                enabled = true,
                childrenJson = """[{"id":"child","enabled":true,"cookie":"SESSION=xyz"}]""",
            ),
        )
        val snapshot = CloudSyncCoordinator.createBackupSnapshot(
            preferences = PersonalBackupPreferences(appearance = "DARK", accentPreset = "BLUE"),
            syncScope = CloudSyncScopePrefs(syncFavorites = true, syncHistory = false),
            installedSources = sources,
            deviceName = "Pixel 9",
            library = listOf(BackupList("likes", "我喜欢的音乐", songs = listOf(
                CloudSong("local", "a", "Back / In Black", "AC/DC", "file://not a path", 1000L),
            ))),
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
    fun exportedBackupPreviewsWithoutWritingAndRejectsUnsafeOrBrokenInput() = withTempDir { dir ->
        val original = PersonalBackupSnapshot(createdAtMs = 1_700_000_000_000L, library = listOf(BackupList("one", "歌单")))
        val sync = CloudSyncCoordinator
        sync.saveLocalBackup(dir, original)
        val entry = sync.listLocalBackups(dir).single()
        val exported = sync.exportLocalBackup(dir, entry)
        assertEquals(original, sync.readExternalBackup(exported.byteInputStream()))
        for (bad in listOf(
            "$exported trailing",
            exported.replaceFirst("{", """{"token":"bad","""),
            exported.replace("\"schemaVersion\":1", "\"schemaVersion\":999"),
            exported.replace("\"swipeToSkip\":true", "\"swipeToSkip\":1"),
            exported.replace("\"library\":[", "\"library\":false,\"ignored\":["),
        )) {
            assertTrue(runCatching { sync.readExternalBackup(bad.byteInputStream()) }.isFailure)
        }
        assertEquals(listOf(entry), sync.listLocalBackups(dir))
    }

    @Test
    fun retentionIncludesAutomaticPointsAndDeleteTargetsOneLocalFile() = withTempDir { dir ->
        val sync = CloudSyncCoordinator
        val files = (1L..12L).map { number ->
            val stamp = 1_700_000_000_000L + number * 2_000L
            val data = PersonalBackupSnapshot(createdAtMs = stamp)
            val file = if (number % 2L == 1L) sync.saveLocalBackup(dir, data) else {
                sync.createLocalRestorePoint(dir, sync.serializeBackupSnapshot(data), nowMs = stamp)
            }
            assertTrue(file.setLastModified(stamp))
            file
        }
        val entries = sync.listLocalBackups(dir)
        assertEquals(files.takeLast(10).reversed().map { it.name }, entries.map { it.fileName })
        val outside = File(dir, "outside.json").apply { writeText("unrelated") }
        val fake = entries.first().copy(filePath = outside.absolutePath, fileName = "../outside.json", sizeBytes = outside.length())
        assertTrue(runCatching { sync.deleteLocalBackup(dir, fake) }.isFailure)
        assertEquals("unrelated", outside.readText())
        assertTrue(sync.deleteLocalBackup(dir, entries[5]))
        assertEquals(entries - entries[5], sync.listLocalBackups(dir))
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
