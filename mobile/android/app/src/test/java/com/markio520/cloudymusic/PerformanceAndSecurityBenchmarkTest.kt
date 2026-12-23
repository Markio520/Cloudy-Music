package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.audio.SafeTagFileWriter
import com.markio520.cloudymusic.data.audio.TrackTagOverride
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.local.LibraryManager
import com.markio520.cloudymusic.data.local.LibrarySortField
import com.markio520.cloudymusic.data.local.CategorySortFilterPrefs
import com.markio520.cloudymusic.data.audio.TagWriteStatus
import com.markio520.cloudymusic.data.recommend.RecommendationEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.system.SystemShareAndShortcuts
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import kotlin.system.measureTimeMillis

/**
 * F01 (Performance benchmark across 0 / 100 / 1,000 / 10,000 / 50,000 synthetic tracks)
 * and F03 (Security & privacy invariant regression suite).
 */
class PerformanceAndSecurityBenchmarkTest {

    private fun synthesizeTracks(count: Int): List<TrackItem> {
        val artists = arrayOf("周杰伦", "陈奕迅", "林俊杰", "王菲", "邓紫棋", "毛不易", "Beyond", "Coldplay", "RADWIMPS", "Aimer")
        val albums = arrayOf("叶惠美", "七里香", "范特西", "认了吧", "江南", "寓言", "平凡的一天", "海阔天空", "Parachutes", "Dawn")
        val formats = arrayOf("FLAC", "WAV", "MP3", "M4A", "OGG", "OPUS")
        return List(count) { i ->
            val artist = artists[i % artists.size]
            val album = albums[(i / 3) % albums.size]
            val format = formats[i % formats.size]
            val sampleRate = when {
                format == "FLAC" && i % 5 == 0 -> 96_000
                format == "FLAC" || format == "WAV" -> 44_100
                else -> 44_100
            }
            TrackItem(
                identityKey = "local:ms:$i",
                sourceId = "local",
                sourceKey = "ms:$i",
                title = "晴天测试曲目 $i",
                artist = artist,
                album = album,
                durationMs = 180_000L + (i % 120) * 1000L,
                uri = "content://media/external/audio/media/$i",
                format = format,
                bitrateKbps = if (format == "FLAC") 1050 else 320,
                sampleRateHz = sampleRate,
                addedAt = 1_700_000_000_000L + i * 1000L,
            )
        }
    }

