package com.markio520.cloudymusic.playback

import androidx.media3.exoplayer.source.ShuffleOrder
import com.markio520.cloudymusic.ui.components.DiscAction
import com.markio520.cloudymusic.ui.components.discActions
import com.markio520.cloudymusic.ui.player.stageSwipeSkips
import kotlin.random.Random
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The disc, 「上一首」 and shuffle. */
class NavigationRulesTest {

    @Test
    fun theDiscDoesWhatItShows() {
        assertEquals(DiscAction.ADD_MUSIC to null, discActions(hasTrack = false, active = false))
        assertEquals("暂停时单击播放、长按展开", DiscAction.PLAY to DiscAction.EXPAND, discActions(hasTrack = true, active = false))
        assertEquals("播放和加载中单击展开、长按暂停", DiscAction.EXPAND to DiscAction.PAUSE, discActions(hasTrack = true, active = true))
    }

    @Test
    fun buttonsRestartTheSongButASwipeGoesBack() {
        assertTrue(previousRestartsSong(3_001L, restart = true))
        assertFalse(previousRestartsSong(3_000L, restart = true))
        assertFalse(previousRestartsSong(200_000L, restart = false))
    }

    @Test
    fun openLyricsAreNotSwipedAway() {
        assertTrue(stageSwipeSkips(enabled = true, lyricsOpen = false))
        assertFalse(stageSwipeSkips(enabled = true, lyricsOpen = true))
        assertFalse(stageSwipeSkips(enabled = false, lyricsOpen = false))
    }

    @Test
    fun previousReturnsToTheSongsReallyHeard() {
        val history = PlayHistory(limit = 3)
        listOf("a", "b", "gone", "c").forEach(history::push)
        val queue = listOf("c", "a", "b")
        assertEquals("c 已是当前歌，不在队列里的跳过", 2, history.popIndex(queue, current = 0))
        assertNull("超过上限的最早一首已丢掉", history.popIndex(queue, current = 2))
    }

    @Test
    fun everyShuffleRoundGetsItsOwnOrder() {
        val order = intArrayOf(2, 0, 4, 1, 3)
        assertNull("这一轮还没放完", nextRoundOrder(order, current = 4))
        assertNull(nextRoundOrder(intArrayOf(1, 0), current = 0))
        val rounds = (0 until 20).map { nextRoundOrder(order, current = 3, random = Random(it))!! }
        rounds.forEach {
            assertEquals(3, it.last())
            assertEquals(listOf(0, 1, 2, 3, 4), it.sorted())
        }
        assertTrue(rounds.distinctBy { it.toList() }.size > 1)
    }

    private fun ShuffleOrder.toList(): List<Int> =
        generateSequence(firstIndex.takeIf { it >= 0 }) { i -> getNextIndex(i).takeIf { it >= 0 } }.toList()

    @Test
    fun playNextFollowsTheCurrentSongAtTheEndOfTheList() {
        // The current song is the last row, 3, and sits in the middle of the shuffled order.
        fun order(next: Boolean) = QueueShuffleOrder(ShuffleOrder.DefaultShuffleOrder(intArrayOf(2, 3, 0, 1), 7L)) { _, _ -> next }
        assertArrayEquals(intArrayOf(2, 3, 4, 5, 0, 1), order(next = true).cloneAndInsert(4, 2).toList().toIntArray())
        assertEquals("加到队尾仍随机散开，原有顺序不变", listOf(2, 3, 0, 1), order(next = false).cloneAndInsert(4, 2).toList().filter { it < 4 })
        assertArrayEquals(intArrayOf(3, 4, 0, 1, 2), order(next = false).cloneAndInsert(2, 1).toList().toIntArray())
    }

    @Test
    fun theNetworkCheckUsesTheHostsOfTheSources() {
        val documents = listOf(
            """[{"search":{"url":"https://api.example.com/s?q={q}"},"site":"http:\/\/media.example.com:8080\/x"}]""",
            """[{"url":"https://api.example.com/other"}]""",
        )
        assertEquals(listOf("api.example.com" to 443, "media.example.com" to 8080), sourceHosts(documents))
        assertEquals(emptyList<Pair<String, Int>>(), sourceHosts(listOf("[]", "https://x.example.com:99999/")))
    }

    @Test
    fun longAudioKeepsItsOwnSpeed() {
        assertFalse(hasOwnSpeed(4 * 60_000L))
        assertFalse("时长未知按普通歌曲", hasOwnSpeed(0L))
        assertTrue(hasOwnSpeed(15 * 60_000L))
    }
}
