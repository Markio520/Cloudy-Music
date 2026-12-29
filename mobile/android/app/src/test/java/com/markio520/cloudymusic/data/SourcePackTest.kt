package com.markio520.cloudymusic.data

import android.content.Context
import android.content.ContextWrapper
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreTransport
import com.markio520.cloudymusic.core.NativeBridge
import com.markio520.cloudymusic.core.SourcePackChild
import com.markio520.cloudymusic.core.SourcePackPreview
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.SearchScope
import com.markio520.cloudymusic.ui.MainUiState
import java.io.File
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class SourcePackTest {
    @get:Rule
    val temp = TemporaryFolder()

    private val repo by lazy {
        CloudyRepository(object : ContextWrapper(null) {
            override fun getDatabasePath(name: String): File = File(temp.root, name)
            override fun getFilesDir(): File = temp.root
            override fun getApplicationContext(): Context = this
        })
    }
    private val asked = mutableListOf<Pair<String, JSONObject>>()

    private fun answer(reply: (String) -> String) {
        CloudyCore.transport = object : CoreTransport {
            override fun invoke(callId: Long, method: String, payload: ByteArray): ByteArray {
                asked += method to JSONObject(payload.decodeToString())
                return reply(method).toByteArray()
            }
            override fun cancel(callId: Long) = Unit
        }
    }

    @After
    fun close() {
        CloudyCore.transport = NativeBridge
        repo.db.close()
    }

    private fun preview(id: String, vararg children: String) = SourcePackPreview(
        id = id, version = "1.0.0", format = 2, origin = "https://music.example", permissions = listOf("network"),
        fingerprint = "f", subscription = "", document = "SIGNED-$id",
        children = children.map { SourcePackChild(it, "pack-$id.$it", "源$it", "https://music.example", listOf("network"), listOf("FLAC")) },
    )

    @Test
    fun pendingImportSearchIsOptInAndOnlyCertainMatchesAreApplied() = runBlocking {
        val pack = repo.installSourcePack(preview("a", "one"))
        repo.installSourcePack(preview("b", "one"))
        repo.setSourcePackEnabled("b", false)
        val ui = MainUiState(sourcePacks = listOf(pack))
        assertTrue(ui.canMatchOnline)
        assertFalse(ui.copy(searchScope = SearchScope.LOCAL).canMatchOnline)
        assertFalse(ui.copy(sourcePacks = emptyList()).canMatchOnline)
        val rows = listOf(
            ImportTrackRecord("locked", "不动", locked = true),
            ImportTrackRecord("ok", "歌曲", "歌手", rawPath = "private/path", rawSourceKey = "private-key"),
            ImportTrackRecord("maybe", "相似", "歌手"),
        )
        val record = PlaylistImportRecord("p", "测试", "text", 1L, 3, 0, 3, 0, 0, rows)
        answer { method ->
            when (method) {
                "source.search" -> """{"ok":true,"data":{"tracks":[{"sourceId":"pack-a.one","key":"1","title":"歌曲","artists":["歌手"]}]}}"""
                "playlist.match" -> {
                    val entries = asked.last().second.getJSONArray("entries")
                    when {
                        entries.length() == 2 -> """{"ok":true,"data":{"matches":[{"status":"missing"},{"status":"missing"}]}}"""
                        entries.getJSONObject(0).getString("title") == "歌曲" -> """{"ok":true,"data":{"matches":[{"status":"matched","tracks":[0]}]}}"""
                        else -> """{"ok":true,"data":{"matches":[{"status":"pending","tracks":[0]}]}}"""
                    }
                }
                else -> error(method)
            }
        }
        assertTrue(repo.matchPending(record).first.isEmpty())
        assertEquals(listOf("playlist.match"), asked.map { it.first })
        val (found, similar) = repo.matchPending(record, repo::searchImportSources)
        assertEquals(setOf("ok"), found.keys)
        assertEquals(1, similar)
        assertTrue(found.getValue("ok").playable)
        assertEquals("src:10:pack-a.one:1", found.getValue("ok").identityKey)
        val requests = asked.filter { it.first == "source.search" }.map { it.second }
        assertEquals(listOf("歌曲 歌手", "相似 歌手"), requests.map { it.getString("query") })
        requests.forEach {
            assertFalse(it.toString().contains("private"))
            assertEquals(1, it.getJSONArray("packs").length())
            assertEquals("SIGNED-a", it.getJSONArray("packs").getJSONObject(0).getString("raw"))
        }
        repo.setSourcePackEnabled("a", false)
        val calls = asked.size
        assertTrue(repo.searchImportSources("歌曲").isEmpty())
        assertEquals(calls, asked.size)
    }

    @Test
    fun everyCallCarriesTheSignedPackagesOnly() = runBlocking {
        repo.installSourcePack(preview("a", "one"))
        repo.installSourcePack(preview("b", "one"))
        repo.setSourcePackEnabled("b", false)
        answer { """{"ok":true,"data":{"tracks":[],"url":"https://music.example/1","lrc":"词","downloadable":true}}""" }
        val track = TrackItem("k", "歌", "歌手", sourceId = "pack-a.one", rawSourceJson = """{"key":"1"}""")

        repo.searchDeclarativeSources("歌")
        repo.resolveDeclarativeTrack(track)
        repo.fetchDeclarativeLyrics(track)
        assertTrue(repo.resolveForDownload(track, "high")!!.downloadable)

        assertEquals(listOf("source.search", "source.resolve", "source.lyrics", "source.resolve_download"), asked.map { it.first })
        for ((method, body) in asked) {
            assertEquals(method, "SIGNED-a", body.getJSONArray("packs").getJSONObject(0).getString("raw"))
            assertEquals(method, 1, body.getJSONArray("packs").length())
        }
        assertEquals("high", asked.last().second.getJSONObject("track").getString("quality"))
    }

    @Test
    fun aRefusedDownloadIsNotTheSameAsAnUnavailableSource() = runBlocking {
        repo.installSourcePack(preview("a", "one"))
        val track = TrackItem("k", "歌", "歌手", sourceId = "pack-a.one", rawSourceJson = """{"key":"1"}""")
        answer { """{"ok":false,"code":"download_denied","error":"不许"}""" }
        assertFalse(repo.resolveForDownload(track, "lossless")!!.downloadable)
        answer { """{"ok":false,"code":"source_unavailable","error":"稍后"}""" }
        assertNull(repo.resolveForDownload(track, "lossless"))
    }

    @Test
    fun aPackageIsUnavailableOnceAllItsSourcesAre() = runBlocking {
        repo.installSourcePack(preview("a", "one", "two"))
        repo.installSourcePack(preview("b", "one"))
        val later = System.currentTimeMillis() + 60_000
        answer {
            """{"ok":true,"data":{"sources":[{"id":"pack-a.one","retryAt":$later},{"id":"pack-a.two","retryAt":0},{"id":"pack-b.one","retryAt":$later}]}}"""
        }
        assertEquals(setOf("b"), repo.unavailableSourcePacks())
    }
}
