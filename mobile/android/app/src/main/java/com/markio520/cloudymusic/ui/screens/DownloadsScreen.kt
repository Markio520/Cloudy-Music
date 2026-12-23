package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.CheckBox
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.CleaningServices
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudDownload
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.DoneAll
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Storage
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material.icons.rounded.Wifi
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.download.CacheStats
import com.markio520.cloudymusic.data.download.DownloadManager
import com.markio520.cloudymusic.data.download.DownloadQuality
import com.markio520.cloudymusic.data.download.DownloadSettings
import com.markio520.cloudymusic.data.download.DownloadStatus
import com.markio520.cloudymusic.data.download.DownloadTask
import com.markio520.cloudymusic.data.download.MobileDataPromptState
import com.markio520.cloudymusic.data.download.formatByteSize
import com.markio520.cloudymusic.data.download.formatTransferSpeed
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PlainIconButton
import androidx.compose.ui.graphics.Brush
import kotlinx.coroutines.launch

private enum class DownloadsTab(val label: String) {
    ACTIVE("正在下载"),
    COMPLETED("已完成"),
    FAILED("下载失败"),
    CACHE("缓存管理"),
}

private enum class CacheClearTarget(val title: String, val detail: String) {
    COVER("清理封面缓存", "仅清理本地封面图缓存，下次浏览时会自动重新加载。不会触碰已下载音乐与本地曲库。"),
    PLAYBACK_TEMP("清理播放与临时缓存", "清理播放缓存及非活跃下载临时文件。正在进行中的断点续传与已完成下载不会受影响。"),
    ALL("一键清理全部缓存", "清理全部封面与播放临时缓存，绝不触碰已下载音乐文件及您的本地原始曲库。"),
}

/**
 * Convenience overload bound directly to [DownloadManager] for one-line host integration.
 */
