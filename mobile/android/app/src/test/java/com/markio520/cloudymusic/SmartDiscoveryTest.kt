package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.discovery.AutoSmartPlaylistType
import com.markio520.cloudymusic.data.discovery.CUSTOM_SMART_PLAYLISTS_KV_KEY
import com.markio520.cloudymusic.data.discovery.CustomSmartPlaylist
import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SearchNormalizer
import com.markio520.cloudymusic.data.discovery.SearchQualityFilter
import com.markio520.cloudymusic.data.discovery.SearchSortBy
import com.markio520.cloudymusic.data.discovery.SearchSourceFilter
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.discovery.SmartMatchMode
import com.markio520.cloudymusic.data.discovery.SmartRule
import com.markio520.cloudymusic.data.discovery.SmartRuleField
import com.markio520.cloudymusic.data.discovery.SmartSortBy
import com.markio520.cloudymusic.data.discovery.TrackListeningStats
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SmartDiscoveryTest {

    private val dayMs = 24L * 60L * 60L * 1000L
    private val nowMs = 1_760_000_000_000L // Fixed deterministic timestamp

    private fun sampleContext(): DiscoveryContext {
        val tracks = listOf(
            TrackItem(
                identityKey = "local:ms:1",
                title = "晴天",
                artist = "周杰伦",
                album = "叶惠美",
                durationMs = 269_000L,
                uri = "file:///storage/emulated/0/Music/Jay/qingtian.flac",
                coverUri = "file:///covers/yehuimei.jpg",
                sourceId = "local",
                format = "FLAC",
                sampleRateHz = 96_000,
                bitrateKbps = 2400,
                lyricsText = "[00:12.00]故事的小黄花\n[00:16.00]从出生那年就飘着",
                addedAt = nowMs - 2 * dayMs,
            ),
            TrackItem(
                identityKey = "local:ms:2",
                title = "夜曲",
                artist = "周杰伦 / 洪敬尧",
                album = "十一月的萧邦",
                durationMs = 226_000L,
                uri = "file:///storage/emulated/0/Music/Jay/yequ.flac",
                coverUri = "file:///covers/chopin.jpg",
                sourceId = "local",
                format = "FLAC",
                sampleRateHz = 44_100,
                bitrateKbps = 950,
                lyricsText = "[00:20.00]一群嗜血的蚂蚁被腐肉所吸引",
                addedAt = nowMs - 45 * dayMs,
            ),
            TrackItem(
                identityKey = "cloud:3",
                title = "富士山下",
                artist = "陈奕迅",
                album = "What's Going On...?",
                durationMs = 259_000L,
                uri = "https://example.invalid/stream/3",
                coverUri = "file:///covers/eason.jpg",
                sourceId = "cloud",
                format = "MP3",
                sampleRateHz = 44_100,
                bitrateKbps = 320,
                lyricsText = "[00:30.00]谁都只得那双手靠拥抱亦难任你拥有",
                addedAt = nowMs - 10 * dayMs,
            ),
            TrackItem(
                identityKey = "cloud:4",
                title = "海阔天空",
                artist = "Beyond",
                album = "乐与怒",
                durationMs = 326_000L,
                uri = "https://example.invalid/stream/4",
                coverUri = "",
                sourceId = "download",
                format = "WAV",
                sampleRateHz = 48_000,
                bitrateKbps = 1411,
                lyricsText = "[00:45.00]原谅我这一生不羁放纵爱自由",
                addedAt = nowMs - 60 * dayMs,
            ),
            TrackItem(
                identityKey = "local:saf:5",
                title = "稻香",
                artist = "周杰伦 feat. 合唱团",
                album = "魔杰座",
                durationMs = 223_000L,
                uri = "file:///storage/emulated/0/Music/Lossless/daoxiang.mp3",
                coverUri = "",
                sourceId = "local",
                format = "MP3",
                sampleRateHz = 44_100,
                bitrateKbps = 128,
                lyricsText = "[00:10.00]还记得你说家是唯一的城堡",
                addedAt = nowMs - 5 * dayMs,
            ),
            TrackItem(
                identityKey = "local:ms:6",
                title = "孤勇者",
                artist = "陈奕迅 & 英雄联盟",
                album = "",
                durationMs = 256_000L,
                uri = "file:///storage/emulated/0/Music/Singles/guyongzhe.dsf",
                coverUri = "",
                sourceId = "local",
                format = "DSF",
                sampleRateHz = 2_822_400,
                bitrateKbps = 5644,
                lyricsText = "[01:00.00]爱你孤身走暗巷",
                addedAt = nowMs - 1 * dayMs,
            ),
        )

        val stats = mapOf(
            "local:ms:1" to TrackListeningStats(
                playCount = 15,
                lastPlayedAtMs = nowMs - 1 * dayMs,
                favoritedAtMs = nowMs - 1 * dayMs,
                recentRepeatCount = 4,
                isDownloaded = true,
                folderPath = "/storage/emulated/0/Music/Jay",
                discNumber = 1,
                trackNumber = 3,
                albumArtist = "周杰伦",
                year = 2003,
                bitDepth = 24,
            ),
            "local:ms:2" to TrackListeningStats(
                playCount = 8,
                lastPlayedAtMs = nowMs - 40 * dayMs,
                favoritedAtMs = nowMs - 20 * dayMs,
                recentRepeatCount = 0,
                isDownloaded = false,
                folderPath = "/storage/emulated/0/Music/Jay",
                discNumber = 1,
                trackNumber = 1,
                albumArtist = "周杰伦",
                year = 2005,
                bitDepth = 16,
            ),
            "cloud:3" to TrackListeningStats(
                playCount = 25,
                lastPlayedAtMs = nowMs - 2 * dayMs,
                favoritedAtMs = nowMs - 5 * dayMs,
                recentRepeatCount = 5,
                isDownloaded = false,
                folderPath = "",
                discNumber = 1,
                trackNumber = 2,
                albumArtist = "陈奕迅",
                year = 2006,
            ),
            "cloud:4" to TrackListeningStats(
                playCount = 0,
                lastPlayedAtMs = 0L,
                favoritedAtMs = 0L,
                recentRepeatCount = 0,
                isDownloaded = true,
                folderPath = "/storage/emulated/0/Music/Classic",
                discNumber = 1,
                trackNumber = 1,
                albumArtist = "Beyond",
                year = 1993,
            ),
            "local:saf:5" to TrackListeningStats(
                playCount = 0,
                lastPlayedAtMs = 0L,
                favoritedAtMs = 0L,
                recentRepeatCount = 0,
                isDownloaded = false,
                folderPath = "/storage/emulated/0/Music/Lossless",
                discNumber = 1,
                trackNumber = 5,
                albumArtist = "周杰伦",
                year = 2008,
            ),
            "local:ms:6" to TrackListeningStats(
                playCount = 4,
                lastPlayedAtMs = nowMs - 3 * dayMs,
                favoritedAtMs = 0L,
                recentRepeatCount = 1,
                isDownloaded = false,
                folderPath = "/storage/emulated/0/Music/Singles",
                discNumber = 1,
                trackNumber = 1,
                year = 2021,
            ),
        )

        val playlists = listOf(
            PlaylistItem(id = "pl:1", name = "深夜循环歌单", trackCount = 12),
            PlaylistItem(id = "pl:2", name = "周杰伦经典精选", trackCount = 20),
        )

        return DiscoveryContext(
            tracks = tracks,
            favoriteIds = setOf("local:ms:1", "local:ms:2", "cloud:3"),
            statsByTrackId = stats,
            downloadedIds = setOf("local:ms:1", "cloud:4"),
            playlists = playlists,
            nowMs = nowMs,
        )
    }

    // ==================== I01 Tests ====================

    @Test
    fun i01_all12AutoSmartPlaylistsResolveAccurately() {
        val ctx = sampleContext()
        assertEquals(12, AutoSmartPlaylistType.entries.size)

        val recentAdded = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.RECENT_ADDED, ctx)
        assertEquals("local:ms:6", recentAdded.first().identityKey)
        assertEquals("cloud:4", recentAdded.last().identityKey)

        val recentPlayed = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.RECENT_PLAYED, ctx)
        assertEquals(listOf("local:ms:1", "cloud:3", "local:ms:6", "local:ms:2"), recentPlayed.map { it.identityKey })

        val mostPlayed = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.MOST_PLAYED, ctx)
        assertEquals(listOf("cloud:3", "local:ms:1", "local:ms:2", "local:ms:6"), mostPlayed.map { it.identityKey })

        val recentFav = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.RECENT_FAVORITED, ctx)
        assertEquals(listOf("local:ms:1", "cloud:3", "local:ms:2"), recentFav.map { it.identityKey })

        val longUnplayed = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.LONG_UNPLAYED, ctx)
        val longIds = longUnplayed.map { it.identityKey }.toSet()
        assertTrue("local:ms:2" in longIds) // played 40 days ago
        assertTrue("cloud:4" in longIds) // added 60 days ago, never played
        assertFalse("local:ms:1" in longIds) // played 1 day ago

        val neverPlayed = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.NEVER_PLAYED, ctx)
        assertEquals(setOf("cloud:4", "local:saf:5"), neverPlayed.map { it.identityKey }.toSet())

        val lossless = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.LOSSLESS, ctx)
        assertEquals(setOf("local:ms:1", "local:ms:2", "cloud:4", "local:ms:6"), lossless.map { it.identityKey }.toSet())

        val hiRes = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.HI_RES, ctx)
        assertEquals(setOf("local:ms:1", "local:ms:6"), hiRes.map { it.identityKey }.toSet())

        val downloaded = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.DOWNLOADED, ctx)
        assertEquals(setOf("local:ms:1", "cloud:4"), downloaded.map { it.identityKey }.toSet())

        val local = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.LOCAL, ctx)
        assertEquals(setOf("local:ms:1", "local:ms:2", "local:saf:5", "local:ms:6"), local.map { it.identityKey }.toSet())

        val repeated = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.RECENT_REPEATED, ctx)
        assertEquals(setOf("cloud:3", "local:ms:1", "local:ms:6"), repeated.map { it.identityKey }.toSet())

        val todayA = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.TODAY_RECOMMEND, ctx)
        val todayB = SmartDiscoveryEngine.resolveAutoSmartPlaylist(AutoSmartPlaylistType.TODAY_RECOMMEND, ctx)
        assertEquals(todayA.map { it.identityKey }, todayB.map { it.identityKey })
        assertTrue(todayA.isNotEmpty())
    }

    // ==================== I02 Tests ====================

    @Test
    fun i02_customSmartPlaylistAllAnySortLimitAndJsonPersistence() {
        val ctx = sampleContext()

        val allRulePlaylist = CustomSmartPlaylist(
            id = "smart:jay_lossless",
            name = "周杰伦无损",
            matchMode = SmartMatchMode.ALL,
            rules = listOf(
                SmartRule(SmartRuleField.ARTIST, "周杰伦"),
                SmartRule(SmartRuleField.FORMAT_QUALITY, "SQ"),
                SmartRule(SmartRuleField.KEYWORD_EXCLUDE, "稻香"),
            ),
            sortBy = SmartSortBy.PLAY_COUNT_DESC,
            maxCount = 10,
            createdAtMs = nowMs,
        )
        val allResult = SmartDiscoveryEngine.evaluateCustomSmartPlaylist(allRulePlaylist, ctx)
        assertEquals(listOf("local:ms:1", "local:ms:2"), allResult.map { it.identityKey })

        val anyRulePlaylist = CustomSmartPlaylist(
            id = "smart:any_mix",
            name = "Hi-Res 或高时长",
            matchMode = SmartMatchMode.ANY,
            rules = listOf(
                SmartRule(SmartRuleField.FORMAT_QUALITY, "Hi-Res"),
                SmartRule(SmartRuleField.DURATION_MIN_SEC, "300"),
            ),
            sortBy = SmartSortBy.DURATION_DESC,
            maxCount = 2,
            createdAtMs = nowMs,
        )
        val anyResult = SmartDiscoveryEngine.evaluateCustomSmartPlaylist(anyRulePlaylist, ctx)
        assertEquals(2, anyResult.size)
        assertEquals("cloud:4", anyResult[0].identityKey) // 326s longest

        val numericRulePlaylist = CustomSmartPlaylist(
            id = "smart:numeric",
            name = "近7天收藏",
            matchMode = SmartMatchMode.ALL,
            rules = listOf(
                SmartRule(SmartRuleField.ADDED_WITHIN_DAYS, "7"),
                SmartRule(SmartRuleField.FAVORITE, "true"),
                SmartRule(SmartRuleField.PLAY_COUNT_MIN, "10"),
                SmartRule(SmartRuleField.PLAY_COUNT_MAX, "20"),
                SmartRule(SmartRuleField.FOLDER, "Jay"),
            ),
            sortBy = SmartSortBy.TITLE,
            maxCount = 50,
            createdAtMs = nowMs,
        )
        val numericResult = SmartDiscoveryEngine.evaluateCustomSmartPlaylist(numericRulePlaylist, ctx)
        assertEquals(listOf("local:ms:1"), numericResult.map { it.identityKey })

        // JSON persistence round-trip
        assertEquals("custom_smart_playlists_v1", CUSTOM_SMART_PLAYLISTS_KV_KEY)
        val rawJson = SmartDiscoveryEngine.serializeCustomSmartPlaylists(listOf(allRulePlaylist, anyRulePlaylist))
        val restored = SmartDiscoveryEngine.deserializeCustomSmartPlaylists(rawJson)
        assertEquals(2, restored.size)
        assertEquals(allRulePlaylist.id, restored[0].id)
        assertEquals(allRulePlaylist.name, restored[0].name)
        assertEquals(allRulePlaylist.matchMode, restored[0].matchMode)
        assertEquals(allRulePlaylist.rules, restored[0].rules)
        assertEquals(anyRulePlaylist.sortBy, restored[1].sortBy)
        assertEquals(anyRulePlaylist.maxCount, restored[1].maxCount)

        // Malformed JSON resilience
        assertTrue(SmartDiscoveryEngine.deserializeCustomSmartPlaylists("not-valid-json").isEmpty())
    }

    // ==================== I03 Tests ====================

    @Test
    fun i03_artistSplittingAndAggregation() {
        assertEquals(
            listOf("周杰伦", "洪敬尧", "陈奕迅", "Beyond"),
            SmartDiscoveryEngine.splitArtists("周杰伦 / 洪敬尧、陈奕迅 & Beyond"),
        )
        assertEquals(
            listOf("周杰伦", "合唱团"),
            SmartDiscoveryEngine.splitArtists("周杰伦 feat. 合唱团"),
        )

        val ctx = sampleContext()
        val jay = SmartDiscoveryEngine.buildArtistDetail("周杰伦", ctx)
        assertEquals("周杰伦", jay.name)
        assertEquals(3, jay.tracks.size)
        assertEquals(3, jay.albums.size)
        assertEquals(2, jay.favoriteTracks.size)
        assertEquals(listOf("local:ms:1", "local:ms:2"), jay.recentTracks.map { it.identityKey })
        assertEquals(listOf("local:ms:1", "local:ms:2"), jay.mostPlayedTracks.map { it.identityKey })
        assertEquals("file:///covers/yehuimei.jpg", jay.coverUri)
    }

    // ==================== I04 Tests ====================

    @Test
    fun i04_albumMultiDiscSameTitleCompilationAndUnknownHandling() {
        val tracks = listOf(
            TrackItem(identityKey = "a1", title = "Disc2 Track1", artist = "歌手甲", album = "同名专辑", durationMs = 200_000L),
            TrackItem(identityKey = "a2", title = "Disc1 Track2", artist = "歌手甲", album = "同名专辑", durationMs = 180_000L),
            TrackItem(identityKey = "a3", title = "Disc1 Track1", artist = "歌手甲", album = "同名专辑", durationMs = 150_000L),
            // Same album title, different artist
            TrackItem(identityKey = "b1", title = "另一首", artist = "歌手乙", album = "同名专辑", durationMs = 210_000L),
            // Compilation album
            TrackItem(identityKey = "c1", title = "合辑一", artist = "歌手丙", album = "华语金曲榜", durationMs = 240_000L),
            TrackItem(identityKey = "c2", title = "合辑二", artist = "歌手丁", album = "华语金曲榜", durationMs = 230_000L),
            // Related album by 歌手甲
            TrackItem(identityKey = "a4", title = "新专曲目", artist = "歌手甲", album = "第二张专辑", durationMs = 190_000L),
            // Unknown album
            TrackItem(identityKey = "u1", title = "无专辑单曲", artist = "独立音乐人", album = "", durationMs = 170_000L),
        )
        val stats = mapOf(
            "a1" to TrackListeningStats(discNumber = 2, trackNumber = 1, albumArtist = "歌手甲", year = 2020),
            "a2" to TrackListeningStats(discNumber = 1, trackNumber = 2, albumArtist = "歌手甲", year = 2020),
            "a3" to TrackListeningStats(discNumber = 1, trackNumber = 1, albumArtist = "歌手甲", year = 2020),
            "b1" to TrackListeningStats(discNumber = 1, trackNumber = 1, albumArtist = "歌手乙", year = 2022),
            "c1" to TrackListeningStats(discNumber = 1, trackNumber = 1, albumArtist = "Various Artists", year = 2021),
            "c2" to TrackListeningStats(discNumber = 1, trackNumber = 2, albumArtist = "Various Artists", year = 2021),
            "a4" to TrackListeningStats(discNumber = 1, trackNumber = 1, albumArtist = "歌手甲", year = 2021),
        )
        val ctx = DiscoveryContext(tracks = tracks, statsByTrackId = stats, nowMs = nowMs)
        val albums = SmartDiscoveryEngine.buildAllAlbums(ctx)

        // Expect 5 distinct albums: 歌手甲《同名专辑》, 歌手乙《同名专辑》, 华语金曲榜(合辑), 歌手甲《第二张专辑》, 未知专辑
        assertEquals(5, albums.size)

        val albumA = SmartDiscoveryEngine.buildAlbumDetailByTitleAndArtist("同名专辑", "歌手甲", ctx)
        assertNotNull(albumA)
        requireNotNull(albumA)
        assertEquals(2, albumA.discGroups.size)
        assertEquals(listOf("a3", "a2"), albumA.discGroups[1]?.map { it.identityKey })
        assertEquals(listOf("a1"), albumA.discGroups[2]?.map { it.identityKey })
        assertEquals(530_000L, albumA.totalDurationMs)
        assertFalse(albumA.isCompilation)
        assertFalse(albumA.isUnknown)
        assertTrue(albumA.relatedAlbums.any { it.title == "第二张专辑" })

        val albumB = SmartDiscoveryEngine.buildAlbumDetailByTitleAndArtist("同名专辑", "歌手乙", ctx)
        assertNotNull(albumB)
        assertFalse(albumA.key == albumB?.key)

        val compilation = albums.firstOrNull { it.isCompilation }
        assertNotNull(compilation)
        assertEquals(2, compilation?.trackCount)

        val unknown = albums.firstOrNull { it.isUnknown }
        assertNotNull(unknown)
        assertEquals("未知专辑", unknown?.title)
        assertEquals(1, unknown?.trackCount)
    }

    // ==================== I05 Tests ====================

    @Test
    fun i05_searchNormalizationPinyinLyricsFiltersAndHighlights() {
        // Full-width to half-width & case normalization
        assertEquals("hello world(remix)", SearchNormalizer.normalize("ＨＥＬＬＯ　ＷＯＲＬＤ（Ｒｅｍｉｘ）"))

        // Pinyin initials & full pinyin
        assertEquals("zjl", SearchNormalizer.toPinyinInitials("周杰伦"))
        assertEquals("zhoujielun", SearchNormalizer.toPinyinFull("周杰伦"))
        assertEquals("qt", SearchNormalizer.toPinyinInitials("晴天"))
        assertEquals("qingtian", SearchNormalizer.toPinyinFull("晴天"))
        assertEquals("hktk", SearchNormalizer.toPinyinInitials("海阔天空"))

        val ctx = sampleContext()

        // 1. Pinyin initials search + highlight range mapping
        val initialsRes = SmartDiscoveryEngine.searchEnhanced("zjl", ctx)
        assertTrue(initialsRes.artists.any { it.artist.name == "周杰伦" })
        assertTrue(initialsRes.tracks.any { it.track.identityKey == "local:ms:1" })
        assertEquals(listOf(0..2), SearchNormalizer.highlightRanges("周杰伦", "zjl"))

        // 2. Full pinyin search + highlight range mapping
        val fullPinyinRes = SmartDiscoveryEngine.searchEnhanced("qingtian", ctx)
        assertEquals("local:ms:1", fullPinyinRes.tracks.first().track.identityKey)
        assertEquals(listOf(0..1), SearchNormalizer.highlightRanges("晴天", "qingtian"))

        // 3. Multi-keyword search across artist + title
        val multiRes = SmartDiscoveryEngine.searchEnhanced("周杰伦 稻香", ctx)
        assertEquals(listOf("local:saf:5"), multiRes.tracks.map { it.track.identityKey })

        // 4. Lyrics search & snippet
        val lyricsRes = SmartDiscoveryEngine.searchEnhanced("小黄花", ctx)
        assertEquals(1, lyricsRes.tracks.size)
        assertEquals("local:ms:1", lyricsRes.tracks[0].track.identityKey)
        assertTrue(lyricsRes.tracks[0].matchedInLyrics)
        assertTrue(lyricsRes.tracks[0].lyricsSnippet.contains("小黄花"))

        // 5. Playlist & Folder search hits
        val plRes = SmartDiscoveryEngine.searchEnhanced("深夜", ctx)
        assertEquals(1, plRes.playlists.size)
        assertEquals("pl:1", plRes.playlists[0].playlist.id)

        val folderRes = SmartDiscoveryEngine.searchEnhanced("Lossless", ctx)
        assertTrue(folderRes.folders.any { it.folderName.equals("Lossless", ignoreCase = true) })

        // 6. Quality & source filters + sorting
        val hiResLocal = SmartDiscoveryEngine.searchEnhanced(
            query = "e",
            context = ctx,
            sortBy = SearchSortBy.QUALITY,
            qualityFilter = SearchQualityFilter.HI_RES,
            sourceFilter = SearchSourceFilter.LOCAL,
        )
        assertTrue(hiResLocal.tracks.all { it.track.isLocal && SmartDiscoveryEngine.isHiResTrack(it.track, ctx.statsOf(it.track)) })

        // 7. Full-width query highlighting on half-width text
        val fwHighlights = SearchNormalizer.highlightRanges("What's Going On...?", "ＧＯＩＮＧ")
        assertEquals(listOf(7..11), fwHighlights)
    }

    @Test
    fun searchSnapshotReusesIndexWithoutLeakingResultsAcrossQueriesOrCopies() {
        val ctx = sampleContext()
        val first = SmartDiscoveryEngine.searchEnhanced("zjl 晴天", ctx)
        val index = ctx.searchIndex
        assertEquals(listOf("local:ms:1"), first.tracks.map { it.track.identityKey })
        assertEquals(listOf(0..1), first.tracks.single().titleHighlights)
        assertEquals(listOf(0..2), first.tracks.single().artistHighlights)
        assertTrue(SmartDiscoveryEngine.searchEnhanced("absent987654", ctx).isEmpty)
        assertEquals(first, SmartDiscoveryEngine.searchEnhanced("zjl 晴天", ctx))
        assertTrue(index === ctx.searchIndex)
        val revised = ctx.copy(tracks = ctx.tracks.drop(1))
        assertTrue(SmartDiscoveryEngine.searchEnhanced("zjl 晴天", revised).tracks.isEmpty())
        assertFalse(revised.searchIndex === index)
    }

    @Test
    fun searchGroupingKeepsCompleteMatchingCollectionsAndStableSuggestions() {
        val ctx = sampleContext()
        val result = SmartDiscoveryEngine.searchEnhanced("zjl", ctx)
        val jay = result.artists.single { it.artist.name == "周杰伦" }.artist
        assertEquals(SmartDiscoveryEngine.buildArtistDetail("周杰伦", ctx), jay)
        val album = SmartDiscoveryEngine.searchEnhanced("叶惠美 zjl", ctx).albums.single().album
        assertEquals(listOf("local:ms:1"), album.allTracks.map { it.identityKey })
        assertEquals(2003, album.year)
        val titles = listOf("song 10", "song 03", "song 01", "song 03", "song", "song 02")
        val snapshot = DiscoveryContext(titles.mapIndexed { i, t -> TrackItem("$i", t, "song 03", "song 02") })
        assertEquals(listOf("song", "song 01", "song 02"), SmartDiscoveryEngine.suggestQueries("song", snapshot, 3))
        assertEquals(listOf("song"), SmartDiscoveryEngine.suggestQueries("", snapshot, 0))
    }

    @Test
    fun searchMixedTermsLyricsAndHighlightsPreserveCharacterOffsets() {
        val lyrics = "[00:00.00]小黄花\n" + "临时文本".repeat(10_000)
        val track = TrackItem("x", "晴天", "周杰伦", lyricsText = lyrics)
        val ctx = DiscoveryContext(listOf(track))
        val hit = SmartDiscoveryEngine.searchEnhanced("小黄花 zjl", ctx).tracks.single()
        assertEquals("小黄花", hit.lyricsSnippet)
        assertTrue(hit.matchedInLyrics)
        assertEquals(listOf(0..2), hit.artistHighlights)
        // "nzhou" crosses qingtian/zhoujielun and only contributes to the filter.
        assertEquals(180, SmartDiscoveryEngine.searchEnhanced("晴天 nzhou", ctx).tracks.single().score)
        assertEquals(listOf(2..4), SearchNormalizer.highlightRanges("  周杰伦  ”", "ｚｊｌ"))
        assertEquals(listOf(1..2, 5..6), SearchNormalizer.highlightRanges(" 晴天  晴天", "晴天"))
    }

    @Test
    fun searchFiltersAndSortRemainIndependentOnTheSameIndex() {
        val ctx = sampleContext()
        val local = SmartDiscoveryEngine.searchEnhanced("zjl", ctx, SearchSortBy.DURATION,
            SearchQualityFilter.LOSSLESS, SearchSourceFilter.LOCAL)
        assertEquals(listOf("local:ms:1", "local:ms:2"), local.tracks.map { it.track.identityKey })
        val downloaded = SmartDiscoveryEngine.searchEnhanced("zjl", ctx, SearchSortBy.ARTIST,
            SearchQualityFilter.ALL, SearchSourceFilter.DOWNLOADED)
        assertEquals(listOf("local:ms:1"), downloaded.tracks.map { it.track.identityKey })
        val online = SmartDiscoveryEngine.searchEnhanced("陈奕迅", ctx, SearchSortBy.QUALITY,
            SearchQualityFilter.HIGH_QUALITY, SearchSourceFilter.CLOUD)
        assertEquals(listOf("cloud:3"), online.tracks.map { it.track.identityKey })
        val ranked = SmartDiscoveryEngine.searchEnhanced("陈奕迅", ctx, SearchSortBy.QUALITY,
            SearchQualityFilter.HIGH_QUALITY, SearchSourceFilter.ALL)
        assertEquals(listOf("local:ms:6", "cloud:3"), ranked.tracks.map { it.track.identityKey })
        val order = SmartDiscoveryEngine.searchEnhanced("zjl", ctx, SearchSortBy.TITLE)
        assertEquals(order.tracks.map { it.track.title }.sorted(), order.tracks.map { it.track.title })
    }
}