    @Test
    fun f01_realScalePerformanceBenchmark() {
        val sizes = listOf(0, 100, 1_000, 10_000, 50_000)
        val report = StringBuilder()
        report.appendLine("=== Cloudy Android F01 Real Scale Performance Benchmark (JVM) ===")
        report.appendLine("Scale | Gen(ms) | Sort(ms) | Search(ms) | SmartList(ms) | Recommend(ms) | HeapUsed(MB)")
        report.appendLine("------|---------|----------|------------|---------------|---------------|-------------")

        val rt = Runtime.getRuntime()
        for (size in sizes) {
            lateinit var tracks: List<TrackItem>
            val genMs = measureTimeMillis { tracks = synthesizeTracks(size) }
            val sortMs = measureTimeMillis {
                LibraryManager.sortAndFilterTracks(tracks, CategorySortFilterPrefs(LibrarySortField.TITLE, true))
            }
            val ctx = DiscoveryContext(
                tracks = tracks,
                favoriteIds = tracks.take(minOf(size, 50)).map { it.identityKey }.toSet(),
            )
            val searchMs = measureTimeMillis {
                val res = SmartDiscoveryEngine.searchEnhanced("zjl 晴天", ctx)
                if (size >= 100) assertTrue("Expected pinyin search hits at scale=$size", res.tracks.isNotEmpty())
            }
            val smartMs = measureTimeMillis {
                SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.LOSSLESS, ctx)
                SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.HI_RES, ctx)
            }
            val recMs = measureTimeMillis {
                val recs = RecommendationEngine.generateDailyRecommendations(
                    allTracks = tracks,
                    favoriteKeys = ctx.favoriteIds,
                    playStats = emptyMap(),
                    prefs = RecommendationPreferences(),
                    dateKey = "2026-12-23",
                    limit = 20,
                )
                assertTrue(recs.size <= minOf(size, 20))
            }
            val heapMb = (rt.totalMemory() - rt.freeMemory()) / (1024.0 * 1024.0)
            val line = String.format(
                "%5d | %7d | %8d | %10d | %13d | %13d | %10.1f",
                size, genMs, sortMs, searchMs, smartMs, recMs, heapMb,
            )
            report.appendLine(line)
            if (size == 10_000) {
                assertTrue("10k sort took too long: ${sortMs}ms", sortMs < 5_000L)
                assertTrue("10k search took too long: ${searchMs}ms", searchMs < 5_000L)
            }
        }
        val text = report.toString()
        println(text)
        // Best-effort persist benchmark evidence if running inside repo tree
        val outDir = File("../../../build/tests/android-round3-20261223").takeIf {
            File("../../../AGENTS.md").exists()
        }
        if (outDir != null) {
            outDir.mkdirs()
            File(outDir, "perf-benchmark.txt").writeText(text, Charsets.UTF_8)
        }
    }

    @Test
    fun f03_securityAndPrivacyInvariantsHold() {
        // 1. Default sync scope keeps non-essential items OFF.
        val defaultScope = CloudSyncScopePrefs()
        assertTrue(defaultScope.syncFavorites)
        assertTrue(defaultScope.syncPlaylists)
        assertFalse(defaultScope.syncHistory)
        assertFalse(defaultScope.syncProgress)
        assertFalse(defaultScope.syncQueue)
        assertFalse(defaultScope.syncLyricOffsets)
        assertFalse(defaultScope.syncSources)
        assertFalse(defaultScope.syncPreferences)

        // 2. Floating lyrics never defaults to enabled (no unsolicited overlay permission request).
        assertFalse(FloatingLyricsConfig().enabled)

        // 3. Cross-device continuation strips local paths & URLs.
        val localTrack = TrackItem(
            identityKey = "local:ms:77",
            sourceId = "local",
            sourceKey = "C:\\Users\\secret\\song.flac",
            title = "Secret",
            artist = "Artist",
            uri = "file:///storage/emulated/0/Music/secret.flac",
        )
        val cloudSong = CloudSyncCoordinator.sanitizeSongForCloud(localTrack)
        assertFalse(cloudSong.key.contains(":\\"))
        assertFalse(cloudSong.key.contains("://"))

        // 4. Backup validator rejects leaked credentials or local paths.
        val leakedJson = """{"version":1,"token":"super-secret-device-token","path":"C:\\Users\\a\\b.flac"}"""
        assertFalse(CloudSyncCoordinator.validateBackupClean(leakedJson).isClean)

        // 5. System share rejects online unlicensed tracks & pending placeholders.
        val onlineTrack = TrackItem(
            identityKey = "src:demo:1",
            sourceId = "demo",
            sourceKey = "1",
            title = "Online Only",
            artist = "Singer",
            uri = "https://example.com/stream.mp3",
        )
        assertFalse(SystemShareAndShortcuts.canShareAudioFile(onlineTrack))
        val pendingTrack = TrackItem(
            identityKey = "import:missing-1",
            sourceId = "import",
            sourceKey = "missing-1",
            title = "Missing",
            artist = "Unknown",
            uri = "",
        )
        assertFalse(SystemShareAndShortcuts.canShareAudioFile(pendingTrack))

        // 6. Tag file writer rejects write-back without explicit authorization or on content:// URI.
        val override = TrackTagOverride(identityKey = "local:ms:1", title = "Edited")
        val noAuth = SafeTagFileWriter.writeTagsSafely(
            uriOrPath = "file:///tmp/test.flac",
            override = override,
            userAuthorizedWriteBack = false,
        )
        assertTrue(noAuth.status == TagWriteStatus.SAVED_INTERNAL_ONLY)
        val contentUriRes = SafeTagFileWriter.writeTagsSafely(
            uriOrPath = "content://media/external/audio/media/1",
            override = override,
            userAuthorizedWriteBack = true,
        )
        assertTrue(contentUriRes.status == TagWriteStatus.UNSUPPORTED_FORMAT)
    }
}
