package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.GroupSwitchRow
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.theme.CloudyType
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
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
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.core.CloudRestorePreview
import com.markio520.cloudymusic.data.cloud.AutoSyncStatus
import com.markio520.cloudymusic.data.cloud.BackupRestoreScope
import com.markio520.cloudymusic.data.cloud.CloudSyncScopePrefs
import com.markio520.cloudymusic.data.cloud.CloudSyncCoordinator
import com.markio520.cloudymusic.data.cloud.FirstConnectPreview
import com.markio520.cloudymusic.data.cloud.LocalBackupEntry
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.withSwitchFeedback
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

// =============================================================================
// C01 / C03: Sync Scope & Auto-Sync Status Section
// =============================================================================

@Composable
fun CloudSyncScopeAndAutoSection(
    scopePrefs: CloudSyncScopePrefs,
    autoSyncStatus: AutoSyncStatus,
    modifier: Modifier = Modifier,
    onUpdateScope: (CloudSyncScopePrefs) -> Unit,
    onOpenScope: () -> Unit,
    onOpenBackupRestore: (() -> Unit)? = null,
) {
    val enabled = listOf(
        scopePrefs.syncFavorites, scopePrefs.syncPlaylists, scopePrefs.syncPlaylistOrder,
        scopePrefs.syncHistory, scopePrefs.syncProgress, scopePrefs.syncQueue,
        scopePrefs.syncLyricOffsets, scopePrefs.syncSources, scopePrefs.syncPreferences,
    ).count { it }
    Column(modifier.fillMaxWidth()) {
        Text(
            "同步", Modifier.padding(start = 16.dp, bottom = 6.dp),
            fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = CloudyTheme.colors.inkSecondary,
        )
        GroupCard(horizontalMargin = 0.dp) {
            GroupSwitchRow(
                title = "自动同步",
                subtitle = "待同步 ${autoSyncStatus.pendingCount} 项",
                checked = scopePrefs.autoSyncEnabled,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(autoSyncEnabled = it)) },
            )
            GroupSwitchRow(
                title = "仅在 Wi-Fi 下",
                checked = scopePrefs.wifiOnlySync,
                divider = true,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(wifiOnlySync = it)) },
            )
            GroupRow("同步内容", value = "已选 $enabled 项", onClick = onOpenScope, divider = true)
            if (onOpenBackupRestore != null) {
                GroupRow("备份与恢复", onClick = onOpenBackupRestore, divider = true)
            }
        }
    }
}

/** The failed sync as a row of 待处理; tapping it shows what to do about it. */
@Composable
internal fun SyncErrorRow(
    status: AutoSyncStatus,
    syncing: Boolean,
    onSyncNow: () -> Unit,
    onRestartSync: () -> Unit,
) {
    val c = CloudyTheme.colors
    var confirmRestart by rememberSaveable { mutableStateOf(false) }
    var open by rememberSaveable { mutableStateOf(false) }
    if (confirmRestart) {
        CloudyDialog(
            title = "重新开始同步？",
            subtitle = "合并本机和云端的歌曲与歌单，两边都不会删除。",
            onDismissRequest = { confirmRestart = false },
            confirmLabel = "重新开始",
            onConfirm = {
                confirmRestart = false
                onRestartSync()
            },
        ) {}
    }
    val next = when {
        status.isStopped -> "处理后会继续自动同步"
        status.nextRetryAtMs > 0L -> "${formatSyncTimestamp(status.nextRetryAtMs)} 再试"
        else -> "等待网络恢复后重试"
    }
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        SyncActionRow(leading = { modifier ->
            Row(
                modifier.heightIn(min = 48.dp)
                    .clickable(onClickLabel = if (open) "收起" else "查看处理建议", role = Role.Button) { open = !open }
                    .semantics { stateDescription = if (open) "已展开" else "已收起" },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Icon(CloudyIcons.Warning, contentDescription = null, tint = c.dangerInk, modifier = Modifier.size(20.dp))
                Column(Modifier.weight(1f)) {
                    Text(
                        if (status.isStopped) "同步已停止" else "同步失败 ${status.consecutiveFailures} 次",
                        style = MaterialTheme.typography.titleMedium, color = c.inkPrimary,
                    )
                    Text(
                        listOf(status.lastError, next).filter { it.isNotBlank() }.joinToString(" · "),
                        style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary,
                    )
                }
            }
        }) { modifier ->
            CloudySecondaryButton(
                modifier = modifier,
                label = if (syncing) "同步中…" else if (status.needsRestart) "重新开始同步" else "重试",
                enabled = !syncing,
                onClick = { if (status.needsRestart) confirmRestart = true else onSyncNow() },
            )
        }
        if (open && status.recoveryHint.isNotBlank()) {
            Text(status.recoveryHint, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
        }
    }
}

