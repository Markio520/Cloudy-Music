package com.markio520.cloudymusic

import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.ui.screens.MineWeekStats
import com.markio520.cloudymusic.ui.screens.buildMineWeekStats
import com.markio520.cloudymusic.ui.screens.formatListenTotal
import com.markio520.cloudymusic.ui.screens.formatWeekComparison
import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.LocalDate
import java.time.ZoneId

/** 「我的」页本周听歌卡：只计有效播放、今天在最后一格、与前 7 天比较。 */
class MineWeekStatsTest {

    private val zone: ZoneId = ZoneId.of("Asia/Shanghai")
    private val today: LocalDate = LocalDate.of(2026, 12, 23)
    private val nowMs = today.atTime(21, 30).atZone(zone).toInstant().toEpochMilli()

    private fun play(daysAgo: Long, minutes: Long, id: String, effective: Boolean = true) = ListeningEvent(
        id = id,
        identityKey = "k$id",
        title = "t$id",
        artist = "a",
        startedAtMs = today.minusDays(daysAgo).atTime(9, 0).atZone(zone).toInstant().toEpochMilli(),
        effectiveDurationMs = if (effective) minutes * 60_000L else 5_000L,
        trackDurationMs = if (effective) minutes * 60_000L else 200_000L,
        completed = effective,
    )

    @Test
    fun weekTotalsDailyBarsAndComparison() {
        val events = listOf(
            play(0, 30, "1"), // today
            play(1, 60, "2"),
            play(6, 20, "3"), // first day of this week window
            play(7, 40, "4"), // previous window
            play(13, 10, "5"),
            play(0, 3, "6", effective = false), // skipped play: not counted
        )
        val stats = buildMineWeekStats(events, nowMs, zone)
        assertEquals(110L * 60_000L, stats.totalMs)
        assertEquals(50L * 60_000L, stats.previousTotalMs)
        assertEquals(7, stats.dailyMs.size)
        assertEquals(30L * 60_000L, stats.dailyMs.last())
        assertEquals(20L * 60_000L, stats.dailyMs.first())
        assertEquals(2, stats.streakDays)
        assertEquals("1 小时 50 分", formatListenTotal(stats.totalMs))
        assertEquals("比上周多 1 小时 0 分 · 连续 2 天", formatWeekComparison(stats))
    }

    @Test
    fun emptyLedgerReadsAsNoRecords() {
        val stats = buildMineWeekStats(emptyList(), nowMs, zone)
        assertEquals(0L, stats.totalMs)
        assertEquals("0 分钟", formatListenTotal(0L))
        assertEquals("还没有听歌记录", formatWeekComparison(stats))
        assertEquals("比上周少 38 分钟", formatWeekComparison(MineWeekStats(0L, 38L * 60_000L, 0, List(7) { 0L })))
    }
}
