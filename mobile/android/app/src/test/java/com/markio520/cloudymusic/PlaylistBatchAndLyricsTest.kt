package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.ExportFormat
import com.markio520.cloudymusic.core.CloudyCore
import com.markio520.cloudymusic.core.CoreTransport
import com.markio520.cloudymusic.data.PlaylistExporter
import com.markio520.cloudymusic.model.BatchSelectionState
import com.markio520.cloudymusic.model.ImportPlan
import com.markio520.cloudymusic.model.ImportTrackRecord
import com.markio520.cloudymusic.model.importRecord
import com.markio520.cloudymusic.model.ImportTrackStatus
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlaylistExtraMeta
import com.markio520.cloudymusic.model.PlaylistImportRecord
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.RecentClearUndo
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.createPlaylistRemoveUndo
import com.markio520.cloudymusic.model.deduplicateTracks
import com.markio520.cloudymusic.model.effectiveLyricPositionMs
import com.markio520.cloudymusic.model.formatLyricsForCopy
import com.markio520.cloudymusic.model.groupRecentPlaysByDate
import com.markio520.cloudymusic.model.mergeReimportKeepingManual
import com.markio520.cloudymusic.model.restoreClearedRecentPlays
import com.markio520.cloudymusic.model.restoreRemovedTrackOrder
import com.markio520.cloudymusic.model.sortPlaylistsWithPinned
import com.markio520.cloudymusic.ui.screens.playlistTransferTargets
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PlaylistBatchAndLyricsTest {

    private fun track(
        id: String,
        title: String = "Song $id",
        artist: String = "Artist $id",
        album: String = "Album $id",
        durationMs: Long = 180_000L,
        uri: String = "content://media/$id",
        sourceId: String = "local",
        sourceKey: String = "ms:$id",
    ) = TrackItem(
        identityKey = id,
        title = title,
        artist = artist,
        album = album,
        durationMs = durationMs,
        uri = uri,
        sourceId = sourceId,
        sourceKey = sourceKey,
    )

    // ========================================================================
    // B01: 批量操作选择范围、筛选切换剔除隐藏项、按可见顺序提交
    // ========================================================================

    @Test
    fun mergeAndMoveRequireDistinctLivePlaylistIdsEvenWhenNamesMatch() {
        val source = PlaylistItem("origin", "同名歌单")
        val other = PlaylistItem("target", "同名歌单")
        val third = PlaylistItem("third", "其他")
        val choices = listOf(source, other, third, other.copy(trackCount = 3), PlaylistItem("", "无效"))
        assertEquals(listOf(other, third), playlistTransferTargets(source.id, choices))
        assertTrue(playlistTransferTargets(source.id, listOf(source)).isEmpty())
        assertTrue(playlistTransferTargets(source.id, listOf(other)).isEmpty())
        assertTrue(playlistTransferTargets("", choices).isEmpty())
        assertFalse(playlistTransferTargets(source.id, listOf(source, third)).any { it.id == other.id })
    }

    @Test
    fun batchSelectionSelectAllOnlyCoversVisibleTracksAndOrdersByVisible() {
        val t1 = track("k1", title = "Alpha")
        val t2 = track("k2", title = "Beta")
        val t3 = track("k3", title = "Gamma")
        val t4 = track("k4", title = "Delta")

        // 当前筛选仅可见 t3, t1
        val filteredVisible = listOf(t3, t1)
        val state = BatchSelectionState().selectAll(filteredVisible)

        assertTrue(state.active)
        assertEquals(setOf("k3", "k1"), state.selectedKeys)
        assertFalse(state.isSelected("k2"))
        assertFalse(state.isSelected("k4"))

        // 严格按当前可见顺序返回
        val ordered = state.orderedSelected(filteredVisible)
        assertEquals(listOf("k3", "k1"), ordered.map { it.identityKey })
    }

    @Test
    fun batchSelectionPrunesHiddenItemsWhenFilterChanges() {
        val t1 = track("k1")
        val t2 = track("k2")
        val t3 = track("k3")
        val initial = BatchSelectionState().selectAll(listOf(t1, t2, t3))

        // 切换筛选后只剩下 t2 可见
        val prune = initial.pruneToVisible(listOf(t2))
        assertEquals(2, prune.prunedCount)
        assertNotNull(prune.notice)
        assertEquals(setOf("k2"), prune.state.selectedKeys)
        assertEquals(listOf("k2"), prune.state.orderedSelected(listOf(t2)).map { it.identityKey })
    }

    // ========================================================================
    // B02: 移除撤销邻近恢复、去重、置顶排序
    // ========================================================================

    @Test
    fun pinnedPlaylistsComeFirst() {
        val metaMap = mapOf(
            "pl-2" to PlaylistExtraMeta("pl-2", description = "通勤精选", pinned = true, pinnedAt = 1000L),
            "pl-3" to PlaylistExtraMeta("pl-3", description = "深夜歌单", customCoverUri = "content://cover/3", pinned = true, pinnedAt = 2000L),
        )
        val playlists = listOf(
            PlaylistItem(id = "pl-1", name = "普通A"),
            PlaylistItem(id = "pl-2", name = "置顶较早"),
            PlaylistItem(id = "pl-3", name = "置顶最新"),
            PlaylistItem(id = "pl-4", name = "普通B"),
        )
        val sorted = sortPlaylistsWithPinned(playlists, metaMap)
        assertEquals(listOf("pl-3", "pl-2", "pl-1", "pl-4"), sorted.map { it.id })
    }

    @Test
    fun restoreRemovedTrackOrderUsesExactNeighborPositionNotEnd() {
        val t1 = track("k1")
        val t2 = track("k2")
        val t3 = track("k3")
        val t4 = track("k4")
        val original = listOf(t1, t2, t3, t4)

        val undo = createPlaylistRemoveUndo("pl-1", original, removedIndex = 1)!!
        assertEquals("k1", undo.prevNeighborKey)
        assertEquals("k3", undo.nextNeighborKey)

        // 正常情况：原前驱仍在，精确插回 k1 之后
        val afterRemove = listOf("k1", "k3", "k4")
        assertEquals(listOf("k1", "k2", "k3", "k4"), restoreRemovedTrackOrder(afterRemove, undo))

        // 前驱被删但后继仍在：精确插回 k3 之前
        val prevAlsoRemoved = listOf("k3", "k4")
        assertEquals(listOf("k2", "k3", "k4"), restoreRemovedTrackOrder(prevAlsoRemoved, undo))

        // 首曲移除后恢复：无前驱，插回原后继之前（索引 0）
        val firstUndo = createPlaylistRemoveUndo("pl-1", original, removedIndex = 0)!!
        assertEquals(listOf("k1", "k2", "k3", "k4"), restoreRemovedTrackOrder(listOf("k2", "k3", "k4"), firstUndo))
    }

    @Test
    fun deduplicateTracksRemovesIdentityAndNormalizedDuplicates() {
        val a1 = track("k1", title = "晴天", artist = "周杰伦", album = "叶惠美")
        val a2SameId = track("k1", title = "晴天", artist = "周杰伦", album = "叶惠美")
        val a3SameMeta = track("k9", title = " 晴天 ", artist = "周杰伦", album = "叶惠美", sourceKey = "ms:9")
        val b1 = track("k2", title = "七里香", artist = "周杰伦", album = "七里香")

        val res = deduplicateTracks(listOf(a1, a2SameId, a3SameMeta, b1))
        assertEquals(listOf("k1", "k2"), res.kept.map { it.identityKey })
        assertEquals(2, res.removed.size)
    }

    // ========================================================================
    // B03: 重新导入保护手动加入歌曲与已锁定匹配项
    // ========================================================================

    @Test
    fun mergeReimportPreservesManualTracksAndLockedMatches() {
        val existing = listOf("local:locked-a", "import:pending-b", "local:manual-1")
        val record = PlaylistImportRecord(
            playlistId = "pl-import",
            sourceName = "fav.m3u8",
            format = "m3u8",
            importedAt = 1_700_000_000_000L,
            totalRawRows = 2,
            matchedCount = 1,
            pendingCount = 1,
            duplicateCount = 0,
            failedCount = 0,
            items = listOf(
                ImportTrackRecord(
                    id = "item-1",
                    rawTitle = "夜曲",
                    rawArtist = "周杰伦",
                    status = ImportTrackStatus.MATCHED,
                    matchedIdentityKey = "local:locked-a",
                    locked = true,
                ),
                ImportTrackRecord(
                    id = "item-2",
                    rawTitle = "稻香",
                    rawArtist = "周杰伦",
                    status = ImportTrackStatus.PENDING,
                    matchedIdentityKey = "import:pending-b",
                    locked = false,
                ),
            ),
        )

        // 重新导入产生新匹配：夜曲尝试换成 local:other-a（应被锁定保护拦截），稻香新匹配为 local:resolved-b，并新增 local:new-c
        val newPlan = listOf(
            track("local:other-a", title = "夜曲", artist = "周杰伦"),
            track("local:resolved-b", title = "稻香", artist = "周杰伦"),
            track("local:new-c", title = "花海", artist = "周杰伦"),
        )

        val merged = mergeReimportKeepingManual(
            existing, record,
            ImportPlan(newPlan, 0, 0).importRecord("pl-import", null, "fav.m3u8", 1L, record).items,
        )
        assertTrue("锁定项必须保留", "local:locked-a" in merged)
        assertFalse("锁定项不应被新匹配覆盖", "local:other-a" in merged)
        assertTrue("未锁定待匹配项应更新为新匹配", "local:resolved-b" in merged)
        assertFalse("旧未锁定待匹配占位符不应残留", "import:pending-b" in merged)
        assertTrue("新增曲目应纳入", "local:new-c" in merged)
        assertTrue("手动加入曲目必须保留", "local:manual-1" in merged)

        // 验证导入记录 JSON 序列化往返
        assertEquals(record, PlaylistImportRecord.fromJson(record.toJson()))
    }

    // ========================================================================
    // B04: M3U8 / CSV / JSON 导出内容、转义与无 URI 跳过计数
    // ========================================================================

    /** The text of the files is the shared core's; here: what it is given, and that a failure is not hidden. */
    @Test
    fun exportsHandEverySongToTheCoreWithThePlaceOfItsFile() = runBlocking {
        val asked = mutableListOf<JSONObject>()
        var reply = """{"ok":true,"data":{"content":"x","mimeType":"text/csv","extension":"csv","count":2}}"""
        val before = CloudyCore.transport
        CloudyCore.transport = object : CoreTransport {
            override fun invoke(callId: Long, method: String, payload: ByteArray): ByteArray {
                asked += JSONObject(String(payload)).put("method", method)
                return reply.toByteArray()
            }
            override fun cancel(callId: Long) = Unit
        }
        try {
            val tracks = listOf(
                track(id = "k1", title = "Hello, \"World\"", artist = "A, B", album = "Line1\nLine2", durationMs = 215_000L, uri = "content://media/1"),
                track(id = "k2", title = "Pending Track", artist = "Unknown", album = "", durationMs = 0L, uri = ""),
            )
            val result = PlaylistExporter.export("My List", ExportFormat.CSV, tracks, mapOf("k1" to "周杰伦/a.flac"))
            assertEquals(2, result.data?.count)
            val request = asked.single()
            assertEquals("csv", request.getString("format"))
            assertFalse(request.toString().contains("content:"))
            val songs = request.getJSONArray("tracks")
            assertEquals(2, songs.length())
            assertEquals("Hello, \"World\"", songs.getJSONObject(0).getString("title"))
            assertEquals("Line1\nLine2", songs.getJSONObject(0).getString("album"))
            assertEquals(215_000L, songs.getJSONObject(0).getLong("durationMs"))
            assertTrue(songs.getJSONObject(0).toString().contains("a.flac"))

            reply = """{"ok":true,"data":{"content":"#EXTM3U","extension":"m3u8","count":1,"skipped":1}}"""
            val m3u8 = PlaylistExporter.export("My List", ExportFormat.M3U8, tracks, mapOf("k1" to "a.flac"))
            assertEquals("1 首，跳过 1 首无路径歌曲", PlaylistExporter.summary(checkNotNull(m3u8.data)))
            assertEquals("共 2 首", PlaylistExporter.summary(checkNotNull(result.data)))

            reply = """{"ok":false,"error":"没有歌曲"}"""
            val failed = PlaylistExporter.export("My List", ExportFormat.JSON, tracks)
            assertEquals(null, failed.data)
            assertEquals("没有歌曲", failed.error)
        } finally {
            CloudyCore.transport = before
        }
    }

    // ========================================================================
    // B05: 最近播放按本地日期分组与清空撤销（保留期间新播放）
    // ========================================================================

    @Test
    fun recentPlaysGroupByLocalDateAndRestorePreservesNewPlays() {
        val zone = ZoneId.of("Asia/Shanghai")
        val todayNoon = LocalDate.of(2026, 12, 23).atTime(12, 0).atZone(zone).toInstant().toEpochMilli()
        val todayMorning = LocalDate.of(2026, 12, 23).atTime(9, 0).atZone(zone).toInstant().toEpochMilli()
        val yesterdayEve = LocalDate.of(2026, 12, 22).atTime(20, 0).atZone(zone).toInstant().toEpochMilli()
        val earlierDay = LocalDate.of(2026, 12, 18).atTime(15, 0).atZone(zone).toInstant().toEpochMilli()

        val t1 = track("k1")
        val t2 = track("k2")
        val t3 = track("k3")
        val tNew = track("k4")

        val groups = groupRecentPlaysByDate(
            items = listOf(t3 to earlierDay, t1 to todayMorning, t2 to yesterdayEve),
            nowMillis = todayNoon,
            zoneId = zone,
        )
        assertEquals(listOf("今天", "昨天", "2026年12月18日"), groups.map { it.dateLabel })
        assertEquals("k1", groups[0].items.single().first.identityKey)
        assertEquals("k2", groups[1].items.single().first.identityKey)
        assertEquals("k3", groups[2].items.single().first.identityKey)

        // 清空后又新播了 tNew，撤销时两者都保留且按时间倒序
        val undo = RecentClearUndo(
            clearedItems = listOf(t1 to todayMorning, t2 to yesterdayEve),
            clearedAt = todayNoon,
        )
        val afterNewPlay = listOf(tNew to (todayNoon + 60_000L))
        val restored = restoreClearedRecentPlays(afterNewPlay, undo)
        assertEquals(listOf("k4", "k1", "k2"), restored.map { it.first.identityKey })
    }

    // ========================================================================
    // E01: 歌词偏好序列化、偏移调节、有效时间与复制格式化
    // ========================================================================

    @Test
    fun lyricsPrefsOffsetStepResetJsonRoundTripAndCopyFormatting() {
        val prefs = LyricsUserPrefs()
            .withFontScale(1.25f)
            .withDisplayMode(LyricDisplayMode.BILINGUAL)
            .stepOffsetLater("k1")
            .stepOffsetLater("k1")
            .stepOffsetEarlier("k2")
            .bindLocalLyrics("k1", "content://lyrics/k1.lrc")

        assertEquals(1000L, prefs.offsetFor("k1"))
        assertEquals(-500L, prefs.offsetFor("k2"))
        assertEquals(11_000L, effectiveLyricPositionMs(10_000L, prefs.offsetFor("k1")))
        assertEquals(0L, effectiveLyricPositionMs(200L, prefs.offsetFor("k2")))

        val roundTrip = LyricsUserPrefs.fromJson(prefs.toJson())
        assertEquals(prefs, roundTrip)

        val reset = roundTrip.resetOffset("k1")
        assertEquals(0L, reset.offsetFor("k1"))
        assertFalse("k1" in reset.trackOffsetsMs)

        val lines = listOf(
            LyricLine(startMs = 1000L, endMs = 3000L, text = "Hello world", translation = "你好世界", roman = "he-lo"),
            LyricLine(startMs = 4000L, endMs = 6000L, text = "Cloudy Music", translation = "", roman = ""),
        )
        assertEquals("Hello world\nCloudy Music", formatLyricsForCopy(lines, LyricDisplayMode.ORIGINAL))
        assertEquals("你好世界\nCloudy Music", formatLyricsForCopy(lines, LyricDisplayMode.TRANSLATION))
        assertEquals("he-lo\nCloudy Music", formatLyricsForCopy(lines, LyricDisplayMode.ROMAN))
        assertEquals("Hello world\n你好世界\nCloudy Music", formatLyricsForCopy(lines, LyricDisplayMode.BILINGUAL))
    }
}