@Composable
internal fun CloudPage(
    title: String,
    onBack: () -> Unit,
    actions: @Composable RowScope.() -> Unit = {},
    content: @Composable () -> Unit,
) {
    Box(Modifier.fillMaxSize().background(CloudyTheme.colors.background)) {
        TopMistWash()
        Column(Modifier.fillMaxSize().statusBarsPadding().sideInsets().navigationBarsPadding()) {
            PageTopBar(onBack, actions = actions)
            PageTitle(title, modifier = Modifier.padding(bottom = 14.dp))
            content()
        }
    }
}

/** The page's one action, kept in the top bar so it stays put while the list scrolls. 38dp pill, 48dp to touch. */
@Composable
internal fun CloudTopAction(label: String, enabled: Boolean, onClick: () -> Unit, icon: ImageVector? = null) {
    val c = CloudyTheme.colors
    Box(
        Modifier.padding(end = 8.dp).heightIn(min = 48.dp).clip(CircleShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Row(
            Modifier.alpha(if (enabled) 1f else 0.5f).clip(CircleShape).background(c.accentSoft)
                .heightIn(min = 38.dp).padding(horizontal = 20.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (icon != null) Icon(icon, contentDescription = null, tint = c.accentInk, modifier = Modifier.size(16.dp))
            Text(label, color = c.accentInk, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, maxLines = 1)
        }
    }
}

@Composable
internal fun CloudSyncContentScreen(
    scopePrefs: CloudSyncScopePrefs,
    onUpdateScope: (CloudSyncScopePrefs) -> Unit,
    bottomContentPadding: Dp,
    onBack: () -> Unit,
) {
    CloudPage("同步内容", onBack) {
        Column(
            Modifier.fillMaxSize().verticalScroll(rememberScrollState())
                .padding(start = 20.dp, end = 20.dp, bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Column {
                SyncGroupTitle("曲库同步")
                GroupCard(horizontalMargin = 0.dp) {
                GroupSwitchRow("我喜欢的音乐", scopePrefs.syncFavorites, { onUpdateScope(scopePrefs.copy(syncFavorites = it)) })
                GroupSwitchRow("自建歌单", scopePrefs.syncPlaylists, { onUpdateScope(scopePrefs.copy(syncPlaylists = it)) }, divider = true)
                GroupSwitchRow("曲目排序", scopePrefs.syncPlaylistOrder, { onUpdateScope(scopePrefs.copy(syncPlaylistOrder = it)) }, divider = true)
                }
            }
            Column {
                SyncGroupTitle("更多同步")
                GroupCard(horizontalMargin = 0.dp) {
                GroupSwitchRow("最近播放历史", scopePrefs.syncHistory, { onUpdateScope(scopePrefs.copy(syncHistory = it)) })
                GroupSwitchRow("跨设备播放进度", scopePrefs.syncProgress, { onUpdateScope(scopePrefs.copy(syncProgress = it)) }, divider = true)
                GroupSwitchRow("播放队列", scopePrefs.syncQueue, { onUpdateScope(scopePrefs.copy(syncQueue = it)) }, divider = true)
                GroupSwitchRow("歌词时间轴偏移", scopePrefs.syncLyricOffsets, { onUpdateScope(scopePrefs.copy(syncLyricOffsets = it)) }, divider = true)
                GroupSwitchRow("可移植音源列表", scopePrefs.syncSources, { onUpdateScope(scopePrefs.copy(syncSources = it)) }, divider = true)
                GroupSwitchRow("外观与播放偏好", scopePrefs.syncPreferences, { onUpdateScope(scopePrefs.copy(syncPreferences = it)) }, divider = true)
                }
            }
        }
    }
}

@Composable
private fun SyncGroupTitle(text: String) {
    Text(
        text, Modifier.padding(start = 16.dp, bottom = 6.dp),
        fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = CloudyTheme.colors.inkSecondary,
    )
}

/** Songs and playlists the cloud cannot take. Everything else goes on syncing. */
@Composable
internal fun BlockedSyncCard(items: List<Pair<String, String>>) {
    val c = CloudyTheme.colors
    var open by rememberSaveable { mutableStateOf(false) }
    Column {
        Row(
            Modifier.fillMaxWidth().clickable(onClickLabel = if (open) "收起" else "查看原因", role = Role.Button) { open = !open }
                .semantics { stateDescription = if (open) "已展开" else "已收起" }.padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(CloudyIcons.Warning, contentDescription = null, tint = c.warn, modifier = Modifier.size(19.dp))
            Spacer(Modifier.width(12.dp))
            Text("${items.size} 项无法同步", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
            Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.rotate(if (open) 90f else 0f))
        }
        if (open) {
            for ((title, reason) in items.take(MAX_BLOCKED_SHOWN)) {
                Column(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}.padding(start = 16.dp, end = 16.dp, bottom = 12.dp)) {
                    Text(title, style = MaterialTheme.typography.bodyLarge, color = c.inkPrimary)
                    Text(reason, style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary)
                }
            }
            if (items.size > MAX_BLOCKED_SHOWN) {
                Text("另有 ${items.size - MAX_BLOCKED_SHOWN} 项", Modifier.padding(start = 16.dp, bottom = 16.dp),
                    style = MaterialTheme.typography.bodyMedium, color = c.inkMuted)
            }
        }
    }
}

private const val MAX_BLOCKED_SHOWN = 50

// =============================================================================
// C02: First-Connect Merge Preview Dialog
// =============================================================================

@Composable
fun FirstConnectMergePreviewDialog(
    preview: FirstConnectPreview,
    onUpdateScope: (CloudSyncScopePrefs) -> Unit,
    onConfirm: (CloudSyncScopePrefs) -> Unit,
    onDismiss: () -> Unit,
) {
    val c = CloudyTheme.colors
    var scope by remember(preview) { mutableStateOf(preview.selectedScope) }

    fun update(next: CloudSyncScopePrefs) {
        scope = next
        onUpdateScope(next)
    }

    CloudyDialog(
        title = "首次同步",
        subtitle = "合并前会自动创建本机恢复点。",
        onDismissRequest = onDismiss,
        confirmLabel = "创建恢复点并合并",
        onConfirm = { onConfirm(scope) },
        dismissLabel = "暂不合并",
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Column(
                Modifier.fillMaxWidth().background(c.segTrack, RoundedCornerShape(14.dp)).padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                SyncCounts("", "本机", "私人云")
                SyncCounts("喜欢的歌曲", "${preview.localFavoritesCount} 首", "${preview.cloudFavoritesCount} 首")
                SyncCounts("自建歌单", "${preview.localPlaylistsCount} 个", "${preview.cloudPlaylistsCount} 个")
            }
            Text("同步范围", color = c.inkSecondary, fontSize = CloudyType.Secondary)
            @OptIn(ExperimentalLayoutApi::class)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                // Same names as the 同步内容 page.
                ScopeChip("我喜欢的音乐", scope.syncFavorites) { update(scope.copy(syncFavorites = it)) }
                ScopeChip("自建歌单", scope.syncPlaylists) { update(scope.copy(syncPlaylists = it)) }
                ScopeChip("曲目排序", scope.syncPlaylistOrder) { update(scope.copy(syncPlaylistOrder = it)) }
                ScopeChip("最近播放历史", scope.syncHistory) { update(scope.copy(syncHistory = it)) }
                ScopeChip("跨设备播放进度", scope.syncProgress) { update(scope.copy(syncProgress = it)) }
                ScopeChip("播放队列", scope.syncQueue) { update(scope.copy(syncQueue = it)) }
                ScopeChip("歌词时间轴偏移", scope.syncLyricOffsets) { update(scope.copy(syncLyricOffsets = it)) }
                ScopeChip("可移植音源列表", scope.syncSources) { update(scope.copy(syncSources = it)) }
                ScopeChip("外观与播放偏好", scope.syncPreferences) { update(scope.copy(syncPreferences = it)) }
            }
            Text("本机曲目 ${preview.localTracksCount} 首 · 云端历史 ${preview.cloudHistoryCount} 首",
                color = c.inkSecondary, fontSize = CloudyType.Secondary)
        }
    }
}

