package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.screens.ListeningReportState
import com.markio520.cloudymusic.ui.screens.ListeningStatsScreen
import com.markio520.cloudymusic.ui.screens.listeningDayRange
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import java.time.LocalDate
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h860dp-xhdpi")
class ListeningStatsScreenTest {
    private val screen = ComposeScreen()
    private val compose = screen.compose
    @get:Rule val rules = screen.rules
    private val actions = mutableListOf<String>()

    private fun show() {
        val tracks = listOf(TrackItem("a", "短歌", "歌手甲", "专辑甲"), TrackItem("b", "长歌", "歌手乙", "专辑乙"))
        val now = System.currentTimeMillis()
        val events = listOf(tracks[0], tracks[0], tracks[1]).mapIndexed { i, song ->
            ListeningEvent(
                "event$i", song.identityKey, song.title, song.artist, song.album, startedAtMs = now,
                effectiveDurationMs = if (i == 2) 300_000L else 60_000L,
            )
        }
        val state = ListeningReportState()
        val index = tracks.associateBy { it.identityKey }
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                ListeningStatsScreen(
                    state, events, index, true, false, {}, { song, queue -> actions += song.title + queue.first().title },
                    { actions += it }, { album, artist -> actions += album + artist }, {}, {},
                    { _, _ -> actions += "删除" }, {}, { _, _ -> },
                )
            }
        }
        waitFor("按次数")
    }

    private fun waitFor(label: String) {
        compose.waitUntil(5_000) { compose.onAllNodesWithText(label).fetchSemanticsNodes().isNotEmpty() }
        screen.settle()
    }

    @Test
    fun allThreeRankingsSwitchToDurationAndKeepTheirActions() {
        show()
        compose.onNodeWithText("按次数").assertIsSelected()
        compose.onNodeWithText("短歌").performClick()
        compose.onNodeWithText("按时长").performClick()
        waitFor("5 分钟")
        compose.onNodeWithText("按时长").assertIsSelected()
        screen.shot("听歌统计-按时长")
        compose.onNodeWithText("长歌").performClick()
        compose.onNodeWithText("歌手").performClick()
        compose.onNodeWithText("5 分钟").assertIsDisplayed()
        compose.onNodeWithText("歌手乙").performClick()
        compose.onNodeWithText("专辑").performClick()
        compose.onNodeWithText("5 分钟").assertIsDisplayed()
        compose.onNodeWithText("专辑乙").performClick()
        assertEquals(listOf("短歌短歌", "长歌长歌", "歌手乙", "专辑乙歌手乙"), actions)
    }

    @Test
    fun calendarSelectionRequiresASecondConfirmationBeforeDeletion() {
        show()
        compose.onNodeWithContentDescription("隐私与记录管理").performClick()
        compose.onNodeWithText("按日期删除").performClick()
        compose.onNodeWithText("开始日期").performClick()
        compose.onNodeWithText("确定").performClick()
        compose.onNodeWithText("删除记录").performClick()
        compose.onNodeWithText("确认删除听歌记录？").assertIsDisplayed()
        assertTrue(actions.isEmpty())
        compose.onNodeWithText("确认删除").performClick()
        assertEquals(listOf("删除"), actions)
    }

    @Test
    fun deletionUsesLocalDaysEvenAcrossClockChanges() {
        val zone = ZoneId.of("America/New_York")
        for ((day, hours) in listOf(LocalDate.of(2025, 3, 9) to 23, LocalDate.of(2025, 11, 2) to 25)) {
            val range = listeningDayRange(day, day, zone)
            assertEquals(hours * 3_600_000L, range.last - range.first + 1)
            assertEquals(day.atStartOfDay(zone).toInstant().toEpochMilli(), range.first)
        }
    }
}
