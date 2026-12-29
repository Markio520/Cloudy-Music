package com.markio520.cloudymusic.ui.screens

import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.material3.LocalTextStyle
import com.markio520.cloudymusic.ui.components.ArtistLine
import com.markio520.cloudymusic.ui.components.SongTitleLine
import com.markio520.cloudymusic.ui.components.BadgePlacement
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.semantics.Role
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.data.download.CacheStats
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadQuality
import com.markio520.cloudymusic.data.download.DownloadSettings
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.MobileDataPromptState
import com.markio520.cloudymusic.data.download.formatByteSize
import com.markio520.cloudymusic.data.download.formatTransferSpeed
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PlainIconButton
import androidx.compose.ui.graphics.Brush
import androidx.activity.compose.BackHandler
import androidx.compose.runtime.saveable.listSaver
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

internal enum class DownloadsTab { ACTIVE, COMPLETED, CACHE }

/** A result belongs only to this visit to the page and the last click made there. */
@Composable
internal fun <T> rememberDownloadClick(open: suspend (T) -> Unit): (T) -> Unit {
    val scope = rememberCoroutineScope()
    val current by rememberUpdatedState(open)
    var pending by remember { mutableStateOf<Job?>(null) }
    return { item ->
        pending?.cancel()
        pending = scope.launch { current(item) }
    }
}

/** The list page last shown and, on top of it, the cache page. */
internal data class DownloadsPages(
    val list: DownloadsTab = DownloadsTab.ACTIVE,
    val cache: Boolean = false,
    private val fromList: Boolean = false,
) {
    val current get() = if (cache) DownloadsTab.CACHE else list
    fun openCache() = copy(cache = true, fromList = true)

    /** What back shows; null leaves the page. */
    fun back(): DownloadsPages? = if (cache && fromList) DownloadsPages(list) else null

    companion object {
        val Saver = listSaver<DownloadsPages, Any>(
            save = { listOf(it.list.name, it.cache, it.fromList) },
            restore = { DownloadsPages(DownloadsTab.valueOf(it[0] as String), it[1] as Boolean, it[2] as Boolean) },
        )
    }
}

/** The one action for the whole list, next to its summary. */
internal enum class ListAction(val label: String) { PAUSE("全部暂停"), RESUME("全部继续"), RETRY("全部重试") }

internal fun listAction(statuses: List<DownloadStatus>): ListAction? = listAction(statuses) { it }

private inline fun <T> listAction(items: List<T>, status: (T) -> DownloadStatus): ListAction? {
    var failures = 0
    var paused = false
    for (item in items) {
        when (status(item)) {
            DownloadStatus.DOWNLOADING, DownloadStatus.QUEUED -> return ListAction.PAUSE
            DownloadStatus.FAILED -> failures++
            DownloadStatus.PAUSED -> paused = true
            DownloadStatus.COMPLETED -> Unit
        }
    }
    return when {
        failures > 1 -> ListAction.RETRY
        paused -> ListAction.RESUME
        else -> null
    }
}

private enum class CacheClearTarget(val title: String, val detail: String) {
    COVER("清理封面缓存", "已下载的音乐不受影响。"),
    PLAYBACK_TEMP("清理播放与临时缓存", "已下载的音乐、当前播放、队列和曲库中的外部音频会保留。"),
    ALL("一键清理全部缓存", "已下载的音乐、当前播放、队列和曲库中的外部音频会保留。"),
}

/**
 * Convenience overload bound directly to [DownloadManager] for one-line host integration.
 */
@Composable
fun DownloadsScreen(
    downloadManager: DownloadManager,
    onBack: () -> Unit,
    onPickDownloadFolder: () -> Unit,
    onPlayDownloadedTrack: suspend (DownloadTask) -> Unit,
    bottomContentPadding: Dp = 0.dp,
    /** Shown above the running downloads (「下载通知 · 开启」). */
    notice: @Composable () -> Unit = {},
    startWithCache: Boolean = false,
    onPlayDownloadSelection: suspend (Set<String>) -> Unit = {},
) {
    val tasks by downloadManager.tasks.collectAsState()
    val settings by downloadManager.settings.collectAsState()
    val cacheStats by downloadManager.cacheStats.collectAsState()
    val mobileDataPrompt by downloadManager.mobileDataPrompt.collectAsState()
    val scope = rememberCoroutineScope()

    DownloadsScreen(
        tasks = tasks,
        settings = settings,
        cacheStats = cacheStats,
        mobileDataPrompt = mobileDataPrompt,
        onBack = onBack,
        onPauseTask = downloadManager::pauseTask,
        onResumeTask = downloadManager::resumeTask,
        onCancelTask = downloadManager::cancelTask,
        onRetryTask = downloadManager::retryTask,
        onPauseAllActive = downloadManager::pauseAllActive,
        onResumeAllPaused = downloadManager::resumeAllPaused,
        onDeleteRecordOnly = downloadManager::deleteRecordOnly,
        onDeleteRecordAndFile = downloadManager::deleteRecordAndFile,
        onPlayDownloadedTrack = onPlayDownloadedTrack,
        onPlayDownloadSelection = onPlayDownloadSelection,
        onToggleWifiOnly = downloadManager::setWifiOnly,
        onSelectQuality = downloadManager::setDownloadQuality,
        onPickDownloadFolder = onPickDownloadFolder,
        onResetDownloadFolder = downloadManager::clearDownloadTreeUri,
        onAllowMobileDataOnce = downloadManager::allowMobileDataOnce,
        onDismissMobileDataPrompt = downloadManager::dismissMobileDataPrompt,
        onRefreshCacheStats = { scope.launch { downloadManager.scanCacheStats() } },
        onSetMaxCacheMb = downloadManager::setMaxCacheMb,
        onSetMaxStreamCacheMb = downloadManager::setMaxStreamCacheMb,
        onClearCoverCache = { scope.launch { downloadManager.clearCoverCache() } },
        onClearPlaybackTempCache = { scope.launch { downloadManager.clearPlaybackTempCache() } },
        onClearAllCache = { scope.launch { downloadManager.clearAllCache() } },
        bottomContentPadding = bottomContentPadding,
        notice = notice,
        startWithCache = startWithCache,
    )
}