@Composable
fun DownloadsScreen(
    downloadManager: DownloadManager,
    onBack: () -> Unit,
    onPickDownloadFolder: () -> Unit,
    onPlayDownloadedTrack: (DownloadTask) -> Unit,
) {
    val tasks by downloadManager.tasks.collectAsState()
    val settings by downloadManager.settings.collectAsState()
    val cacheStats by downloadManager.cacheStats.collectAsState()
    val mobileDataPrompt by downloadManager.mobileDataPrompt.collectAsState()
    val scope = rememberCoroutineScope()

    LaunchedEffect(Unit) {
        downloadManager.scanCacheStats()
    }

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
        onPauseTasks = downloadManager::pauseTasks,
        onResumeTasks = downloadManager::resumeTasks,
        onRetryTasks = downloadManager::retryTasks,
        onCancelTasks = downloadManager::cancelTasks,
        onPauseAllActive = downloadManager::pauseAllActive,
        onResumeAllPaused = downloadManager::resumeAllPaused,
        onRetryAllFailed = downloadManager::retryAllFailed,
        onCancelAllActive = downloadManager::cancelAllActive,
        onDeleteRecordOnly = downloadManager::deleteRecordOnly,
        onDeleteRecordAndFile = downloadManager::deleteRecordAndFile,
        onDeleteRecordsOnly = downloadManager::deleteRecordsOnly,
        onDeleteRecordsAndFiles = downloadManager::deleteRecordsAndFiles,
        onPlayDownloadedTrack = onPlayDownloadedTrack,
        onToggleWifiOnly = downloadManager::setWifiOnly,
        onSelectQuality = downloadManager::setDownloadQuality,
        onPickDownloadFolder = onPickDownloadFolder,
        onResetDownloadFolder = downloadManager::clearDownloadTreeUri,
        onAllowMobileDataOnce = downloadManager::allowMobileDataOnce,
        onDismissMobileDataPrompt = downloadManager::dismissMobileDataPrompt,
        onRefreshCacheStats = { scope.launch { downloadManager.scanCacheStats() } },
        onSetMaxCacheMb = downloadManager::setMaxCacheMb,
        onClearCoverCache = { scope.launch { downloadManager.clearCoverCache() } },
        onClearPlaybackTempCache = { scope.launch { downloadManager.clearPlaybackTempCache() } },
        onClearAllCache = { scope.launch { downloadManager.clearAllCache() } },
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
    onPauseTasks: (Set<String>) -> Unit,
    onResumeTasks: (Set<String>) -> Unit,
    onRetryTasks: (Set<String>) -> Unit,
    onCancelTasks: (Set<String>) -> Unit,
    onPauseAllActive: () -> Unit,
    onResumeAllPaused: () -> Unit,
    onRetryAllFailed: () -> Unit,
    onCancelAllActive: () -> Unit,
    onDeleteRecordOnly: (String) -> Unit,
    onDeleteRecordAndFile: (String) -> Unit,
    onDeleteRecordsOnly: (Set<String>) -> Unit,
    onDeleteRecordsAndFiles: (Set<String>) -> Unit,
    onPlayDownloadedTrack: (DownloadTask) -> Unit,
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
) {
    val c = CloudyTheme.colors
    var currentTab by remember { mutableStateOf(DownloadsTab.ACTIVE) }
    var selectionMode by remember { mutableStateOf(false) }
    var selectedIds by remember { mutableStateOf(setOf<String>()) }

    var showSettingsDialog by remember { mutableStateOf(false) }
    var showCancelAllConfirm by remember { mutableStateOf(false) }
    var showBatchCancelConfirm by remember { mutableStateOf(false) }
    var pendingDeleteTask by remember { mutableStateOf<DownloadTask?>(null) }
    var pendingDeleteFileConfirmTask by remember { mutableStateOf<DownloadTask?>(null) }
    var showBatchDeleteChoice by remember { mutableStateOf(false) }
    var showBatchDeleteFileConfirm by remember { mutableStateOf(false) }
    var pendingCacheClear by remember { mutableStateOf<CacheClearTarget?>(null) }

    val activeTasks = remember(tasks) { tasks.filter { it.isActive } }
    val completedTasks = remember(tasks) { tasks.filter { it.status == DownloadStatus.COMPLETED } }
    val failedTasks = remember(tasks) { tasks.filter { it.status == DownloadStatus.FAILED } }

    val visibleList = when (currentTab) {
        DownloadsTab.ACTIVE -> activeTasks
        DownloadsTab.COMPLETED -> completedTasks
        DownloadsTab.FAILED -> failedTasks
        DownloadsTab.CACHE -> emptyList()
    }

    LaunchedEffect(currentTab) {
        selectionMode = false
        selectedIds = emptySet()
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
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            // Plain back + batch / ⋯ settings, large title, segment (mock 21).
            PageTopBar(onBack = onBack) {
                if (currentTab != DownloadsTab.CACHE && visibleList.isNotEmpty()) {
                    PlainIconButton(
                        icon = if (selectionMode) Icons.Rounded.Close else Icons.Rounded.DoneAll,
                        contentDescription = if (selectionMode) "退出多选" else "批量管理",
                        tint = if (selectionMode) c.accent else c.inkPrimary,
                        onClick = {
                            selectionMode = !selectionMode
                            selectedIds = emptySet()
                        },
                    )
                }
                PlainIconButton(icon = CloudyIcons.More, contentDescription = "下载设置", onClick = { showSettingsDialog = true })
            }
            PageTitle(if (currentTab == DownloadsTab.CACHE) "缓存" else "下载")

            DownloadsSegmentBar(
                selected = currentTab,
                activeCount = activeTasks.size,
                completedCount = completedTasks.size,
                failedCount = failedTasks.size,
                onSelect = { currentTab = it },
                modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp),
            )

            // Mobile data confirmation banner
            if (mobileDataPrompt.visible && currentTab == DownloadsTab.ACTIVE) {
                MobileDataPromptCard(
                    pendingCount = mobileDataPrompt.pendingTaskCount,
                    onAllowOnce = onAllowMobileDataOnce,
                    onDismiss = onDismissMobileDataPrompt,
                    modifier = Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
                )
            }

            // Main content
            when (currentTab) {
                DownloadsTab.ACTIVE -> {
                    ActiveDownloadsContent(
                        tasks = activeTasks,
                        selectionMode = selectionMode,
                        selectedIds = selectedIds,
                        onToggleSelect = { id ->
                            selectedIds = if (id in selectedIds) selectedIds - id else selectedIds + id
                        },
                        onPauseTask = onPauseTask,
                        onResumeTask = onResumeTask,
                        onCancelTask = onCancelTask,
                        onPauseAll = onPauseAllActive,
                        onResumeAll = onResumeAllPaused,
                        onRequestCancelAll = { showCancelAllConfirm = true },
                        wifiOnly = settings.wifiOnly,
                        modifier = Modifier.weight(1f),
                    )
                }
                DownloadsTab.COMPLETED -> {
                    CompletedDownloadsContent(
                        tasks = completedTasks,
                        selectionMode = selectionMode,
                        selectedIds = selectedIds,
                        onToggleSelect = { id ->
                            selectedIds = if (id in selectedIds) selectedIds - id else selectedIds + id
                        },
                        onPlayTrack = onPlayDownloadedTrack,
                        onRequestDelete = { task -> pendingDeleteTask = task },
                        modifier = Modifier.weight(1f),
                    )
                }
                DownloadsTab.FAILED -> {
                    FailedDownloadsContent(
                        tasks = failedTasks,
                        selectionMode = selectionMode,
                        selectedIds = selectedIds,
                        onToggleSelect = { id ->
                            selectedIds = if (id in selectedIds) selectedIds - id else selectedIds + id
                        },
                        onRetryTask = onRetryTask,
                        onDeleteRecord = onDeleteRecordOnly,
                        onRetryAll = onRetryAllFailed,
                        modifier = Modifier.weight(1f),
                    )
                }
                DownloadsTab.CACHE -> {
                    CacheManagementContent(
                        stats = cacheStats,
                        settings = settings,
                        onSetMaxCacheMb = onSetMaxCacheMb,
                        onRequestClear = { pendingCacheClear = it },
                        onOpenSettings = { showSettingsDialog = true },
                        onPickDownloadFolder = onPickDownloadFolder,
                        modifier = Modifier.weight(1f),
                    )
                }
            }

            // 手机存储 strip pinned above the mini player (mock 21); 管理 opens the cache tools.
            if (!selectionMode && currentTab != DownloadsTab.CACHE) {
                StorageStrip(
                    downloadedBytes = completedTasks.sumOf { it.totalBytes.coerceAtLeast(0L) },
                    cacheBytes = cacheStats.totalCacheBytes,
                    onManage = { currentTab = DownloadsTab.CACHE },
                )
            }

            // Bottom batch action bar
            if (selectionMode && currentTab != DownloadsTab.CACHE) {
                val allSelected = visibleList.isNotEmpty() && selectedIds.size == visibleList.size
                BatchActionBar(
                    tab = currentTab,
                    selectedCount = selectedIds.size,
                    allSelected = allSelected,
                    onToggleSelectAll = {
                        selectedIds = if (allSelected) emptySet() else visibleList.mapTo(HashSet()) { it.id }
                    },
                    onBatchPause = {
                        onPauseTasks(selectedIds)
                        selectionMode = false
                        selectedIds = emptySet()
                    },
                    onBatchResume = {
                        onResumeTasks(selectedIds)
                        selectionMode = false
                        selectedIds = emptySet()
                    },
                    onBatchCancel = { showBatchCancelConfirm = true },
                    onBatchRetry = {
                        onRetryTasks(selectedIds)
                        selectionMode = false
                        selectedIds = emptySet()
                    },
                    onBatchDeleteCompleted = { showBatchDeleteChoice = true },
                    onBatchDeleteFailed = {
                        onDeleteRecordsOnly(selectedIds)
                        selectionMode = false
                        selectedIds = emptySet()
                    },
                )
            }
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

    if (showCancelAllConfirm) {
        CloudyDialog(
            title = "取消全部下载任务？",
            subtitle = "将取消当前队列中全部 ${activeTasks.size} 个未完成任务并清理临时断点文件，已完成歌曲不受影响。",
            onDismissRequest = { showCancelAllConfirm = false },
            confirmLabel = "全部取消",
            isDanger = true,
            onConfirm = {
                showCancelAllConfirm = false
                onCancelAllActive()
            },
        ) {}
    }

    if (showBatchCancelConfirm) {
        CloudyDialog(
            title = "取消所选任务？",
            subtitle = "将取消已选中的 ${selectedIds.size} 个下载任务并清理对应的临时文件。",
            onDismissRequest = { showBatchCancelConfirm = false },
            confirmLabel = "确认取消",
            isDanger = true,
            onConfirm = {
                val ids = selectedIds
                showBatchCancelConfirm = false
                selectionMode = false
                selectedIds = emptySet()
                onCancelTasks(ids)
            },
        ) {}
    }

    pendingDeleteTask?.let { task ->
        CloudyDialog(
            title = "删除已下载曲目",
            subtitle = "${task.title} · ${task.artist}",
            onDismissRequest = { pendingDeleteTask = null },
            confirmLabel = "仅删记录",
            onConfirm = {
                pendingDeleteTask = null
                onDeleteRecordOnly(task.id)
            },
        ) {
            Text(
                text = "“仅删记录”会保留设备上的音频文件；如需彻底释放存储空间，可选择同时删除本地文件。",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
            Spacer(Modifier.height(12.dp))
            CloudySecondaryButton(
                label = "删除记录并删除本地文件",
                icon = Icons.Rounded.DeleteOutline,
                isDanger = true,
                onClick = {
                    pendingDeleteTask = null
                    pendingDeleteFileConfirmTask = task
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }

    pendingDeleteFileConfirmTask?.let { task ->
        CloudyDialog(
            title = "确认永久删除本地文件？",
            subtitle = "将同时移除下载记录与本地音频文件《${task.localFileName.ifBlank { task.title }}》，此操作无法撤销。",
            onDismissRequest = { pendingDeleteFileConfirmTask = null },
            confirmLabel = "确认删除文件",
            isDanger = true,
            onConfirm = {
                pendingDeleteFileConfirmTask = null
                onDeleteRecordAndFile(task.id)
            },
        ) {}
    }

    if (showBatchDeleteChoice) {
        val count = selectedIds.size
        CloudyDialog(
            title = "删除所选 $count 首记录",
            subtitle = "请选择仅清理下载列表记录，或同时删除对应的本地音频文件。",
            onDismissRequest = { showBatchDeleteChoice = false },
            confirmLabel = "仅删记录",
            onConfirm = {
                val ids = selectedIds
                showBatchDeleteChoice = false
                selectionMode = false
                selectedIds = emptySet()
                onDeleteRecordsOnly(ids)
            },
        ) {
            CloudySecondaryButton(
                label = "删除记录并删除本地文件",
                icon = Icons.Rounded.DeleteOutline,
                isDanger = true,
                onClick = {
                    showBatchDeleteChoice = false
                    showBatchDeleteFileConfirm = true
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }

    if (showBatchDeleteFileConfirm) {
        val count = selectedIds.size
        CloudyDialog(
            title = "永久删除 $count 个本地音频文件？",
            subtitle = "删除后无法恢复，仅影响本次选中的已下载曲目。",
            onDismissRequest = { showBatchDeleteFileConfirm = false },
            confirmLabel = "永久删除",
            isDanger = true,
            onConfirm = {
                val ids = selectedIds
                showBatchDeleteFileConfirm = false
                selectionMode = false
                selectedIds = emptySet()
                onDeleteRecordsAndFiles(ids)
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
    failedCount: Int,
    onSelect: (DownloadsTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val items = buildList {
        add(DownloadsTab.ACTIVE to "下载中 · $activeCount")
        add(DownloadsTab.COMPLETED to "已完成 · $completedCount")
        if (failedCount > 0 || selected == DownloadsTab.FAILED) add(DownloadsTab.FAILED to "失败 · $failedCount")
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
            .padding(start = 20.dp, end = 20.dp, top = 14.dp, bottom = 16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("手机存储", fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            Text(
                text = buildString {
                    append("下载 ${formatByteSize(downloadedBytes)} · 缓存 ${formatByteSize(cacheBytes)}")
                    if (stat != null) append(" · 剩余 ${formatByteSize(stat.first)}")
                },
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.labelMedium,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                "管理",
                modifier = Modifier.clickable(onClick = onManage),
                fontSize = CloudyType.Small,
                fontWeight = FontWeight.SemiBold,
                color = c.accent,
            )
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
                imageVector = Icons.Rounded.Wifi,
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
                Text(
                    text = "已开启“仅 Wi-Fi 下载”。你可以单次允许本次使用流量继续下载。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
            }
        }
        Spacer(Modifier.height(10.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
        ) {
            CloudySecondaryButton(label = "稍后", onClick = onDismiss)
            Spacer(Modifier.width(8.dp))
            CloudyPrimaryButton(label = "本次允许流量下载", onClick = onAllowOnce)
        }
    }
}

@Composable
private fun ActiveDownloadsContent(
    tasks: List<DownloadTask>,
    selectionMode: Boolean,
    selectedIds: Set<String>,
    onToggleSelect: (String) -> Unit,
    onPauseTask: (String) -> Unit,
    onResumeTask: (String) -> Unit,
    onCancelTask: (String) -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onRequestCancelAll: () -> Unit,
    wifiOnly: Boolean = false,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    if (tasks.isEmpty()) {
        EmptyStateBlock(
            icon = Icons.Rounded.CloudDownload,
            title = "暂无进行中的下载",
            subtitle = "在曲库或在线搜索中点击下载，可在此查看实时进度与断点续传状态。",
            modifier = modifier,
        )
        return
    }

    val hasRunningOrQueued = tasks.any { it.status == DownloadStatus.DOWNLOADING || it.status == DownloadStatus.QUEUED }
    val hasPaused = tasks.any { it.status == DownloadStatus.PAUSED }

    val remaining = tasks.sumOf { (it.totalBytes - it.downloadedBytes).coerceAtLeast(0L) }
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(top = 4.dp, bottom = 10.dp),
    ) {
        if (!selectionMode) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth().height(52.dp).padding(horizontal = 20.dp),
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
                    if (hasRunningOrQueued) {
                        CloudySecondaryButton(label = "全部暂停", onClick = onPauseAll)
                    } else if (hasPaused) {
                        CloudySecondaryButton(label = "全部继续", onClick = onResumeAll)
                    }
                    PlainIconButton(
                        icon = Icons.Rounded.Close,
                        contentDescription = "全部取消",
                        onClick = onRequestCancelAll,
                        tint = c.inkMuted,
                        iconSize = 18.dp,
                    )
                }
            }
        }

        items(tasks, key = { it.id }) { task ->
            ActiveTaskCard(
                task = task,
                selectionMode = selectionMode,
                selected = task.id in selectedIds,
                onToggleSelect = { onToggleSelect(task.id) },
                onPause = { onPauseTask(task.id) },
                onResume = { onResumeTask(task.id) },
                onCancel = { onCancelTask(task.id) },
            )
        }
    }
}

/** 72dp download row (mock 21): 42dp cover, title + badge, 3dp progress, 11.5sp meta, one action. */
@Composable
private fun ActiveTaskCard(
    task: DownloadTask,
    selectionMode: Boolean,
    selected: Boolean,
    onToggleSelect: () -> Unit,
    onPause: () -> Unit,
    onResume: () -> Unit,
    onCancel: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(72.dp)
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .then(if (selectionMode) Modifier.clickable(onClick = onToggleSelect) else Modifier)
            .padding(start = 20.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        if (selectionMode) {
            Icon(
                imageVector = if (selected) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                contentDescription = null,
                tint = if (selected) c.accent else c.inkMuted,
                modifier = Modifier.size(22.dp),
            )
        }
        CoverArt(coverUri = task.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = task.title + task.artist)
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = task.title,
                    modifier = Modifier.weight(1f, fill = false),
                    fontSize = CloudyType.Body,
                    color = c.inkPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                QualityBadge(label = task.qualityBadge)
            }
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
                    else -> {
                        add(if (task.status == DownloadStatus.QUEUED) "等待中" else task.status.label)
                        if (sizeText.isNotEmpty()) add(sizeText)
                    }
                }
                if (!task.resumable) add("仅支持从头下载")
            }.joinToString(" · ")
            Text(
                text = meta,
                style = MaterialTheme.typography.labelMedium,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (!selectionMode) {
            when (task.status) {
                DownloadStatus.DOWNLOADING -> PlainIconButton(CloudyIcons.Pause, "暂停", onPause, tint = c.inkSecondary, iconSize = 18.dp)
                DownloadStatus.QUEUED -> PlainIconButton(CloudyIcons.Clock, "暂停", onPause, tint = c.inkSecondary, iconSize = 20.dp)
                DownloadStatus.PAUSED -> PlainIconButton(CloudyIcons.Play, "继续", onResume, tint = c.accent, iconSize = 18.dp)
                else -> Unit
            }
            PlainIconButton(Icons.Rounded.Close, "取消", onCancel, tint = c.inkMuted, iconSize = 16.dp, modifier = Modifier.size(36.dp))
        }
    }
}

@Composable
private fun CompletedDownloadsContent(
    tasks: List<DownloadTask>,
    selectionMode: Boolean,
    selectedIds: Set<String>,
    onToggleSelect: (String) -> Unit,
    onPlayTrack: (DownloadTask) -> Unit,
    onRequestDelete: (DownloadTask) -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    if (tasks.isEmpty()) {
        EmptyStateBlock(
            icon = Icons.Rounded.CheckCircle,
            title = "还没有已完成的下载",
            subtitle = "下载完成的无损或高品质音乐会自动加入本地曲库，支持离线播放。",
            modifier = modifier,
        )
        return
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(vertical = 8.dp),
    ) {
        items(tasks, key = { it.id }) { task ->
            val selected = task.id in selectedIds
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .clickable { if (selectionMode) onToggleSelect(task.id) else onPlayTrack(task) }
                    .padding(start = 20.dp, end = 6.dp, top = 8.dp, bottom = 8.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (selectionMode) {
                        Icon(
                            imageVector = if (selected) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                            contentDescription = null,
                            tint = if (selected) c.accent else c.inkMuted,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(10.dp))
                    }
                    CoverArt(
                        coverUri = task.coverUri,
                        size = 42.dp,
                        cornerRadius = CloudyCorners.Small,
                        seed = task.title + task.artist,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = task.title,
                            fontSize = CloudyType.Body,
                            color = c.inkPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(3.dp))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            QualityBadge(label = task.qualityBadge)
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = buildString {
                                    append(task.artist)
                                    if (task.totalBytes > 0L) {
                                        append(" · ")
                                        append(formatByteSize(task.totalBytes))
                                    }
                                },
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (task.targetDisplayPath.isNotBlank() || task.lyricsSaved) {
                            Spacer(Modifier.height(3.dp))
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                if (task.lyricsSaved) {
                                    Icon(
                                        imageVector = Icons.Rounded.Lyrics,
                                        contentDescription = "已保存歌词",
                                        tint = c.emerald,
                                        modifier = Modifier.size(12.dp),
                                    )
                                    Spacer(Modifier.width(4.dp))
                                }
                                Text(
                                    text = task.targetDisplayPath.ifBlank { task.localFileName },
                                    style = MaterialTheme.typography.labelMedium,
                                    color = c.inkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                    if (!selectionMode) {
                        IconButton(onClick = { onRequestDelete(task) }, modifier = Modifier.size(34.dp)) {
                            Icon(
                                imageVector = Icons.Rounded.DeleteOutline,
                                contentDescription = "删除",
                                tint = c.inkMuted,
                                modifier = Modifier.size(19.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun FailedDownloadsContent(
    tasks: List<DownloadTask>,
    selectionMode: Boolean,
    selectedIds: Set<String>,
    onToggleSelect: (String) -> Unit,
    onRetryTask: (String) -> Unit,
    onDeleteRecord: (String) -> Unit,
    onRetryAll: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    if (tasks.isEmpty()) {
        EmptyStateBlock(
            icon = Icons.Rounded.ErrorOutline,
            title = "没有失败任务",
            subtitle = "所有下载校验或网络中断的曲目都会归档于此，便于一键重试。",
            modifier = modifier,
        )
        return
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(vertical = 8.dp),
    ) {
        if (!selectionMode) {
            item {
                Row(
                    Modifier.fillMaxWidth().height(52.dp).padding(horizontal = 20.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("${tasks.size} 项下载失败", Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                    CloudySecondaryButton(label = "全部重试", icon = CloudyIcons.Refresh, onClick = onRetryAll)
                }
            }
        }

        items(tasks, key = { it.id }) { task ->
            val selected = task.id in selectedIds
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .then(if (selectionMode) Modifier.clickable { onToggleSelect(task.id) } else Modifier)
                    .padding(start = 20.dp, end = 6.dp, top = 8.dp, bottom = 8.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    if (selectionMode) {
                        Icon(
                            imageVector = if (selected) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                            contentDescription = null,
                            tint = if (selected) c.accent else c.inkMuted,
                            modifier = Modifier.size(22.dp),
                        )
                        Spacer(Modifier.width(10.dp))
                    }
                    CoverArt(
                        coverUri = task.coverUri,
                        size = 42.dp,
                        cornerRadius = CloudyCorners.Small,
                        seed = task.title + task.artist,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = task.title,
                            fontSize = CloudyType.Body,
                            color = c.inkPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = "下载失败 · " + task.errorMessage.ifBlank { "点按重试" },
                            style = MaterialTheme.typography.labelMedium,
                            color = c.danger,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    if (!selectionMode) {
                        IconButton(onClick = { onRetryTask(task.id) }, modifier = Modifier.size(34.dp)) {
                            Icon(
                                imageVector = Icons.Rounded.Refresh,
                                contentDescription = "重试",
                                tint = c.accent,
                                modifier = Modifier.size(19.dp),
                            )
                        }
                        IconButton(onClick = { onDeleteRecord(task.id) }, modifier = Modifier.size(34.dp)) {
                            Icon(
                                imageVector = Icons.Rounded.DeleteOutline,
                                contentDescription = "删除记录",
                                tint = c.inkMuted,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                    }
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
    onRequestClear: (CacheClearTarget) -> Unit,
    onOpenSettings: () -> Unit,
    onPickDownloadFolder: () -> Unit,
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
                    Text(
                        text = "上限 ${if (stats.maxCacheMb >= 1024) "${stats.maxCacheMb / 1024} GB" else "${stats.maxCacheMb} MB"}",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                    )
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

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    CacheLegendDot(color = c.accent, label = "封面缓存", value = formatByteSize(stats.coverCacheBytes))
                    CacheLegendDot(color = c.emerald, label = "播放与临时缓存", value = formatByteSize(stats.playbackTempCacheBytes))
                }

                HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)

                // Isolation notice
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(c.hoverVeil)
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Shield,
                        contentDescription = null,
                        tint = c.emerald,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(10.dp))
                    Text(
                        text = "安全隔离：清理缓存仅清除应用内部临时文件，绝不触碰已完成下载及您的本地原始音乐。",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
            }
        }

        // Capacity limit presets
        item {
            GlassCard(
                modifier = Modifier.fillMaxWidth(),
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Rounded.Storage, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = "缓存容量上限",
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
                        val active = stats.maxCacheMb == mb
                        val label = if (mb >= 1024) "${mb / 1024} GB" else "$mb MB"
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .height(34.dp)
                                .clip(CircleShape)
                                .background(if (active) c.accentSoft else c.hoverVeil)
                                .border(
                                    width = 1.dp,
                                    color = if (active) c.accent else c.hairline,
                                    shape = CircleShape,
                                )
                                .clickable { onSetMaxCacheMb(mb) },
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = label,
                                fontSize = CloudyType.Secondary,
                                fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                color = if (active) c.accent else c.inkPrimary,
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
                    icon = Icons.Rounded.Image,
                    title = "清理封面缓存",
                    subtitle = "当前占用 ${formatByteSize(stats.coverCacheBytes)}",
                    actionLabel = "清理",
                    onClick = { onRequestClear(CacheClearTarget.COVER) },
                )
                HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)
                CacheActionRow(
                    icon = Icons.Rounded.CleaningServices,
                    title = "清理播放与临时缓存",
                    subtitle = "当前占用 ${formatByteSize(stats.playbackTempCacheBytes)}",
                    actionLabel = "清理",
                    onClick = { onRequestClear(CacheClearTarget.PLAYBACK_TEMP) },
                )
                Spacer(Modifier.height(14.dp))
                CloudySecondaryButton(
                    label = "一键清理全部缓存",
                    icon = Icons.Rounded.CleaningServices,
                    isDanger = true,
                    enabled = stats.totalCacheBytes > 0L,
                    onClick = { onRequestClear(CacheClearTarget.ALL) },
                    modifier = Modifier.fillMaxWidth(),
                )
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
                    Icon(Icons.Rounded.FolderOpen, contentDescription = null, tint = c.accent, modifier = Modifier.size(20.dp))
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
                    IconButton(onClick = onPickDownloadFolder, modifier = Modifier.size(34.dp)) {
                        Icon(Icons.Rounded.Tune, contentDescription = "调整设置", tint = c.inkSecondary, modifier = Modifier.size(18.dp))
                    }
                }
            }
        }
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
    CloudyDialog(
        title = "下载设置",
        subtitle = "配置下载网络、音质偏好与保存目录",
        onDismissRequest = onDismiss,
        confirmLabel = "完成",
        dismissLabel = null,
        onConfirm = onDismiss,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text("仅 Wi-Fi 下载", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                Text("移动网络下将挂起并征询确认", style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
            }
            CloudySwitch(checked = settings.wifiOnly, onCheckedChange = onToggleWifiOnly)
        }

        HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("下载音质", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            DesktopSegmentedControl(
                items = listOf(
                    DownloadQuality.LOSSLESS_FIRST to "无损优先",
                    DownloadQuality.HIGH_QUALITY to "高品质",
                ),
                selected = settings.quality,
                onSelect = onSelectQuality,
            )
        }

        HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)

        Column(modifier = Modifier.fillMaxWidth()) {
            Text("下载保存目录", fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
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
                    icon = Icons.Rounded.FolderOpen,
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

@Composable
private fun BatchActionBar(
    tab: DownloadsTab,
    selectedCount: Int,
    allSelected: Boolean,
    onToggleSelectAll: () -> Unit,
    onBatchPause: () -> Unit,
    onBatchResume: () -> Unit,
    onBatchCancel: () -> Unit,
    onBatchRetry: () -> Unit,
    onBatchDeleteCompleted: () -> Unit,
    onBatchDeleteFailed: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 18.dp, vertical = 10.dp)
            .clip(CircleShape)
            .background(c.pillSurface)
            .border(1.dp, c.glassBorder, CircleShape)
            .padding(horizontal = 14.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = if (allSelected) "取消全选" else "全选 ($selectedCount)",
            fontSize = CloudyType.Control,
            fontWeight = FontWeight.SemiBold,
            color = c.accent,
            modifier = Modifier
                .clip(CircleShape)
                .clickable(onClick = onToggleSelectAll)
                .padding(horizontal = 8.dp, vertical = 6.dp),
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            when (tab) {
                DownloadsTab.ACTIVE -> {
                    CloudySecondaryButton(label = "暂停", enabled = selectedCount > 0, onClick = onBatchPause)
                    CloudySecondaryButton(label = "继续", enabled = selectedCount > 0, onClick = onBatchResume)
                    CloudyPrimaryButton(label = "取消", isDanger = true, enabled = selectedCount > 0, onClick = onBatchCancel)
                }
                DownloadsTab.COMPLETED -> {
                    CloudyPrimaryButton(label = "删除 ($selectedCount)", isDanger = true, enabled = selectedCount > 0, onClick = onBatchDeleteCompleted)
                }
                DownloadsTab.FAILED -> {
                    CloudySecondaryButton(label = "重试", enabled = selectedCount > 0, onClick = onBatchRetry)
                    CloudyPrimaryButton(label = "删记录", isDanger = true, enabled = selectedCount > 0, onClick = onBatchDeleteFailed)
                }
                DownloadsTab.CACHE -> Unit
            }
        }
    }
}

@Composable
private fun CompactPillAction(
    icon: ImageVector,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    isDanger: Boolean = false,
) {
    val c = CloudyTheme.colors
    val tint = if (isDanger) c.danger else c.inkPrimary
    Row(
        modifier = modifier
            .height(34.dp)
            .clip(CircleShape)
            .background(if (isDanger) c.dangerSoft else c.surface)
            .border(1.dp, if (isDanger) c.danger.copy(alpha = 0.24f) else c.hairline, CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(15.dp))
        Spacer(Modifier.width(5.dp))
        Text(
            text = label,
            fontSize = CloudyType.Secondary,
            fontWeight = FontWeight.SemiBold,
            color = tint,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun EmptyStateBlock(
    icon: ImageVector,
    title: String,
    subtitle: String,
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
        Spacer(Modifier.height(6.dp))
        Text(
            text = subtitle,
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkSecondary,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
    }
}
