package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.cloud.BackupList
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator as Sync
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.data.cloud.PortableSourceRef
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PolishMainRestoreScopeTest {
    @get:Rule val storage = TemporaryFolder()
    private val current = PersonalBackupSnapshot(1, 1100, portableSources = listOf(
        PortableSourceRef("one", "first", true), PortableSourceRef("two", "second", true),
    ))
    private val target = PersonalBackupSnapshot(1, 2200)
    private val mediaOnly = BackupRestoreScope(restorePreferences = false, restoreSyncScope = false)

    @Test fun missingGroupsNeverWriteARestorePointOrApply() {
        var calls = 0
        for (backup in listOf(target, target.copy(library = emptyList()), target.copy(library = listOf(BackupList("likes", "收藏"))))) {
            val result = Sync.restoreWithRollback(storage.root, current, Sync.serializeBackupSnapshot(backup), mediaOnly) { _, _ -> calls++ }
            assertFalse(result.ok)
            assertNull(result.rollbackFile)
        }
        assertEquals(0, calls)
        assertTrue(storage.root.listFiles().orEmpty().isEmpty())
    }

    @Test fun missingOrMismatchedSourcesDoNotReportASuccessfulRestore() {
        val missing = listOf(PortableSourceRef("one", "other", false), PortableSourceRef("third", "second", false))
        val json = Sync.serializeBackupSnapshot(target.copy(portableSources = missing))
        var calls = 0
        val result = Sync.restoreWithRollback(storage.root, current, json, mediaOnly) { _, _ -> calls++ }
        assertFalse(result.ok)
        assertTrue(result.error.contains("音源"))
        assertNull(result.rollbackFile)
        assertEquals(0, calls)
    }

    @Test fun userCreatedPlaylistWithNoSongsIsStillRestorable() {
        val playlist = BackupList("walk", "散步")
        val json = Sync.serializeBackupSnapshot(target.copy(library = listOf(playlist)))
        val applied = mutableListOf<BackupRestoreScope>()
        val result = Sync.restoreWithRollback(storage.root, current, json, mediaOnly) { _, scope -> applied += scope }
        assertTrue(result.ok)
        assertEquals(listOf(mediaOnly.copy(restoreSources = false)), applied)
        assertTrue(result.rollbackFile!!.isFile)
    }

    @Test fun anApplicationFailureCannotRollbackGroupsOutsideThePreview() {
        val scopeLog = mutableListOf<BackupRestoreScope>()
        val result = Sync.restoreWithRollback(storage.root, current, Sync.serializeBackupSnapshot(target)) { snapshot, scope ->
            scopeLog += scope
            if (snapshot.createdAtMs == target.createdAtMs) error("写入中断")
        }
        assertFalse(result.ok)
        assertTrue(result.error.contains("已自动回滚"))
        assertEquals(List(2) { BackupRestoreScope(restoreLibrary = false, restoreSources = false) }, scopeLog)
    }

    @Test fun explicitlyClearedGroupsNeverInvokeTheWriter() {
        val scope = BackupRestoreScope(false, false, false, false)
        var writes = 0
        val result = Sync.restoreWithRollback(storage.root, current, Sync.serializeBackupSnapshot(current), scope) { _, _ -> writes++ }
        assertFalse(result.ok)
        assertNull(result.rollbackFile)
        assertEquals(0, writes)
    }

    @Test fun partialSuccessCountsUnmatchedPackagesOnlyWhenSelected() {
        val source = PortableSourceRef("sample", "a".repeat(64), true)
        val other = PortableSourceRef("other", "b".repeat(64), true)
        val before = current.copy(portableSources = listOf(source, other))
        val changed = source.copy(enabled = false)
        val foreign = other.copy(fingerprint = "c".repeat(64), enabled = false)
        val json = Sync.serializeBackupSnapshot(target.copy(portableSources = listOf(changed, foreign)))
        val applied = mutableListOf<PortableSourceRef>()
        val result = Sync.restoreWithRollback(storage.root, before, json, mediaOnly) { snapshot, scope ->
            if (scope.restoreSources) applied += snapshot.portableSources
        }
        assertTrue(result.ok)
        assertEquals(1, result.skippedSources)
        assertEquals(listOf(changed), applied)
        assertEquals(before, Sync.parseBackupSnapshot(result.rollbackFile!!.readText()))
        val prefs = Sync.restoreWithRollback(storage.root, before, json, BackupRestoreScope(restoreSources = false)) { _, scope ->
            if (scope.restoreSources) error("unexpected source write")
        }
        assertTrue(prefs.ok)
        assertEquals(0, prefs.skippedSources)
    }

    @Test fun mixedIdentitiesApplyAndRollbackOnlyTheMatchingSource() {
        val changed = PortableSourceRef("one", "first", false)
        val json = Sync.serializeBackupSnapshot(target.copy(portableSources = listOf(changed, PortableSourceRef("two", "different", false))))
        val writes = mutableListOf<List<PortableSourceRef>>()
        val result = Sync.restoreWithRollback(storage.root, current, json, mediaOnly) { snapshot, _ ->
            writes += snapshot.portableSources
            if (snapshot.createdAtMs == target.createdAtMs) error("写入中断")
        }
        assertFalse(result.ok)
        assertEquals(listOf(listOf(changed), listOf(current.portableSources.first())), writes)
        assertEquals(current, Sync.parseBackupSnapshot(result.rollbackFile!!.readText()))
    }
}