@Composable
fun DownloadsScreen(
    tasks: List<DownloadTask>,
    settings: DownloadSettings,
    cacheStats: CacheStats,
    mobileDataPrompt: MobileDataPromptState,
    onBack: () -> Unit,
    onPauseTask: (String) -> Unit,
    onResumeTask: (String) -> Unit,
    onCancelTask: (String) -> Unit,
    onRetryTask: (String) -> Unit,
    onPauseAllActive: () -> Unit,
    onResumeAllPaused: () -> Unit,
    onDeleteRecordOnly: (String) -> Unit,
    onDeleteRecordAndFile: (String) -> Unit,
    onPlayDownloadedTrack: suspend (DownloadTask) -> Unit,
    onToggleWifiOnly: (Boolean) -> Unit,
    onSelectQuality: (DownloadQuality) -> Unit,
    onPickDownloadFolder: () -> Unit,
    onResetDownloadFolder: () -> Unit,
    onAllowMobileDataOnce: () -> Unit,
    onDismissMobileDataPrompt: () -> Unit,
    onRefreshCacheStats: () -> Unit,
    onSetMaxCacheMb: (Int) -> Unit,
    onClearCoverCache: () -> Unit,
    onClearPlaybackTempCache: () -> Unit,
    onClearAllCache: () -> Unit,
    /** Space reserved for the floating mini player (mock 21); 0 = just the navigation bar. */
    bottomContentPadding: Dp = 0.dp,
    notice: @Composable () -> Unit = {},
    /** Opened for the cache tools, from 设置. Back then leaves the page. */
    startWithCache: Boolean = false,
    onSetMaxStreamCacheMb: (Int) -> Unit = {},
    onPlayDownloadSelection: suspend (Set<String>) -> Unit = {},
) {
    val c = CloudyTheme.colors
    var pages by rememberSaveable(stateSaver = DownloadsPages.Saver) { mutableStateOf(DownloadsPages(cache = startWithCache)) }
    val currentTab = pages.current
    val goBack = { pages.back()?.let { pages = it } ?: onBack() }
    BackHandler(enabled = pages.back() != null) { goBack() }

    var showSettingsDialog by rememberSaveable { mutableStateOf(false) }
    var deleteTaskId by rememberSaveable { mutableStateOf<String?>(null) }
    var deleteFileTaskId by rememberSaveable { mutableStateOf<String?>(null) }
    var pendingCacheClear by rememberSaveable { mutableStateOf<CacheClearTarget?>(null) }

    // Mock 21: failed tasks stay in the 下载中 list (red line, tap to retry); no separate tab.
    val (activeTasks, completedTasks) = remember(SnapshotRef(tasks)) {
        tasks.partition { it.status != DownloadStatus.COMPLETED }
    }
    val completedBytes = remember(SnapshotRef(completedTasks)) {
        completedTasks.sumOf { if (it.fileRemoved) 0L else it.totalBytes.coerceAtLeast(0L) }
    }
    val pendingCleanup = remember(SnapshotRef(completedTasks)) { completedTasks.any { it.fileRemoved } }
    val available = LocalConfiguration.current.screenHeightDp.dp - bottomContentPadding
    val short = available < 450.dp || (mobileDataPrompt.visible && available < 660.dp)
    val activeState = androidx.compose.foundation.lazy.rememberLazyListState()
    val completedState = androidx.compose.foundation.lazy.rememberLazyListState()

    LaunchedEffect(currentTab) {
        onRefreshCacheStats()
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .then(if (bottomContentPadding > 0.dp) Modifier.padding(bottom = bottomContentPadding) else Modifier.navigationBarsPadding()),
        ) {
            // Plain back + ⋯ settings, large title, segment (mock 21).
            val title = if (currentTab == DownloadsTab.CACHE) "缓存" else "下载"
            PageTopBar(onBack = goBack) {
                if (short) Text(title, fontSize = CloudyType.Section, fontWeight = FontWeight.Bold, color = c.inkPrimary, modifier = Modifier.weight(1f))
                PlainIconButton(icon = CloudyIcons.More, contentDescription = "下载设置", onClick = { showSettingsDialog = true })
            }
            if (!short) PageTitle(title)

            if (currentTab != DownloadsTab.CACHE) DownloadsSegmentBar(
                selected = currentTab,
                activeCount = activeTasks.size,
                completedCount = completedTasks.size,
                pendingCleanup = pendingCleanup,
                onSelect = { pages = DownloadsPages(it) },
                modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = if (short) 0.dp else 12.dp),
            )

            // A pinned prompt, notice and storage summary can consume the entire list viewport
            // in landscape. Keep them reachable in the list when space is tight.
            val storage: @Composable () -> Unit = {
                StorageStrip(completedBytes, cacheStats.totalCacheBytes, onManage = { pages = pages.openCache() })
            }
            val extras: @Composable () -> Unit = {
                if (mobileDataPrompt.visible && currentTab == DownloadsTab.ACTIVE) {
                    MobileDataPromptCard(
                        pendingCount = mobileDataPrompt.pendingTaskCount,
                        onAllowOnce = onAllowMobileDataOnce,
                        onDismiss = onDismissMobileDataPrompt,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
                    )
                }

                if (currentTab == DownloadsTab.ACTIVE && activeTasks.isNotEmpty()) notice()
            }
            if (!short) extras()

            // Main content
            when (currentTab) {
                DownloadsTab.ACTIVE -> {
                    ActiveDownloadsContent(
                        state = activeState,
                        header = if (short) ({ extras(); storage() }) else null,
                        tasks = activeTasks,
                        onPauseTask = onPauseTask,
                        onResumeTask = onResumeTask,
                        onCancelTask = onCancelTask,
                        onRetryTask = onRetryTask,
                        onDeleteRecord = onDeleteRecordOnly,
                        onPauseAll = onPauseAllActive,
                        onResumeAll = onResumeAllPaused,
                        wifiOnly = settings.wifiOnly,
                        modifier = Modifier.weight(1f),
                    )
                }
                DownloadsTab.COMPLETED -> {
                    val play = rememberDownloadClick<Pair<DownloadTask?, Set<String>>> { (task, ids) ->
                        if (task == null) onPlayDownloadSelection(ids) else onPlayDownloadedTrack(task)
                    }
                    CompletedDownloadsContent(
                        state = completedState,
                        header = if (short) storage else null,
                        tasks = completedTasks,
                        onPlayTrack = { play(it to emptySet()) },
                        onPlaySelection = { play(null to it) },
                        onRequestDelete = { task -> deleteTaskId = task.id },
                        modifier = Modifier.weight(1f),
                    )
                }
                DownloadsTab.CACHE -> {
                    CacheManagementContent(
                        stats = cacheStats,
                        settings = settings,
                        onSetMaxCacheMb = onSetMaxCacheMb,
                        onSetMaxStreamCacheMb = onSetMaxStreamCacheMb,
                        onRequestClear = { pendingCacheClear = it },
                        onOpenSettings = { showSettingsDialog = true },
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            if (!short && currentTab != DownloadsTab.CACHE) storage()
        }
    }

    // --- Dialogs ---

    if (showSettingsDialog) {
        DownloadSettingsDialog(
            settings = settings,
            onDismiss = { showSettingsDialog = false },
            onToggleWifiOnly = onToggleWifiOnly,
            onSelectQuality = onSelectQuality,
            onPickDownloadFolder = onPickDownloadFolder,
            onResetDownloadFolder = onResetDownloadFolder,
        )
    }

    deleteTaskId?.let { id -> tasks.firstOrNull { it.id == id } }?.let { task ->
        CloudyDialog(
            title = if (task.fileRemoved) "更新曲库记录" else "删除已下载曲目",
            subtitle = "${task.title} · ${task.artist}",
            onDismissRequest = { deleteTaskId = null },
            confirmLabel = "仅删记录",
            onConfirm = {
                deleteTaskId = null
                onDeleteRecordOnly(task.id)
            },
        ) {
            CloudySecondaryButton(
                label = if (task.fileRemoved) "重试清理曲库和下载记录" else "删除记录并删除本地文件",
                icon = if (task.fileRemoved) CloudyIcons.Refresh else CloudyIcons.Trash,
                isDanger = !task.fileRemoved,
                onClick = {
                    deleteTaskId = null
                    if (task.fileRemoved) onDeleteRecordAndFile(task.id)
                    else deleteFileTaskId = task.id
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }

    deleteFileTaskId?.let { id -> tasks.firstOrNull { it.id == id } }?.let { task ->
        CloudyDialog(
            title = if (task.fileRemoved) "更新曲库记录" else "确认永久删除本地文件？",
            subtitle = if (task.fileRemoved) "仅清理曲库和下载记录，不会再次删除文件。" else "删除后无法撤销。",
            onDismissRequest = { deleteFileTaskId = null },
            confirmLabel = if (task.fileRemoved) "重试清理" else "确认删除文件",
            isDanger = !task.fileRemoved,
            onConfirm = {
                deleteFileTaskId = null
                onDeleteRecordAndFile(task.id)
            },
        ) {}
    }

    pendingCacheClear?.let { target ->
        CloudyDialog(
            title = target.title,
            subtitle = target.detail,
            onDismissRequest = { pendingCacheClear = null },
            confirmLabel = "确认清理",
            isDanger = target == CacheClearTarget.ALL,
            onConfirm = {
                pendingCacheClear = null
                when (target) {
                    CacheClearTarget.COVER -> onClearCoverCache()
                    CacheClearTarget.PLAYBACK_TEMP -> onClearPlaybackTempCache()
                    CacheClearTarget.ALL -> onClearAllCache()
                }
            },
        ) {}
    }
}

@Composable
private fun DownloadsSegmentBar(
    selected: DownloadsTab,
    activeCount: Int,
    completedCount: Int,
    pendingCleanup: Boolean,
    onSelect: (DownloadsTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val items = buildList {
        add(DownloadsTab.ACTIVE to "下载中 · $activeCount")
        add(DownloadsTab.COMPLETED to if (pendingCleanup) "下载记录 · $completedCount" else "已完成 · $completedCount")
    }
    DesktopSegmentedControl(
        items = items,
        selected = selected,
        onSelect = onSelect,
        modifier = modifier,
        fill = true,
    )
}

/** Bottom strip: 手机存储 · 下载 / 缓存 / 剩余, a two-tone usage bar and 管理. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun StorageStrip(downloadedBytes: Long, cacheBytes: Long, onManage: () -> Unit) {
    val c = CloudyTheme.colors
    val stat = remember {
        runCatching {
            val fs = android.os.StatFs(android.os.Environment.getDataDirectory().path)
            fs.availableBytes to fs.totalBytes
        }.getOrNull()
    }
    val total = stat?.second?.takeIf { it > 0L } ?: (downloadedBytes + cacheBytes).coerceAtLeast(1L)
    Column(
        Modifier
            .fillMaxWidth()
            .background(Brush.verticalGradient(listOf(Color.Transparent, c.background.copy(alpha = 0.96f), c.background)))
            .clickable(onClickLabel = "管理存储", onClick = onManage)
            .padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 16.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("手机存储", fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = c.inkPrimary,
                modifier = Modifier.weight(1f))
            Text("管理", fontSize = CloudyType.Small, fontWeight = FontWeight.SemiBold, color = c.accentInk)
        }
        // Each label travels with its quantity and unit, even when a third group needs a new line.
        FlowRow(Modifier.fillMaxWidth().padding(top = 4.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            val style = MaterialTheme.typography.labelMedium
            Text("下载 ${formatByteSize(downloadedBytes)}", style = style, color = c.inkSecondary)
            Text("缓存 ${formatByteSize(cacheBytes)}", style = style, color = c.inkSecondary)
            if (stat != null) Text("剩余 ${formatByteSize(stat.first)}", style = style, color = c.inkSecondary)
        }
        Spacer(Modifier.height(8.dp))
        Row(
            Modifier.fillMaxWidth().height(4.dp).clip(CircleShape).background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f)),
        ) {
            val dl = (downloadedBytes.toFloat() / total).coerceIn(0f, 1f)
            val cache = (cacheBytes.toFloat() / total).coerceIn(0f, 1f - dl)
            if (dl > 0f) Box(Modifier.fillMaxHeight().weight(dl.coerceAtLeast(0.004f)).background(c.accent))
            if (cache > 0f) Box(Modifier.fillMaxHeight().weight(cache.coerceAtLeast(0.004f)).background(c.accent.copy(alpha = 0.35f)))
            val rest = 1f - dl - cache
            if (rest > 0f) Spacer(Modifier.weight(rest))
        }
    }
}

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun MobileDataPromptCard(
    pendingCount: Int,
    onAllowOnce: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    GlassCard(
        modifier = modifier.fillMaxWidth(),
        cornerRadius = CloudyCorners.Pane,
        padding = 14.dp,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = CloudyIcons.Wifi,
                contentDescription = null,
                tint = c.warn,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(10.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "当前为移动网络，已暂停 $pendingCount 项下载",
                    fontSize = CloudyType.Value,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                )
            }
        }
        Spacer(Modifier.height(10.dp))
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            CloudySecondaryButton(label = "稍后", onClick = onDismiss, modifier = Modifier.heightIn(min = 48.dp))
            CloudyPrimaryButton(label = "本次允许流量下载", onClick = onAllowOnce, modifier = Modifier.heightIn(min = 48.dp))
        }
    }
}

@Composable
private fun ActiveDownloadsContent(
    state: androidx.compose.foundation.lazy.LazyListState,
    header: (@Composable () -> Unit)?,
    tasks: List<DownloadTask>,
    onPauseTask: (String) -> Unit,
    onResumeTask: (String) -> Unit,
    onCancelTask: (String) -> Unit,
    onRetryTask: (String) -> Unit,
    onDeleteRecord: (String) -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    modifier: Modifier = Modifier,
    wifiOnly: Boolean = false,
) {
    val c = CloudyTheme.colors
    if (tasks.isEmpty() && header == null) {
        EmptyStateBlock(
            icon = CloudyIcons.CloudDownload,
            title = "暂无进行中的下载",
            modifier = modifier,
        )
        return
    }

    val action = remember(SnapshotRef(tasks)) { listAction(tasks) { it.status } }

    val remaining = remember(SnapshotRef(tasks)) { tasks.sumOf { (it.totalBytes - it.downloadedBytes).coerceAtLeast(0L) } }
    LazyColumn(
        state = state,
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(top = 4.dp, bottom = 10.dp),
    ) {
        if (header != null) item { header() }
        if (tasks.isEmpty()) {
            item { EmptyStateBlock(CloudyIcons.CloudDownload, "暂无进行中的下载", Modifier.padding(vertical = 24.dp)) }
            return@LazyColumn
        }
        item {
                Row(
                    modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 20.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = buildString {
                            append(if (remaining > 0L) "剩余 ${formatByteSize(remaining)}" else "${tasks.size} 项")
                            if (wifiOnly) append(" · 仅 Wi-Fi 下载")
                        },
                        modifier = Modifier.weight(1f),
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (action != null) CloudySecondaryButton(
                        label = action.label,
                        onClick = when (action) {
                            ListAction.PAUSE -> onPauseAll
                            ListAction.RESUME -> onResumeAll
                            ListAction.RETRY -> ({ tasks.filter { it.status == DownloadStatus.FAILED }.forEach { onRetryTask(it.id) } })
                        },
                    )
                }
        }

        items(tasks, key = { it.id }, contentType = { "download" }) { task ->
            ActiveTaskCard(
                task = task,
                onPause = { onPauseTask(task.id) },
                onResume = { onResumeTask(task.id) },
                onCancel = { if (task.status == DownloadStatus.FAILED) onDeleteRecord(task.id) else onCancelTask(task.id) },
                onRetry = { onRetryTask(task.id) },
            )
        }
    }
}

/** Keep the title separate from transfer metadata so long names remain distinguishable. */
@Composable
private fun ActiveTaskCard(
    task: DownloadTask,
    onPause: () -> Unit,
    onResume: () -> Unit,
    onCancel: () -> Unit,
    onRetry: () -> Unit,
) {
    val failed = task.status == DownloadStatus.FAILED
    val compact = LocalConfiguration.current.screenWidthDp < 340 * androidx.compose.ui.platform.LocalDensity.current.fontScale
    val c = CloudyTheme.colors
    val titleStyle = LocalTextStyle.current.merge(TextStyle(fontSize = CloudyType.Body, color = c.inkPrimary))
    val titled: @Composable (@Composable () -> Unit) -> Unit = { below ->
        BadgePlacement(task.title, titleStyle, task.qualityBadge) { titleBadge, artistBadge ->
            SongTitleLine(AnnotatedString(task.title), titleStyle, titleBadge)
            ArtistLine(artistBadge) { modifier ->
                Text(
                    task.artist.ifBlank { "未知歌手" }, modifier = modifier, style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
            }
            below()
        }
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 72.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .then(if (failed) Modifier.clickable(onClickLabel = "重试下载", onClick = onRetry) else Modifier)
            .padding(start = if (compact) 12.dp else 20.dp, end = if (compact) 4.dp else 6.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(if (compact) 6.dp else 12.dp),
    ) {
        CoverArt(coverUri = task.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = task.title + task.artist)
        // On narrow screens and large text the title line runs above the buttons, so it keeps its room next to the badge.
        val transfer: @Composable () -> Unit = {
            val fraction = task.progress.coerceIn(0f, 1f)
            Box(
                modifier = Modifier
                    .padding(top = 6.dp, bottom = 4.dp)
                    .fillMaxWidth()
                    .height(3.dp)
                    .clip(CircleShape)
                    .background(c.hoverVeil.copy(alpha = if (c.isDark) 0.08f else 0.055f)),
            ) {
                if (fraction > 0f) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth(fraction)
                            .fillMaxHeight()
                            .clip(CircleShape)
                            .background(if (task.status == DownloadStatus.PAUSED) c.inkMuted else c.accent),
                    )
                }
            }
            val sizeText = when {
                task.totalBytes > 0L && task.downloadedBytes > 0L -> "${formatByteSize(task.downloadedBytes)} / ${formatByteSize(task.totalBytes)}"
                task.totalBytes > 0L -> formatByteSize(task.totalBytes)
                task.downloadedBytes > 0L -> formatByteSize(task.downloadedBytes)
                else -> ""
            }
            val meta = buildList {
                when (task.status) {
                    DownloadStatus.DOWNLOADING -> {
                        if (sizeText.isNotEmpty()) add(sizeText)
                        if (task.speedBytesPerSec > 0L) add(formatTransferSpeed(task.speedBytesPerSec))
                        if (sizeText.isEmpty()) add("准备中")
                    }
                    DownloadStatus.FAILED -> add("下载失败，点按重试 · " + task.errorMessage.ifBlank { "原因未知" })
                    else -> {
                        add(if (task.status == DownloadStatus.QUEUED) "等待中" else task.status.label)
                        if (sizeText.isNotEmpty()) add(sizeText)
                    }
                }
            }.joinToString(" · ")
            Text(
                text = meta,
                style = MaterialTheme.typography.labelMedium,
                color = if (failed) c.dangerInk else c.inkSecondary,
                maxLines = if (failed) 4 else 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
        val controls: @Composable (@Composable () -> Unit) -> Unit = { text ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(if (compact) 6.dp else 12.dp)) {
                Box(Modifier.weight(1f)) { text() }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    when (task.status) {
                        DownloadStatus.DOWNLOADING -> PlainIconButton(CloudyIcons.Pause, "暂停", onPause, tint = c.inkSecondary, iconSize = 18.dp)
                        DownloadStatus.QUEUED -> PlainIconButton(CloudyIcons.Clock, "暂停", onPause, tint = c.inkSecondary, iconSize = 20.dp)
                        DownloadStatus.PAUSED -> PlainIconButton(CloudyIcons.Play, "继续", onResume, tint = c.accent, iconSize = 18.dp)
                        DownloadStatus.FAILED -> PlainIconButton(CloudyIcons.Refresh, "重试", onRetry, tint = c.accent, iconSize = 18.dp)
                        else -> Unit
                    }
                    PlainIconButton(CloudyIcons.Close, if (failed) "删除记录" else "取消", onCancel, tint = c.inkMuted, iconSize = 16.dp, modifier = Modifier.size(48.dp))
                }
            }
        }
        Box(modifier = Modifier.weight(1f)) {
            if (compact) titled { controls { Column { transfer() } } }
            else controls { titled(transfer) }
        }
    }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun CompletedDownloadsContent(
    state: androidx.compose.foundation.lazy.LazyListState,
    header: (@Composable () -> Unit)?,
    tasks: List<DownloadTask>,
    onPlayTrack: (DownloadTask) -> Unit,
    onPlaySelection: (Set<String>) -> Unit,
    onRequestDelete: (DownloadTask) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    var query by rememberSaveable { mutableStateOf("") }
    var searching by rememberSaveable { mutableStateOf(false) }
    var selected by remember { mutableStateOf<Set<String>?>(null) }
    var menuId by remember { mutableStateOf<String?>(null) }
    val visible = remember(SnapshotRef(tasks), query) {
        val term = query.trim()
        if (term.isEmpty()) tasks else tasks.filter { it.title.contains(term, true) || it.artist.contains(term, true) }
    }
    val available = remember(SnapshotRef(visible)) { visible.filter { it.hasCompletedFile }.mapTo(linkedSetOf()) { it.id } }
    val picked = selected?.intersect(available)
    val closeSearch = { searching = false; query = "" }
    BackHandler(enabled = selected != null || searching) {
        if (selected != null) selected = null else closeSearch()
    }
    if (tasks.isEmpty() && header == null) {
        EmptyStateBlock(
            icon = CloudyIcons.CheckCircle,
            title = "还没有已完成的下载",
            modifier = modifier,
        )
        return
    }

    LazyColumn(
        state = state,
        modifier = modifier.fillMaxSize().imePadding(),
        contentPadding = PaddingValues(vertical = 8.dp),
    ) {
        if (header != null) item { header() }
        if (tasks.isEmpty()) item {
            EmptyStateBlock(CloudyIcons.CheckCircle, "还没有已完成的下载", Modifier.padding(vertical = 24.dp))
        } else item {
            Column(Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    val ids = picked ?: available
                    Row(
                        Modifier.weight(1f).heightIn(min = 48.dp)
                            .clickable(enabled = ids.isNotEmpty()) { onPlaySelection(ids) },
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        val tint = if (ids.isEmpty()) c.inkMuted else c.accentInk
                        Icon(CloudyIcons.Play, null, Modifier.size(18.dp), tint = tint)
                        Text(if (picked == null) "播放全部" else "播放所选 · ${ids.size}", color = tint, fontSize = CloudyType.Action)
                    }
                    if (picked == null) {
                        PlainIconButton(CloudyIcons.Search, "搜索下载", { if (searching) closeSearch() else searching = true })
                        if (available.isNotEmpty()) PlainIconButton(CloudyIcons.Checklist, "多选", { selected = emptySet() })
                    } else {
                        val all = picked == available
                        PlainIconButton(if (all) CloudyIcons.Select else CloudyIcons.Square, if (all) "取消全选" else "全选", {
                            selected = if (all) emptySet() else available
                        })
                        PlainIconButton(CloudyIcons.Close, "退出多选", { selected = null })
                    }
                }
                if (searching && picked == null) CloudyTextField(
                    query, { query = it }, "搜索歌名或歌手", Modifier.fillMaxWidth().padding(end = 8.dp),
                    leadingIcon = CloudyIcons.Search,
                )
                if (visible.isEmpty()) Text("没有匹配的下载记录", color = c.inkSecondary, modifier = Modifier.padding(vertical = 16.dp))
            }
        }
        items(visible, key = { it.id }, contentType = { "download" }) { task ->
            val checked = picked?.contains(task.id) == true
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .then(when {
                        task.fileRemoved -> Modifier
                        picked != null -> Modifier.toggleable(checked, role = Role.Checkbox) {
                            selected = if (it) picked + task.id else picked - task.id
                        }
                        else -> Modifier.combinedClickable(
                            onClick = { onPlayTrack(task) }, onLongClick = { selected = setOf(task.id) }, onLongClickLabel = "多选",
                        )
                    })
                    .padding(start = 20.dp, end = 6.dp, top = 8.dp, bottom = 8.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CoverArt(
                        coverUri = task.coverUri,
                        size = 42.dp,
                        cornerRadius = CloudyCorners.Small,
                        seed = task.title + task.artist,
                    )
                    Spacer(Modifier.width(12.dp))
                    Box(modifier = Modifier.weight(1f)) {
                        val titleStyle = LocalTextStyle.current.merge(TextStyle(fontSize = CloudyType.Body, color = c.inkPrimary))
                        BadgePlacement(task.title, titleStyle, task.qualityBadge) { titleBadge, artistBadge ->
                            SongTitleLine(AnnotatedString(task.title), titleStyle, titleBadge)
                            Spacer(Modifier.height(3.dp))
                            ArtistLine(artistBadge) { modifier ->
                                Text(
                                    // A badge moved down here takes the place of the size.
                                    text = buildString {
                                        append(task.artist)
                                        if (artistBadge == null && !task.fileRemoved && task.totalBytes > 0L) {
                                            append(" · ")
                                            append(formatByteSize(task.totalBytes))
                                        }
                                    },
                                    modifier = modifier,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                    when {
                        task.fileRemoved -> PlainIconButton(CloudyIcons.Refresh, "重试清理记录", { onRequestDelete(task) })
                        picked != null -> Icon(if (checked) CloudyIcons.Select else CloudyIcons.Square, null,
                            Modifier.padding(12.dp).size(24.dp), tint = if (checked) c.accentInk else c.inkSecondary)
                        task.errorMessage.isNotBlank() -> PlainIconButton(CloudyIcons.Trash, "删除", { onRequestDelete(task) })
                        else -> PlainIconButton(CloudyIcons.MoreV, "更多操作", { menuId = task.id })
                    }
                }
                CloudyMenuSheet(menuId == task.id, { menuId = null }, title = "下载操作") {
                    CloudyMenuItem("立即播放", CloudyIcons.Play, { menuId = null; onPlaySelection(setOf(task.id)) })
                    CloudyMenuItem("多选", CloudyIcons.Checklist, { menuId = null; selected = setOf(task.id) })
                    CloudyMenuItem("删除…", CloudyIcons.Trash, { menuId = null; onRequestDelete(task) }, isDanger = true)
                }
                // A refused delete can still play. Once the file is gone, retry only the library update.
                if (task.errorMessage.isNotBlank()) {
                    Text(
                        text = if (task.fileRemoved) task.errorMessage else "删除失败：${task.errorMessage}",
                        modifier = Modifier.padding(start = 54.dp, end = 12.dp, top = 4.dp)
                            .semantics { liveRegion = LiveRegionMode.Polite },
                        color = c.dangerInk,
                        style = MaterialTheme.typography.bodyMedium,
                    )
                }
            }
        }
    }
}


@Composable
private fun CacheManagementContent(
    stats: CacheStats,
    settings: DownloadSettings,
    onSetMaxCacheMb: (Int) -> Unit,
    onSetMaxStreamCacheMb: (Int) -> Unit,
    onRequestClear: (CacheClearTarget) -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val capPresets = listOf(256, 512, 1024, 2048)

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 18.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // Storage overview card
        item {
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.Bottom,
                ) {
                    Column {
                        Text(
                            text = "应用缓存占用",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = formatByteSize(stats.totalCacheBytes),
                            fontSize = CloudyType.PageTitle,
                            fontWeight = FontWeight.ExtraBold,
                            color = c.inkPrimary,
                        )
                    }
                }

                Spacer(Modifier.height(12.dp))

                // Dual-segment cache usage bar
                val totalCap = stats.maxCacheBytes.toFloat().coerceAtLeast(1f)
                val coverFrac = (stats.coverCacheBytes.toFloat() / totalCap).coerceIn(0f, 1f)
                val tempFrac = (stats.playbackTempCacheBytes.toFloat() / totalCap).coerceIn(0f, (1f - coverFrac).coerceAtLeast(0f))
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(8.dp)
                        .clip(CircleShape)
                        .background(c.segTrack),
                ) {
                    if (coverFrac > 0f) {
                        Box(
                            modifier = Modifier
                                .fillMaxHeight()
                                .fillMaxWidth(coverFrac)
                                .background(c.accent),
                        )
                    }
                    if (tempFrac > 0f) {
                        Box(
                            modifier = Modifier
                                .fillMaxHeight()
                                .fillMaxWidth(if (1f - coverFrac > 0f) (tempFrac / (1f - coverFrac)).coerceIn(0f, 1f) else 0f)
                                .background(c.emerald),
                        )
                    }
                }

                Spacer(Modifier.height(12.dp))

                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    CacheLegendDot(color = c.accent, label = "封面缓存", value = formatByteSize(stats.coverCacheBytes))
                    CacheLegendDot(color = c.emerald, label = "在线播放缓存", value = formatByteSize(stats.streamCacheBytes))
                    CacheLegendDot(color = c.emerald, label = "外部音频副本", value = formatByteSize(stats.externalAudioBytes))
                    CacheLegendDot(color = c.emerald, label = "临时文件", value = formatByteSize(stats.playbackTempCacheBytes - stats.streamCacheBytes - stats.externalAudioBytes))
                }

            }
        }

        // Capacity limit presets
        items(2) { index ->
            val stream = index == 0
            val limit = if (stream) stats.maxStreamCacheMb else stats.maxCacheMb
            val select = if (stream) onSetMaxStreamCacheMb else onSetMaxCacheMb
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(CloudyIcons.Storage, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = if (stream) "在线播放缓存上限" else "封面缓存上限",
                        fontSize = CloudyType.Body,
                        fontWeight = FontWeight.SemiBold,
                        color = c.inkPrimary,
                    )
                }
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    capPresets.forEach { mb ->
                        val active = limit == mb
                        val label = if (mb >= 1024) "${mb / 1024} GB" else "$mb MB"
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .heightIn(min = 34.dp)
                                .clip(CircleShape)
                                .background(if (active) c.accentSoft else c.hoverVeil)
                                .border(
                                    width = 1.dp,
                                    color = if (active) c.accent else c.hairline,
                                    shape = CircleShape,
                                )
                                .clickable { select(mb) },
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = label,
                                fontSize = CloudyType.Secondary,
                                fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                color = if (active) c.accentInk else c.inkPrimary,
                            )
                        }
                    }
                }
            }
        }

        // Cache cleanup actions
        item {
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
            ) {
                CacheActionRow(
                    icon = CloudyIcons.Picture,
                    title = "清理封面缓存",
                    subtitle = "当前占用 ${formatByteSize(stats.coverCacheBytes)}",
                    actionLabel = "清理",
                    onClick = { onRequestClear(CacheClearTarget.COVER) },
                )
                HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
                CacheActionRow(
                    icon = CloudyIcons.Clean,
                    title = "清理播放与临时缓存",
                    subtitle = "当前占用 ${formatByteSize(stats.playbackTempCacheBytes)}",
                    actionLabel = "清理",
                    onClick = { onRequestClear(CacheClearTarget.PLAYBACK_TEMP) },
                )
                Spacer(Modifier.height(14.dp))
                CloudySecondaryButton(
                    label = "一键清理全部缓存",
                    icon = CloudyIcons.Clean,
                    isDanger = true,
                    enabled = stats.totalCacheBytes > 0L,
                    onClick = { onRequestClear(CacheClearTarget.ALL) },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }

        // Personal files are shown separately and never offered for cache clearing.
        item {
            GlassCard(modifier = Modifier.fillMaxWidth(), cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                StorageLine("离线封面", stats.offlineCoverBytes)
                HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
                StorageLine("背景图", stats.backgroundBytes)
                HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
                StorageLine("本地备份与恢复点", stats.backupBytes)
            }
        }

        // Quick download storage entry
        item {
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
                onClick = onOpenSettings,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(CloudyIcons.Folder, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(10.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "下载存储与网络策略",
                            fontSize = CloudyType.Body,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "${settings.downloadDirLabel} · ${settings.quality.label} · ${if (settings.wifiOnly) "仅 Wi-Fi" else "不限网络"}",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp))
                }
            }
        }
    }
}

