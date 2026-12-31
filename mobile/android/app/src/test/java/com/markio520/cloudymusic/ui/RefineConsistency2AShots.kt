package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.MutableState
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.data.download.*
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.playback.PlaybackUiState
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/**
 * Second style check, part A: sort panels, the single-choice sheets, and a dark / narrow-large-type sweep
 * of the pages changed since the first round. Writes only into $CLOUDY_CONS2/<variant>
 * (nothing without it). Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
open class RefineConsistency2AShots {
    protected open val variant = "light"
    private val dark get() = variant == "dark"

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui get() = screen.compose
    @get:Rule val outputDir = object : org.junit.rules.ExternalResource() {
        private var previous: String? = null
        override fun before() {
            previous = System.getProperty("cloudy.shots")
            System.setProperty("cloudy.shots", System.getenv("CLOUDY_CONS2")?.let { "$it/$variant" }.orEmpty())
        }
        override fun after() {
            previous?.let { System.setProperty("cloudy.shots", it) } ?: System.clearProperty("cloudy.shots")
        }
    }

    // ---- helpers
    private fun load() { repeat(5) { screen.settle(); Thread.sleep(100) } }
    private fun show(content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { content() }
            }
        }
        load()
    }
    private fun window() = ShadowDialog.getLatestDialog().window!!.decorView
    private fun page(name: String) = screen.shot(name)
    private fun popup(name: String) = screen.shot(name, window())
    private fun SemanticsNodeInteraction.tap() { runCatching { performScrollTo() }; performClick(); load() }
    private fun text(value: String, substring: Boolean = false) = ui.onAllNodesWithText(value, substring = substring).onFirst().tap()
    private fun desc(value: String, substring: Boolean = false) = ui.onAllNodesWithContentDescription(value, substring = substring).onFirst().tap()
    private fun list() = ui.onAllNodes(hasScrollToIndexAction()).onFirst()
    private fun find(value: String) { list().performScrollToNode(hasText(value, substring = true)); load() }

    // ---- data
    private val songs = listOf("凌晨四点的海" to "南岸乐队", "慢车" to "林小满", "Paper Planes" to "Northern Lights",
        "旧城雨" to "陈默", "十二月的信" to "林小满", "夏夜散步指南" to "南岸乐队").mapIndexed { i, (t, a) ->
        TrackItem("s$i", t, a, "海岸线", 200_000L + i * 7_000L, uri = "file:///storage/emulated/0/Music/$i.flac", format = "FLAC", sampleRateHz = 44_100, addedAt = 1_000L)
    }
    private val list1 = PlaylistItem("p0", "通勤路上", trackCount = 6)
    private val list2 = PlaylistItem("p1", "写代码专用", trackCount = 126)

    // ---- sort panels
    @Composable private fun Library() = LibraryScreen(
        MainUiState(libraryReady = true, localTracks = songs, playlists = listOf(list1, list2)),
        null, false, 0.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
    )
    @Test fun sortSongs() {
        show { Library() }; text("歌曲"); text("添加时间", substring = true); popup("sort-songs")
        text("音频格式"); popup("sort-format")
    }
    @Test fun sortPlaylists() { show { Library() }; text("歌单"); desc("歌单排序", substring = true); popup("sort-playlists") }

    // ---- playlist detail
    private fun detail() = show {
        PlaylistDetailScreen(
            list1, null, songs + songs[0], emptySet(), true, "s1", true, 0.dp, {}, songs, { _, _ -> }, { _, _ -> },
            { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            onEditDescription = { _, _ -> }, onSaveOrder = {}, onDeduplicatePlaylist = {},
            playlists = listOf(list1, list2), onMergePlaylist = { _, _ -> }, onMoveToPlaylist = { _, _, _ -> },
        )
    }
    @Test fun sortDetail() { detail(); desc("更多"); text("排序"); popup("sort-detail") }
    @Test fun sortSmart() {
        show { CustomSmartPlaylistEditorDialog(null, DiscoveryContext(songs), {}, {}, { _, _ -> }) }
        text("排序方式"); popup("sort-smart")
    }

    // ---- single choices
    private fun settings() = show { SettingsScreen(ui = MainUiState(), onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {}, onOpenScenePicker = {},
        onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {}, fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {}) }
    @Test fun choiceFontSize() { settings(); text("外观"); text("字号"); popup("choice-font-size") }
    @Test fun choiceQuality() { settings(); text("播放"); text("在线音质"); popup("choice-quality") }
    private fun sources(row: String, name: String) {
        show { SourcesScreen(MainUiState(sourcesReady = true), {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, onSelectSearchScope = {}, onSelectAudioQuality = {}) }
        text(row); popup(name)
    }
    @Test fun choiceScope() = sources("搜索范围", "choice-scope")
    @Test fun choiceSourceQuality() = sources("在线音质", "choice-source-quality")
    @Test fun choiceCacheCap() { downloads(cacheTab = true); find("封面缓存上限"); text("封面缓存上限"); popup("choice-cache-cap") }
    @Test fun choiceStreamCap() { downloads(cacheTab = true); find("在线播放缓存上限"); text("在线播放缓存上限"); popup("choice-stream-cap") }
    @Test fun choiceEqPreset() {
        show { EqualizerContent(com.markio520.cloudymusic.playback.AudioEffectState(supported = true, enabled = true), {}, {}, { _, _ -> }, {}, {}) }
        text("预设"); popup("choice-eq-preset")
    }
    @Test fun lyricsSettings() { show { LyricsSettingsScreen(LyricsUserPrefs(), {}, {}, {}, {}, {}) }; page("lyrics-settings") }

    // ---- sweep
    @Test fun sweepSettings() { settings(); page("sweep-settings"); text("外观"); page("sweep-appearance") }
    @Test fun sweepLibrary() {
        show { Library() }; text("歌曲"); page("sweep-library"); desc("多选"); text("慢车"); page("sweep-library-batch")
    }
    @Test fun sweepDetail() { detail(); page("sweep-detail") }
    @Test fun sweepSmart() {
        show { SmartPlaylistDetailScreen("最近添加", "30 首", tracks = List(30) { songs[it % 6].copy(identityKey = "l$it") }, currentTrackId = null, isActuallyPlaying = false,
            favoriteIds = emptySet(), onBack = {}, onPlayAll = {}, onShufflePlay = {}, onSaveAsRegularPlaylist = { _, _ -> }, onPlayTrack = { _, _ -> }, onToggleFavorite = {}, onMore = {}, onEditRules = {}) }
        page("sweep-smart"); list().performScrollToIndex(12); load(); page("sweep-smart-scrolled")
    }
    @Test fun sweepRecent() {
        show { RecentPlaysScreen(songs.map { it to System.currentTimeMillis() }, emptySet(), "s1", true, 0.dp, {}, { _, _ -> }, {}, {}, {}, {}, {}) }
        desc("批量管理"); text("慢车"); page("sweep-recent-batch")
    }
    @Test fun sweepAddMusic() { show { com.markio520.cloudymusic.ui.components.AddMusicSheet({}, {}, {}, {}, {}, {}, {}) }; popup("sweep-add-music") }
    @Test fun sweepTrackMenu() {
        show { com.markio520.cloudymusic.ui.components.TrackActionBottomSheet(songs[1], true, false, onDismiss = {}, onPlayNext = {}, onAppendToQueue = {}, onToggleFavorite = {},
            onAddToPlaylist = {}, onDownload = {}, onShowDetails = {}, onOpenArtist = {}, onOpenAlbum = { _, _ -> }) }
        popup("sweep-track-menu")
    }
    @Test fun sweepQueue() {
        show { EnhancedQueueSheet(PlaybackUiState(currentTrack = songs[1], queue = songs, currentIndex = 1, isPlaying = true, durationMs = 200_000L),
            {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {}) }
        popup("sweep-queue"); text("批量管理"); popup("sweep-queue-batch")
    }
    @Test fun sweepMine() { show { MineScreen(MainUiState(), 0.dp, {}, {}, {}, {}, {}, {}) }; page("sweep-mine") }
    @Test fun sweepDownloads() { completed(); page("sweep-downloads") }

    // ---- downloads
    private val tasks = songs.mapIndexed { i, s ->
        DownloadTask("d$i", s.identityKey, s.title, s.artist, status = DownloadStatus.COMPLETED, totalBytes = 31_000_000L, downloadedBytes = 31_000_000L, progress = 1f, format = "FLAC")
    }
    private val cache = CacheStats(coverCacheBytes = 86_000_000L, playbackTempCacheBytes = 342_000_000L, totalCacheBytes = 428_000_000L)
    private fun downloads(cacheTab: Boolean = false) = show {
        DownloadsScreen(tasks, DownloadSettings(), cache, MobileDataPromptState(false, 0), {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {},
            startWithCache = cacheTab)
    }
    private fun completed() { downloads(); text("已完成", substring = true) }
    @Test fun downloadSettings() { downloads(); desc("下载设置"); popup("download-settings") }
}

class RefineConsistency2ADarkShots : RefineConsistency2AShots() {
    override val variant = "dark"
}

/** Narrow phone with large text. */
@Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f)
class RefineConsistency2ABigShots : RefineConsistency2AShots() {
    override val variant = "big"
}
