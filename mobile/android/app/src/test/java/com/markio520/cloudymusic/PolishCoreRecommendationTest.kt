package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.discovery.DiscoveryContext
import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.data.recommend.PrivateFmEngine
import com.markio520.cloudymusic.data.recommend.RecommendationEngine
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.TrackPlayStats
import com.markio520.cloudymusic.model.TrackItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate

class PolishCoreRecommendationTest {
    private val date = "2026-12-27"
    private val now = RecommendationEngine.defaultNowMsForDate(date)

    private fun track(id: Int, artist: String, title: String = "晴天 Mix") = TrackItem(
        id.toString(), title, artist, album = "精选", uri = "file:///fixture/$id.wav", addedAt = 0L,
    )

    @Test
    fun albumAffinityDistinguishesHomonymsAndKeepsCompilations() {
        fun score(like: TrackItem, candidate: TrackItem) = RecommendationEngine.scoreTrack(
            candidate, listOf(like, candidate), setOf(like.identityKey), emptyMap(),
            RecommendationPreferences(), date, now,
        )
        val like = track(1, "甲")
        val other = track(2, "乙")
        val baseline = score(like, other.copy(album = "别的专辑")).score
        assertEquals(baseline, score(like, other).score, 0.0)
        assertEquals(baseline, score(like, other.copy(artist = "未知歌手")).score, 0.0)
        val uri = "content://media/external/audio/media/1#cloudy-audio-cover:77;v=2"
        val tagged = like.copy(coverUri = uri)
        val guest = other.copy(coverUri = uri.replace("/1#", "/2#"))
        assertTrue(score(tagged, guest).reason.contains("常听专辑"))
        assertEquals(baseline, score(tagged, guest.copy(coverUri = uri.replace(":77;", ":78;"))).score, 0.0)
        val duet = other.copy(artist = "甲 / 乙")
        assertTrue(score(like, duet).score > score(like, duet.copy(album = "别的专辑")).score)
    }

    @Test
    fun mixedSearchKeepsVersionsAndMatchesCollaborators() {
        val context = DiscoveryContext(
            listOf(track(1, "甲"), track(2, "甲 / 乙", "晴天 Mix (Live)"), track(3, "丙")), nowMs = now,
        )
        fun hits(query: String) = SmartDiscoveryEngine.searchEnhanced(query, context).tracks.map { it.track.identityKey }.toSet()
        assertEquals(setOf("1", "2", "3"), hits("qingtian ＭＩＸ"))
        assertEquals(setOf("2"), hits("乙 qt live"))
        assertEquals(setOf("1", "2"), hits("甲 晴天 mix"))
    }

    @Test
    fun fmRechecksExclusionsWhenRefillingAnExistingQueue() {
        val songs = (1..8).map { track(it, "歌手 $it") }
        val fm = PrivateFmEngine(randomSeed = 2026361L)
        fun fill(avoid: Set<String>) = fm.ensureQueue(songs, emptySet(), emptyMap(), 4, now, avoid)
            .map { it.track.identityKey }
        val first = fill(emptySet())
        val next = fill(setOf(first.first()))
        assertEquals(first.drop(1), next.take(3))
        assertEquals(4, next.distinct().size)
        assertTrue(first.first() !in next)
    }

    @Test
    fun fmUsesSuppliedClockForDailyHistoryDecay() {
        val song = track(1, "甲")
        val prefs = RecommendationPreferences(recentDailyHistory = mapOf("2021-11-01" to listOf(song.identityKey)))
        fun score(day: String) = PrivateFmEngine(prefs, randomSeed = 17L).ensureQueue(
            listOf(song), emptySet(), emptyMap(), nowMs = RecommendationEngine.defaultNowMsForDate(day),
        ).single().score
        assertEquals(16.0, score("2021-11-09") - score("2021-11-02"), 1e-9)
    }

    @Test
    fun fixedHistoryAndColdStart() {
        val songs = (0 until 256).map { track(it, "歌手 ${it % 32}", "晴天 Mix $it").copy(album = "专辑 ${it % 64}") }
        for (cold in listOf(false, true)) {
            val favorites = if (cold) emptySet() else songs.take(6).map { it.identityKey }.toSet()
            val history = if (cold) emptyMap() else (10..37).associate {
                it.toString() to TrackPlayStats(it.toString(), playCount = if (it < 30) 2 else 1)
            }
            var prefs = RecommendationPreferences(dislikedTrackKeys = setOf("32", "33"), reducedArtists = setOf("歌手 31"))
            val coverage = mutableSetOf<String>()
            var previous = emptySet<String>()
            var overlap = 0
            var peak = 0
            repeat(7) { offset ->
                val day = LocalDate.parse(date).plusDays(offset.toLong()).toString()
                val picks = RecommendationEngine.generateDailyRecommendations(songs, favorites, history, prefs, day, limit = 30)
                val ids = picks.map { it.track.identityKey }.toSet()
                assertEquals(30, ids.size)
                assertTrue(picks.none { it.track.identityKey in prefs.dislikedTrackKeys || it.track.artist == "歌手 31" })
                peak = maxOf(peak, picks.groupingBy { it.track.artist }.eachCount().values.max())
                overlap += ids.intersect(previous).size
                coverage += ids
                previous = ids
                prefs = RecommendationEngine.recordDailyHistory(prefs, day, picks)
            }
            assertTrue(coverage.size > 30)
            assertTrue(peak <= 3)
            println("Android cold=$cold overlap=$overlap/180 coverage=${coverage.size}/246 peak artist=$peak/30 blocked=0/210 duplicates=0/210")
        }
    }
}
