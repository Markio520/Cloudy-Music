package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.*
import org.junit.Test

class CloudSyncIntegrationTest {
    @Test fun disabledCategoriesDoNotConsumeEachOthersHistory() {
        val prefs = CloudSyncScopePrefs(syncFavorites = false)
        assertFalse(prefs.includesList("likes"))
        assertTrue(prefs.includesList("playlist"))
        val cursors = LibraryCursors(3, 22)
        assertEquals(22L, cursors.start(prefs))
        assertEquals(3L, cursors.start(prefs.copy(syncFavorites = true)))
        assertEquals(22L, cursors.forList("playlist"))
        assertEquals(3L, cursors.forList("likes"))
    }

    @Test fun previewCountsCurrentMembershipAcrossReplayAndDeletion() {
        val counts = PreviewCounts()
        val song = CloudSong("catalog", "x", "A", "", "", 1000)
        val add = CloudChange("1", "add", "likes", song = song)
        counts.apply(add)
        counts.apply(add)
        counts.apply(add.copy(song = song.copy(source = "other")))
        counts.apply(add.copy(kind = "remove"))
        counts.apply(CloudChange("2", "create", "a"))
        counts.apply(CloudChange("3", "create", "b"))
        counts.apply(CloudChange("4", "delete", "a"))
        assertEquals(setOf("other" to "x"), counts.favorites)
        assertEquals(setOf("b"), counts.playlists)
    }

    @Test fun portableProfileUsesWindowsEnumsAndPreservesUnselectedFields() {
        val mobile = PersonalBackupPreferences(appearance = "DARK", stageStyle = "SCENE").toCloudProfilePreferences()
        assertEquals("dark", mobile.appearance)
        assertEquals("", mobile.motion)
        val src = CloudProfileSource("signed", "a".repeat(64), true, listOf(CloudProfileChild("child", false)))
        val remote = CloudProfile(4, CloudProfilePreferences("light", "lite", glassPanels = true), listOf(src))
        val merged = mergeProfile(remote, CloudProfile(preferences = mobile))
        assertEquals(4L, merged.version)
        assertEquals(remote.sources, merged.sources)
        assertEquals("lite", merged.preferences?.motion)
        assertTrue(merged.preferences!!.glassPanels)
        assertEquals("dark", merged.preferences?.appearance)
        assertEquals(remote, mergeProfile(remote, CloudProfile(sources = listOf(src.copy(enabled = false, fingerprint = "b".repeat(64))))))
        assertEquals(listOf(src.copy(enabled = false)), mergeProfile(remote, CloudProfile(
            sources = listOf(src.copy(enabled = false, children = emptyList())),
        )).sources)
    }

    @Test fun lookAndLyricsComeBackFromTheCloudAsTheyWere() {
        for (surface in SurfaceMaterial.entries) for (mode in LyricDisplayMode.entries) {
            val mine = PersonalBackupPreferences(surfaceMaterial = surface.name, lyricDisplayMode = mode.name,
                lyricTrans = mode == LyricDisplayMode.BILINGUAL || mode == LyricDisplayMode.TRANSLATION)
            val other = mine.copy(appearance = "DARK", surfaceMaterial = "SOLID", lyricDisplayMode = "", lyricTrans = false)
            assertEquals(mine, other.withCloud(mine.toCloudProfilePreferences()))
        }
        // What only a computer has stays as it was there.
        val computer = CloudProfilePreferences("light", "lite", globalGlass = true, lyricBlur = false)
        val merged = mergeProfile(CloudProfile(3, computer), CloudProfile(preferences = PersonalBackupPreferences().toCloudProfilePreferences()))
        assertEquals("lite", merged.preferences?.motion)
        assertTrue(merged.preferences!!.globalGlass)
        assertFalse(merged.preferences!!.lyricBlur)
        // Its own switches of single sources travel too.
        val pack = CloudProfileSource("signed", "a".repeat(64), true, listOf(CloudProfileChild("x", true), CloudProfileChild("y", true)))
        val off = pack.copy(children = listOf(CloudProfileChild("x", true), CloudProfileChild("y", false)))
        assertEquals(listOf(off), mergeProfile(CloudProfile(sources = listOf(pack)), CloudProfile(sources = listOf(off))).sources)
    }

    @Test fun localIdCollisionsNeverAutoplayOrMatchUnplayableRows() {
        val incoming = CloudProgressExtra(CloudSong("local", "ms:7", "Song", "Singer", "", 40000),
            12000L, 1_700_000_000L, "Windows")
        val wrong = TrackItem("local:ms:7", "Another", "Singer", uri = "content://test/7", sourceKey = "ms:7")
        val absent = wrong.copy(title = "Song", uri = "")
        val missing = CloudSyncCoordinator.resolveRemoteContinuation(incoming, null, listOf(wrong, absent))!!
        assertTrue(missing.needsRematch)
        assertFalse(missing.autoStartPlayback)
        assertEquals(1_700_000_000_000L, missing.updatedAtMs)
        assertEquals("local\u0000ms:7", incoming.song.portableId())
    }

    @Test fun localBackupsPreserveRomanLyricsAndRejectUnknownVersions() {
        val prefs = PersonalBackupPreferences(lyricDisplayMode = "ROMAN", fadeOnPlayPause = false)
        val target = CloudSyncCoordinator.createBackupSnapshot(prefs, CloudSyncScopePrefs())
        val json = CloudSyncCoordinator.serializeBackupSnapshot(target)
        assertEquals(prefs, CloudSyncCoordinator.parseBackupSnapshot(json).preferences)
        assertTrue(runCatching { CloudSyncCoordinator.parseBackupSnapshot("""{"schemaVersion":999}""") }.isFailure)
    }
}