@Composable
private fun StorageLine(label: String, bytes: Long) {
    val c = CloudyTheme.colors
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f), fontSize = CloudyType.Value, color = c.inkPrimary)
        Text(formatByteSize(bytes), fontSize = CloudyType.Secondary, color = c.inkSecondary)
    }
}

@Composable
private fun CacheLegendDot(color: Color, label: String, value: String) {
    val c = CloudyTheme.colors
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(
            modifier = Modifier
                .size(8.dp)
                .clip(CircleShape)
                .background(color),
        )
        Spacer(Modifier.width(6.dp))
        Text(text = "$label ", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        Text(
            text = value,
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
            color = c.inkPrimary,
        )
    }
}

@Composable
private fun CacheActionRow(
    icon: ImageVector,
    title: String,
    subtitle: String,
    actionLabel: String,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(text = title, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            Text(text = subtitle, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        }
        CloudySecondaryButton(label = actionLabel, onClick = onClick)
    }
}

@Composable
private fun DownloadSettingsDialog(
    settings: DownloadSettings,
    onDismiss: () -> Unit,
    onToggleWifiOnly: (Boolean) -> Unit,
    onSelectQuality: (DownloadQuality) -> Unit,
    onPickDownloadFolder: () -> Unit,
    onResetDownloadFolder: () -> Unit,
) {
    val c = CloudyTheme.colors
    CloudyDialog(docked = true,
        title = "下载设置",
        onDismissRequest = onDismiss,
        confirmLabel = "完成",
        dismissLabel = null,
        onConfirm = onDismiss,
    ) {
        Column(Modifier.verticalScroll(rememberScrollState())) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("仅 Wi-Fi 下载", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, modifier = Modifier.weight(1f))
                CloudySwitch(checked = settings.wifiOnly, onCheckedChange = onToggleWifiOnly)
            }
    
            HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
    
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("下载音质", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                DesktopSegmentedControl(
                    items = DownloadQuality.entries.map { it to it.label },
                    fill = true,
                    selected = settings.quality,
                    onSelect = onSelectQuality,
                )
            }
    
            HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
    
            Column(modifier = Modifier.fillMaxWidth()) {
                Text("下载保存目录", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                if (settings.downloadTreeUri.isBlank()) {
                    Text(
                        "保存到 Music/Cloudy 时，MP3 和 FLAC 可内嵌歌词，其他格式的歌词仅保存在应用内。选择文件夹可同时保存 .lrc。",
                        style = MaterialTheme.typography.bodySmall, color = c.inkSecondary,
                    )
                }
                Spacer(Modifier.height(4.dp))
                Text(
                    text = settings.downloadDirLabel,
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(10.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    CloudySecondaryButton(
                        label = "选择文件夹",
                        icon = CloudyIcons.Folder,
                        onClick = onPickDownloadFolder,
                        modifier = Modifier.weight(1f),
                    )
                    if (settings.downloadTreeUri.isNotBlank()) {
                        CloudySecondaryButton(
                            label = "恢复默认",
                            onClick = onResetDownloadFolder,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun EmptyStateBlock(
    icon: ImageVector,
    title: String,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = 36.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(
            modifier = Modifier
                .size(56.dp)
                .clip(CircleShape)
                .background(c.surface)
                .border(1.dp, c.hairline, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(26.dp))
        }
        Spacer(Modifier.height(14.dp))
        Text(
            text = title,
            fontSize = CloudyType.Section,
            fontWeight = FontWeight.Bold,
            color = c.inkPrimary,
        )
    }
}
