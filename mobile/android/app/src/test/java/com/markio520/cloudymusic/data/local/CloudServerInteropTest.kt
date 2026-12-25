package com.markio520.cloudymusic.data.local

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.CloudChange
import com.markio520.cloudymusic.core.CloudDevice
import com.markio520.cloudymusic.core.CloudProfile
import com.markio520.cloudymusic.core.CloudSong
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreTransport
import com.markio520.cloudymusic.core.PlaylistImportEntry
import com.markio520.cloudymusic.core.PlaylistImportPreview
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.PersonalBackupPreferences
import com.markio520.cloudymusic.data.cloud.mergeProfile
import com.markio520.cloudymusic.data.cloud.syncPlayback
import com.markio520.cloudymusic.data.newSyncId
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.model.manifest
import com.markio520.cloudymusic.model.planImport
import java.io.File
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/**
 * Two phones against the real server through the real core. Runs when CLOUDY_CLOUD_BRIDGE names the
 * program built with `go build ./tools/cloudbridge` in mobile/.
 */
class CloudServerInteropTest {
    @get:Rule
    val temp = TemporaryFolder()

    private class Bridge(path: String) : CoreTransport {
        private val process = ProcessBuilder(path).redirectError(ProcessBuilder.Redirect.INHERIT).start()
        private val input = process.outputStream.bufferedWriter()
        private val output = process.inputStream.bufferedReader()

        @Synchronized
        fun send(method: String, payload: String): String {
            input.write(JSONObject().put("method", method).put("payload", payload).toString())
            input.newLine()
            input.flush()
            return output.readLine() ?: error("测试服务退出了")
        }

        fun test(method: String): JSONObject = JSONObject(send("test.$method", "")).also { assertTrue(it.toString(), it.getBoolean("ok")) }

        override fun invoke(callId: Long, method: String, payload: ByteArray) = send(method, payload.decodeToString()).toByteArray()
        override fun cancel(callId: Long) = Unit

        fun close() {
            input.close()
            process.waitFor()
        }
    }

    private lateinit var bridge: Bridge
    private val realTransport = CloudyCore.transport
    private val opened = mutableListOf<CloudyRepository>()

    @Before
    fun start() {
        val path = System.getenv("CLOUDY_CLOUD_BRIDGE").orEmpty()
        assumeTrue("没有 CLOUDY_CLOUD_BRIDGE", path.isNotEmpty())
        bridge = Bridge(path)
        CloudyCore.transport = bridge
    }

    @After
    fun stop() {
        CloudyCore.transport = realTransport
        opened.forEach { it.db.close() }
        if (::bridge.isInitialized) bridge.close()
    }

    private class Phone(val repo: CloudyRepository, val device: CloudDevice)

