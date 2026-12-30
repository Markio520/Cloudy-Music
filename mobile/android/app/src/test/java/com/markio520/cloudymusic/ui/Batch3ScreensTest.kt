package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.data.LyricVersion
import com.markio520.cloudymusic.model.LyricColor
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.ui.screens.EqualizerContent
import com.markio520.cloudymusic.playback.SleepTimerState
import com.markio520.cloudymusic.system.RingtoneKind
import com.markio520.cloudymusic.ui.player.NowPlayingScreen
import com.markio520.cloudymusic.ui.player.PlayerMoreBottomSheet
import com.markio520.cloudymusic.ui.player.PlayerMoreSubPanel
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class Batch3ScreensTest {
    private val screen = ComposeScreen()
    private val compose = screen.compose

    @get:Rule
    val rules = screen.rules

    private val local = TrackItem(identityKey = "k", title = "夜航星", artist = "林予安", album = "远行的人", uri = "file:///a.mp3", durationMs = 252_000L)
    private val online = local.copy(uri = "", rawSourceJson = "{}")
    private val lyrics = listOf("作词 : 某人", "风把云吹成了海", "我把灯点给远方的人", "等一颗夜航星", "落在你窗台", "照亮回家的路")
        .mapIndexed { i, text -> LyricLine(i * 10_000L, (i + 1) * 10_000L, text, timed = true) }

    private fun allowWritingSettings(allowed: Boolean) {
        val app = androidx.test.core.app.ApplicationProvider.getApplicationContext<Application>()
        org.robolectric.Shadows.shadowOf(app.getSystemService(android.app.AppOpsManager::class.java)).setMode(
            android.app.AppOpsManager.OPSTR_WRITE_SETTINGS, android.os.Process.myUid(), app.packageName,
            if (allowed) android.app.AppOpsManager.MODE_ALLOWED else android.app.AppOpsManager.MODE_ERRORED,
        )
        org.junit.Assert.assertEquals(allowed, android.provider.Settings.System.canWrite(app))
    }

    private fun sheet(
        track: TrackItem = local,
        panel: PlayerMoreSubPanel = PlayerMoreSubPanel.MENU,
        dark: Boolean = false,
        prefs: () -> LyricsUserPrefs = { LyricsUserPrefs() },
        update: ((LyricsUserPrefs) -> LyricsUserPrefs) -> Unit = {},
        done: MutableList<String> = mutableListOf(),
        lines: List<LyricLine> = lyrics,
    ) = compose.setContent {
        CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
            PlayerMoreBottomSheet(
                track = track,
                playback = PlaybackUiState(currentTrack = track, lyrics = lines),
                sleepTimer = SleepTimerState(),
                lyricsPrefs = prefs(),
                isDownloaded = false,
                initialPanel = panel,
                onDismiss = {}, onSelectPlayMode = {}, onStartSleepMinutes = { _, _ -> }, onStartSleepAfterCurrent = {},
                onStartSleepAfterTracks = { _, _ -> }, onToggleSleepFade = {}, onExtendSleepTimer = {}, onCancelSleepTimer = {},
                onSetSpeed = { _, _ -> }, onResetSpeed = {}, onBindLocalLyrics = { done += "import" }, onUnbindLocalLyrics = {},
                onSetLyricFontScale = {}, onSetLyricDisplayMode = {}, onRefetchLyrics = {}, onCopyLyricsFeedback = {},
                onOpenAudioEffects = {}, onDownloadTrack = {},
                onOpenArtist = { done += "artist" },
                onOpenAlbum = { done += "album" },
                onShowDetails = { done += "details" },
                onShareAudio = { done += "share" },
                onSetRingtone = { done += it.name },
                onOpenOutputSwitcher = { done += "output" },
                onUpdateLyricsPrefs = update,
                onExportLyrics = { done += "export" },
                loadLyricVersions = {
                    done += "load:$it"
                    listOf(
                        LyricVersion("夜航星", "林予安 · 4:12 · 在线", "A", byWord = true, translated = false),
                        LyricVersion("夜航星 (现场版)", "林予安 · 4:38 · 在线", "B", byWord = false, translated = true, preview = "预览正文"),
                        LyricVersion("夜航星", "内嵌歌词", "C", byWord = false, translated = false),
                    )
                },
                loadPickedLyrics = { "A" },
                onPickLyrics = { done += "pick:$it" },
            )
        }
    }

    private fun shot(name: String) = screen.shot(name, ShadowDialog.getLatestDialog().window!!.decorView)
    private fun count(text: String) = compose.onAllNodes(androidx.compose.ui.test.hasText(text)).fetchSemanticsNodes().size

    @Test
    fun theMenuHasShortcutsAndFileActionsForALocalSong() {
        val done = mutableListOf<String>()
        sheet(done = done)
        screen.settle()
        shot("b3-menu")
        listOf("歌手", "专辑").forEach { compose.onNodeWithText(it).performScrollTo().performClick() }
        compose.onNodeWithContentDescription("歌曲信息").performScrollTo().performClick()
        compose.onNodeWithText("输出设备").performScrollTo().performClick()
        compose.onNodeWithText("分享音频文件").performScrollTo()
        shot("b3-menu-bottom")
        compose.onNodeWithText("分享音频文件").performClick()
        assertEquals(listOf("artist", "album", "details", "output", "share"), done)
    }

    @Test
    fun anOnlineSongOffersNoFileActions() {
        sheet(track = online)
        screen.settle()
        assertEquals(0, count("设为铃声"))
        assertEquals(0, count("分享音频文件"))
    }

    @Test
    fun aSongCutFromAnAlbumFileOffersNoFileActions() {
        sheet(track = local.copy(startMs = 10_000L, endMs = 20_000L))
        screen.settle()
        assertEquals(0, count("设为铃声"))
    }

    @Test
    fun ringtoneAsksForThePermissionFirst() {
        allowWritingSettings(false)
        sheet()
        screen.settle()
        compose.onNodeWithText("设为铃声").performScrollTo().performClick()
        screen.settle()
        assertEquals(1, count("去授权"))
        assertEquals(0, count("设为来电铃声"))
        shot("b3-ringtone-permission")
    }

    @Test
    fun ringtoneOffersCallAndAlarmOnceAllowed() {
        allowWritingSettings(true)
        val done = mutableListOf<String>()
        sheet(done = done)
        screen.settle()
        compose.onNodeWithText("设为铃声").performScrollTo().performClick()
        screen.settle()
        shot("b3-ringtone")
        compose.onNodeWithText("设为来电铃声").performClick()
        assertEquals(listOf(RingtoneKind.CALL.name), done)
    }

    @Test
    fun theLyricsPanelChangesTheNewSettings() {
        var prefs by mutableStateOf(LyricsUserPrefs())
        val done = mutableListOf<String>()
        sheet(panel = PlayerMoreSubPanel.LYRICS, prefs = { prefs }, update = { prefs = it(prefs) }, done = done)
        screen.settle()
        shot("b3-lyrics-panel")
        assertEquals(1, count("逐字动效"))
        compose.onNodeWithText("整行亮起").performClick()
        compose.onNodeWithText("模糊其余歌词").performClick()
        compose.onNodeWithText("隐藏制作信息").performClick()
        compose.onNodeWithContentDescription("歌词颜色：浅蓝").performClick()
        screen.settle()
        assertEquals(LyricsUserPrefs(wholeLine = true, blurOthers = true, hideCredits = true, color = LyricColor.BLUE), prefs)
        assertEquals(0, count("逐字动效"))
        shot("b3-lyrics-panel-on")
        compose.onNodeWithText("本曲").performClick()
        screen.settle()
        compose.onNodeWithText("导出为 .lrc").performScrollTo().performClick()
        shot("b3-lyrics-panel-bottom")
        assertEquals(listOf("export"), done)
    }

    @Test
    fun equalizerPowerControlsBothPresetsAndSliders() {
        var enabled by mutableStateOf(false)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EqualizerContent(AudioEffectState(supported = true, enabled = enabled), {}, {}, { _, _ -> }, {}, {})
            }
        }
        val balance = SemanticsMatcher.expectValue(SemanticsProperties.ProgressBarRangeInfo, ProgressBarRangeInfo(0f, -1f..1f))
        compose.onNodeWithText("预设").assertIsNotEnabled()
        compose.onNode(balance).assertIsNotEnabled()
        compose.runOnIdle { enabled = true }
        compose.onNodeWithText("预设").assertIsEnabled()
        compose.onNode(balance).assertIsEnabled()
    }

    @Test
    fun emptyLyricsShowSourcesFirstAndHideUnavailableActions() {
        val done = mutableListOf<String>()
        sheet(panel = PlayerMoreSubPanel.LYRICS, done = done, lines = emptyList())
        screen.settle()
        compose.onNodeWithText("搜索歌词").assertExists()
        assertEquals(0, count("导出为 .lrc"))
        assertEquals(0, count("歌词动效"))
        compose.onNodeWithText("显示").performClick()
        screen.settle()
        compose.onNodeWithText("歌词动效").assertExists()
        compose.onNodeWithText("本曲").performClick()
        screen.settle()
        compose.onNodeWithText("导入本地歌词").performScrollTo().performClick()
        assertEquals(listOf("import"), done)
    }

    @Test
    fun anotherVersionCanBePickedAndUndone() {
        val done = mutableListOf<String>()
        sheet(panel = PlayerMoreSubPanel.LYRICS, done = done)
        screen.settle()
        compose.onNodeWithText("本曲").performClick()
        screen.settle()
        compose.onNodeWithText("换一个版本…").performScrollTo().performClick()
        screen.settle()
        shot("b3-lyric-versions")
        compose.onNodeWithContentDescription("预览夜航星 (现场版)歌词").performScrollTo().performClick()
        compose.onNodeWithText("预览正文").assertExists()
        assertEquals(listOf("load:夜航星 林予安"), done)
        compose.onNodeWithText("夜航星 (现场版)").performScrollTo().performClick()
        compose.onNodeWithText("恢复默认歌词").performScrollTo().performClick()
        assertEquals(listOf("load:夜航星 林予安", "pick:B", "pick:"), done)
    }

    private fun player(prefs: LyricsUserPrefs, stage: PlayerStageStyle) = compose.setContent {
        CloudyMusicTheme(ThemePreference.DARK) {
            NowPlayingScreen(
                playback = PlaybackUiState(currentTrack = local, queue = listOf(local), currentIndex = 0, durationMs = 252_000L, lyrics = lyrics),
                position = { 31_000L },
                isFavorite = false,
                defaultStage = stage,
                swipeToSkip = true,
                ambient = CoverPaletteExtractor.fallbackFor("shot"),
                onQueueChange = {}, onDismiss = {}, onTogglePlay = {},
                onNext = {}, onPrevious = {}, onSeek = {}, onCyclePlayMode = {},
                onToggleFavorite = {}, onAddToPlaylist = {},
                lyricsPrefs = prefs,
            )
        }
    }

    @Test
    fun creditsLeaveTheListWhenHidden() {
        player(LyricsUserPrefs(hideCredits = true), PlayerStageStyle.LYRICS)
        screen.settle()
        assertEquals(0, count("作词 : 某人"))
    }

    @Test
    fun theListShowsColourWholeLineAndBlur() {
        player(LyricsUserPrefs(wholeLine = true, blurOthers = true, color = LyricColor.YELLOW), PlayerStageStyle.LYRICS)
        screen.settle()
        assertEquals(1, count("等一颗夜航星"))
        screen.shot("b3-list-yellow-blur")
    }

    @Test
    fun thePlainListForComparison() {
        player(LyricsUserPrefs(), PlayerStageStyle.LYRICS)
        screen.settle()
        screen.shot("b3-list-default")
    }

    @Test
    fun theSceneHeadlineTakesTheColour() {
        player(LyricsUserPrefs(wholeLine = true, color = LyricColor.PINK), PlayerStageStyle.SCENE)
        screen.settle()
        screen.shot("b3-headline-pink")
    }
}
