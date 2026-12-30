package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine
import com.markio520.cloudymusic.model.TrackItem
import java.time.LocalDate
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged

/** Pure text / count helpers behind the 首页 (01/02); kept free of Compose so they can be unit-tested. */

/** 早上好 05–10 · 中午好 11–12 · 下午好 13–17 · 晚上好 18–04. */
fun homeGreeting(hour: Int): String = when (hour) {
    in 5..10 -> "早上好"
    in 11..12 -> "中午好"
    in 13..17 -> "下午好"
    else -> "晚上好"
}

/** 「12月30日 · 周三」 shown subtly beneath the greeting in the home header. */
fun homeDateSubtitle(date: LocalDate): String {
    val week = when (date.dayOfWeek) {
        java.time.DayOfWeek.MONDAY -> "周一"
        java.time.DayOfWeek.TUESDAY -> "周二"
        java.time.DayOfWeek.WEDNESDAY -> "周三"
        java.time.DayOfWeek.THURSDAY -> "周四"
        java.time.DayOfWeek.FRIDAY -> "周五"
        java.time.DayOfWeek.SATURDAY -> "周六"
        java.time.DayOfWeek.SUNDAY -> "周日"
    }
    return "${date.monthValue}月${date.dayOfMonth}日 · $week"
}

/** 「每日推荐 · 12月23日」 */
fun dailyHeadline(date: LocalDate): String = "每日推荐 · ${date.monthValue}月${date.dayOfMonth}日"

/** 「落日飞行 等 30 首」; a single track shows only its title. */
fun dailyTitle(tracks: List<TrackItem>): String {
    val first = tracks.firstOrNull()?.title?.ifBlank { "未知曲目" } ?: return ""
    return if (tracks.size > 1) "$first 等 ${tracks.size} 首" else first
}

/** Distinct artists of the first tracks, e.g. 「北纬三十度 · 白鸟乐队 · 周南」. */
fun dailyArtists(tracks: List<TrackItem>, max: Int = 3): String =
    tracks.asSequence()
        .flatMap { SmartDiscoveryEngine.splitArtists(it.artist).asSequence() }
        .map { it.trim() }
        .filter { it.isNotEmpty() && it != "未知艺术家" && it != "未知歌手" }
        .distinct()
        .take(max)
        .joinToString(" · ")

/** Window for the 「最近添加」 tile. */
const val RECENT_ADDED_WINDOW_DAYS = 30

/** Library tracks added in the last [windowDays] days, newest first. */
fun recentlyAddedTracks(library: List<TrackItem>, nowMs: Long, windowDays: Int = RECENT_ADDED_WINDOW_DAYS): List<TrackItem> {
    val cutoff = nowMs - windowDays * 24L * 60 * 60 * 1000
    return library.filter { it.addedAt in cutoff..nowMs }.sortedByDescending { it.addedAt }
}

data class HomeTileCounts(val favorites: Int, val recentAdded: Int, val lossless: Int)

/** Counts on the 我喜欢 / 最近添加 / 无损音乐 tiles (lossless matches the 无损音乐 smart playlist). */
fun homeTileCounts(library: List<TrackItem>, favoriteCount: Int, nowMs: Long): HomeTileCounts = HomeTileCounts(
    favorites = favoriteCount.coerceAtLeast(0),
    recentAdded = recentlyAddedTracks(library, nowMs).size,
    lossless = library.count { SmartDiscoveryEngine.isLosslessTrack(it) },
)

/** 「128 首」; zero reads as 「暂无」. */
fun tileCountLabel(count: Int): String = if (count > 0) "$count 首" else "暂无"

/** 「北纬三十度 · 落日飞行」 under a 最近播放 row; album dropped when blank. */
fun artistAlbumLine(track: TrackItem): String =
    listOf(track.artist, track.album).map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" · ")

/** What 首页 shows of the whole library. Worked out once per library and day, away from the screen. */
data class HomeLibrary(
    val recentAdded: List<TrackItem> = emptyList(),
    val lossless: Int = 0,
    val anyCover: String = "",
    val recentCover: String = "",
    val losslessCover: String = "",
)

fun homeLibrary(library: List<TrackItem>, nowMs: Long): HomeLibrary {
    val recent = recentlyAddedTracks(library, nowMs)
    val withCover = library.filter { it.coverUri.isNotBlank() }
    return HomeLibrary(
        recentAdded = recent,
        lossless = library.count { SmartDiscoveryEngine.isLosslessTrack(it) },
        anyCover = withCover.firstOrNull()?.coverUri.orEmpty(),
        recentCover = (recent.firstOrNull { it.coverUri.isNotBlank() } ?: withCover.maxByOrNull { it.addedAt })?.coverUri.orEmpty(),
        losslessCover = withCover.firstOrNull { it.isLossless }?.coverUri.orEmpty(),
    )
}

/** Follows [libraries] and the calendar; hearts, plays and other changes on the page do not get here. */
internal fun homeLibraryFlow(
    libraries: Flow<List<TrackItem>>,
    day: Flow<LocalDate>,
    work: (List<TrackItem>) -> HomeLibrary = { homeLibrary(it, System.currentTimeMillis()) },
): Flow<HomeLibrary> = combine(libraries.distinctUntilChanged { a, b -> a === b }, day.distinctUntilChanged()) { library, _ -> work(library) }
