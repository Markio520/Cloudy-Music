package com.markio520.cloudymusic

import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.lyricIndexAt
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.overlay.floatingLine
import com.markio520.cloudymusic.overlay.lineShift
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerManager
import com.markio520.cloudymusic.playback.SleepTimerMode
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.playback.endsSoon
import com.markio520.cloudymusic.playback.pageOf
import com.markio520.cloudymusic.playback.sleepTimerTickMs
import com.markio520.cloudymusic.ui.player.toggleCardLine
import com.markio520.cloudymusic.ui.player.wordProgress
import com.markio520.cloudymusic.widget.CloudyWidgetUpdater
import com.markio520.cloudymusic.widget.WidgetState
import com.markio520.cloudymusic.widget.WidgetUpdates
import com.markio520.cloudymusic.widget.widgetLyric
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class WidgetAndOverlayTest {
    private class Home(scope: CoroutineScope, saved: Pair<WidgetState, String?> = WidgetState() to null, load: suspend (String) -> String?) {
        val drawn = mutableListOf<Pair<String, String?>>()
        var stored: WidgetState = saved.first
        var cover: String? = saved.second
        val updates = WidgetUpdates(
            scope = scope,
            stored = { saved },
            store = { stored = it },
            load = load,
            storeCover = { cover = it },
            draw = { state, picture -> drawn += state.title to picture },
        )
    }

    private fun song(name: String) = WidgetState(trackKey = name, title = name, coverUri = "https://covers/$name", playing = true)

    @Test
    fun aLateCoverNeverReachesTheNextSong() = runTest {
        val covers = mapOf("a" to CompletableDeferred<String>(), "b" to CompletableDeferred())
        val home = Home(backgroundScope) { covers.getValue(it.substringAfterLast('/')).await() }
        home.updates.update { song("a") }
        runCurrent()
        home.updates.update { song("b") }
        runCurrent()
        covers.getValue("b").complete("cover b")
        covers.getValue("a").complete("cover a")
        runCurrent()
        assertEquals(listOf("a" to null, "b" to null, "b" to "cover b"), home.drawn)
        assertEquals("cover b", home.cover)
    }

    @Test
    fun aSlowCoverDoesNotHoldUpTheRestAndIsGivenUp() = runTest {
        val home = Home(backgroundScope) { awaitCancellation() }
        home.updates.update { song("a") }
        // Drawn and returned although the cover is still loading, so a broadcast ends at once.
        assertEquals(listOf<Pair<String, String?>>("a" to null), home.drawn)
        advanceTimeBy(WidgetUpdates.COVER_TIMEOUT_MS + 1)
        home.updates.update { it.copy(playing = false) }
        assertEquals(2, home.drawn.size)
    }

    @Test
    fun aFreshProcessDrawsWhatWasStored() = runTest {
        val saved = song("a").copy(playing = false, progress = 420)
        val home = Home(backgroundScope, saved to "stored cover") { error("must not load") }
        home.updates.update { it }
        assertEquals(listOf<Pair<String, String?>>("a" to "stored cover"), home.drawn)
        assertEquals(saved, WidgetState.fromJson(saved.toJson()))
        assertEquals(WidgetState(), WidgetState.fromJson("{broken"))
    }

    @Test
    fun widgetProgressIsAThousandth() {
        assertEquals(500, CloudyWidgetUpdater.widgetProgress(90_000L, 180_000L))
        assertEquals(1000, CloudyWidgetUpdater.widgetProgress(200_000L, 180_000L))
        assertEquals(0, CloudyWidgetUpdater.widgetProgress(5L, 0L))
    }

    // ---- floating lyrics ----

    private val lyrics = listOf(LyricLine(1_000L, 0L, "one"), LyricLine(3_000L, 4_500L, "two", translation = "二"), LyricLine(9_000L, 0L, "three"))

    private fun playing(positionMs: Long, isPlaying: Boolean = true) = PlaybackUiState(
        currentTrack = TrackItem(identityKey = "t", title = "Title", artist = "Artist"), lyrics = lyrics, positionMs = positionMs, isPlaying = isPlaying,
    )

    @Test
    fun widgetUsesOneTimedLineAndFallsBackBetweenLines() {
        assertEquals("", widgetLyric(playing(500L), 0L))
        assertEquals("one", widgetLyric(playing(1_500L), 0L))
        assertEquals("two", widgetLyric(playing(1_500L), 2_000L))
        assertEquals("", widgetLyric(playing(4_500L), 0L))
        assertEquals("", widgetLyric(playing(9_500L).copy(lyricsPlain = true), 0L))
        val track = song("a").copy(album = "album")
        assertEquals("album", track.caption)
        assertEquals("line", track.copy(lyric = "line").caption)
        assertEquals(track, WidgetState.fromJson(track.copy(lyric = "line").toJson()))
    }

    @Test
    fun widgetLyricOnlyRedrawsWhenChangedAndDoesNotPersist() = runTest {
        val home = Home(backgroundScope) { null }
        home.updates.update { song("a").copy(coverUri = "") }
        repeat(2) { home.updates.update(skipUnchanged = true) { it.copy(lyric = "live") } }
        assertEquals(2, home.drawn.size)
        assertEquals("", home.stored.lyric)
    }

    @Test
    fun floatingLineFollowsPositionAndOffset() {
        val config = FloatingLyricsConfig(twoLines = true, showTranslation = true, hideWhenPaused = false)
        assertEquals("Title" to "Artist", floatingLine(playing(0L), config, 0L)!!.let { it.primary to it.secondary })
        val one = floatingLine(playing(1_500L), config, 0L)!!
        assertEquals("one" to "two", one.primary to one.secondary)
        assertEquals(2_000L, one.durationMs)
        // The offset counts at once, not with the next line.
        val two = floatingLine(playing(1_500L), config, 2_000L)!!
        assertEquals("two" to "二", two.primary to two.secondary)
        assertEquals(1_500L, two.durationMs)
        assertEquals(0L, floatingLine(playing(9_500L), config, 0L)!!.durationMs)
        assertNull(floatingLine(playing(1_500L, isPlaying = false), config.copy(hideWhenPaused = true), 0L))
    }

    @Test
    fun aLongLineMovesFromItsStartToItsEnd() {
        assertEquals(0, lineShift(300, 0f))
        assertEquals(0, lineShift(300, 0.1f))
        assertEquals(150, lineShift(300, 0.5f))
        assertEquals(300, lineShift(300, 0.9f))
        assertEquals(300, lineShift(300, 5f))
    }

    // ---- lyrics on the player ----

    @Test
    fun theCurrentLineChangesExactlyAtItsStart() {
        assertEquals(-1, lyricIndexAt(lyrics, 999L))
        assertEquals(0, lyricIndexAt(lyrics, 1_000L))
        assertEquals(0, lyricIndexAt(lyrics, 2_999L))
        assertEquals(1, lyricIndexAt(lyrics, 3_000L))
        assertEquals(2, lyricIndexAt(lyrics, 1_000_000L))
        assertEquals(-1, lyricIndexAt(emptyList(), 5L))
    }

    @Test
    fun wordsFillWhileTheyAreSung() {
        val word = LyricWord(startMs = 1_000L, endMs = 1_400L, text = "la")
        assertEquals(0f, wordProgress(word, 900L), 0f)
        assertEquals(0.5f, wordProgress(word, 1_200L), 0.001f)
        assertEquals(1f, wordProgress(word, 2_000L), 0f)
    }

    @Test
    fun aCardHasOneToFiveLines() {
        assertEquals(setOf(3), toggleCardLine(setOf(3), 3))
        assertEquals(setOf(3, 4), toggleCardLine(setOf(3), 4))
        val full = setOf(1, 2, 3, 4, 5)
        assertEquals(full, toggleCardLine(full, 6))
        assertEquals(setOf(1, 2, 4, 5), toggleCardLine(full, 3))
    }

    @Test
    fun alignmentIsKept() {
        assertTrue(LyricsUserPrefs.fromJson(LyricsUserPrefs(centered = true).toJson()).centered)
        assertFalse(LyricsUserPrefs.fromJson("{}").centered)
    }

    // ---- sleep timer ----

    private fun TestScope.timer(volume: (Float) -> Unit = {}, onStop: () -> Unit = {}) = SleepTimerManager(
        scope = backgroundScope, onPausePlayback = onStop, onSetVolume = volume, nowMs = { testScheduler.currentTime },
    )

    @Test
    fun tenMoreMinutesInTheLastSecondsBringTheVolumeBack() = runTest {
        var volume = 1f
        var stopped = false
        val timer = timer({ volume = it }) { stopped = true }
        timer.startDuration(1, fadeOut = true)
        advanceTimeBy(55_000L)
        assertTrue(volume < 1f)
        assertTrue(timer.state.value.endsSoon())
        timer.extend()
        runCurrent()
        assertEquals(1f, volume, 0f)
        assertEquals(605_000L, timer.state.value.remainingMs)
        assertFalse(timer.state.value.endsSoon())
        advanceTimeBy(604_000L)
        assertFalse(stopped)
        advanceTimeBy(1_100L)
        assertTrue(stopped)
    }

    @Test
    fun extendingWithoutACountdownStartsOne() = runTest {
        val timer = timer()
        timer.startAfterCurrentTrack()
        timer.extend()
        assertEquals(SleepTimerMode.DURATION, timer.state.value.mode)
        assertEquals(600_000L, timer.state.value.remainingMs)
        assertFalse(SleepTimerState(active = true, mode = SleepTimerMode.AFTER_CURRENT_TRACK, remainingMs = 30_000L).endsSoon())
    }

    @Test
    fun theCountdownWakesOncePerSecondExceptWhileFading() {
        assertEquals(1_000L, sleepTimerTickMs(600_000L, true))
        assertEquals(400L, sleepTimerTickMs(599_400L, true))
        assertEquals(250L, sleepTimerTickMs(SleepTimerManager.FADE_OUT_WINDOW_MS - 1, true))
        assertEquals(1_000L, sleepTimerTickMs(5_000L, false))
        assertEquals(1L, sleepTimerTickMs(0L, false))
    }

    // ---- car ----

    @Test
    fun everyPageOfALargeLibraryCanBeReached() {
        val songs = (0 until 950).toList()
        assertEquals((200 until 300).toList(), pageOf(songs, 2, 100))
        assertEquals((900 until 950).toList(), pageOf(songs, 9, 100))
        assertTrue(pageOf(songs, 10, 100).isEmpty())
        assertEquals(songs, pageOf(songs, 0, Int.MAX_VALUE))
        assertTrue(pageOf(songs, Int.MAX_VALUE, 100).isEmpty())
    }
}
