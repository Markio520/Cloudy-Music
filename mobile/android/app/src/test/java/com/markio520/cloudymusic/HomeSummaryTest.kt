package com.markio520.cloudymusic

import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.HomeTileCounts
import com.markio520.cloudymusic.ui.screens.artistAlbumLine
import com.markio520.cloudymusic.ui.screens.dailyArtists
import com.markio520.cloudymusic.ui.screens.dailyHeadline
import com.markio520.cloudymusic.ui.screens.dailyTitle
import com.markio520.cloudymusic.ui.screens.homeDateSubtitle
import com.markio520.cloudymusic.ui.screens.homeGreeting
import com.markio520.cloudymusic.ui.screens.homeTileCounts
import com.markio520.cloudymusic.ui.screens.recentlyAddedTracks
import com.markio520.cloudymusic.ui.screens.tileCountLabel
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Test

class HomeSummaryTest {
    private val day = 24L * 60 * 60 * 1000
    private val now = 1_800_000_000_000L

    private fun track(id: String, title: String = id, artist: String = "A", album: String = "", addedAt: Long = now, format: String = "MP3", rate: Int = 44_100) =
        TrackItem(identityKey = id, title = title, artist = artist, album = album, addedAt = addedAt, format = format, sampleRateHz = rate, uri = "file://$id")

    @Test fun greetingFollowsTimeOfDay() {
        val byHour = (0..23).associateWith(::homeGreeting)
        (5..10).forEach { assertEquals("早上好", byHour[it]) }
        (11..12).forEach { assertEquals("中午好", byHour[it]) }
        (13..17).forEach { assertEquals("下午好", byHour[it]) }
        ((18..23) + (0..4)).forEach { assertEquals("晚上好", byHour[it]) }
    }

    @Test fun dailyLineUsesRealDateFirstTitleAndArtists() {
        assertEquals("12月30日 · 周三", homeDateSubtitle(LocalDate.of(2026, 12, 30)))
        assertEquals("1月5日 · 周二", homeDateSubtitle(LocalDate.of(2027, 1, 5)))
        assertEquals("每日推荐 · 12月23日", dailyHeadline(LocalDate.of(2026, 12, 23)))
        assertEquals("每日推荐 · 1月5日", dailyHeadline(LocalDate.of(2027, 1, 5)))
        val tracks = listOf(
            track("1", "落日飞行", "北纬三十度"),
            track("2", artist = "白鸟乐队/北纬三十度"),
            track("3", artist = "未知艺术家"),
            track("4", artist = "周南"),
            track("5", artist = "第四位"),
        )
        assertEquals("落日飞行 等 5 首", dailyTitle(tracks))
        assertEquals("落日飞行", dailyTitle(tracks.take(1)))
        assertEquals("", dailyTitle(emptyList()))
        assertEquals("北纬三十度 · 白鸟乐队 · 周南", dailyArtists(tracks))
    }

    @Test fun tileCountsCoverFavoritesRecentWindowAndLossless() {
        val library = listOf(
            track("new", addedAt = now - 2 * day),
            track("edge", addedAt = now - 30 * day),
            track("old", addedAt = now - 31 * day, format = "FLAC"),
            track("flac-no-rate", format = "FLAC", rate = 0),
            track("wav", addedAt = now - 40 * day, format = "WAV", rate = 96_000),
            track("future", addedAt = now + day),
        )
        assertEquals(HomeTileCounts(favorites = 7, recentAdded = 3, lossless = 2), homeTileCounts(library, 7, now))
        assertEquals(listOf("flac-no-rate", "new", "edge"), recentlyAddedTracks(library, now).map { it.identityKey })
        assertEquals(HomeTileCounts(0, 0, 0), homeTileCounts(emptyList(), -1, now))
    }

    @Test fun tileAndRowLabels() {
        assertEquals("128 首", tileCountLabel(128))
        assertEquals("暂无", tileCountLabel(0))
        assertEquals("北纬三十度 · 落日飞行", artistAlbumLine(track("x", artist = "北纬三十度", album = "落日飞行")))
        assertEquals("北纬三十度", artistAlbumLine(track("y", artist = "北纬三十度", album = " ")))
    }
}
