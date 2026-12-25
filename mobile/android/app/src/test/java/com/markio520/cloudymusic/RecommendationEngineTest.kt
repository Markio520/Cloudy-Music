package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.recommend.PrivateFmEngine
import com.markio520.cloudymusic.data.recommend.RecommendationEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.TrackPlayStats
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.forRecommendations
import com.markio520.cloudymusic.ui.fmExclusions
import com.markio520.cloudymusic.ui.nextRecommendationCheck
import java.time.ZoneId
import java.time.ZonedDateTime
import com.markio520.cloudymusic.ui.stableDaily
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RecommendationEngineTest {

    private val baseNowMs = RecommendationEngine.defaultNowMsForDate("2026-12-23")
    private val dayMs = 86_400_000L

    private fun track(
        id: String,
        title: String = "Track $id",
        artist: String = "Artist $id",
        album: String = "Album $id",
        uri: String = "file:///music/$id.flac",
        rawSourceJson: String = "",
        addedAt: Long = baseNowMs - 60L * dayMs,
    ) = TrackItem(
        identityKey = id,
        title = title,
        artist = artist,
        album = album,
        durationMs = 210_000L,
        uri = uri,
        format = "FLAC",
        rawSourceJson = rawSourceJson,
        addedAt = addedAt,
    )

    // -------------------------------------------------------------------------
    // R01: Preference Scoring & Explainable Reasons
    // -------------------------------------------------------------------------

    @Test
    fun sevenDayWindowExpiresAtExactInstantAndDoesNotAlterRediscovery() {
        val moment = baseNowMs
        assertFalse(RecommendationEngine.isNewlyAdded(0, moment))
        assertFalse(RecommendationEngine.isNewlyAdded(moment + 1L, moment))
        assertTrue(RecommendationEngine.isNewlyAdded(moment, moment))
        assertTrue(RecommendationEngine.isNewlyAdded(moment - 7L * dayMs + 1L, moment))
        assertFalse(RecommendationEngine.isNewlyAdded(moment - 7L * dayMs, moment))
        assertFalse(RecommendationEngine.isNewlyAdded(moment - 7L * dayMs - 1L, moment))
        val oldTrack = track("retro")
        fun scoreAfterDays(days: Int) = RecommendationEngine.scoreTrack(
            oldTrack, listOf(oldTrack), emptySet(), mapOf(
                "retro" to TrackPlayStats("retro", 1, 1, lastPlayedAtMs = moment - days * dayMs),
            ), RecommendationPreferences(), nowMs = moment,
        )
        assertFalse(scoreAfterDays(13).reason.contains("好久没听"))
        assertTrue(scoreAfterDays(14).reason.contains("好久没听"))
    }

    @Test
    fun cachedDailyRechecksSevenDaysWithinTheDayAndAfterRestartAndMidnight() {
        val zone = ZoneId.of("Asia/Shanghai")
        val expiry = ZonedDateTime.of(2026, 12, 23, 9, 0, 0, 0, zone).toInstant().toEpochMilli()
        val midnight = expiry + 15L * 3_600_000L
        val day = "2026-12-23"
        val pool = listOf(track("new", addedAt = expiry - 7L * dayMs))
        for (personal in listOf(true, false)) {
            val defaults = RecommendationPreferences(personalizedEnabled = personal)
            val first = stableDaily(pool, emptySet(), emptyMap(), defaults, day, nowMs = expiry - 1L)
            assertEquals("近期新加入曲库", first.single().reason)
            assertEquals(expiry, nextRecommendationCheck(first, expiry - 1L, zone))
            val saved = RecommendationEngine.recordDailyHistory(defaults, day, first)
            val reloaded = RecommendationEngine.deserializePreferences(RecommendationEngine.serializePreferences(saved))
            val sameDay = stableDaily(pool, emptySet(), emptyMap(), reloaded, day, nowMs = expiry)
            assertNotEquals("近期新加入曲库", sameDay.single().reason)
            assertEquals(midnight, nextRecommendationCheck(sameDay, expiry, zone))
            val nextDay = stableDaily(pool, emptySet(), emptyMap(), reloaded, "2026-12-24", nowMs = midnight)
            assertNotEquals("近期新加入曲库", nextDay.single().reason)
        }
    }

    @Test
    fun fmRefillPreservesInsertedTracksAndCyclesOnlyAfterSmallPoolIsExhausted() {
        val pool = (1..5).map { track("t$it") }
        val queue = pool.take(3) + track("insert") + pool[3]
        val avoid = fmExclusions(pool, queue, 2)
        val next = PrivateFmEngine().ensureQueue(pool, emptySet(), emptyMap(), avoidKeys = avoid)
        assertEquals(listOf("t5"), next.map { it.track.identityKey })
        assertTrue("insert" in avoid)
        assertEquals(setOf("t5"), fmExclusions(pool, pool, pool.lastIndex))
        assertEquals(pool.map { it.identityKey }.toSet(), fmExclusions(pool, pool, 3))
    }

    @Test
    fun dailyRestoresSavedOrderAndSkipsHiddenOrMissingItems() {
        val date = "2026-12-23"
        val pool = (1..45).map { track("t$it") }
        val initial = stableDaily(pool, emptySet(), emptyMap(), RecommendationPreferences(), date)
        val saved = RecommendationEngine.recordDailyHistory(RecommendationPreferences(), date, initial)
        val reloaded = RecommendationEngine.deserializePreferences(RecommendationEngine.serializePreferences(saved))
        val keys = initial.map { it.track.identityKey }
        assertEquals(20, keys.size)
        val later = stableDaily(pool.reversed(), setOf("t42"), emptyMap(), reloaded, date)
        assertEquals(keys, later.map { it.track.identityKey })
        val edited = stableDaily(
            pool.filterNot { it.identityKey == keys[0] }, emptySet(), emptyMap(),
            reloaded.copy(dislikedTrackKeys = setOf(keys[1])), date,
        ).map { it.track.identityKey }
        assertEquals(keys.drop(2), edited.take(18))
        assertEquals(20, edited.distinct().size)
        assertTrue(edited.none { it == keys[0] || it == keys[1] })
        val refreshed = stableDaily(pool, emptySet(), emptyMap(), reloaded, date, 1)
        assertNotEquals(keys, refreshed.map { it.track.identityKey })
    }

    @Test
    fun changingTheBatchShowsEverythingBeforeAnythingComesBack() {
        val day = "2026-12-23"
        val pool = (1..100).map { track("t$it", artist = "a${it % 9}") }
        // Loved and often played songs score far above the rest and used to come back again and again.
        val hearts = (1..25).map { "t$it" }.toSet()
        var prefs = RecommendationPreferences()
        val shown = mutableListOf<String>()
        val batches = (0..4).map { batch ->
            val items = stableDaily(pool, hearts, emptyMap(), prefs, day, batch)
            // As after a restart.
            prefs = RecommendationEngine.deserializePreferences(
                RecommendationEngine.serializePreferences(RecommendationEngine.recordDailyHistory(prefs, day, items, batch = batch)),
            )
            assertEquals(batch, prefs.batchOn(day))
            items.map { it.track.identityKey }.also { shown += it }
        }
        assertEquals(100, shown.distinct().size)
        // All seen: those shown longest ago return first.
        val again = stableDaily(pool, hearts, emptyMap(), prefs, day, 5).map { it.track.identityKey }
        assertEquals(batches[0].toSet(), again.toSet())
        assertEquals(0, prefs.batchOn("2026-12-24"))
        assertTrue(prefs.shownOn("2026-12-24").isEmpty())
    }

    @Test
    fun recommendationBridgeUsesEffectivePlaysWithoutLosingSkipSignals() {
        val event = com.markio520.cloudymusic.data.stats.ListeningEvent(
            id = "a", identityKey = "track", title = "song", artist = "artist",
            startedAtMs = 1_700_000_000_000L, effectiveDurationMs = 45_000L,
        )
        val stats = com.markio520.cloudymusic.data.stats.ListeningLedgerStore.buildTrackPlayStatsMap(
            listOf(event, event.copy(id = "b", effectiveDurationMs = 500L, skipped = true)),
        ).forRecommendations().getValue("track")
        assertEquals(1, stats.playCount)
        assertEquals(1, stats.skipCount)
        assertEquals(45_500L, stats.totalListenMs)
    }

    @Test
    fun scoreTrack_favorsFavoriteCompletedRepeatOverSkipped() {
        val favTrack = track("t1", artist = "周杰伦", album = "叶惠美")
        val skippedTrack = track("t2", artist = "某歌手", album = "某专辑")
        val all = listOf(favTrack, skippedTrack)
        val stats = mapOf(
            "t1" to TrackPlayStats(
                identityKey = "t1",
                playCount = 8,
                completedCount = 7,
                skipCount = 0,
                repeatCount = 3,
                totalListenMs = 8 * 210_000L,
                lastPlayedAtMs = baseNowMs - 2L * dayMs,
            ),
            "t2" to TrackPlayStats(
                identityKey = "t2",
                playCount = 5,
                completedCount = 0,
                skipCount = 5,
                repeatCount = 0,
                totalListenMs = 45_000L,
                lastPlayedAtMs = baseNowMs - 1L * dayMs,
            ),
        )
        val prefs = RecommendationPreferences()

        val s1 = RecommendationEngine.scoreTrack(favTrack, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)
        val s2 = RecommendationEngine.scoreTrack(skippedTrack, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)

        assertTrue("Favorite + completed + repeated track should outscore heavily skipped track", s1.score > s2.score + 40.0)
        assertTrue("Reason should be non-blank Chinese", s1.reason.isNotBlank())
        assertTrue("Favorite track reason should reflect real positive signal", s1.reason.contains("收藏") || s1.reason.contains("循环") || s1.reason.contains("完整"))
    }

    @Test
    fun scoreTrack_coldStartNewTrackAndFrequentArtistAffinity() {
        val lovedOld = track("t1", artist = "陈奕迅", album = "U87")
        val unplayedSameArtist = track("t2", artist = "陈奕迅", album = "认了吧")
        val newTrack = track("t3", artist = "新锐乐队", album = "首专", addedAt = baseNowMs - 3L * dayMs)
        val all = listOf(lovedOld, unplayedSameArtist, newTrack)
        val stats = mapOf(
            "t1" to TrackPlayStats("t1", playCount = 10, completedCount = 9, repeatCount = 4, totalListenMs = 2_000_000L),
        )
        val prefs = RecommendationPreferences()

        val artistScored = RecommendationEngine.scoreTrack(unplayedSameArtist, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)
        val newScored = RecommendationEngine.scoreTrack(newTrack, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)

        assertTrue("Should explain frequent artist affinity", artistScored.reason.contains("常听歌手") && artistScored.reason.contains("陈奕迅"))
        assertEquals("近期新加入曲库", newScored.reason)
    }

    @Test
    fun scoreTrack_personalizedDisabledIgnoresPersonalStats() {
        val t1 = track("t1")
        val t2 = track("t2")
        val all = listOf(t1, t2)
        val stats = mapOf("t1" to TrackPlayStats("t1", playCount = 20, completedCount = 20, repeatCount = 10))
        val prefs = RecommendationPreferences(personalizedEnabled = false)

        val s1 = RecommendationEngine.scoreTrack(t1, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)
        val s2 = RecommendationEngine.scoreTrack(t2, all, setOf("t1"), stats, prefs, "2026-12-23", baseNowMs)

        assertEquals(s1.score, s2.score, 0.001)
        assertEquals("曲库精选发现", s1.reason)
    }

    // -------------------------------------------------------------------------
    // R02: Daily Recommendations
    // -------------------------------------------------------------------------

    @Test
    fun dailyRecommendations_deterministicWithinSameDateAndBatch() {
        val library = (1..30).map { i -> track("t$i", artist = "Artist ${i % 10}") }
        val prefs = RecommendationPreferences()

        val first = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t5", "t9"),
            playStats = emptyMap(),
            prefs = prefs,
            dateKey = "2026-12-23",
            batchIndex = 0,
            limit = 15,
        )
        val second = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t5", "t9"),
            playStats = emptyMap(),
            prefs = prefs,
            dateKey = "2026-12-23",
            batchIndex = 0,
            limit = 15,
        )

        assertEquals(15, first.size)
        assertEquals(first.map { it.track.identityKey }, second.map { it.track.identityKey })
        assertEquals(first.map { it.reason }, second.map { it.reason })
    }

    @Test
    fun dailyRecommendations_refreshBatchChangesSelectionDeterministically() {
        val library = (1..40).map { i -> track("t$i", artist = "Artist ${i % 12}") }
        val prefs = RecommendationPreferences()

        val batch0 = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t2"),
            playStats = emptyMap(),
            prefs = prefs,
            dateKey = "2026-12-23",
            batchIndex = 0,
            limit = 12,
        )
        // What was shown is recorded and no longer computed again.
        val afterBatch0 = RecommendationEngine.recordDailyHistory(prefs, "2026-12-23", batch0)
        val batch1 = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t2"),
            playStats = emptyMap(),
            prefs = afterBatch0,
            dateKey = "2026-12-23",
            batchIndex = 1,
            limit = 12,
        )
        val batch1Again = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t2"),
            playStats = emptyMap(),
            prefs = afterBatch0,
            dateKey = "2026-12-23",
            batchIndex = 1,
            limit = 12,
        )

        val keys0 = batch0.map { it.track.identityKey }.toSet()
        val keys1 = batch1.map { it.track.identityKey }.toSet()
        assertNotEquals("Manual refresh batch should differ from batch 0", keys0, keys1)
        assertTrue("Batch 1 repeats nothing while there are unseen songs", keys0.intersect(keys1).isEmpty())
        assertEquals("Same batchIndex must remain deterministic", batch1.map { it.track.identityKey }, batch1Again.map { it.track.identityKey })
    }

    @Test
    fun dailyRecommendations_crossDayHistoryReducesRepetition() {
        val library = (1..36).map { i -> track("t$i", artist = "Artist ${i % 12}") }
        val day1Prefs = RecommendationPreferences()
        val day1 = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t2", "t3"),
            playStats = emptyMap(),
            prefs = day1Prefs,
            dateKey = "2026-12-22",
            limit = 12,
        )
        val day2Prefs = RecommendationEngine.recordDailyHistory(day1Prefs, "2026-12-22", day1)
        val day2 = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = setOf("t1", "t2", "t3"),
            playStats = emptyMap(),
            prefs = day2Prefs,
            dateKey = "2026-12-23",
            limit = 12,
        )

        val day1Keys = day1.map { it.track.identityKey }.toSet()
        val day2Keys = day2.map { it.track.identityKey }.toSet()
        val overlap = day1Keys.intersect(day2Keys).size
        assertTrue("Cross-day decay should avoid heavy repetition (overlap=$overlap)", overlap <= 4)
    }

    @Test
    fun dailyRecommendations_smallLibraryNeverDuplicatesOrIncludesExcludedOrUnplayable() {
        val library = listOf(
            track("t1", artist = "A"),
            track("t2", artist = "B"),
            track("t3", artist = "BlockedArtist"),
            track("t4", artist = "C"),
            track("t5", artist = "D", uri = ""), // unplayable placeholder
        )
        val prefs = RecommendationPreferences(
            dislikedTrackKeys = setOf("t2"),
            reducedArtists = setOf("BlockedArtist"),
        )

        val result = RecommendationEngine.generateDailyRecommendations(
            allTracks = library,
            favoriteKeys = emptySet(),
            playStats = emptyMap(),
            prefs = prefs,
            dateKey = "2026-12-23",
            limit = 20,
        )

        val keys = result.map { it.track.identityKey }
        assertEquals("Should naturally shrink to only 2 eligible tracks", 2, keys.size)
        assertEquals(setOf("t1", "t4"), keys.toSet())
    }

    @Test
    fun dailyRecommendations_balancesFamiliarNewAndLessPlayed() {
        val familiar = (1..10).map { track("fam$it", artist = "FamArtist $it") }
        val fresh = (1..5).map { track("new$it", artist = "NewArtist $it", addedAt = baseNowMs - 2L * dayMs) }
        val explore = (1..10).map { track("exp$it", artist = "ExpArtist $it") }
        val all = familiar + fresh + explore
        val stats = familiar.associate { it.identityKey to TrackPlayStats(it.identityKey, playCount = 5, completedCount = 4) }

        val result = RecommendationEngine.generateDailyRecommendations(
            allTracks = all,
            favoriteKeys = setOf("fam1", "fam2"),
            playStats = stats,
            prefs = RecommendationPreferences(),
            dateKey = "2026-12-23",
            limit = 12,
        )

        val keys = result.map { it.track.identityKey }
        assertEquals(12, keys.size)
        assertTrue("Should include familiar tracks", keys.any { it.startsWith("fam") })
        assertTrue("Should include newly added tracks", keys.any { it.startsWith("new") })
        assertTrue("Should include less-played discovery tracks", keys.any { it.startsWith("exp") })
    }

    // -------------------------------------------------------------------------
    // R03: Private FM Session Engine
    // -------------------------------------------------------------------------

    @Test
    fun privateFm_avoidsShortTermRepeatsAndAdaptsToLike() {
        val library = (1..20).map { i ->
            val artist = if (i <= 5) "林俊杰" else "Artist $i"
            track("fm$i", artist = artist)
        }
        val engine = PrivateFmEngine(randomSeed = 42L)

        val played = mutableListOf<String>()
        repeat(10) {
            val next = engine.nextTrack(library, emptySet(), emptyMap(), baseNowMs)
            assertNotNull(next)
            played.add(next!!.track.identityKey)
        }
        assertEquals("Should not repeat within 10 tracks of a 20-track library", 10, played.distinct().size)

        // Fresh session: like a 林俊杰 track and verify upcoming queue prioritizes 林俊杰
        engine.resetSession()
        engine.onTrackLiked(
            track = library[0],
            liked = true,
            allTracks = library,
            favoriteKeys = setOf("fm1"),
            playStats = emptyMap(),
            nowMs = baseNowMs,
        )
        val queue = engine.peekQueue()
        assertTrue("Upcoming queue should contain tracks", queue.isNotEmpty())
        assertTrue(
            "Liked artist should appear at the front of refreshed queue",
            queue.take(3).any { it.track.artist == "林俊杰" },
        )
    }

    @Test
    fun privateFm_dislikeAndReduceArtistWithUndo() {
        val t1 = track("t1", title = "Song One", artist = "Artist A")
        val t2 = track("t2", title = "Song Two", artist = "Artist A")
        val t3 = track("t3", title = "Song Three", artist = "Artist B")
        val library = listOf(t1, t2, t3)
        val engine = PrivateFmEngine(randomSeed = 7L)

        engine.ensureQueue(library, emptySet(), emptyMap(), minSize = 5, nowMs = baseNowMs)
        assertEquals(3, engine.peekQueue().size)

        // Dislike t1
        val (afterDislike, dislikeUndo) = engine.dislikeTrack(t1)
        assertTrue("t1" in afterDislike.dislikedTrackKeys)
        assertEquals(RecommendationEngine.UNDO_KIND_DISLIKE_TRACK, dislikeUndo.kind)
        assertFalse(engine.peekQueue().any { it.track.identityKey == "t1" })

        // Undo dislike
        val restoredFromDislike = engine.undoLastFeedback()
        assertNotNull(restoredFromDislike)
        assertFalse("t1" in restoredFromDislike!!.dislikedTrackKeys)
        assertNull(engine.peekLastUndo())

        // Reduce Artist A
        engine.ensureQueue(library, emptySet(), emptyMap(), minSize = 5, nowMs = baseNowMs)
        val (afterReduce, reduceUndo) = engine.reduceArtist("Artist A")
        assertTrue("Artist A" in afterReduce.reducedArtists)
        assertEquals(RecommendationEngine.UNDO_KIND_REDUCE_ARTIST, reduceUndo.kind)
        assertFalse(engine.peekQueue().any { it.track.artist == "Artist A" })
        assertEquals(listOf("t3"), engine.peekQueue().map { it.track.identityKey })

        // Undo reduce artist
        val restoredFromReduce = engine.undoLastFeedback()
        assertNotNull(restoredFromReduce)
        assertFalse("Artist A" in restoredFromReduce!!.reducedArtists)
    }

    @Test
    fun privateFm_returnsNullWhenNoEligibleTracks() {
        val engine = PrivateFmEngine(
            initialPreferences = RecommendationPreferences(dislikedTrackKeys = setOf("only1")),
        )
        val library = listOf(track("only1"))
        assertTrue(engine.ensureQueue(library, emptySet(), emptyMap(), nowMs = baseNowMs).isEmpty())
        assertNull(engine.nextTrack(library, emptySet(), emptyMap(), nowMs = baseNowMs))
    }

    // -------------------------------------------------------------------------
    // R05: Preference Serialization & Safe Fallback
    // -------------------------------------------------------------------------

    @Test
    fun preferencesSerialization_roundTripAndMalformedFallback() {
        val original = RecommendationPreferences(
            personalizedEnabled = false,
            recordBehaviorEnabled = true,
            dislikedTrackKeys = setOf("local:ms:1", "local:saf:2"),
            reducedArtists = setOf("Artist X", "周杰伦"),
            recentDailyHistory = mapOf(
                "2026-12-22" to listOf("t1", "t2", "t3"),
                "2026-12-23" to listOf("t4", "t5"),
            ),
        )

        val json = RecommendationEngine.serializePreferences(original)
        val restored = RecommendationEngine.deserializePreferences(json)
        assertEquals(original, restored)

        // Malformed or empty JSON should fall back to safe defaults
        assertEquals(RecommendationPreferences(), RecommendationEngine.deserializePreferences(""))
        assertEquals(RecommendationPreferences(), RecommendationEngine.deserializePreferences("{not-valid-json"))
        assertEquals("recommend_prefs_v1", RecommendationEngine.PREFS_STATE_KEY)
    }
}
