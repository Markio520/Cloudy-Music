package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.decodeText
import com.markio520.cloudymusic.data.local.FileResult
import com.markio520.cloudymusic.data.local.ManagedScanResult
import com.markio520.cloudymusic.data.local.MediaStoreExtraMetadata
import com.markio520.cloudymusic.data.local.MissingArtwork
import com.markio520.cloudymusic.data.local.PendingFile
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanProgress
import com.markio520.cloudymusic.data.local.ScanQueue
import com.markio520.cloudymusic.data.local.ScanResultStats
import com.markio520.cloudymusic.data.local.ScanStart
import com.markio520.cloudymusic.data.local.artworkSide
import com.markio520.cloudymusic.data.local.canDecode
import com.markio520.cloudymusic.data.local.isFolderCover
import com.markio520.cloudymusic.data.local.documentPath
import com.markio520.cloudymusic.data.local.filePlace
import com.markio520.cloudymusic.data.local.storagePlace
import com.markio520.cloudymusic.data.local.musicPath
import com.markio520.cloudymusic.data.local.parseCue
import com.markio520.cloudymusic.data.local.mediaStoreDiscNumber
import com.markio520.cloudymusic.data.local.mediaStoreTrackNumber
import com.markio520.cloudymusic.data.local.metadataYear
import com.markio520.cloudymusic.data.local.totalTracksFromTag
import com.markio520.cloudymusic.data.local.readFiles
import com.markio520.cloudymusic.data.local.scanMessage
import com.markio520.cloudymusic.data.local.scanStart
import com.markio520.cloudymusic.data.local.sidecarName
import com.markio520.cloudymusic.data.local.splitBy
import com.markio520.cloudymusic.data.local.unplayableContainer
import com.markio520.cloudymusic.data.unusedGrants
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.scanButtonLabel
import com.markio520.cloudymusic.ui.components.coverSeedIndex
import java.nio.charset.Charset
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryScanTest {
    @Test
    fun missingCoversExpireEvictAndResetOnScan() {
        var now = 0L
        val cache = MissingArtwork { now }
        repeat(512) { cache.record("song$it") }
        assertTrue(cache.contains("song0"))
        cache.record("song512")
        assertFalse(cache.contains("song1"))
        now = 29_999_999_999L
        assertTrue(cache.contains("song0"))
        now++
        assertFalse(cache.contains("song0"))
        cache.record("song0")
        cache.clear()
        assertFalse(cache.contains("song0"))
    }

    @Test
    fun coverSeedCannotIndexBeforeTheFirstGradient() {
        assertEquals(Int.MIN_VALUE, "polygenelubricants".hashCode())
        assertEquals(2, coverSeedIndex("polygenelubricants"))
        assertEquals(1, coverSeedIndex("a"))
    }

    private fun song(n: Int) = TrackItem("local:ms:$n", "歌$n", "歌手")

    @Test
    fun filesAreReadByFourAtATimeAndHandedOverInGroups() = runBlocking {
        val active = AtomicInteger()
        val most = AtomicInteger()
        val files = (1..120).map { n ->
            PendingFile(null) {
                most.accumulateAndGet(active.incrementAndGet(), ::maxOf)
                delay(2)
                active.decrementAndGet()
                FileResult.Songs(listOf(song(n)))
            }
        }
        val groups = mutableListOf<Pair<Int, Int>>()
        val keys = hashSetOf<String>()
        readFiles(files) { results, done ->
            groups += results.size to done
            results.forEach { keys += (it as FileResult.Songs).tracks.single().identityKey }
        }
        assertEquals(listOf(50 to 50, 50 to 100, 20 to 120), groups)
        assertEquals(120, keys.size)
        assertTrue("${most.get()} readers", most.get() in 2..4)
    }

    @Test
    fun cancellingAScanKeepsTheGroupsAlreadySaved() = runBlocking {
        val hang = CompletableDeferred<Unit>()
        val files = (1..80).map { n ->
            PendingFile(null) { if (n > 60) hang.await(); FileResult.Songs(listOf(song(n))) }
        }
        val saved = mutableListOf<FileResult>()
        val first = CompletableDeferred<Unit>()
        val job = launch(Dispatchers.Default) {
            readFiles(files) { results, _ -> saved += results; first.complete(Unit) }
        }
        withTimeout(5_000) { first.await() }
        job.cancel()
        withTimeout(1_000) { job.join() }
        assertEquals(50, saved.size)
    }

    @Test
    fun scansRunOneAfterAnotherAndChangedRulesGiveOneScan() = runBlocking {
        val scope = CoroutineScope(coroutineContext + kotlinx.coroutines.Job())
        val runs = mutableListOf<Boolean>()
        val active = AtomicInteger()
        val queue = ScanQueue(scope, settleMs = 60) { incremental ->
            assertEquals(1, active.incrementAndGet())
            runs += incremental
            delay(40)
            active.decrementAndGet()
        }
        repeat(3) { queue.requestSoon(); delay(10) }
        withTimeout(5_000) { while (runs.isEmpty()) delay(5) }
        // Asked for three times while one is running: one more, and it is the complete one.
        queue.request(true); queue.request(false); queue.request(true)
        withTimeout(5_000) { while (queue.isRunning) delay(5) }
        assertEquals(listOf(true, false), runs)
        queue.request(true)
        delay(5)
        queue.stop()
        assertFalse(queue.isRunning)
        scope.coroutineContext[kotlinx.coroutines.Job]!!.cancel()
    }

    @Test
    fun everyScanButtonAsksForThePermissionOnce() {
        assertEquals(ScanStart.EVERYTHING, scanStart(granted = true, justDenied = false, hasFolders = false))
        assertEquals(ScanStart.ASK, scanStart(granted = false, justDenied = false, hasFolders = true))
        assertEquals(ScanStart.FOLDERS_ONLY, scanStart(granted = false, justDenied = true, hasFolders = true))
        assertEquals(ScanStart.NOTHING, scanStart(granted = false, justDenied = true, hasFolders = false))
    }

    @Test
    fun theResultSaysWhatWasRemovedSkippedAndNotAllowed() {
        val stats = ScanResultStats(1L, totalFound = 9, added = 2, removed = 1, skippedBroken = 3, unsupported = 1, invalidPermissionCount = 1)
        val none = MediaStoreExtraMetadata(emptyMap(), emptyMap(), emptyMap())
        assertEquals(
            "扫描完成，共 9 首，新增 2 首，移除 1 首已删除的，跳过 3 个损坏文件，1 首这台手机放不了，1 个文件夹需重新授权，没有音频权限，只扫描了选过的文件夹",
            scanMessage(ManagedScanResult(ScanConfig(lastStats = stats), none, noAudioPermission = true)),
        )
        assertEquals("扫描中 1200/5000", scanButtonLabel(true, ScanProgress(1200, 5000)))
        assertEquals("扫描中…", scanButtonLabel(true, null))
        assertEquals("扫描新歌曲", scanButtonLabel(false, null))
    }

    @Test
    fun onlyFormatsWithoutADecoderAreMarked() {
        val phone = setOf("audio/mpeg", "audio/flac", "audio/mp4a-latm", "audio/raw")
        assertTrue(canDecode("audio/mpeg", phone))
        assertTrue(canDecode("AUDIO/FLAC", phone))
        assertTrue(canDecode("audio/raw", emptySet()))
        // Nothing is claimed about a file the phone could not name.
        assertTrue(canDecode("", phone))
        assertFalse(canDecode("audio/alac", phone))
        assertTrue(canDecode("audio/alac", phone + "audio/alac"))

        assertEquals("APE", unplayableContainer("MAC \u0000\u0000\u0000\u0000\u0000\u0000\u0000\u0000".toByteArray(Charsets.ISO_8859_1)))
        assertEquals("DSF", unplayableContainer("DSD xxxxxxxx".toByteArray()))
        assertEquals("DFF", unplayableContainer("FRM8xxxxxxxx".toByteArray()))
        assertNull(unplayableContainer("not music at".toByteArray()))
        assertNull(unplayableContainer(ByteArray(0)))
        assertFalse(song(1).copy(uri = "content://media/1", unsupported = true).playable)
    }

    @Test
    fun albumTagsRecogniseLegacyPackedNumbersAndExplicitTags() {
        assertEquals(2, mediaStoreDiscNumber(2012, null))
        assertEquals(12, mediaStoreTrackNumber(2012))
        assertEquals(3, mediaStoreDiscNumber(2012, "03/05"))
        assertEquals(1, mediaStoreDiscNumber(12, "0"))
        assertEquals(0, mediaStoreTrackNumber(-1))
        assertEquals(15, totalTracksFromTag("07 / 15"))
        assertEquals(0, totalTracksFromTag("7"))
        assertEquals(0, totalTracksFromTag("7/4"))
        assertEquals(0, metadataYear("N/A"))
        assertEquals(2021, metadataYear("2021-10-01"))
    }

    @Test
    fun cueSheetsSplitAnAlbumFile() {
        val sheet = """
            REM DATE "2020-03-15"
            PERFORMER "白鸟乐队"
            TITLE "现场"
            FILE "live.flac" WAVE
              TRACK 01 AUDIO
                TITLE "开场"
                INDEX 01 00:00:00
              TRACK 02 AUDIO
                TITLE "晴天"
                REM DATE 2019
                PERFORMER "周南"
                INDEX 00 03:58:00
                INDEX 01 04:00:75
        """.trimIndent().replace("04:00:75", "04:00:15")
        val parts = parseCue(sheet).getValue("live.flac")
        assertEquals(listOf("开场", "晴天"), parts.map { it.title })
        assertEquals(listOf("白鸟乐队", "周南"), parts.map { it.artist })
        assertEquals(240_200L, parts[0].endMs)

        val album = TrackItem("local:saf:ab", "live", "未知歌手", durationMs = 600_000, uri = "content://live", sourceKey = "saf:ab")
        val songs = album.splitBy(parts)
        assertEquals(listOf(1, 2), songs.map { it.trackNumber })
        assertTrue(songs.all { it.totalTrackCount == 2 })
        assertTrue(songs.all { it.albumArtist == "白鸟乐队" })
        assertEquals(listOf(2020, 2019), songs.map { it.year })
        assertEquals(listOf("local:saf:ab#1", "local:saf:ab#2"), songs.map { it.identityKey })
        assertEquals(listOf(240_200L, 359_800L), songs.map { it.durationMs })
        assertEquals(listOf(0L to 240_200L, 240_200L to 0L), songs.map { it.startMs to it.endMs })
        assertTrue(songs.all { it.uri == album.uri && it.album == "现场" })
        assertTrue(parseCue("TRACK 01 AUDIO\nTITLE \"没有时间\"").isEmpty())
    }

    @Test
    fun lyricsBelongToTheSongOfTheSameNameInTheSameFolder() {
        assertEquals(sidecarName("Music/专辑/", "晴天.FLAC"), sidecarName("Music/专辑", "晴天.lrc"))
        assertFalse(sidecarName("Music/甲", "晴天.flac") == sidecarName("Music/乙", "晴天.lrc"))
    }

    @Test
    fun textFilesAreReadInTheEncodingTheyWereSavedIn() {
        val text = "[00:01.00]晴天，故事的小黄花"
        assertEquals(text, decodeText(text.toByteArray()))
        assertEquals(text, decodeText(byteArrayOf(0xEF.toByte(), 0xBB.toByte(), 0xBF.toByte()) + text.toByteArray()))
        assertEquals(text, decodeText(byteArrayOf(0xFF.toByte(), 0xFE.toByte()) + text.toByteArray(Charsets.UTF_16LE)))
        assertEquals(text, decodeText(byteArrayOf(0xFE.toByte(), 0xFF.toByte()) + text.toByteArray(Charsets.UTF_16BE)))
        assertEquals(text, decodeText(text.toByteArray(Charset.forName("GB18030"))))
        assertEquals("", decodeText(ByteArray(0)))
    }

    @Test
    fun coversAreReadInTheSizeThatIsShown() {
        assertEquals(listOf(128, 128, 320, 768, 768), listOf(42, 128, 129, 900, null).map(::artworkSide))
        assertTrue(isFolderCover("Cover.JPG"))
        assertTrue(isFolderCover("folder.png"))
        assertFalse(isFolderCover("cover.txt"))
        assertFalse(isFolderCover("live cover.jpg"))
    }

    @Test
    fun permissionsNothingRefersToAreGivenBack() {
        val held = listOf("content://p/tree/music", "content://p/tree/old", "content://p/document/lyrics", "content://p/document/song")
        val used = setOf("content://p/tree/music", "content://p/tree/old/document/a.flac", "content://p/document/song")
        assertEquals(listOf("content://p/document/lyrics"), unusedGrants(held, used))
    }

    @Test
    fun filesAreNamedByTheirPlaceBelowTheMusicFolder() {
        assertEquals("周杰伦/晴天.flac", musicPath("Music/周杰伦/晴天.flac"))
        assertEquals("Download/a.mp3", musicPath("/storage/emulated/0/Download/a.mp3"))
        assertEquals("a.mp3", musicPath("/storage/1234-ABCD/Music/a.mp3"))
        assertEquals("周杰伦/A+B.flac", documentPath(
            "content://com.android.externalstorage.documents/tree/primary%3AMusic/document/primary%3AMusic%2F%E5%91%A8%E6%9D%B0%E4%BC%A6%2FA+B.flac"))
        assertEquals("", documentPath("content://com.android.providers.media.documents/document/audio%3A42"))
        assertEquals("", documentPath("https://example.invalid/a.mp3"))
    }

    @Test
    fun bothWaysToAFileNameTheSamePlace() {
        val inMusic = "primary:Music/周杰伦/A+B.flac"
        assertEquals(inMusic, storagePlace(
            "content://com.android.externalstorage.documents/tree/primary%3AMusic/document/primary%3AMusic%2F%E5%91%A8%E6%9D%B0%E4%BC%A6%2FA+B.flac"))
        assertEquals(inMusic, filePlace("/storage/emulated/0/Music/周杰伦/A+B.flac"))
        assertEquals("1234-abcd:a.mp3", filePlace("/storage/1234-ABCD/a.mp3"))
        assertEquals("primary:Documents/a.mp3", storagePlace(
            "content://com.android.externalstorage.documents/document/home%3Aa.mp3"))
        assertEquals("", storagePlace("content://com.android.providers.media.documents/document/audio%3A42"))
        assertEquals("", filePlace("/data/a.mp3"))
    }
}
