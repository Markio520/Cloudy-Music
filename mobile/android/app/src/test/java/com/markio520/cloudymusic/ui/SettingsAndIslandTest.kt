package com.markio520.cloudymusic.ui

import android.app.Application
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.provider.Settings
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color as ComposeColor
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.AudioQualityPreference
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.overlay.FloatingLyricsConfig
import com.markio520.cloudymusic.overlay.FloatingLyricsPermission
import com.markio520.cloudymusic.overlay.FloatingStyle
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.system.AppIcon
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.CustomAccentSheet
import com.markio520.cloudymusic.ui.screens.DesktopLyricsScreen
import com.markio520.cloudymusic.ui.screens.IslandHelpSheet
import com.markio520.cloudymusic.ui.screens.LyricsSettingsScreen
import com.markio520.cloudymusic.ui.screens.SettingsRow
import com.markio520.cloudymusic.ui.screens.SettingsScreen
import com.markio520.cloudymusic.ui.screens.openNotificationSettings
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.MotionLevel
import com.markio520.cloudymusic.ui.theme.UiPrefs
import com.markio520.cloudymusic.ui.theme.buildCloudyColors
import com.markio520.cloudymusic.ui.theme.contrastRatio
import com.markio520.cloudymusic.ui.theme.withFontScale
import java.io.ByteArrayInputStream
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/** 外观 / 播放 / 歌词 settings, the island help and the looks kept on this device. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi")
class SettingsAndIslandTest {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val compose = screen.compose
    private val app = ApplicationProvider.getApplicationContext<Application>()

    private val done = mutableListOf<String>()

    @Composable
    private fun Settings(
        theme: ThemePreference = ThemePreference.LIGHT,
        ui: MainUiState = MainUiState(),
    ) = CloudyMusicTheme(theme, fontFamily = UiPrefs(app).fontFamily()) {
        SettingsScreen(
            ui = ui, onBack = {}, onSelectTheme = {}, onSelectAccent = { done += it.name }, onSelectMaterial = {},
            onOpenScenePicker = {}, onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {},
            fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {},
            onPickAccent = { done += "color" }, onSetAudioQuality = { done += it.name },
            onSetSourceFailover = { done += "failover $it" }, onOpenLyricsSettings = { done += "lyrics" },
            onOpenDesktopLyrics = { done += "desktop" }, onMessage = { done += it },
        )
    }

    private fun scrollTo(text: String) = compose.onNode(hasScrollAction()).performScrollToNode(hasText(text))

    private fun open(page: String) {
        compose.onNodeWithText(page).performClick()
        screen.settle()
    }

    private fun back() {
        compose.onNodeWithContentDescription("返回").performClick()
        screen.settle()
    }

    private fun dialog() = ShadowDialog.getLatestDialog().window!!.decorView

    @Test
    fun theNewRowsDoWhatTheySay() {
        compose.setContent { Settings() }
        open("外观")
        screen.shot("设置-1-外观")
        scrollTo("应用图标")
        back()
        open("播放")
        scrollTo("后台耗电限制")
        screen.shot("设置-2-播放")
        compose.onNodeWithText("无法播放时换源").performClick()
        back()
        compose.onNode(hasSetTextAction()).performTextReplacement("音质")
        compose.onNodeWithText("在线音质").performClick()
        screen.settle()
        compose.onNodeWithText("Hi-Res 优先").performClick()
        screen.settle()
        compose.onNode(hasSetTextAction()).performTextReplacement("")
        scrollTo("桌面歌词")
        compose.onNodeWithText("播放页歌词").performClick()
        compose.onNodeWithText("桌面歌词").performClick()
        scrollTo("关于")
        screen.shot("设置-3-歌词")
        assertEquals(listOf("failover false", "HIRES_FIRST", "lyrics", "desktop"), done)
    }

    @Test
    fun darkAndLargeType() {
        compose.setContent { Settings(ThemePreference.DARK, MainUiState(accentPreset = AccentPreset.CUSTOM, accentCustom = 0xFF7A2FD0)) }
        screen.shot("设置-深色-自定义色")
        scrollTo("导出诊断")
        compose.onNodeWithText("高级与诊断").assertDoesNotExist()
        compose.onNodeWithText("悬浮岛").assertIsDisplayed()
        screen.shot("设置-深色-播放")
    }

    @Test
    fun searchStillOpensShortcutsAndBatteryIsAlwaysVisible() {
        assertTrue(SettingsRow.BATTERY in SettingsRow.visible(""))
        assertEquals(setOf(SettingsRow.BATTERY), SettingsRow.visible("保活"))
        for ((query, row) in listOf(
            "私人云" to SettingsRow.CLOUD, "下载与缓存" to SettingsRow.CACHE, "在线音质" to SettingsRow.QUALITY,
            "悬浮岛" to SettingsRow.ISLAND, "导出诊断" to SettingsRow.DIAGNOSTICS,
        )) {
            // Only these two have no place of their own on a settings page.
            assertEquals(row != SettingsRow.CLOUD && row != SettingsRow.CACHE, row in SettingsRow.visible("  "))
            assertEquals(setOf(row), SettingsRow.visible(query))
        }
    }

    @Test
    fun appearanceRowsChangeLiveWithoutLosingSearch() {
        val prefs = UiPrefs(app)
        compose.setContent {
            androidx.compose.runtime.CompositionLocalProvider(com.markio520.cloudymusic.ui.theme.LocalUiPrefs provides prefs) {
                Settings()
            }
        }
        compose.onNode(hasSetTextAction()).performTextReplacement("动画")
        compose.onNodeWithText("关闭").performClick()
        screen.settle()
        assertEquals(MotionLevel.OFF, prefs.motion)
        assertEquals(0f, prefs.animationScale, 0f)
        compose.onNodeWithText("精简").performClick()
        assertEquals(MotionLevel.CALM, prefs.motion)
        compose.onNode(hasSetTextAction()).performTextReplacement("缩放")
        compose.onNodeWithText("字号").performClick()
        screen.settle()
        compose.onNodeWithText("115%").performClick()
        screen.settle()
        assertEquals(1.15f, prefs.fontScale, 0f)
        compose.onNodeWithText("115%").assertIsDisplayed()
        compose.onNodeWithText("场景").assertDoesNotExist()
    }

    @Test
    fun theCustomColourIsPickedInASheet() {
        compose.setContent { Settings() }
        open("外观")
        compose.onNodeWithContentDescription("自定义").performClick()
        screen.settle()
        screen.shot("自定义主题色", dialog())
        compose.onNodeWithText("使用此颜色").performScrollTo().performClick()
        assertEquals(listOf("color"), done)
    }

    @Test
    fun theSheetAloneReturnsTheColourItShows() {
        var picked = 0L
        compose.setContent { CloudyMusicTheme(ThemePreference.LIGHT) { CustomAccentSheet(0xFF2E6AC6, { picked = it }, {}) } }
        screen.settle()
        compose.onNodeWithText("使用此颜色").performClick()
        assertEquals(0xFF2E6AC6.toInt().toDouble(), picked.toInt().toDouble(), 2.0)
    }

    @Test
    fun allThreeColourControlsUpdateTheSavedColour() {
        var picked = 0L
        compose.setContent { CloudyMusicTheme(ThemePreference.DARK) { CustomAccentSheet(0xFF2E6AC6, { picked = it }, {}) } }
        screen.settle()
        for ((label, target) in listOf("色相" to 120f, "饱和度" to 1f, "明度" to 0.8f)) {
            compose.onNodeWithContentDescription(label).performSemanticsAction(SemanticsActions.SetProgress) { it(target) }
        }
        screen.settle()
        compose.onNodeWithText("120°").assertIsDisplayed()
        compose.onNodeWithText("80%").assertIsDisplayed()
        compose.onNodeWithText("使用此颜色").performClick()
        assertEquals(0xFF00CC00L, picked)
    }

    @Test
    fun aPickedColourStaysReadable() {
        for (dark in listOf(false, true)) for (custom in listOf(0xFFFFFF00, 0xFF000000, 0xFFFFFFFF, 0xFF7A2FD0)) {
            val c = buildCloudyColors(dark, AccentPreset.CUSTOM, customAccent = ComposeColor(custom))
            assertTrue("$dark $custom", contrastRatio(c.accent, c.background) >= 4.5)
        }
        val repo = CloudyRepository(app)
        try {
            assertEquals(AccentPreset.CUSTOM.swatchHex, repo.getCustomAccent())
            repo.setCustomAccent(0xFF123456)
            assertEquals(0xFF123456, repo.getCustomAccent())
            assertTrue(repo.getSourceFailover())
            repo.setSourceFailover(false)
            assertFalse(repo.getSourceFailover())
            repo.setAudioQualityPreference(AudioQualityPreference.HIRES_FIRST)
            assertEquals(AudioQualityPreference.HIRES_FIRST, repo.getAudioQualityPreference())
        } finally {
            repo.db.close()
        }
    }

    @Test
    fun theIslandSheetOpensTheNotificationSettingsOfTheApp() {
        compose.setContent { CloudyMusicTheme(ThemePreference.LIGHT) { IslandHelpSheet({}, {}) } }
        screen.settle()
        screen.shot("悬浮岛帮助", dialog())
        compose.onNodeWithText("通知设置").performScrollTo().performClick()
        val started: Intent = shadowOf(app).nextStartedActivity ?: shadowOf(compose.activity).nextStartedActivity
        assertEquals(Settings.ACTION_APP_NOTIFICATION_SETTINGS, started.action)
        assertEquals(app.packageName, started.getStringExtra(Settings.EXTRA_APP_PACKAGE))
    }

    @Test
    fun oneLauncherEntryFollowsTheChosenIcon() {
        fun launchers() = app.packageManager.queryIntentActivities(
            Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER).setPackage(app.packageName), 0,
        ).map { it.activityInfo.name.substringAfterLast('.') }
        assertEquals(listOf("LauncherGradient"), launchers())
        assertEquals(AppIcon.GRADIENT, AppIcon.current(app))
        AppIcon.choose(app, AppIcon.CAT)
        assertEquals(listOf("LauncherCat"), launchers())
        assertEquals(AppIcon.CAT, AppIcon.current(app))
        AppIcon.choose(app, AppIcon.GRADIENT)
        assertEquals(listOf("LauncherGradient"), launchers())
    }

    @Test
    fun motionAndTextSizeAreKeptOnTheDevice() {
        val prefs = UiPrefs(app)
        assertEquals(MotionLevel.FULL, prefs.motion)
        prefs.motion = MotionLevel.CALM
        prefs.fontScale = 1.3f
        assertEquals(MotionLevel.CALM, UiPrefs(app).motion)
        val base = app.resources.configuration.fontScale
        val scaled = app.withFontScale(UiPrefs(app).fontScale)
        assertEquals(base * 1.3f, scaled.resources.configuration.fontScale, 0.001f)
        assertEquals(app.resources.configuration.screenWidthDp, scaled.resources.configuration.screenWidthDp)
        assertEquals(base, app.withFontScale(1f).resources.configuration.fontScale, 0.001f)
    }

    @Test
    fun onlyAFontFileBecomesTheFont() {
        val prefs = UiPrefs(app)
        assertFalse(prefs.importFont("a.ttf", ByteArrayInputStream("not a font".toByteArray())))
        assertEquals("", prefs.fontName)
        // A serif from this machine: easy to tell from the default in the screenshot.
        val font = File("/usr/share/fonts").walk().firstOrNull {
            it.name in setOf("DejaVuSerif.ttf", "LiberationSerif-Regular.ttf", "DejaVuSansMono.ttf")
        } ?: System.getenv("WINDIR")?.let { File(it, "Fonts/times.ttf").takeIf(File::isFile) }
            ?: File("/System/Library/Fonts/Supplemental/Times New Roman.ttf").takeIf(File::isFile)
        assumeTrue("no font on this machine", font != null)
        assertTrue(font!!.inputStream().use { prefs.importFont(font.name, it) })
        assertEquals(font.name, prefs.fontName)
        assertNotNull(prefs.fontFamily())
        compose.setContent { Settings() }
        open("外观")
        scrollTo("字体")
        screen.shot("设置-导入字体后")
        assertFalse(prefs.importFont("b.ttf", ByteArrayInputStream(ByteArray(10))))
        assertEquals("a bad file leaves the font in use", font.name, prefs.fontName)
        prefs.useSystemFont()
        assertEquals("", prefs.fontName)
    }

    @Test
    fun lyricsPages() {
        var mode: LyricDisplayMode? = null
        var config by mutableStateOf(FloatingLyricsConfig(enabled = true))
        var page by mutableStateOf(0)
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                if (page == 0) LyricsSettingsScreen(LyricsUserPrefs(), {}, { mode = it }, {}, {}, {})
                else DesktopLyricsScreen(config, true, { config = it }, {}, {})
            }
        }
        screen.shot("歌词设置")
        compose.onNodeWithText("原文").performClick()
        assertEquals(LyricDisplayMode.ORIGINAL, mode)
        page = 1
        screen.settle()
        screen.shot("桌面歌词-深色胶囊")
        compose.onNodeWithText("浅色").performScrollTo().performClick()
        assertEquals(FloatingStyle.LIGHT, config.style)
        screen.shot("桌面歌词-浅色胶囊")
        compose.onNodeWithText("无底描边").performScrollTo().performClick()
        assertEquals(FloatingStyle.OUTLINE, config.style)
        compose.onNodeWithContentDescription("暖黄").performScrollTo()
            .assertWidthIsAtLeast(48.dp).assertHeightIsAtLeast(48.dp).performClick()
        assertEquals("#FFDB88", config.textColorHex)
        screen.shot("桌面歌词-描边")
    }

    @Test
    fun wholeLineHidesTheWordByWordChoice() {
        var prefs by mutableStateOf(LyricsUserPrefs())
        compose.setContent { CloudyMusicTheme(ThemePreference.LIGHT) { LyricsSettingsScreen(prefs, {}, {}, {}, {}, {}) } }
        compose.onNodeWithText("逐字动效").assertIsDisplayed()
        prefs = prefs.copy(wholeLine = true)
        screen.settle()
        compose.onNodeWithText("逐字动效").assertDoesNotExist()
    }

    @Test
    fun overlayLockRequiresPermissionAndAnAvailableUnlockChannel() {
        val manager = app.getSystemService(android.app.NotificationManager::class.java)
        shadowOf(app).denyPermissions(android.Manifest.permission.POST_NOTIFICATIONS)
        assertFalse(FloatingLyricsPermission.canLock(app))
        shadowOf(app).grantPermissions(android.Manifest.permission.POST_NOTIFICATIONS)
        shadowOf(manager).setNotificationsEnabled(true)
        assertTrue(FloatingLyricsPermission.canLock(app))
        manager.createNotificationChannel(android.app.NotificationChannel(
            FloatingLyricsPermission.CHANNEL, "解锁提示", android.app.NotificationManager.IMPORTANCE_NONE,
        ))
        assertFalse(FloatingLyricsPermission.canLock(app))
        assertEquals(android.provider.Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS, FloatingLyricsPermission.notificationSettings(app).action)
    }

    @Test
    fun theStyleOfTheDesktopLyricsIsSavedAndReadable() {
        val light = FloatingLyricsConfig(style = FloatingStyle.LIGHT)
        assertEquals(light, FloatingLyricsConfig.fromJson(light.toJson()))
        assertEquals(FloatingStyle.DARK, FloatingLyricsConfig.fromJson("{}").style)
        assertEquals(Color.rgb(29, 29, 31), light.shownTextColor())
        assertEquals(Color.WHITE, FloatingLyricsConfig().shownTextColor())
        assertTrue(Color.luminance(light.copy(textColorHex = "#FFDB88").shownTextColor()) < 0.2f)
        // An edit of one setting keeps the style saved meanwhile.
        val shown = FloatingLyricsConfig()
        assertEquals(FloatingStyle.LIGHT, light.withEdit(shown, shown.copy(locked = true)).style)
    }

    @Test
    fun theQueueHasStopAndClearInItsHeader() {
        var cleared = false
        val tracks = listOf("夜航星", "海边的信", "旧城以西").map { TrackItem(identityKey = it, title = it, artist = "林予安", uri = "file:///$it") }
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(
                    PlaybackUiState(queue = tracks, currentIndex = 0, currentTrack = tracks[0], queueTotalDurationMs = 7_500_000),
                    {}, {}, {}, { _, _ -> }, {}, { cleared = true }, {}, {}, {}, {},
                )
            }
        }
        screen.settle()
        screen.shot("队列", dialog())
        compose.onNodeWithContentDescription("队列操作").performClick()
        screen.settle()
        compose.onNodeWithText("停止并清空队列…").performClick()
        screen.settle()
        compose.onNodeWithText("清空").performClick()
        assertTrue(cleared)
    }

    @Test
    @Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w320dp-h640dp-xhdpi", fontScale = 1.3f)
    fun narrowLibraryTabsKeepEveryCharacter() {
        val labels = listOf("歌曲", "专辑", "歌手", "歌单", "文件夹")
        compose.setContent {
            CloudyMusicTheme(ThemePreference.DARK) {
                DesktopSegmentedControl(
                    labels.map { it to it }, labels.first(), {}, Modifier.padding(horizontal = 20.dp), fill = true,
                )
            }
        }
        screen.settle()
        labels.forEach { label ->
            val layouts = mutableListOf<TextLayoutResult>()
            compose.onNodeWithText(label, useUnmergedTree = true).assertIsDisplayed()
                .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { it(layouts) }
            assertFalse(label, layouts.single().hasVisualOverflow)
        }
    }

    @Test
    fun queueRemovalIncludesSelectionsFromOtherSearchResults() {
        var removed = emptySet<Int>()
        val tracks = listOf("夜航", "秋日", "星光").map { TrackItem(it, it, "合成", uri = "file:///$it") }
        compose.setContent {
            CloudyMusicTheme(ThemePreference.LIGHT) {
                EnhancedQueueSheet(
                    PlaybackUiState(queue = tracks, currentIndex = 0, currentTrack = tracks.first()),
                    {}, {}, {}, { _, _ -> }, { removed = it }, {}, {}, {}, {}, {},
                )
            }
        }
        screen.settle()
        compose.onNodeWithContentDescription("搜索队列").performClick()
        screen.settle()
        compose.onNode(hasSetTextAction()).assertIsFocused().performTextReplacement("秋")
        compose.onNodeWithText("匹配 1 首 · 共 3 首").assertIsDisplayed()
        compose.onNodeWithContentDescription("队列操作").performClick()
        screen.settle()
        compose.onNodeWithText("批量管理").performClick()
        screen.settle()
        compose.onNodeWithText("秋日").performClick()
        compose.onNode(hasSetTextAction()).performTextReplacement("星")
        compose.onNodeWithText("星光").performClick()
        compose.onNodeWithText("已选 2 首").assertIsDisplayed()
        compose.onNodeWithText("含筛选外 1 首").assertIsDisplayed()
        compose.onNodeWithText("移除 2 首").performClick()
        assertEquals(setOf(1, 2), removed)
    }

    /** 130%, the largest size the settings offer, on a narrow screen. */
    @Test
    @Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w360dp-h800dp-xhdpi", fontScale = 1.3f)
    fun largestTextSize() {
        var page by mutableStateOf(0)
        compose.setContent {
            when (page) {
                0 -> Settings()
                1 -> CloudyMusicTheme(ThemePreference.LIGHT) { DesktopLyricsScreen(FloatingLyricsConfig(), true, {}, {}, {}) }
                else -> CloudyMusicTheme(ThemePreference.LIGHT) {
                    val track = TrackItem("a", "夜航星", "林予安", uri = "file:///a")
                    EnhancedQueueSheet(
                        PlaybackUiState(queue = listOf(track), currentIndex = 0, currentTrack = track, queueTotalDurationMs = 7_500_000),
                        {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {},
                    )
                }
            }
        }
        open("播放")
        scrollTo("单击歌曲时")
        screen.shot("大字130-设置")
        page = 1
        screen.settle()
        screen.shot("大字130-桌面歌词")
        page = 2
        screen.settle()
        screen.shot("大字130-队列", dialog())
        compose.onNodeWithContentDescription("队列操作").performClick()
        screen.settle()
        compose.onNodeWithText("停止并清空队列…").assertIsDisplayed()
    }

    @Test
    fun searchFindsTheNewSettings() {
        assertEquals(setOf(SettingsRow.ISLAND), SettingsRow.matching("悬浮岛"))
        assertEquals(setOf(SettingsRow.ANIMATION), SettingsRow.matching("动画"))
        assertEquals(setOf(SettingsRow.ICON), SettingsRow.matching("图标"))
        assertEquals(setOf(SettingsRow.QUALITY), SettingsRow.matching("音质"))
        assertEquals(setOf(SettingsRow.LYRICS, SettingsRow.DESKTOP_LYRICS), SettingsRow.matching("歌词").intersect(setOf(SettingsRow.LYRICS, SettingsRow.DESKTOP_LYRICS)))
    }
}