    private suspend fun phone(name: String): Phone {
        val root = temp.newFolder(name)
        val repo = CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(root, name)
            override fun getFilesDir(): File = root
            override fun getApplicationContext(): Context = this
        }).also { opened += it }
        val paired = CloudyCore.pair(bridge.test("invite").getJSONObject("data").getString("invite"), name)
        return Phone(repo, paired.data?.device ?: error(paired.error))
    }

    private suspend fun Phone.sync() = repo.syncLibrary(device, CloudSyncScopePrefs()) { _, _ -> true }
        .also { assertTrue(it.error, it.ok) }.data!!

    private suspend fun Phone.syncPlayback(prefs: CloudSyncScopePrefs) =
        repo.cloud.syncPlayback(repo, device, prefs, connected = { true })

    private suspend fun Phone.liked() = repo.getFavoriteTracks().map { it.title }

    private fun song(key: String) = TrackItem(identityKey = "src:4:demo:$key", title = "歌$key", artist = "歌手",
        durationMs = 200_000, sourceId = "demo", sourceKey = key)

    @Test
    fun twoPhonesAndTheServerAgree() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        listOf("1", "2", "3", "坏?键").forEach { a.repo.toggleFavorite(song(it)) }
        val list = a.repo.createPlaylist("旅行 🎵")
        a.repo.addTracksToPlaylist(list.id, List(120) { song("p$it") })
        a.repo.reorderPlaylistTracks(list.id, List(120) { song("p$it").identityKey }.reversed())
        a.repo.reorderFavorites(listOf("2", "3", "1").map { song(it).identityKey })
        a.sync()
        assertEquals(1, a.repo.cloud.blocked().size)
        b.sync()
        assertEquals(listOf("歌2", "歌3", "歌1"), b.liked())
        assertEquals("旅行 🎵", b.repo.getPlaylists().single().name)
        assertEquals(List(120) { "p$it" }.reversed(), b.repo.getPlaylistTracks(list.id).map { it.sourceKey })

        // Both change things before they meet again.
        b.repo.toggleFavorite(song("1"))
        b.repo.reorderFavorites(listOf("3", "2").map { song(it).identityKey })
        a.repo.toggleFavorite(song("4"))
        b.sync()
        a.sync()
        b.sync()
        a.sync()
        assertEquals(a.liked().filter { "?" !in it }, b.liked())
        assertEquals(setOf("歌2", "歌3", "歌4"), b.liked().toSet())
    }

    @Test
    fun aServerPutBackFromABackupIsFilledAgain() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        a.repo.toggleFavorite(song("1"))
        a.sync()
        b.sync()
        bridge.test("save")
        listOf("2", "3").forEach { a.repo.toggleFavorite(song(it)) }
        val prefs = CloudSyncScopePrefs(syncLyricOffsets = true)
        a.repo.saveLyricsPrefs(a.repo.loadLyricsPrefs().adjustOffset(song("1").identityKey, 500))
        a.sync()
        a.syncPlayback(prefs)
        a.syncPlayback(prefs)
        bridge.test("put_back")
        // Lyric offsets go on by themselves. The library asks first, then nothing is lost on either side.
        a.syncPlayback(prefs)
        assertEquals("cursor_rollback", a.repo.syncLibrary(a.device, CloudSyncScopePrefs()) { _, _ -> true }.code)
        a.repo.cloud.requestRejoin()
        a.sync()
        b.sync()
        b.syncPlayback(prefs)
        assertEquals(setOf("歌1", "歌2", "歌3"), b.liked().toSet())
        assertEquals(500L, b.repo.loadLyricsPrefs().offsetFor(song("1").identityKey))
    }

    @Test
    fun songsOfAComputerPlayFromTheFileOnThePhone() = runBlocking {
        val phone = phone("a")
        val computer = phone("pc").device
        val file = TrackItem(identityKey = "ms:1", title = "晴天", artist = "周杰伦", durationMs = 269_500, uri = "content://1", sourceKey = "ms:1")
        phone.repo.db.upsertTracks(listOf(file))
        val foreign = CloudSong("device-file", "ab12", "晴天", "周杰伦", "叶惠美", 269_000)
        val sent = CloudyCore.exchange(computer, 0, listOf(CloudChange(id = newSyncId(), kind = "add", list = "likes", song = foreign)))
        assertTrue(sent.error, sent.ok)
        phone.sync()
        val liked = phone.repo.getFavoriteTracks().single()
        assertEquals("content://1", liked.uri)
        // Taking it off the list on the phone names the song of the computer.
        phone.repo.toggleFavorite(liked)
        phone.sync()
        val last = CloudyCore.exchange(computer, 0, emptyList()).data!!.changes.last()
        assertEquals("remove" to foreign, last.kind to last.song)
    }

    @Test
    fun importedRowsReachTheOtherPhone() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        val rows = List(3) { PlaylistImportEntry(it + 1, "歌$it", listOf("甲"), "专辑", 1000L, "", "") }
        val plan = PlaylistImportPreview("歌单", "txt", rows, 0, 0, emptyList()).planImport(emptyList(), emptyList())
        val playlist = a.repo.commitPlaylistImport("歌单", plan) { plan.importRecord(it.id, null, "歌单", 1L) }
        suspend fun Phone.imports() = repo.syncImports(device, CloudSyncScopePrefs()) { _, _ -> true }
        for (p in listOf(a, b)) {
            p.sync()
            p.imports()
        }
        val there = b.repo.db.loadImportRecords().records.getValue(playlist.id)
        assertEquals(rows, there.manifest().entries)
        // One more exchange changes nothing on either side.
        for (p in listOf(a, b, a)) assertEquals(false, p.imports())
        assertEquals(there, b.repo.db.loadImportRecords().records.getValue(playlist.id))
        assertEquals("", a.repo.db.getState("cloud_imports_notice"))
    }

    @Test
    fun thePlaceAfterSeekingWhilePausedReachesTheOtherPhone() = runBlocking {
        val prefs = CloudSyncScopePrefs(syncProgress = true, syncQueue = true)
        val a = phone("a")
        val b = phone("b")
        for (p in listOf(a, b)) {
            p.repo.db.putState("cloud_bound_at", "1")
            p.repo.db.upsertTracks(listOf(song("1"), song("2")))
        }
        val queue = listOf(song("1").identityKey, song("2").identityKey)
        a.repo.savePlaybackSnapshot(queue, 0, 5_000L, PlayMode.SEQUENTIAL)
        a.repo.recordRecentPlay(queue[0])
        a.syncPlayback(prefs)
        a.repo.savePlaybackSnapshot(null, 1, 90_000L, PlayMode.SEQUENTIAL)
        a.repo.cloud.playbackTouched()
        a.syncPlayback(prefs)
        assertNull("自己传的不提示接着听", a.repo.cloud.continuation.value)
        b.syncPlayback(prefs)
        val there = b.repo.cloud.continuation.value
        assertNotNull(there)
        assertEquals("歌2" to 90_000L, there!!.song.title to there.positionMs)
        assertEquals(1, there.queueIndex)
    }

    @Test
    fun theLookComesBackAsItWas() = runBlocking {
        val a = phone("a")
        val b = phone("b")
        for (mode in listOf("ORIGINAL", "TRANSLATION", "BILINGUAL", "ROMAN")) for (look in listOf("SOLID", "FROSTED", "LIQUID")) {
            val mine = PersonalBackupPreferences(appearance = "DARK", surfaceMaterial = look, lyricDisplayMode = mode,
                lyricTrans = mode in listOf("TRANSLATION", "BILINGUAL"))
            val prior = CloudyCore.loadProfile(a.device).data!!.profile ?: CloudProfile()
            val saved = CloudyCore.saveProfile(a.device, mergeProfile(prior, CloudProfile(preferences = mine.toCloudProfilePreferences())))
            assertTrue(saved.error, saved.ok)
            val got = CloudyCore.loadProfile(b.device).data!!.profile!!.preferences!!
            assertEquals(mine, PersonalBackupPreferences().withCloud(got))
        }
    }
}
