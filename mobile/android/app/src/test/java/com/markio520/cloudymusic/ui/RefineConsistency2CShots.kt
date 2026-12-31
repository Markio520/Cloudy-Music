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
import com.markio520.cloudymusic.core.*
import com.markio520.cloudymusic.data.CloudyRepository
import com.markio520.cloudymusic.data.cloud.*
import com.markio520.cloudymusic.data.discovery.*
import com.markio520.cloudymusic.data.docs.BundledDoc
import com.markio520.cloudymusic.data.docs.BundledDocs
import com.markio520.cloudymusic.data.docs.Changelog
import com.markio520.cloudymusic.data.download.*
import com.markio520.cloudymusic.data.local.ScanConfig
import com.markio520.cloudymusic.data.local.ScanFolderEntry
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.update.UpdateCheckResult
import com.markio520.cloudymusic.data.update.UpdateInstallProgress
import com.markio520.cloudymusic.data.update.UpdateManifest
import com.markio520.cloudymusic.model.*
import com.markio520.cloudymusic.ui.player.EnhancedQueueSheet
import com.markio520.cloudymusic.ui.screens.*
import com.markio520.cloudymusic.ui.theme.CloudyMusicTheme
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.data.stats.ListeningEvent
import com.markio520.cloudymusic.playback.PlaybackUiState
import kotlinx.coroutines.MainScope
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowDialog

