package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.ResolvedStream
import com.markio520.cloudymusic.data.download.AudioHeaderValidator
import com.markio520.cloudymusic.data.download.CacheDirectoryPolicy
import com.markio520.cloudymusic.data.download.DownloadFileNameHelper
import com.markio520.cloudymusic.data.download.DownloadQuality
import com.markio520.cloudymusic.data.download.DownloadStateCodec
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.EnqueueOutcome
import com.markio520.cloudymusic.data.download.NetworkLosses
import com.markio520.cloudymusic.data.download.downloadedKeys
import com.markio520.cloudymusic.data.download.evaluateBatchEnqueue
import com.markio520.cloudymusic.data.download.evaluateEnqueueCandidate
import com.markio520.cloudymusic.data.download.reserveDownloadJobs
import com.markio520.cloudymusic.data.download.reserveNewDownload
import com.markio520.cloudymusic.data.download.requireSelectedDirectory
import com.markio520.cloudymusic.data.download.validResumeTotal
import com.markio520.cloudymusic.data.download.waitForNetwork
import com.markio520.cloudymusic.data.download.spaceShortage
import com.markio520.cloudymusic.data.download.resumeValidator
import com.markio520.cloudymusic.data.download.hasWholeFile
import com.markio520.cloudymusic.data.download.continuesSameFile
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.withContext
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class DownloadManagerTest {
    @Test
    fun onlyDownloadsWithTheirFileCountAsDownloaded() {
        val tasks = listOf(
            DownloadTask(id = "1", trackIdentityKey = "a", title = "一", artist = "歌手", status = DownloadStatus.COMPLETED),
            DownloadTask(id = "2", trackIdentityKey = "b", title = "二", artist = "歌手", status = DownloadStatus.COMPLETED),
            DownloadTask(id = "3", trackIdentityKey = "c", title = "三", artist = "歌手", status = DownloadStatus.PAUSED),
        )
        assertEquals(setOf("a", "b"), downloadedKeys(tasks, emptySet()))
        assertEquals(setOf("a"), downloadedKeys(tasks, setOf("2")))
        // The new download of a song whose old file is gone counts again.
        assertEquals(setOf("a", "b"), downloadedKeys(tasks + tasks[1].copy(id = "4"), setOf("2")))
    }

    @Test
    fun simultaneousSchedulersReserveEachIdOnlyOnceAndRespectGlobalLimit() = runTest {
        val active = ConcurrentHashMap<String, Job>()
        val started = java.util.concurrent.ConcurrentLinkedQueue<String>()
        val hold = CompletableDeferred<Unit>()
        val queued = (1..8).map { DownloadTask("id$it", "test$it", "synth", "artist") }
        val workers = this
        withContext(Dispatchers.Default) {
            List(40) {
                async {
                    reserveDownloadJobs(workers, active, queued, {}) { id ->
                        started.add(id)
                        hold.await()
                    }
                }
            }.awaitAll()
        }
        testScheduler.runCurrent()
        assertEquals(2, active.size)
        assertEquals(listOf("id1", "id2"), started.toList())
        val jobs = active.values.toList()
        hold.complete(Unit)
        jobs.joinAll()
        assertTrue(active.isEmpty())
    }

    @Test
    fun lostNetworkPreservesPartButDiscardsTransientUrlAndRejectsWrongRange() {
        val active = DownloadTask("id", "key", "song", "artist", status = DownloadStatus.DOWNLOADING,
            totalBytes = 4096, resolvedUrl = "https://example.invalid/temporary", speedBytesPerSec = 500)
        val queued = active.waitForNetwork(1024)
        assertEquals(DownloadStatus.QUEUED, queued.status)
        assertEquals(1024L, queued.downloadedBytes)
        assertEquals(0.25f, queued.progress, 0.0001f)
        assertEquals("", queued.resolvedUrl)
        assertFalse(active.toJson().toString().contains("temporary"))
        assertEquals(4096L, validResumeTotal("bytes 1024-4095/4096", 1024L, 3072L))
        assertEquals(null, validResumeTotal("bytes 512-4095/4096", 1024L, 3584L))
        assertEquals(null, validResumeTotal("bytes 1024-4095/4096", 1024L, 3000L))
        assertEquals(null, validResumeTotal(null, 1024L, -1L))
    }

    @Test
    fun resumingContinuesOnlyTheSameRemoteFile() {
        val task = DownloadTask("id", "key", "song", "artist", partTotalBytes = 4096, partValidator = "\"v1\"")
        assertTrue(task.continuesSameFile(4096, "\"v1\""))
        assertTrue(task.continuesSameFile(4096, ""))
        assertFalse(task.continuesSameFile(5000, "\"v1\""))
        assertFalse(task.continuesSameFile(4096, "\"v2\""))
        assertTrue(DownloadTask("id", "key", "song", "artist").continuesSameFile(4096, "\"v1\""))
        assertEquals(task, DownloadTask.fromJson(task.toJson()))
        assertEquals("\"v1\"", resumeValidator("\"v1\"", "yesterday"))
        assertEquals("yesterday", resumeValidator("W/\"v1\"", "yesterday"))
        assertEquals("", resumeValidator(null, null))
        // Received in full before saving failed: no request is needed.
        assertTrue(task.hasWholeFile(4096))
        assertFalse(task.hasWholeFile(4095))
        assertFalse(DownloadTask("id", "key", "song", "artist").hasWholeFile(0))
    }

    @Test
    fun spaceCheckCountsTheRestAndTheSavedCopy() {
        assertEquals(null, spaceShortage(remaining = 1, total = 100, buffer = 50, cacheFree = 151, targetFree = null))
        assertEquals(151L to 150L, spaceShortage(remaining = 1, total = 100, buffer = 50, cacheFree = 150, targetFree = null))
        assertEquals(null, spaceShortage(remaining = 100, total = 100, buffer = 50, cacheFree = 150, targetFree = 150))
        assertEquals(150L to 149L, spaceShortage(remaining = 1, total = 100, buffer = 50, cacheFree = 500, targetFree = 149))
        assertEquals(50L to 10L, spaceShortage(remaining = -5, total = 0, buffer = 50, cacheFree = 10, targetFree = null))
    }

    @Test
    fun batchQueuesEverySongBeforeAnyAddressIsResolved() = runTest {
        val tracks = List(300) { TrackItem(identityKey = "s:$it", title = "t$it", artist = "a", sourceId = "s", rawSourceJson = "{}", format = "flac") }
        val (created, summary) = evaluateBatchEnqueue(tracks, emptyList(), DownloadQuality.LOSSLESS_FIRST, { false }, null)
        assertEquals(300, summary.enqueuedCount)
        assertTrue(created.all { it.status == DownloadStatus.QUEUED && it.resolvedUrl.isEmpty() && it.format == "FLAC" })
    }

    @Test
    fun selectedDirectoryFailureNeverFallsBackToAnotherDestination() {
        var fallback = false
        val result = runCatching {
            requireSelectedDirectory<String> { null }
            fallback = true
        }
        assertTrue(result.exceptionOrNull() is java.io.IOException)
        assertFalse(fallback)
        val denied = runCatching { requireSelectedDirectory<String> { throw SecurityException("denied") } }
        assertTrue(denied.exceptionOrNull()?.cause is SecurityException)
        assertEquals("saf", requireSelectedDirectory { "saf" })
    }

    @Test
    fun simultaneousEqualNamesNeverOverwriteAnExistingFile() = runTest {
        val dir = tempFolder.newFolder("download")
        val first = File(dir, "song.flac").apply { writeText("original") }
        val results = List(12) { index ->
            async(Dispatchers.IO) {
                reserveNewDownload(dir, "song.flac").apply { writeText(index.toString()) }
            }
        }.awaitAll()
        assertEquals(12, results.toSet().size)
        assertEquals("original", first.readText())
        results.forEachIndexed { i, f -> assertEquals(i.toString(), f.readText()) }
    }
    @Test
    fun downloadBadgeSeparatesRequestedPreferenceFromValidatedFormat() {
        val queued = DownloadTask("task", "source:1", "synth", "test", format = "FLAC")
        assertEquals("无损优先", queued.qualityBadge)
        assertEquals("Hi-Res 优先", queued.copy(quality = DownloadQuality.HIRES_FIRST).qualityBadge)
        assertEquals("hires", DownloadQuality.fromStorage("HIRES_FIRST").coreQuality)
        assertEquals("高品质优先", queued.copy(quality = DownloadQuality.HIGH_QUALITY).qualityBadge)
        val completed = queued.copy(status = DownloadStatus.COMPLETED)
        assertEquals("FLAC", completed.qualityBadge)
        assertEquals("MP3", completed.copy(format = "mp3").qualityBadge)
        assertEquals("DSF", completed.copy(format = "DSF").qualityBadge)
        assertEquals("未核验", completed.copy(format = "").qualityBadge)
        assertEquals("未核验", completed.copy(format = "SQ").qualityBadge)
    }

    @get:Rule
    val tempFolder = TemporaryFolder()

    // --- 1. Audio Header Magic-Byte Validation ---

    @Test
    fun `valid audio magic headers are accepted with correct format`() {
        val flac = byteArrayOf(0x66, 0x4C, 0x61, 0x43, 0x00, 0x00, 0x00, 0x22)
        val wav = "RIFF\u0024\u0008\u0000\u0000WAVEfmt ".toByteArray(Charsets.US_ASCII)
        val mp3Id3 = byteArrayOf(0x49, 0x44, 0x33, 0x03, 0x00, 0x00, 0x00, 0x00)
        val mp3Frame = byteArrayOf(0xFF.toByte(), 0xFB.toByte(), 0x90.toByte(), 0x64)
        val m4a = byteArrayOf(0x00, 0x00, 0x00, 0x20, 0x66, 0x74, 0x79, 0x70, 0x4D, 0x34, 0x41, 0x20)
        val ogg = "OggS\u0000\u0002\u0000\u0000".toByteArray(Charsets.US_ASCII)

        val flacRes = AudioHeaderValidator.validateBytes(flac, 4096L)
        assertTrue(flacRes.valid)
        assertEquals("FLAC", flacRes.format)

        val wavRes = AudioHeaderValidator.validateBytes(wav, 8192L)
        assertTrue(wavRes.valid)
        assertEquals("WAV", wavRes.format)

        val mp3Id3Res = AudioHeaderValidator.validateBytes(mp3Id3, 4096L)
        assertTrue(mp3Id3Res.valid)
        assertEquals("MP3", mp3Id3Res.format)

        val mp3FrameRes = AudioHeaderValidator.validateBytes(mp3Frame, 4096L)
        assertTrue(mp3FrameRes.valid)
        assertEquals("MP3", mp3FrameRes.format)

        val m4aRes = AudioHeaderValidator.validateBytes(m4a, 4096L)
        assertTrue(m4aRes.valid)
        assertEquals("M4A", m4aRes.format)

        val oggRes = AudioHeaderValidator.validateBytes(ogg, 4096L)
        assertTrue(oggRes.valid)
        assertEquals("OGG", oggRes.format)
    }

    @Test
    fun `html json xml and tiny files are strictly rejected`() {
        val html = "<!DOCTYPE html><html><body>403 Forbidden</body></html>".toByteArray()
        val json = """{"code":403,"error":"license denied"}""".toByteArray()
        val xml = """<?xml version="1.0"?><Error><Code>AccessDenied</Code></Error>""".toByteArray()
        val tinyFlac = byteArrayOf(0x66, 0x4C, 0x61, 0x43, 0x00, 0x00, 0x00, 0x22)
        val empty = ByteArray(0)

        assertFalse(AudioHeaderValidator.validateBytes(html, 4096L).valid)
        assertFalse(AudioHeaderValidator.validateBytes(json, 4096L).valid)
        assertFalse(AudioHeaderValidator.validateBytes(xml, 4096L).valid)
        assertFalse(AudioHeaderValidator.validateBytes(tinyFlac, 512L).valid)
        assertFalse(AudioHeaderValidator.validateBytes(empty, 0L).valid)
    }

    // --- 2. Safe Filename Sanitization & Conflict Numbering ---

    @Test
    fun `safe filename sanitizes illegal characters and resolves conflicts with numbering`() {
        val sanitized = DownloadFileNameHelper.sanitizeFileName(
            title = "Night: Rain/Storm*?",
            artist = "A|B<C>",
            ext = ".FLAC",
        )
        assertFalse(sanitized.contains('/'))
        assertFalse(sanitized.contains(':'))
        assertFalse(sanitized.contains('*'))
        assertFalse(sanitized.contains('?'))
        assertFalse(sanitized.contains('|'))
        assertTrue(sanitized.endsWith(".flac"))

        val existing = setOf(
            "Artist - Song.flac",
            "artist - song (1).flac",
            "Artist - Song (2).flac",
        )
        val resolved = DownloadFileNameHelper.resolveConflictName("Artist - Song.flac", existing)
        assertEquals("Artist - Song (3).flac", resolved)

        val unique = DownloadFileNameHelper.resolveConflictName("Artist - Another.mp3", existing)
        assertEquals("Artist - Another.mp3", unique)
    }

    // --- 3. License Enforcement (downloadable=false Blocked) ---

    @Test
    fun `license boundary strictly blocks non-downloadable streams and allows licensed streams`() = runTest {
        val remoteTrack = TrackItem(
            identityKey = "src:demo:1001",
            title = "Licensed Track",
            artist = "Tester",
            sourceId = "demo",
            sourceKey = "1001",
            rawSourceJson = """{"key":"1001"}""",
        )
        val localTrack = TrackItem(
            identityKey = "local:ms:42",
            title = "Local Song",
            artist = "Local Artist",
            uri = "content://media/external/audio/media/42",
            sourceId = "local",
        )

        val blocked = evaluateEnqueueCandidate(
            track = remoteTrack,
            existingTasks = emptyList(),
            isCompletedFilePresent = { true },
            resolveStream = {
                ResolvedStream(
                    url = "https://example.invalid/stream.flac",
                    format = "flac",
                    size = 20_000_000L,
                    durationMs = 210_000L,
                    sourceName = "DemoSource",
                    downloadable = false,
                )
            },
        )
        assertEquals(EnqueueOutcome.NOT_DOWNLOADABLE, blocked.outcome)

        val allowed = evaluateEnqueueCandidate(
            track = remoteTrack,
            existingTasks = emptyList(),
            isCompletedFilePresent = { true },
            resolveStream = {
                ResolvedStream(
                    url = "https://example.invalid/stream.flac",
                    format = "flac",
                    size = 20_000_000L,
                    durationMs = 210_000L,
                    sourceName = "DemoSource",
                    downloadable = true,
                )
            },
        )
        assertEquals(EnqueueOutcome.ENQUEUED, allowed.outcome)
        assertNotNull(allowed.resolved)

        val localDecision = evaluateEnqueueCandidate(
            track = localTrack,
            existingTasks = emptyList(),
            isCompletedFilePresent = { true },
            resolveStream = { null },
        )
        assertEquals(EnqueueOutcome.ALREADY_LOCAL, localDecision.outcome)
    }

    // --- 4. Task State Persistence & Restart Recovery ---

    @Test
    fun `tasks serialize and deserialize cleanly and downloading tasks go on after a restart`() {
        val original = listOf(
            DownloadTask(
                id = "task-downloading",
                trackIdentityKey = "src:s1:k1",
                title = "Song A",
                artist = "Artist A",
                quality = DownloadQuality.LOSSLESS_FIRST,
                format = "FLAC",
                status = DownloadStatus.DOWNLOADING,
                downloadedBytes = 1024 * 1024L,
                totalBytes = 4 * 1024 * 1024L,
                progress = 0.25f,
                speedBytesPerSec = 512_000L,
                resumable = true,
                resolvedUrl = "https://example.invalid/a.flac",
            ),
            DownloadTask(
                id = "task-completed",
                trackIdentityKey = "src:s1:k2",
                title = "Song B",
                artist = "Artist B",
                quality = DownloadQuality.HIGH_QUALITY,
                format = "MP3",
                status = DownloadStatus.COMPLETED,
                downloadedBytes = 3_200_000L,
                totalBytes = 3_200_000L,
                progress = 1f,
                targetUri = "content://media/external/audio/media/99",
                targetDisplayPath = "Music/Cloudy/Artist B - Song B.mp3",
                localFileName = "Artist B - Song B.mp3",
                lyricsSaved = true,
                completedAt = 1_700_000_000_000L,
            ),
            DownloadTask(
                id = "task-failed",
                trackIdentityKey = "src:s1:k3",
                title = "Song C",
                artist = "Artist C",
                status = DownloadStatus.FAILED,
                errorMessage = "存储空间不足",
                resumable = false,
            ),
        )

        val encoded = DownloadStateCodec.encodeTasks(original)
        val decoded = DownloadStateCodec.decodeTasks(encoded)
        assertEquals(3, decoded.size)
        assertEquals("Song B", decoded[1].title)
        assertEquals(true, decoded[1].lyricsSaved)
        assertEquals("存储空间不足", decoded[2].errorMessage)
        assertEquals(false, decoded[2].resumable)

        val restored = DownloadStateCodec.restoreTasksAfterRestart(decoded)
        assertEquals(DownloadStatus.QUEUED, restored[0].status)
        assertEquals("", restored[0].resolvedUrl)
        assertEquals(0L, restored[0].speedBytesPerSec)
        assertEquals(1024 * 1024L, restored[0].downloadedBytes)
        assertEquals(DownloadStatus.COMPLETED, restored[1].status)
        assertEquals(DownloadStatus.FAILED, restored[2].status)
    }

    // --- 5. Batch Enqueue Deduplication & Summary Counts ---

    @Test
    fun `batch enqueue accurately counts enqueued downloaded queued local and blocked tracks`() = runTest {
        val localTrack = TrackItem(
            identityKey = "local:ms:1",
            title = "Local",
            artist = "A",
            uri = "content://local/1",
            sourceId = "local",
        )
        val alreadyDownloaded = TrackItem(
            identityKey = "src:s1:done",
            title = "Done",
            artist = "B",
            sourceId = "s1",
            rawSourceJson = """{"key":"done"}""",
        )
        val alreadyQueued = TrackItem(
            identityKey = "src:s1:queued",
            title = "Queued",
            artist = "C",
            sourceId = "s1",
            rawSourceJson = """{"key":"queued"}""",
        )
        val nonDownloadable = TrackItem(
            identityKey = "src:s1:denied",
            title = "Denied",
            artist = "D",
            sourceId = "s1",
            rawSourceJson = """{"key":"denied"}""",
        )
        val fresh1 = TrackItem(
            identityKey = "src:s1:fresh1",
            title = "Fresh 1",
            artist = "E",
            sourceId = "s1",
            rawSourceJson = """{"key":"fresh1"}""",
        )
        val fresh1Duplicate = fresh1.copy()

        val existing = listOf(
            DownloadTask(
                id = "t-done",
                trackIdentityKey = alreadyDownloaded.identityKey,
                title = "Done",
                artist = "B",
                status = DownloadStatus.COMPLETED,
                targetUri = "file:///music/done.flac",
            ),
            DownloadTask(
                id = "t-queued",
                trackIdentityKey = alreadyQueued.identityKey,
                title = "Queued",
                artist = "C",
                status = DownloadStatus.QUEUED,
            ),
        )

        val (created, summary) = evaluateBatchEnqueue(
            tracks = listOf(localTrack, alreadyDownloaded, alreadyQueued, nonDownloadable, fresh1, fresh1Duplicate),
            existingTasks = existing,
            quality = DownloadQuality.LOSSLESS_FIRST,
            isCompletedFilePresent = { true },
            resolveStream = { tr ->
                when (tr.identityKey) {
                    nonDownloadable.identityKey -> ResolvedStream(
                        url = "https://example.invalid/denied.flac",
                        format = "flac",
                        size = 10_000_000L,
                        durationMs = 180_000L,
                        sourceName = "S1",
                        downloadable = false,
                    )
                    else -> ResolvedStream(
                        url = "https://example.invalid/${tr.identityKey}.flac",
                        format = "flac",
                        size = 15_000_000L,
                        durationMs = 200_000L,
                        sourceName = "S1",
                        downloadable = true,
                    )
                }
            },
        )

        assertEquals(1, created.size)
        assertEquals(6, summary.totalRequested)
        assertEquals(1, summary.enqueuedCount)
        assertEquals(1, summary.skippedLocalCount)
        assertEquals(1, summary.skippedDownloadedCount)
        assertEquals(2, summary.skippedQueuedCount) // alreadyQueued + fresh1Duplicate
        assertEquals(1, summary.skippedNotDownloadableCount)
    }

    // --- 6. Cache Directory Isolation ---

    @Test
    fun `cache clearing isolates app cache root and never touches external downloads or active parts`() {
        val cacheRoot = tempFolder.newFolder("cache")
        val coverDir = File(cacheRoot, CacheDirectoryPolicy.COVER_CACHE_DIR).apply { mkdirs() }
        val tmpDir = File(cacheRoot, CacheDirectoryPolicy.DOWNLOAD_TMP_DIR).apply { mkdirs() }
        val userDownloadsDir = tempFolder.newFolder("user_music_downloads")

        val coverFile = File(coverDir, "cover_1.jpg").apply { writeBytes(ByteArray(2048)) }
        val stalePart = File(tmpDir, "old.part").apply { writeBytes(ByteArray(4096)) }
        val activePart = File(tmpDir, "active.part").apply { writeBytes(ByteArray(1024)) }
        val userMusicFile = File(userDownloadsDir, "KeepMe.flac").apply { writeBytes(ByteArray(8192)) }

        assertTrue(CacheDirectoryPolicy.isInsideCacheRoot(coverDir, cacheRoot))
        assertFalse(CacheDirectoryPolicy.isInsideCacheRoot(userDownloadsDir, cacheRoot))
        assertFalse(CacheDirectoryPolicy.isInsideCacheRoot(cacheRoot, cacheRoot))

        // Attempting to clear userDownloadsDir must do nothing and return 0 freed bytes.
        val freedExternal = CacheDirectoryPolicy.clearDirContentsSafely(userDownloadsDir, cacheRoot)
        assertEquals(0L, freedExternal)
        assertTrue(userMusicFile.exists())

        // Clearing cover cache deletes coverFile only.
        val freedCover = CacheDirectoryPolicy.clearDirContentsSafely(coverDir, cacheRoot)
        assertEquals(2048L, freedCover)
        assertFalse(coverFile.exists())

        // Clearing tmpDir with protected activePart deletes stalePart and preserves activePart.
        val freedTmp = CacheDirectoryPolicy.clearDirContentsSafely(
            targetDir = tmpDir,
            cacheRoot = cacheRoot,
            protectedFileNames = setOf("active.part"),
        )
        assertEquals(4096L, freedTmp)
        assertFalse(stalePart.exists())
        assertTrue(activePart.exists())
        assertTrue(userMusicFile.exists())
    }

    @Test
    fun switchingNetworksWithoutAGapCountsAsALoss() {
        val losses = NetworkLosses()
        losses.onAvailable("wifi")
        losses.onAvailable("wifi")
        assertEquals(0L, losses.get())
        losses.onAvailable("mobile")
        assertEquals(1L, losses.get())
        losses.onLost()
        losses.onAvailable("wifi")
        assertEquals(2L, losses.get())
    }
}