/** A multi-select tag: 40dp to touch, a check when chosen. */
@Composable
private fun ScopeChip(label: String, checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    val c = CloudyTheme.colors
    Box(
        Modifier.toggleable(checked, role = Role.Checkbox, onValueChange = withSwitchFeedback(onCheckedChange))
            .heightIn(min = 44.dp),
        contentAlignment = Alignment.Center,
    ) {
        Row(
            Modifier.clip(CircleShape).background(if (checked) c.accentSoft else c.segTrack)
                .heightIn(min = 36.dp).padding(horizontal = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (checked) Icon(CloudyIcons.Check, contentDescription = null, tint = c.accentInk, modifier = Modifier.size(14.dp))
            Text(
                label, fontSize = CloudyType.Value, color = if (checked) c.accentInk else c.inkPrimary,
                fontWeight = if (checked) FontWeight.SemiBold else FontWeight.Normal,
            )
        }
    }
}

// =============================================================================
// C06: Personal Backup & Restore Screen
// =============================================================================

@Composable
fun CloudBackupRestoreScreen(
    cloudConnected: Boolean,
    cloudRestorePreview: CloudRestorePreview? = null,
    localBackups: List<LocalBackupEntry>,
    preMergeCopies: List<com.markio520.cloudymusic.data.cloud.ConflictCopyRecord>,
    onRestorePreMerge: (com.markio520.cloudymusic.data.cloud.ConflictCopyRecord) -> Unit,
    selectedBackupEntry: LocalBackupEntry? = null,
    selectedBackupPreview: PersonalBackupSnapshot? = null,
    busy: Boolean = false,
    statusMessage: String? = null,
    onBack: () -> Unit,
    onCreateLocalBackup: () -> Unit,
    onSyncCloudProfileNow: () -> Unit,
    onPreviewCloudRestore: () -> Unit,
    onSelectLocalBackup: (LocalBackupEntry) -> Unit,
    onConfirmRestoreLocal: (LocalBackupEntry, BackupRestoreScope) -> Unit,
    onConfirmRestoreCloud: (BackupRestoreScope) -> Unit,
    onImportBackup: () -> Unit = {},
    onExportBackup: (LocalBackupEntry) -> Unit = {},
    onDeleteBackup: (LocalBackupEntry) -> Unit = {},
    onDismissPreview: () -> Unit = {},
    bottomContentPadding: Dp = 32.dp,
) {
    val c = CloudyTheme.colors
    val listState = rememberLazyListState()
    LaunchedEffect(statusMessage) {
        if (!statusMessage.isNullOrBlank() && selectedBackupPreview == null) listState.scrollToItem(0)
    }
    val profile = cloudRestorePreview?.takeUnless { it.profileFailed }?.profile
    val hasPreferences = profile?.preferences != null
    val sourceCount = profile?.sources?.size ?: 0
    var cloudScope by remember(cloudRestorePreview) {
        mutableStateOf(BackupRestoreScope(
            restorePreferences = hasPreferences, restoreSources = sourceCount > 0,
            restoreSyncScope = false, restoreLibrary = false,
        ))
    }
    var deleting by remember { mutableStateOf<LocalBackupEntry?>(null) }
    var menu by remember { mutableStateOf<LocalBackupEntry?>(null) }

    CloudPage(
        "备份与恢复", onBack,
        actions = { CloudTopAction("立即备份", enabled = !busy, onClick = onCreateLocalBackup, icon = CloudyIcons.Add) },
    ) {
        LazyColumn(
            state = listState,
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {

            if (!statusMessage.isNullOrBlank() && selectedBackupPreview == null) {
                item {
                    Text(
                        text = statusMessage,
                        modifier = Modifier.fillMaxWidth()
                            .background(c.accentSoft, RoundedCornerShape(CloudyCorners.Card))
                            .padding(horizontal = 14.dp, vertical = 10.dp)
                            .semantics { liveRegion = LiveRegionMode.Polite },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                }
            }

            item {
                Column {
                    SyncGroupTitle("本地备份 ${localBackups.size} / ${CloudSyncCoordinator.LOCAL_BACKUP_LIMIT}")
                    if (localBackups.isEmpty()) EmptyStateView("暂无本地备份", icon = CloudyIcons.Clock)
                    GroupCard(horizontalMargin = 0.dp) {
                        localBackups.forEachIndexed { index, entry ->
                            GroupRow(
                                title = "${entry.label} · v${entry.schemaVersion}",
                                subtitle = "${formatSyncTimestamp(entry.createdAtMs)} · ${formatBytes(entry.sizeBytes)}",
                                divider = index > 0,
                                enabled = !busy,
                                chevron = false,
                                onClick = { onSelectLocalBackup(entry) },
                                leading = { Icon(CloudyIcons.Clock, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(20.dp)) },
                                trailing = {
                                    PlainIconButton(CloudyIcons.More, "${entry.label}的更多操作", { if (!busy) menu = entry })
                                },
                            )
                        }
                        GroupRow("导入 JSON", divider = localBackups.isNotEmpty(), enabled = !busy, onClick = onImportBackup)
                    }
                }
            }

            item {
                Column {
                    SyncGroupTitle("云端配置")
                    GroupCard(horizontalMargin = 0.dp) {
                        GroupRow(
                            title = "同步配置到云端", enabled = cloudConnected && !busy, chevron = false,
                            onClick = onSyncCloudProfileNow,
                            trailing = { Icon(CloudyIcons.Refresh, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(18.dp)) },
                        )
                        GroupRow("预览云端恢复", divider = true, enabled = cloudConnected && !busy, onClick = onPreviewCloudRestore)
                    if (cloudRestorePreview != null) {
                        HorizontalDivider(color = c.hairline)
                        Column(Modifier.padding(16.dp)) {
                        val available = hasPreferences || sourceCount > 0
                        val canChoose = cloudConnected && !busy
                        Text(
                            text = "云端可恢复内容预览",
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = when {
                                !cloudConnected -> "已断开私人云，请重新连接后预览"
                                cloudRestorePreview.profileFailed -> "读取配置失败，请重新预览"
                                !available -> "云端暂无可恢复的配置"
                                else -> "曲库：${cloudRestorePreview.library.ifBlank { "默认" }}"
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            modifier = Modifier.padding(top = 4.dp, bottom = 8.dp),
                        )
                        if (available) {
                            SyncToggleRow(
                                title = "恢复外观与播放偏好",
                                subtitle = if (hasPreferences) "" else "云端没有这项配置",
                                checked = cloudScope.restorePreferences,
                                enabled = canChoose && hasPreferences,
                                onCheckedChange = { cloudScope = cloudScope.copy(restorePreferences = it) },
                            )
                            SyncToggleRow(
                                title = "恢复可移植音源清单",
                                subtitle = if (sourceCount > 0) "共 ${sourceCount} 个，仅恢复本机匹配的音源" else "云端没有音源记录",
                                checked = cloudScope.restoreSources,
                                enabled = canChoose && sourceCount > 0,
                                onCheckedChange = { cloudScope = cloudScope.copy(restoreSources = it) },
                            )
                            Spacer(Modifier.height(12.dp))
                        }
                        CloudyPrimaryButton(
                            label = "从云端恢复",
                            enabled = canChoose && cloudScope.hasAnySelected(),
                            onClick = { onConfirmRestoreCloud(cloudScope) },
                            modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                        )
                        }
                    }
                    }
                }
            }

            if (preMergeCopies.isNotEmpty()) {
                item {
                    Column {
                        SyncGroupTitle("本次连接合并前的曲目清单")
                        GroupCard(horizontalMargin = 0.dp) {
                            preMergeCopies.forEachIndexed { index, copy ->
                                if (index > 0) HorizontalDivider(Modifier.padding(start = 16.dp), thickness = 0.5.dp, color = c.hairline)
                                Box(Modifier.padding(horizontal = 16.dp, vertical = 10.dp)) {
                                    SyncActionRow(leading = { modifier ->
                                        Text(
                                            text = copy.title.ifBlank { "合并前的歌单" },
                                            modifier = modifier,
                                            style = MaterialTheme.typography.titleMedium,
                                            color = c.inkPrimary,
                                        )
                                    }) { modifier ->
                                        CloudySecondaryButton(
                                            label = "恢复为新歌单",
                                            enabled = !busy,
                                            modifier = modifier,
                                            onClick = { onRestorePreMerge(copy) },
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    menu?.let { entry ->
        CloudyMenuSheet(
            expanded = true, onDismissRequest = { menu = null }, title = "${entry.label} · v${entry.schemaVersion}",
            subtitle = "${formatSyncTimestamp(entry.createdAtMs)} · ${formatBytes(entry.sizeBytes)}",
        ) {
            CloudyMenuItem("导出备份", CloudyIcons.Share, onClick = { menu = null; onExportBackup(entry) })
            CloudyMenuItem("删除…", CloudyIcons.Trash, isDanger = true, onClick = { menu = null; deleting = entry })
        }
    }

    deleting?.let { entry ->
        CloudyDialog(
            title = "删除这份备份？",
            subtitle = "${entry.label} · ${formatSyncTimestamp(entry.createdAtMs)}",
            onDismissRequest = { deleting = null },
            confirmLabel = "删除",
            confirmEnabled = !busy,
            isDanger = true,
            onConfirm = {
                deleting = null
                onDeleteBackup(entry)
            },
        ) {
            Text("删除后无法撤销。当前曲库和已导出的文件会保留。", Modifier.verticalScroll(rememberScrollState()), fontSize = CloudyType.Secondary, lineHeight = 19.sp, color = c.inkSecondary)
        }
    }

    // Local Backup Restore Preview Dialog
    if (selectedBackupEntry != null && selectedBackupPreview != null) {
        val available = remember(selectedBackupPreview) { BackupRestoreScope().availableIn(selectedBackupPreview) }
        // Keep the requested options for the existing callback. Only actual contents can enable a restore.
        var localScope by remember(selectedBackupEntry, selectedBackupPreview) {
            mutableStateOf(BackupRestoreScope(restoreLibrary = available.restoreLibrary))
        }
        val scroll = rememberScrollState()
        LaunchedEffect(statusMessage) { if (!statusMessage.isNullOrBlank()) scroll.scrollTo(0) }
        val prefs = selectedBackupPreview.preferences
        val theme = ThemePreference.entries.firstOrNull { it.name.equals(prefs.appearance, true) }?.label ?: "未知"
        val material = SurfaceMaterial.fromStorage(prefs.surfaceMaterial).label
        CloudyDialog(
            title = "恢复前预览",
            subtitle = "${selectedBackupEntry.label} · ${formatSyncTimestamp(selectedBackupPreview.createdAtMs)}",
            onDismissRequest = { if (!busy) onDismissPreview() },
            canDismiss = { !busy },
            confirmLabel = "保存当前状态并恢复",
            confirmEnabled = !busy && localScope.availableIn(selectedBackupPreview).hasAnySelected(),
            onConfirm = { onConfirmRestoreLocal(selectedBackupEntry, localScope) },
            dismissLabel = if (busy) null else "取消",
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(scroll),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (busy) {
                    Text(
                        "正在保存恢复点并恢复所选内容…",
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                } else if (!statusMessage.isNullOrBlank()) {
                    Text(
                        text = statusMessage,
                        modifier = Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite }
                            .background(c.dangerSoft, RoundedCornerShape(12.dp)).padding(10.dp),
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                }
                Text(
                    text = listOfNotNull(
                        selectedBackupPreview.library?.let { "喜欢 ${selectedBackupPreview.favoritesCount} 首 · 歌单 ${selectedBackupPreview.playlistsCount} 个" },
                        "可移植音源 ${selectedBackupPreview.portableSources.size} 个",
                    ).joinToString(" · "),
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
                HorizontalDivider(color = c.hairline)
                if (available.restoreLibrary) SyncToggleRow(
                    title = "喜欢与歌单",
                    subtitle = "补回缺少的，现有的保留",
                    enabled = !busy,
                    checked = localScope.restoreLibrary,
                    onCheckedChange = { localScope = localScope.copy(restoreLibrary = it) },
                )
                SyncToggleRow(
                    title = "外观与播放偏好",
                    subtitle = "主题：$theme · 材质：$material",
                    enabled = !busy,
                    checked = localScope.restorePreferences,
                    onCheckedChange = { localScope = localScope.copy(restorePreferences = it) },
                )
                SyncToggleRow(
                    title = "同步范围配置",
                    enabled = !busy,
                    checked = localScope.restoreSyncScope,
                    onCheckedChange = { localScope = localScope.copy(restoreSyncScope = it) },
                )
                SyncToggleRow(
                    title = "可移植音源列表",
                    subtitle = if (available.restoreSources) "仅恢复本机匹配的音源" else "这份备份没有音源记录",
                    enabled = !busy && available.restoreSources,
                    checked = available.restoreSources && localScope.restoreSources,
                    onCheckedChange = { localScope = localScope.copy(restoreSources = it) },
                )
            }
        }
    }
}

// =============================================================================
// Private UI Helpers
// =============================================================================

/** Use the card's actual content width, including the user's text scale and the fixed icon/padding. */
@Composable
internal fun SyncActionRow(
    equalButtons: Boolean = false,
    leading: @Composable (Modifier) -> Unit,
    action: @Composable (Modifier) -> Unit,
) {
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val minInline = with(LocalDensity.current) {
            // Convert actual type sizes, not one large sp value (font scaling is nonlinear on Android 14+).
            if (equalButtons) 116.dp + 14.sp.toDp() * 14.5f else 80.dp + 14.sp.toDp() * 13.5f
        }
        val button = Modifier.heightIn(min = 48.dp)
        if (maxWidth < minInline) {
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                leading(if (equalButtons) button.fillMaxWidth() else Modifier.fillMaxWidth())
                action(button.fillMaxWidth())
            }
        } else {
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
                leading(if (equalButtons) button.weight(1f) else Modifier.weight(1f))
                action(if (equalButtons) button.weight(1f) else button)
            }
        }
    }
}

@Composable
private fun SyncToggleRow(
    title: String,
    subtitle: String = "",
    checked: Boolean,
    enabled: Boolean = true,
    onCheckedChange: (Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)
            .toggleable(value = checked, enabled = enabled, role = Role.Switch, onValueChange = withSwitchFeedback(onCheckedChange))
            .padding(vertical = 4.dp),
        verticalArrangement = Arrangement.Center,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                text = title,
                modifier = Modifier.weight(1f).padding(end = 12.dp),
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = if (enabled) c.inkPrimary else c.inkSecondary,
            )
            CloudySwitch(checked = checked, onCheckedChange = null)
        }
        if (subtitle.isNotBlank()) {
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                modifier = Modifier.padding(top = 2.dp),
            )
        }
    }
}

@Composable
private fun SyncCounts(label: String, local: String, remote: String) {
    val c = CloudyTheme.colors
    val color = if (label.isEmpty()) c.inkSecondary else c.inkPrimary
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(label, color = color, fontSize = 14.sp, modifier = Modifier.weight(1.25f))
        for (count in listOf(local, remote)) {
            Text(count, color = color, fontSize = 14.sp, modifier = Modifier.weight(1f),
                textAlign = androidx.compose.ui.text.style.TextAlign.End)
        }
    }
}

private fun formatSyncTimestamp(epochMs: Long): String {
    if (epochMs <= 0L) return "未知"
    val fmt = SimpleDateFormat("MM-dd HH:mm", Locale.getDefault())
    return fmt.format(Date(epochMs))
}

private fun formatDurationMs(durationMs: Long): String {
    val totalSec = (durationMs.coerceAtLeast(0L) / 1000L).toInt()
    val min = totalSec / 60
    val sec = totalSec % 60
    return String.format(Locale.US, "%02d:%02d", min, sec)
}

private fun formatBytes(bytes: Long): String {
    if (bytes < 1024L) return "${bytes}B"
    val kb = bytes / 1024.0
    if (kb < 1024.0) return String.format(Locale.US, "%.1f KB", kb)
    return String.format(Locale.US, "%.2f MB", kb / 1024.0)
}