/**
 * Route C of the second style check: every confirmation and input dialog, and the lyric style panel. Each is opened the way a user opens it. Writes only into $CLOUDY_CONSC/<variant>
 * (nothing without it). Not part of the app.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], application = Application::class, qualifiers = "zh-rCN-w390dp-h844dp-port-xhdpi")
open class RefineConsistency2CShots {
    protected open val variant = "light"
    private val dark get() = variant == "dark"

    private val screen = ComposeScreen()
    @get:Rule val rules = screen.rules
    private val ui get() = screen.compose
    @get:Rule val outputDir = object : org.junit.rules.ExternalResource() {
        private var previous: String? = null
        override fun before() {
            previous = System.getProperty("cloudy.shots")
            System.setProperty("cloudy.shots", System.getenv("CLOUDY_CONSC")?.let { "$it/$variant" }.orEmpty())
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

    // ---- lyric style panel
    @Test fun lyricStyle() {
        // The preview never rests; reduced motion draws it still.
        show {
            androidx.compose.runtime.CompositionLocalProvider(com.markio520.cloudymusic.ui.components.LocalReduceMotion provides true) {
                LyricsSettingsScreen(LyricsUserPrefs(), {}, {}, {}, {}, {})
            }
        }
        page("lyrics-settings"); text("歌词动效"); popup("lyric-style")
    }

    // ---- sort panels
    @Composable private fun Library() = LibraryScreen(
        MainUiState(libraryReady = true, localTracks = songs, playlists = listOf(list1, list2)),
        null, false, 0.dp, {}, {}, {}, { _, _ -> }, onOpenAlbum = {}, onOpenArtistCollection = { _, _ -> },
        onOpenSourceCollection = { _, _ -> }, onToggleFavorite = {}, onPlayNext = {}, onBatchPlayNext = {}, onRequestAddToPlaylist = {},
    )
    // ---- playlist detail
    private fun detail() = show {
        PlaylistDetailScreen(
            list1, null, songs + songs[0], emptySet(), true, "s1", true, 0.dp, {}, songs, { _, _ -> }, { _, _ -> },
            { _, _ -> }, {}, {}, {}, {}, { _, _ -> }, { _, _ -> }, { _, _ -> }, {}, {}, { _, _ -> },
            onEditDescription = { _, _ -> }, onSaveOrder = {}, onDeduplicatePlaylist = {},
            playlists = listOf(list1, list2), onMergePlaylist = { _, _ -> }, onMoveToPlaylist = { _, _, _ -> },
        )
    }
    private fun detailMenu(item: String) { detail(); desc("更多"); text(item, substring = true) }
    @Test fun playlistRename() { detailMenu("重命名"); popup("dlg-playlist-rename") }
    @Test fun playlistDescription() { detailMenu("简介"); popup("dlg-playlist-desc") }
    @Test fun playlistDedup() { detailMenu("重复"); popup("dlg-playlist-dedup") }
    @Test fun playlistDelete() { detailMenu("删除歌单"); popup("dlg-playlist-delete") }
    @Test fun playlistMerge() { detailMenu("合并"); popup("dlg-playlist-merge") }

    // ---- library playlists / songs
    private fun playlistMenu(item: String) { show { Library() }; text("歌单"); desc("歌单操作"); text(item, substring = true) }
    @Test fun libraryRename() { playlistMenu("重命名"); popup("dlg-library-rename") }
    @Test fun libraryDelete() { playlistMenu("删除歌单"); popup("dlg-library-delete") }
    @Test fun libraryCreate() { show { Library() }; text("歌单"); desc("新建歌单"); popup("dlg-library-create") }
    @Test fun libraryRemove() {
        show { Library() }; text("歌曲"); desc("多选"); text("慢车"); text("移出曲库", substring = true); popup("dlg-library-remove")
    }

    // ---- smart playlist, recommendation prefs, duplicates
    @Test fun smartDelete() {
        val custom = CustomSmartPlaylist("c1", "夜里听", createdAtMs = 1L, rules = listOf(SmartRule(SmartRuleField.ARTIST, "林")))
        show { SmartPlaylistsHubScreen(DiscoveryContext(songs), listOf(custom), {}, {}, {}, {}, {}, { _, _ -> }) }
        desc("智能歌单操作"); text("删除智能歌单…"); popup("dlg-smart-delete")
    }
    @Test fun prefsReset() {
        show { RecommendationPrefsScreen(RecommendationPreferences(), songs.associateBy { it.identityKey }, {}, {}, {}, {}, {}, {}) }
        find("重置推荐偏好"); text("重置推荐偏好", substring = true); popup("dlg-prefs-reset")
    }
    private fun duplicates() {
        val group = com.markio520.cloudymusic.data.audio.SmartDuplicateGroup("g", com.markio520.cloudymusic.data.audio.DuplicateCategory.entries.first(), "相同", songs.take(2))
        show { SmartDuplicateManagerScreen(listOf(group), {}, { _, _, _ -> }, {}, {}) }
    }
    @Test fun duplicateCopies() { duplicates(); text("移出", substring = true); popup("dlg-duplicate-copies") }
    @Test fun duplicateKeep() { duplicates(); find("保留所选"); text("保留所选", substring = true); popup("dlg-duplicate-keep") }

    // ---- scan / sources
    private fun scan() = show {
        ScanManageScreen(ScanConfig(folders = listOf(ScanFolderEntry("content://t/a", "Music", trackCount = 234))), false,
            {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {}, {}, {}, folderChoices = listOf("Recordings" to 3, "WeChat" to 12))
    }
    @Test fun scanRemove() { scan(); desc("文件夹操作", substring = true); text("移除…"); popup("dlg-scan-remove") }
    @Test fun scanMinSize() { scan(); find("忽略小于"); text("忽略小于"); popup("dlg-scan-size") }
    @Test fun scanDuration() { scan(); find("不限"); text("自定义", substring = true); popup("dlg-scan-duration") }
    @Test fun scanExclude() { scan(); find("排除的文件夹"); text("排除的文件夹"); find("添加规则"); text("添加规则", substring = true); popup("dlg-scan-exclude") }
    private fun sources() = show {
        SourcesScreen(MainUiState(sourcesReady = true, sourcePacks = listOf(InstalledSourcePack("demo", "示例音源", "1.2", "file", "abcd1234", "", true))),
            {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, onSelectSearchScope = {}, onSelectAudioQuality = {})
    }
    @Test fun sourceUninstall() { sources(); desc("操作", substring = true); text("卸载…"); popup("dlg-source-uninstall") }
    @Test fun sourceUrl() { sources(); text("添加订阅链接…"); popup("dlg-source-url") }

    // ---- recent plays, mine, stats
    private fun recent() = show {
        RecentPlaysScreen(songs.map { it to System.currentTimeMillis() }, emptySet(), "s1", true, 0.dp, {}, { _, _ -> }, {}, {}, {}, {}, {})
    }
    @Test fun recentClear() { recent(); desc("更多"); text("清空全部…"); popup("dlg-recent-clear") }
    @Test fun nickname() {
        show { MineScreen(MainUiState(), 0.dp, {}, {}, {}, {}, {}, {}) }
        ui.onNode(SemanticsMatcher("昵称行") {
            it.config.getOrElseNullable(androidx.compose.ui.semantics.SemanticsActions.OnClick) { null }?.label == "编辑本地昵称"
        }, useUnmergedTree = true).tap()
        popup("dlg-nickname")
    }
    private fun stats() {
        val now = System.currentTimeMillis()
        val events = songs.take(3).mapIndexed { i, s -> ListeningEvent("e$i", s.identityKey, s.title, s.artist, s.album, startedAtMs = now, effectiveDurationMs = 60_000L) }
        show { ListeningStatsScreen(ListeningReportState(), events, songs.associateBy { it.identityKey }, true, false, {}, { _, _ -> }, {}, { _, _ -> }, {}, {}, { _, _ -> }, {}, { _, _ -> }) }
        desc("隐私与记录管理")
    }
    @Test fun statsClear() { stats(); text("清空全部"); popup("dlg-stats-clear") }
    @Test fun statsByTrack() { stats(); text("按歌曲删除"); popup("dlg-stats-pick"); text("慢车", substring = true); popup("dlg-stats-track") }
    @Test fun statsByDate() { stats(); text("按日期删除"); popup("dlg-stats-date"); text("删除记录"); popup("dlg-stats-date-confirm") }

    // ---- queue
    private fun queue(item: String, name: String) {
        show {
            EnhancedQueueSheet(PlaybackUiState(currentTrack = songs[1], queue = songs, currentIndex = 1, isPlaying = true, durationMs = 200_000L),
                {}, {}, {}, { _, _ -> }, {}, {}, {}, {}, {}, {})
        }
        desc("队列操作"); text(item); popup(name)
    }
    @Test fun queueClear() = queue("停止并清空队列…", "dlg-queue-clear")
    @Test fun queueOthers() = queue("清除当前以外…", "dlg-queue-others")
    @Test fun queueSave() = queue("存为歌单…", "dlg-queue-save")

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
    @Test fun downloadDelete() {
        completed(); desc("更多操作"); text("删除…"); popup("dlg-download-delete")
        text("连本地文件一起删", substring = true); popup("dlg-download-delete-file")
    }
    @Test fun downloadBatchDelete() {
        completed(); desc("多选"); text("慢车"); desc("删除所选"); popup("dlg-download-batch")
        text("连本地文件一起删", substring = true); popup("dlg-download-batch-file")
    }
    @Test fun cacheClear() { downloads(cacheTab = true); find("清理全部"); text("清理全部", substring = true); popup("dlg-cache-clear") }

    // ---- private cloud and backups
    private val at = 1_798_594_000_000L
    private val device = CloudDevice("https://cloud.example.org", "synthetic", "family")
    private val profile = AccountProfile("member", "林小满", "xiaoman", true, false, 0L, 5, 3, 2, "", true, true, "here", "本机", emptyList())
    private val devices = listOf(AuthorizedDevice("here", "小满的手机", true, "Android", 1, 1, true), AuthorizedDevice("pc", "书房电脑", false, "Windows", 1, 1, true))
    private val copy = ConflictCopyRecord("c1", "通勤路上（副本）", "两端都改了这个歌单", "", "p", "", "", at)
    private fun cloud(state: MainUiState, data: Map<String, Any?> = emptyMap()) {
        val unsafe = Class.forName("sun.misc.Unsafe").getDeclaredField("theUnsafe").apply { isAccessible = true }.get(null)
        val vm = unsafe.javaClass.getMethod("allocateInstance", Class::class.java).invoke(unsafe, MainViewModel::class.java) as MainViewModel
        val actions = CloudActions(vm, CloudyRepository(ApplicationProvider.getApplicationContext<Application>()), MainScope(), device)
        (mapOf<String, Any?>("confirmed" to true, "status" to AutoSyncStatus(lastSyncAtMs = at)) + data).forEach { (name, value) ->
            val f = CloudActions::class.java.getDeclaredField("$name\$delegate").apply { isAccessible = true }
            @Suppress("UNCHECKED_CAST")
            (f.get(actions) as MutableState<Any?>).value = value
        }
        show {
            PrivateCloudScreen(state, 0.dp, {}, {}, {}, { _, _, _ -> }, { _, _, _, _ -> null }, {}, {}, { null }, { _, _, _ -> null }, {},
                { _, _ -> null }, { _, _ -> null }, {}, {}, {}, { _, _ -> }, { _, _ -> null }, {}, { null }, {}, actions)
        }
    }
    private val connected get() = MainUiState(cloudDevice = device, accountProfile = profile, myDevices = devices, lastSyncAt = at)
    private fun deviceMenu(item: String, name: String) { cloud(connected); find("申请提额"); desc("书房电脑的操作"); text(item); popup(name) }
    @Test fun deviceRemove() = deviceMenu("移除授权…", "dlg-device-remove")
    @Test fun deviceRename() = deviceMenu("改名", "dlg-device-rename")
    @Test fun copyDiscard() {
        cloud(connected, mapOf("conflicts" to listOf(copy))); find("冲突副本 1 份"); text("冲突副本 1 份"); text("不再保留…"); popup("dlg-copy-discard")
    }
    private val backup = LocalBackupEntry("test.json", "/test.json", at, 20_480, "手动备份", 1)
    @Test fun backupDelete() {
        show { CloudBackupRestoreScreen(true, null, listOf(backup), emptyList(), {}, onBack = {}, onCreateLocalBackup = {}, onSyncCloudProfileNow = {},
            onPreviewCloudRestore = {}, onSelectLocalBackup = {}, onConfirmRestoreLocal = { _, _ -> }, onConfirmRestoreCloud = {}) }
        desc("手动备份的更多操作", substring = true); text("删除…"); popup("dlg-backup-delete")
    }

    // ---- cloud forms
    @Test fun cloudNickname() { cloud(connected); find("修改昵称"); text("修改昵称"); popup("cloud-nickname") }
    @Test fun cloudPassword() { cloud(connected); find("修改密码"); text("修改密码"); popup("cloud-password") }
    @Test fun cloudLogout() { cloud(connected); find("退出私人云"); text("退出私人云"); popup("dlg-cloud-logout") }
    @Test fun sceneRemove() {
        show { com.markio520.cloudymusic.ui.player.ScenePickerSheet(com.markio520.cloudymusic.data.scene.SceneSelection(com.markio520.cloudymusic.data.scene.SceneKind.COVER),
            listOf("u1" to java.io.File("/nonexistent")), null, {}, {}, {}, {}, {}) }
        ui.onNode(SemanticsMatcher.keyIsDefined(androidx.compose.ui.semantics.SemanticsActions.OnLongClick)).performScrollTo().performSemanticsAction(androidx.compose.ui.semantics.SemanticsActions.OnLongClick); load(); popup("dlg-scene-remove")
    }

    // ---- import
    @Test fun importSheet() { show { PlaylistImportSheet("", {}, {}, {}, {}) }; popup("dlg-import") }
    @Test fun importManual() {
        val placeholder = songs[0].copy(identityKey = "import:x", title = "稻香 (Live)", artist = "周杰伦", uri = "")
        val record = ImportPlan(listOf(placeholder), 0, 0, listOf(ImportRow(PlaylistImportEntry(1, "稻香 (Live)", listOf("周杰伦"), "", 0, "", ""), ImportTrackStatus.PENDING, placeholder)))
            .importRecord("p", null, "通勤", 1L)
        show { PlaylistImportManageScreen("通勤", record, songs, 0.dp, {}, { _, _ -> }, {}, {}, false, {}, {}, suggest = { listOf(songs[1], songs[2]) }) }
        desc("手动替换匹配"); popup("dlg-import-manual")
    }
    // ---- the dialogs that need a little state of their own
    @Test fun addCreate() {
        show { com.markio520.cloudymusic.ui.components.AddToPlaylistFlow("慢车", "林小满", "", "s1", listOf(list1), emptySet(), "新建歌单并加入", {}, { _, _ -> }, {}) }
        text("新建歌单", substring = true); popup("dlg-add-create")
    }
    @Test fun syncRestart() {
        show { SyncErrorRow(AutoSyncStatus(lastError = "网络不可用", consecutiveFailures = 3, errorCode = "cursor_rollback"), false, {}, {}) }
        text("重新开始同步"); popup("dlg-sync-restart")
    }
    @Test fun firstSync() { show { FirstConnectMergePreviewDialog(FirstConnectPreview(12, 8, 3, 2, 240, 30), {}, {}, {}) }; popup("dlg-first-sync") }
    @Test fun continueQueue() {
        val song = CloudSong("local", "k", "慢车", "林小满", "海岸线", 207_000L)
        show { ContinuationPrompt(RemoteContinuationInfo(song, 63_000L, at, "书房电脑", listOf(song), 0, songs[1]), false, {}, {}, {}) }
        text("在本机续播"); popup("dlg-continue")
    }
    @Test fun sourcePreview() {
        show {
            SourcesScreen(MainUiState(sourcesReady = true, sourcePreview = SourcePackPreview("demo", "1.2", 1, "file", listOf("network"), "abcd1234ef567890", "", "", emptyList())),
                {}, {}, {}, {}, {}, {}, { _, _ -> }, {}, onSelectSearchScope = {}, onSelectAudioQuality = {})
        }
        popup("dlg-source-preview")
    }
    @Test fun deviceAdd() { cloud(connected.copy(deviceInvite = DevicePairingInvite("https://cloud.example.org/join#x", "123456", at))); popup("dlg-device-add") }
}

class RefineConsistency2CDarkShots : RefineConsistency2CShots() {
    override val variant = "dark"
}

/** Narrow phone with large text. */
@Config(qualifiers = "zh-rCN-w320dp-h640dp-port-xhdpi", fontScale = 1.4f)
class RefineConsistency2CBigShots : RefineConsistency2CShots() {
    override val variant = "big"
}
