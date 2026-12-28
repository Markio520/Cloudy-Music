package com.markio520.cloudymusic.ui

import android.app.Application
import android.view.View
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricColor
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreSubPanel
import com.markio520.cloudymusic.ui.player.lyricStyleNote
import com.markio520.cloudymusic.ui.screens.LyricsSettingsScreen
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h720dp-port-mdpi")
class LyricStylePickerTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private var prefs by mutableStateOf(LyricsUserPrefs(karaokeStyle = KaraokeStyle.MEDIUM, blurOthers = true, color = LyricColor.PINK))
    private val tried = mutableListOf<String?>()
    private var dismissed = 0
    private val song = TrackItem("one", "晚风", "Cloudy", uri = "file:///one.wav", durationMs = 60_000L)

    private fun sheet() {
        // The preview plays on, so nothing here waits for it to end.
        compose.mainClock.autoAdvance = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                PlayerMoreBottomSheet(
                    track = song, playback = PlaybackUiState(currentTrack = song, lyrics = previewLines, isPlaying = true),
                    sleepTimer = SleepTimerState(), lyricsPrefs = prefs, isDownloaded = false,
                    initialPanel = PlayerMoreSubPanel.LYRICS, onDismiss = { dismissed++ },
                    onSelectPlayMode = { error("mode") }, onStartSleepMinutes = { _, _ -> error("sleep") },
                    onStartSleepAfterCurrent = {}, onStartSleepAfterTracks = { _, _ -> }, onToggleSleepFade = {},
                    onExtendSleepTimer = {}, onCancelSleepTimer = {}, onSetSpeed = { _, _ -> error("speed") }, onResetSpeed = {},
                    onBindLocalLyrics = {}, onUnbindLocalLyrics = {}, onSetLyricFontScale = {}, onSetLyricDisplayMode = {},
                    onRefetchLyrics = { error("refetch") }, onCopyLyricsFeedback = {}, onOpenAudioEffects = {}, onDownloadTrack = {},
                    onAddToPlaylist = {}, onUpdateLyricsPrefs = { prefs = it(prefs) }, onTryLyricStyle = { tried += it },
                )
            }
        }
        steps()
    }

    private fun steps(ms: Long = 600) {
        repeat((ms / 16).toInt()) {
            org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
            compose.mainClock.advanceTimeByFrame()
        }
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
    }

    private fun tap(text: String) {
        compose.onNodeWithText(text).performClick()
        steps()
    }

    @Test
    fun tryingShowsAtOnceAndCancellingPutsItBack() {
        sheet()
        tap("歌词动效")
        compose.onNodeWithText("经典").assertIsSelected()
        compose.onNodeWithText("保存").assertIsNotEnabled()
        for (style in LyricMotionStyle.entries.drop(1)) {
            tap(style.label)
            compose.onNodeWithText(style.label).assertIsSelected()
            compose.onNodeWithText(style.hint).assertExists()
            // One preview, of the style picked.
            compose.onNodeWithContentDescription("${style.label}预览").assertExists()
            assertEquals(style.id, tried.last())
        }
        val before = prefs
        tap("取消")
        assertNull(tried.last())
        assertEquals(before, prefs)
        assertEquals(0, dismissed)
        compose.onNodeWithText("歌词管理").assertExists()
    }

    @Test
    fun savingKeepsTheStyleAndNothingElse() {
        val before = prefs
        sheet()
        tap("歌词动效")
        tap("聚焦")
        tap("保存")
        assertEquals(before.copy(motionStyle = "focus"), prefs)
        assertNull(tried.last())
        tap("歌词动效")
        compose.onNodeWithText("聚焦").assertIsSelected()
        tap("恢复默认")
        assertEquals("classic", tried.last())
        compose.onNodeWithText("经典").assertIsSelected()
        compose.onNodeWithText("保存").assertIsEnabled()
        tap("保存")
        assertEquals(before.copy(motionStyle = "classic"), prefs)
    }

    @Test
    fun leavingTheSheetPutsTheKeptStyleBack() {
        var open by mutableStateOf(true)
        compose.mainClock.autoAdvance = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                if (open) androidx.compose.foundation.layout.Column {
                    com.markio520.cloudymusic.ui.player.LyricStylePanel(prefs, { tried += it }, { error("saved") }, {})
                }
            }
        }
        steps()
        tap("轻抬")
        assertEquals("lift", tried.last())
        open = false
        steps()
        assertNull(tried.last())
    }

    @Test
    fun theSettingsPageHasTheSamePicker() {
        compose.mainClock.autoAdvance = false
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                LyricsSettingsScreen(prefs, {}, {}, {}, {}, {}, onSetMotionStyle = { id -> prefs = prefs.copy(motionStyle = id) })
            }
        }
        steps()
        tap("歌词动效")
        steps()
        tap("余韵")
        keep("picker-settings")
        compose.onNodeWithText("保存").performScrollTo()
        tap("保存")
        assertEquals("afterglow", prefs.motionStyle)
        steps()
        compose.onNodeWithText("余韵").assertExists()
    }

    private fun keep(name: String) {
        val dir = System.getenv("CLOUDY_LOOK").orEmpty().ifEmpty { return }
        val view: View = ShadowDialog.getLatestDialog()!!.window!!.decorView
        val picture = android.graphics.Bitmap.createBitmap(view.width, view.height, android.graphics.Bitmap.Config.ARGB_8888)
        System.setProperty("robolectric.pixelCopyRenderMode", "hardware")
        android.view.PixelCopy.request(ShadowDialog.getLatestDialog()!!.window!!, picture, {}, android.os.Handler(android.os.Looper.getMainLooper()))
        org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
        java.io.File(dir, "$name.png").outputStream().use { picture.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it) }
    }

    @Test
    @Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f)
    fun everythingIsInReachOnASmallPhoneWithLargeText() {
        sheet()
        compose.onNodeWithText("歌词动效").performScrollTo()
        tap("歌词动效")
        for (style in LyricMotionStyle.entries) compose.onNodeWithText(style.label).performScrollTo()
        tap("双行接唱")
        keep("picker-320-140")
        compose.onNodeWithText("保存").performScrollTo().performClick()
        steps()
        assertEquals("pair", prefs.motionStyle)
    }

    @Test
    fun reasonsAreGivenWhereAStyleCannotShow() {
        val lift = LyricMotionStyle.LIFT
        val wave = LyricMotionStyle.LINE_WAVE
        val p = LyricsUserPrefs()
        val byLine = listOf(LyricLine(0, 1, "一", timed = false))
        assertNull(lyricStyleNote(lift, p, false, false, previewLines))
        assertNull(lyricStyleNote(LyricMotionStyle.CLASSIC, p, true, true, byLine, true))
        assertTrue(lyricStyleNote(lift, p, true, false)!!.contains("动画已关闭"))
        assertTrue(lyricStyleNote(lift, p, false, true)!!.contains("精简"))
        assertTrue(lyricStyleNote(lift, p.copy(wholeLine = true), false, false)!!.contains("整行亮起"))
        assertNull(lyricStyleNote(wave, p.copy(wholeLine = true), false, false))
        assertTrue(lyricStyleNote(lift, p, false, false, byLine)!!.contains("整句时间"))
        assertNull(lyricStyleNote(wave, p, false, false, byLine))
        assertTrue(lyricStyleNote(wave, p, false, false, byLine, true)!!.contains("没有时间"))
        assertTrue(lyricStyleNote(wave, p.copy(karaokeStyle = KaraokeStyle.OFF), false, false)!!.contains("逐字动效"))
    }

    @Test
    fun oldPreferencesKeepEverythingAndTheirLook() {
        val old = JSONObject(
            """{"fontScale":1.2,"displayMode":"ORIGINAL","karaokeStyle":"SMALL","centered":true,"wholeLine":true,
            "blurOthers":true,"hideCredits":true,"color":"BLUE","trackOffsetsMs":{"a":-500},"boundLocalLyricsUri":{"a":"content://x"}}""",
        )
        val read = LyricsUserPrefs.fromJson(old.toString())
        assertEquals(LyricMotionStyle.CLASSIC, LyricMotionStyle.fromStorage(read.motionStyle))
        assertEquals(
            LyricsUserPrefs(
                1.2f, LyricDisplayMode.ORIGINAL, mapOf("a" to -500L), mapOf("a" to "content://x"), KaraokeStyle.SMALL,
                centered = true, wholeLine = true, blurOthers = true, hideCredits = true, color = LyricColor.BLUE,
            ),
            read,
        )
        // Nothing new is written until a style is picked.
        assertFalse(JSONObject(read.toJson()).has("motionStyle"))
        val picked = read.copy(motionStyle = "pair")
        assertEquals(picked, LyricsUserPrefs.fromJson(picked.toJson()))
        // One of a later version shows as 经典, and other changes do not lose it.
        val later = LyricsUserPrefs.fromJson(old.put("motionStyle", "spiral").toString())
        assertEquals(LyricMotionStyle.CLASSIC, LyricMotionStyle.fromStorage(later.motionStyle))
        assertEquals("spiral", LyricsUserPrefs.fromJson(later.withFontScale(1f).toJson()).motionStyle)
    }
}
