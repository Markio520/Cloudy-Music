package com.markio520.cloudymusic.ui

import android.app.Application
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.*
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.data.local.TrackAudioDetails
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.components.*
import com.markio520.cloudymusic.ui.player.ScenePickerSheet
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/**
 * Pages and sheets for the whole-app style check, synthetic data. Writes only into $CLOUDY_CONS
 * (nothing without it). Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
class RefineConsistencyShots {
    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui = screen.compose
    @get:Rule val outputDir = object : org.junit.rules.ExternalResource() {
        private var previous: String? = null
        override fun before() {
            previous = System.getProperty("cloudy.shots")
            System.setProperty("cloudy.shots", System.getenv("CLOUDY_CONS").orEmpty())
        }
        override fun after() {
            previous?.let { System.setProperty("cloudy.shots", it) } ?: System.clearProperty("cloudy.shots")
        }
    }

    private val songs = listOf("凌晨四点的海" to "南岸乐队", "慢车" to "林小满", "Paper Planes" to "Northern Lights",
        "旧城雨" to "陈默", "十二月的信" to "林小满", "夏夜散步指南" to "南岸乐队").mapIndexed { i, (t, a) ->
        TrackItem("s$i", t, a, "海岸线", 200_000L + i * 7_000L, uri = "file:///storage/emulated/0/Music/$i.flac", format = "FLAC", sampleRateHz = 44_100, addedAt = 1_000L)
    }
    private val album = AlbumDetailModel("a", "海岸线", "南岸乐队", 2024, "", 1_200_000L, mapOf(1 to songs), false, false)
    private val lists = listOf(PlaylistItem("p0", "通勤路上", trackCount = 48), PlaylistItem("p1", "写代码专用", trackCount = 126))

    private fun load() { repeat(5) { screen.settle(); Thread.sleep(100) } }
    private fun show(dark: Boolean = false, content: @Composable () -> Unit) {
        ui.setContent {
            CloudyMusicTheme(if (dark) ThemePreference.DARK else ThemePreference.LIGHT) {
                Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) { content() }
            }
        }
        load()
    }
    private fun window() = ShadowDialog.getLatestDialog().window!!.decorView
    private fun page(name: String, content: @Composable () -> Unit) { show(content = content); screen.shot(name) }
    private fun sheet(name: String, dark: Boolean = false, content: @Composable () -> Unit) { show(dark, content); screen.shot(name, window()) }

    @Test fun sources() = page("sources") {
        SourcesScreen(MainUiState(sourcesReady = true, sourcePacks = listOf(InstalledSourcePack("demo", "示例音源", "1.2", "file", "abcd1234", "", true))), {}, {}, {}, {}, {}, {}, { _, _ -> }, {},
            onSelectSearchScope = {}, onSelectAudioQuality = {})
    }
    @Test fun sourcesQuality() {
        sources(); ui.onNodeWithText("在线音质").performClick(); load(); screen.shot("sources-quality", window())
    }
    private val rec = songs.map { RecommendedTrack(it, 1.0, "你常听林小满") }
    @Test fun daily() = page("daily") {
        DailyRecommendScreen("12月30日", rec, "s1", true, setOf("s0"), {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, onOpenPrefs = {}, dateMonth = 12, dateDay = 30, onShufflePlay = {})
    }
    @Test fun prefs() = page("prefs") {
        RecommendationPrefsScreen(RecommendationPreferences(dislikedTrackKeys = setOf("s0"), reducedArtists = setOf("陈默")), songs.associateBy { it.identityKey }, {}, {}, {}, {}, {}, {})
    }
    private val custom = CustomSmartPlaylist("c1", "夜里听", createdAtMs = 1L, rules = listOf(SmartRule(SmartRuleField.ARTIST, "林")))
    @Test fun smartHub() = page("smart-hub") {
        SmartPlaylistsHubScreen(DiscoveryContext(songs), listOf(custom), {}, {}, {}, {}, {}, { _, _ -> })
    }
    @Test fun smartEditor() = sheet("smart-editor") { CustomSmartPlaylistEditorDialog(custom, DiscoveryContext(songs), {}, {}, { _, _ -> }) }
    @Test fun smartDetail() = page("smart-detail") {
        SmartPlaylistDetailScreen("最近添加", "6 首", tracks = songs, currentTrackId = "s1", isActuallyPlaying = true, favoriteIds = setOf("s0"), onBack = {},
            onPlayAll = {}, onShufflePlay = {}, onSaveAsRegularPlaylist = { _, _ -> }, onPlayTrack = { _, _ -> }, onToggleFavorite = {}, onMore = {})
    }
    @Test fun artist() = page("artist") {
        ArtistDetailScreen(ArtistDetailModel("南岸乐队", "", songs, listOf(album), songs.take(2), songs.take(3), songs.take(3)), "s1", true, setOf("s0"), {}, {}, {}, {}, { _, _ -> }, {}, {}, onMore = {})
    }
    @Test fun albumPage() = page("album") {
        AlbumDetailScreen(album, "s1", true, setOf("s0"), onBack = {}, onOpenArtist = {}, onPlayAlbum = {}, onToggleFavoriteAlbum = {}, onDownloadAlbum = {},
            onPlayTrack = { _, _ -> }, onToggleFavoriteTrack = {}, onOpenRelatedAlbum = {}, onMore = {})
    }
    private val details = TrackAudioDetails("凌晨四点的海", "南岸乐队", "海岸线", 1, "2024", "流行", "0.flac", "Music/0.flac", 31_000_000L, 200_000L, "FLAC", 900, 44_100, 16, 2, "本地", "本地", false, true, true)
    @Test fun trackDetail() = sheet("track-detail") { TrackDetailSheet(songs[0], preloadedDetails = details, onDismiss = {}, onPlayTrack = {}) }
    @Test fun tagEditor() = page("tag-editor") { TrackTagEditor(songs[0], details, false, {}, {}, { _, _ -> }) }
    @Test fun addToPlaylist() = sheet("add-to-playlist") { AddToPlaylistFlow("慢车", "林小满", "", "慢车", lists, setOf("p0"), "新建歌单", {}, { _, _ -> }, {}) }
    @Test fun addToPlaylistCreate() {
        addToPlaylist(); ui.onNodeWithText("新建歌单", substring = true).performClick(); load(); screen.shot("add-to-playlist-create", window())
    }
    @Test fun addMusic() = sheet("add-music") { AddMusicSheet({}, {}, {}, {}, {}, {}, {}) }
    @Test fun trackActions() = sheet("track-actions") {
        TrackActionBottomSheet(songs[1], true, false, showRemoveFromPlaylist = true, showRemoveFromLibrary = true, onDismiss = {}, onPlayNext = {}, onAppendToQueue = {}, onToggleFavorite = {},
            onAddToPlaylist = {}, onDownload = {}, onShowDetails = {}, onRemoveFromPlaylist = {}, onRemoveFromLibrary = {}, onOpenArtist = {}, onOpenAlbum = { _, _ -> })
    }
    @Test fun trackActionsCompact() = sheet("track-actions-compact") { CloudyTrackActionSheet(songs[1], true, {}, {}, {}, {}, {}, {}) }
    @Test fun export() = sheet("export") { PlaylistExportBottomSheet("通勤路上", 48, 48, 0, {}, { _, _ -> }, {}, {}) }
    @Test fun scene() = sheet("scene-picker") { ScenePickerSheet(com.markio520.cloudymusic.data.scene.SceneSelection(com.markio520.cloudymusic.data.scene.SceneKind.COVER), emptyList(), null, {}, {}, {}, {}, {}) }
    @Test fun choice() = sheet("choice") { ChoiceSheet("在线音质", listOf(1 to "Hi-Res 优先", 2 to "无损优先", 3 to "高品质"), 2, {}, {}) }
    @Test fun choiceDark() = sheet("choice-dark", true) { ChoiceSheet("在线音质", listOf(1 to "Hi-Res 优先", 2 to "无损优先", 3 to "高品质"), 2, {}, {}) }
    @Test @Config(fontScale = 1.3f) fun choiceBig() = sheet("choice-big") { ChoiceSheet("在线音质", listOf(1 to "Hi-Res 优先", 2 to "无损优先", 3 to "高品质"), 2, {}, {}) }
    @Test fun confirm() = sheet("confirm") { CloudyDialog("删除歌单「通勤路上」？", "歌单里的歌曲仍保留在曲库中。", {}, "删除", {}, isDanger = true) {} }
    @Test fun widgets() = sheet("widgets") { WidgetPickerSheet({}, {}) }
    @Test fun lyricCard() = sheet("lyric-card") {
        com.markio520.cloudymusic.ui.player.LyricCardSheet(songs[1], listOf(com.markio520.cloudymusic.core.LyricLine(0L, 9_000L, "慢车开过旧城", timed = true)), 0,
            LyricDisplayMode.ORIGINAL, com.markio520.cloudymusic.ui.theme.AmbientPalette(androidx.compose.ui.graphics.Color(0xFF1F3B63), androidx.compose.ui.graphics.Color(0xFF16253E), androidx.compose.ui.graphics.Color(0xFF090D16), androidx.compose.ui.graphics.Color(0xFF2E6AC6), androidx.compose.ui.graphics.Color(0xFF5A97F0)), {}, {})
    }
    @Test fun statsPrivacy() {
        show { ListeningStatsScreen(ListeningReportState(), emptyList(), emptyMap(), true, false, {}, { _, _ -> }, {}, { _, _ -> }, {}, {}, { _, _ -> }, {}, { _, _ -> }) }
        ui.onNodeWithContentDescription("隐私与记录管理").performClick(); load(); screen.shot("stats-privacy", window())
    }
    @Test fun fontPicker() {
        show { SettingsScreen(ui = MainUiState(), onBack = {}, onSelectTheme = {}, onSelectAccent = {}, onSelectMaterial = {}, onOpenScenePicker = {},
            onSelectStageStyle = {}, onToggleSwipeToSkip = {}, onSetTapSongMode = {}, fadeOnPlayPause = true, onSetFadeOnPlayPause = {}, onOpenPrivateCloud = {}) }
        ui.onNodeWithText("外观").performClick(); load(); ui.onNodeWithText("字体").performClick(); load(); screen.shot("font-picker", window())
    }
    @Test fun smartCap() { smartEditor(); ui.onNodeWithText("曲目上限").performClick(); load(); screen.shot("smart-cap", window()) }
    @Test fun duplicateCategory() {
        val group = com.markio520.cloudymusic.data.audio.SmartDuplicateGroup("g", com.markio520.cloudymusic.data.audio.DuplicateCategory.entries.first(), "相同", songs.take(2))
        show { SmartDuplicateManagerScreen(listOf(group), {}, { _, _, _ -> }, {}, {}) }
        ui.onNodeWithText("分类").performClick(); load(); screen.shot("duplicate-category", window())
    }
    private val copy = com.markio520.cloudymusic.data.cloud.ConflictCopyRecord("1", "通勤路上（副本）", "本机与云端都改过", "", "p0", "{}", "{}", 0L)
    @Test fun conflictActions() {
        show { GroupCard { ConnectedCloudCopies(listOf(copy), {}, {}, {}) } }
        ui.onNodeWithText("冲突副本 1 份").performClick(); load(); screen.shot("conflict-actions", window())
    }
    @Test fun trackActionsDark() = sheet("track-actions-dark", true) {
        TrackActionBottomSheet(songs[1], true, false, onDismiss = {}, onPlayNext = {}, onAppendToQueue = {}, onToggleFavorite = {},
            onAddToPlaylist = {}, onDownload = {}, onShowDetails = {}, onOpenArtist = {}, onOpenAlbum = { _, _ -> })
    }
    @Test @Config(fontScale = 1.3f) fun trackActionsBig() = sheet("track-actions-big") {
        TrackActionBottomSheet(songs[1], true, false, onDismiss = {}, onPlayNext = {}, onAppendToQueue = {}, onToggleFavorite = {},
            onAddToPlaylist = {}, onDownload = {}, onShowDetails = {}, onOpenArtist = {}, onOpenAlbum = { _, _ -> })
    }
    @androidx.compose.runtime.Composable private fun LongSmartDetail() = SmartPlaylistDetailScreen("最近添加", "30 首", tracks = List(30) { songs[it % 6].copy(identityKey = "l$it") },
        currentTrackId = null, isActuallyPlaying = false, favoriteIds = emptySet(), onBack = {}, onPlayAll = {}, onShufflePlay = {},
        onSaveAsRegularPlaylist = { _, _ -> }, onPlayTrack = { _, _ -> }, onToggleFavorite = {}, onMore = {}, onEditRules = {})
    private fun scrolled(name: String, dark: Boolean) {
        show(dark) { LongSmartDetail() }
        screen.shot("$name-top")
        ui.onNode(hasScrollToIndexAction()).performScrollToIndex(12); load(); screen.shot(name)
    }
    @Test fun smartScrolled() = scrolled("smart-scrolled", false)
    @Test fun smartScrolledDark() = scrolled("smart-scrolled-dark", true)
}
