package com.markio520.cloudymusic.core

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CloudyCoreTest {

    @After
    fun restoreTransport() {
        CloudyCore.transport = NativeBridge
    }

    private fun answer(reply: (String, String) -> String) {
        CloudyCore.transport = object : CoreTransport {
            override fun invoke(callId: Long, method: String, payload: ByteArray) =
                reply(method, payload.decodeToString()).toByteArray()
            override fun cancel(callId: Long) = Unit
        }
    }

    @Test
    fun parseLyricsEnvelopeDecodesWordTimedLines() = runBlocking {
        answer { method, _ ->
            assertEquals("lyrics.parse", method)
            """{"ok":true,"data":{"lines":[{"startMs":1000,"endMs":3000,"text":"云端音乐","translation":"Cloudy Music","timed":true,"words":[{"text":"云端","startMs":1000,"endMs":1800},{"text":"音乐","startMs":1800,"endMs":3000}]}]}}"""
        }
        val res = CloudyCore.parseLyrics("[1000,2000](1000,800,0)云端(1800,1200,0)音乐")
        assertTrue(res.ok)
        val lines = res.data!!.lines
        assertFalse(res.data!!.plain)
        assertEquals(1, lines.size)
        assertTrue(lines[0].timed)
        assertEquals(2, lines[0].words.size)
        assertEquals("Cloudy Music", lines[0].translation)
    }

    @Test
    fun loginDeviceLimitStructuredErrorIsPreserved() = runBlocking {
        answer { _, _ ->
            """{"ok":false,"code":"device_limit_reached","error":"已达到设备数量上限（2 / 2 台）","meta":{"current":2,"limit":2,"user":"alice"}}"""
        }
        val res = CloudyCore.login("https://cloud.example", "alice", "secret1234", "Pixel")
        assertFalse(res.ok)
        assertEquals("device_limit_reached", res.code)
        assertNotNull(res.deviceLimit)
        assertEquals(2, res.deviceLimit?.current)
        assertEquals(2, res.deviceLimit?.limit)
    }

    @Test
    fun orderExchangeSendsOnlySourceKeysAndDecodesLowercaseFields() = runBlocking {
        val device = CloudDevice("https://cloud.example", "demo", "library")
        val songs = listOf(OrderSong("one", "a"), OrderSong("two", "a"))
        answer { method, payload ->
            assertEquals("cloud.exchange_order", method)
            val req = JSONObject(payload)
            assertEquals(8L, req.getLong("after"))
            val update = req.getJSONArray("updates").getJSONObject(0)
            assertEquals("list", update.getString("list"))
            val row = update.getJSONArray("songs").getJSONObject(1)
            assertEquals(setOf("source", "key"), row.keySet())
            assertEquals("two", row.getString("source"))
            """{"ok":true,"data":{"supported":true,"after":9,"records":[{"list":"list","songs":[{"source":"two","key":"a"},{"source":"one","key":"a"}]}]}}"""
        }
        val result = CloudyCore.exchangeOrder(device, 8L, listOf(OrderUpdate("id", "list", songs)))
        assertTrue(result.ok)
        assertEquals(9L, result.data?.after)
        assertEquals(songs.reversed(), result.data?.records?.single()?.songs)
    }

    @Test
    fun resolvePassesSelectedQualityWithoutReplacingTrackIdentity() = runBlocking {
        for (quality in listOf("lossless", "high")) {
            answer { method, payload ->
                assertEquals("source.resolve", method)
                val track = JSONObject(payload).getJSONObject("track")
                assertEquals("demo", track.getString("sourceId"))
                assertEquals(quality, track.getString("quality"))
                """{"ok":true,"data":{"url":"https://music.example/track"}}"""
            }
            val result = CloudyCore.resolveSourceStream("""{"sourceId":"demo","quality":"old"}""", emptyList(), quality)
            assertTrue(result.ok)
        }
    }

    @Test
    fun loginPendingApprovalStructuredErrorIsPreserved() = runBlocking {
        answer { _, _ ->
            """{"ok":false,"code":"pending_approval","error":"已发送登录请求","meta":{"approvalId":"ap-1","approvalMode":"device","pollToken":"pt-1","expires":999999,"current":1,"limit":2}}"""
        }
        val res = CloudyCore.login("https://cloud.example", "alice", "secret1234", "Pixel")
        assertFalse(res.ok)
        assertEquals("pending_approval", res.code)
        assertEquals("device", res.pendingApproval?.approvalMode)
        assertEquals("pt-1", res.pendingApproval?.pollToken)
    }

    @Test
    fun downloadHelpersAndPlaylistExportDecodeCorrectly() = runBlocking {
        answer { method, _ ->
            when (method) {
                "download.safe_filename" -> """{"ok":true,"data":{"filename":"Artist - Song.flac"}}"""
                "download.validate_header" -> """{"ok":true,"data":{"valid":true,"format":"FLAC","reason":""}}"""
                "playlist.export" -> """{"ok":true,"data":{"content":"#EXTM3U\n","mimeType":"audio/x-mpegurl","extension":"m3u8","count":1}}"""
                else -> """{"ok":false,"error":"unexpected"}"""
            }
        }
        val fn = CloudyCore.safeDownloadFilename("Song", "Artist", ext = "flac")
        assertTrue(fn.ok)
        assertEquals("Artist - Song.flac", fn.data)

        val hdr = CloudyCore.validateAudioHeader("ZkxhQw==")
        assertTrue(hdr.ok)
        assertTrue(hdr.data!!.valid)
        assertEquals("FLAC", hdr.data!!.format)

        val exp = CloudyCore.exportPlaylist(
            name = "Demo",
            format = "m3u8",
            tracks = listOf(ExportTrackPayload("Song", "Artist", "Alb", 120000L, "content://1", "local", "ms:1")),
        )
        assertTrue(exp.ok)
        assertEquals(1, exp.data!!.count)
        assertEquals("m3u8", exp.data!!.extension)
    }

    @Test
    fun cloudExtrasAndProfileDecodeCorrectly() = runBlocking {
        answer { method, _ ->
            when (method) {
                "cloud.exchange_extras" -> """{"ok":true,"data":{"supported":true,"after":5,"progress":{"song":{"Source":"demo","Key":"k1","Title":"晴天","Artist":"周杰伦","Album":"叶惠美","Duration":269000},"positionMs":92000,"updatedAt":1735000000000,"deviceName":"Windows-PC"},"lyricOffset":{"offsets":{"demo\u0000k1":-500},"updatedAt":1735000000000}}}"""
                "cloud.load_profile" -> """{"ok":true,"data":{"supported":true,"profile":{"Version":2,"Preferences":{"Appearance":"dark","Motion":"lite","LyricTrans":true}}}}"""
                "cloud.preview_restore" -> """{"ok":true,"data":{"library":"lib-1","extraFailed":false,"profileFailed":false,"extras":{"supported":true,"after":5},"profile":{"Version":2}}}"""
                else -> """{"ok":false,"error":"unexpected"}"""
            }
        }
        val dev = CloudDevice("http://127.0.0.1:8080", "tok", "lib-1")
        val ex = CloudyCore.exchangeExtras(dev, 0L)
        assertTrue(ex.ok)
        assertTrue(ex.data!!.supported)
        assertEquals("Windows-PC", ex.data!!.progress?.deviceName)
        assertEquals(92000L, ex.data!!.progress?.positionMs)
        assertEquals(-500, ex.data!!.lyricOffset?.offsets?.get("demo\u0000k1"))

        val prof = CloudyCore.loadProfile(dev)
        assertTrue(prof.ok)
        assertEquals("dark", prof.data!!.profile?.preferences?.appearance)

        val prev = CloudyCore.previewRestore(dev)
        assertTrue(prev.ok)
        assertEquals("lib-1", prev.data!!.library)
    }

    @Test
    fun cancellingReturnsAtOnceAndStopsTheCoreCall() = runBlocking {
        val entered = CompletableDeferred<Long>()
        val cancelled = CompletableDeferred<Long>()
        val release = CountDownLatch(1)
        CloudyCore.transport = object : CoreTransport {
            override fun invoke(callId: Long, method: String, payload: ByteArray): ByteArray {
                entered.complete(callId)
                release.await(10, TimeUnit.SECONDS)
                return """{"ok":true}""".toByteArray()
            }
            override fun cancel(callId: Long) { cancelled.complete(callId) }
        }
        val call = async(Dispatchers.Default) { CloudyCore.version() }
        val id = withTimeout(5000) { entered.await() }
        withTimeout(2000) { call.cancelAndJoin() }
        assertTrue(call.isCancelled)
        assertEquals(id, withTimeout(2000) { cancelled.await() })
        release.countDown()
        answer { _, _ -> """{"ok":true,"data":{"version":"9"}}""" }
        assertEquals("9", CloudyCore.version().data)
    }

    @Test
    fun badTrackTextIsAResultNotACrash() = runBlocking {
        answer { _, _ -> error("not reached") }
        val res = CloudyCore.resolveSourceStream("not json", emptyList())
        assertFalse(res.ok)
        assertEquals("bad_request", res.code)
    }

    @Test
    fun emojiAndNulReachTheCoreUnchanged() = runBlocking {
        val title = "a\u0000b 😀 𠮷"
        answer { _, payload ->
            val line = JSONObject().put("text", JSONObject(payload).getString("text"))
            JSONObject().put("ok", true)
                .put("data", JSONObject().put("plain", true).put("lines", JSONArray().put(line))).toString()
        }
        val res = CloudyCore.parseLyrics(title)
        assertEquals(title, res.data?.lines?.single()?.text)
        assertTrue(res.data!!.plain)
    }

    @Test
    fun packagesGoToTheCoreSignedAndWhole() = runBlocking {
        answer { method, payload ->
            assertEquals("source.search", method)
            val pack = JSONObject(payload).getJSONArray("packs").getJSONObject(0)
            assertEquals("SIGNED", pack.getString("raw"))
            assertEquals("b", pack.getJSONArray("children").getString(0))
            """{"ok":true,"data":{"tracks":[{"sourceId":"s","key":"1","title":"歌","artists":["甲"],"candidates":[{"sourceId":"t","key":"2"}]}]}}"""
        }
        val track = CloudyCore.searchSources("歌", listOf(SourcePackSpec("SIGNED", listOf("b")))).data!!.single()
        assertEquals("t", JSONObject(track.rawJson).getJSONArray("candidates").getJSONObject(0).getString("sourceId"))
    }

    @Test
    fun matchesPointBackIntoTheLibrary() = runBlocking {
        answer { _, payload ->
            assertEquals("AC/DC", JSONObject(payload).getJSONArray("tracks").getJSONObject(0).getString("artist"))
            """{"ok":true,"data":{"matches":[{"status":"pending","tracks":[2,0],"reading":1}]}}"""
        }
        val entry = PlaylistImportEntry(1, "歌", emptyList(), "", 0, "", "", alternates = listOf(TitleReading("甲", listOf("乙"))))
        val song = LibrarySong("local", "ms:1", "歌", "AC/DC", "", 0)
        assertEquals(PlaylistMatch("pending", listOf(2, 0), 1), CloudyCore.matchPlaylist(listOf(entry), listOf(song)).data!!.single())
    }
}
