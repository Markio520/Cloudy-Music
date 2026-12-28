package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyIcons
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
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.rounded.Backup
import com.markio520.cloudymusic.ui.icons.rounded.CloudSync
import com.markio520.cloudymusic.ui.icons.rounded.History
import com.markio520.cloudymusic.ui.icons.rounded.Restore
import com.markio520.cloudymusic.ui.icons.rounded.Sync
import com.markio520.cloudymusic.ui.icons.rounded.WarningAmber
import androidx.compose.material3.CircularProgressIndicator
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
import androidx.compose.ui.draw.clip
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
import com.markio520.cloudymusic.data.cloud.FirstConnectPreview
import com.markio520.cloudymusic.data.cloud.LocalBackupEntry
import com.markio520.cloudymusic.data.cloud.PersonalBackupSnapshot
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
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
    syncing: Boolean = false,
    onUpdateScope: (CloudSyncScopePrefs) -> Unit,
    onSyncNow: () -> Unit,
    onRestartSync: () -> Unit,
    onOpenBackupRestore: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var confirmRestart by rememberSaveable { mutableStateOf(false) }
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

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // Error & Recovery Card (C03)
        if (autoSyncStatus.hasError) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Pane))
                    .background(c.dangerSoft)
                    .border(1.dp, c.danger.copy(alpha = 0.28f), RoundedCornerShape(CloudyCorners.Pane))
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.WarningAmber,
                        contentDescription = null,
                        tint = c.dangerInk,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(
                        text = if (autoSyncStatus.isStopped) "同步已停止" else "同步暂未完成（连续失败 ${autoSyncStatus.consecutiveFailures} 次）",
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.dangerInk,
                    )
                }
                if (autoSyncStatus.lastError.isNotBlank()) {
                    Text(
                        text = autoSyncStatus.lastError,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                    )
                }
                if (autoSyncStatus.recoveryHint.isNotBlank()) {
                    Text(
                        text = autoSyncStatus.recoveryHint,
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )
                }
                SyncActionRow(leading = { modifier ->
                    Text(
                        modifier = modifier,
                        text = if (autoSyncStatus.isStopped) {
                            "处理后会继续自动同步"
                        } else if (autoSyncStatus.nextRetryAtMs > 0L) {
                            "下次自动重试：${formatSyncTimestamp(autoSyncStatus.nextRetryAtMs)}"
                        } else {
                            "等待网络恢复后重试"
                        },
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                    )
                }) { modifier ->
                    CloudyPrimaryButton(
                        modifier = modifier,
                        label = if (syncing) "同步中…" else if (autoSyncStatus.needsRestart) "重新开始同步" else "立即重试",
                        icon = Icons.Rounded.Sync,
                        enabled = !syncing,
                        onClick = { if (autoSyncStatus.needsRestart) confirmRestart = true else onSyncNow() },
                    )
                }
            }
        }

        // Auto-Sync Policy & Status Card (C03)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            SyncActionRow(leading = { modifier ->
                Row(
                    modifier = modifier,
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.CloudSync,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(
                        text = "自动同步策略",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                    )
                }
            }) { modifier ->
                if (syncing) {
                    Box(modifier, contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = c.accent,
                        )
                    }
                } else {
                    CloudySecondaryButton(
                        label = "立即同步",
                        modifier = modifier,
                        icon = Icons.Rounded.Sync,
                        onClick = onSyncNow,
                    )
                }
            }

            Spacer(Modifier.height(12.dp))

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                SyncMetricChip(
                    label = "最近同步",
                    value = if (autoSyncStatus.lastSyncAtMs > 0L) {
                        formatSyncTimestamp(autoSyncStatus.lastSyncAtMs)
                    } else {
                        "尚未同步"
                    },
                    modifier = Modifier.weight(1f),
                )
                SyncMetricChip(
                    label = "待同步变更",
                    value = "${autoSyncStatus.pendingCount} 项",
                    modifier = Modifier.weight(1f),
                )
            }

            HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp), color = c.hairline)

            SyncToggleRow(
                title = "开启自动同步",
                checked = scopePrefs.autoSyncEnabled,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(autoSyncEnabled = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "仅在 Wi-Fi 下自动同步",
                checked = scopePrefs.wifiOnlySync,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(wifiOnlySync = it)) },
            )
        }

        // Core Sync Scope Card (C01 - Default On)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text(
                text = "曲库同步",
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            Spacer(Modifier.height(12.dp))

            SyncToggleRow(
                title = "我喜欢的音乐",
                checked = scopePrefs.syncFavorites,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncFavorites = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "自建歌单",
                checked = scopePrefs.syncPlaylists,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncPlaylists = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "曲目排序",
                checked = scopePrefs.syncPlaylistOrder,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncPlaylistOrder = it)) },
            )
        }

        // Extended & Cross-Device Scope Card (C01 - Privacy-First Default Off)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text(
                text = "更多同步",
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            Spacer(Modifier.height(12.dp))

            SyncToggleRow(
                title = "最近播放历史",
                checked = scopePrefs.syncHistory,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncHistory = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "跨设备播放进度",
                checked = scopePrefs.syncProgress,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncProgress = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "播放队列",
                checked = scopePrefs.syncQueue,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncQueue = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "歌词时间轴偏移",
                checked = scopePrefs.syncLyricOffsets,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncLyricOffsets = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "可移植音源列表",
                checked = scopePrefs.syncSources,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncSources = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "外观与播放偏好",
                checked = scopePrefs.syncPreferences,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncPreferences = it)) },
            )
        }

        if (onOpenBackupRestore != null) {
            GlassCard(
                cornerRadius = CloudyCorners.Pane,
                padding = 16.dp,
                onClick = onOpenBackupRestore,
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        modifier = Modifier.weight(1f),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(38.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .background(c.accentSoft),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Backup,
                                contentDescription = null,
                                tint = c.accent,
                                modifier = Modifier.size(20.dp),
                            )
                        }
                        Column {
                            Text(
                                text = "备份与恢复",
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.inkPrimary,
                            )
                        }
                    }
                    Icon(
                        imageVector = CloudyIcons.ChevronRight,
                        contentDescription = null,
                        tint = c.inkMuted,
                    )
                }
            }
        }
    }
}

/** Songs and playlists the cloud cannot take. Everything else goes on syncing. */
@Composable
internal fun BlockedSyncCard(items: List<Pair<String, String>>) {
    val c = CloudyTheme.colors
    var open by rememberSaveable { mutableStateOf(false) }
    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 0.dp) {
        Row(
            Modifier.fillMaxWidth().clickable(onClickLabel = if (open) "收起" else "查看原因", role = Role.Button) { open = !open }
                .semantics { stateDescription = if (open) "已展开" else "已收起" }.padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Rounded.WarningAmber, contentDescription = null, tint = c.warn, modifier = Modifier.size(19.dp))
            Spacer(Modifier.width(8.dp))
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
        title = "首次连接合并预览",
        onDismissRequest = onDismiss,
        confirmLabel = "创建恢复点并合并",
        onConfirm = { onConfirm(scope) },
        dismissLabel = "暂不合并",
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // Side-by-side counts comparison
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                CompareCountBox(
                    title = "本机数据",
                    lines = listOf(
                        "收藏 ${preview.localFavoritesCount} 首",
                        "歌单 ${preview.localPlaylistsCount} 个",
                        "曲目 ${preview.localTracksCount} 首",
                    ),
                    modifier = Modifier.weight(1f),
                )
                CompareCountBox(
                    title = "云端数据",
                    lines = listOf(
                        "收藏 ${preview.cloudFavoritesCount} 首",
                        "歌单 ${preview.cloudPlaylistsCount} 个",
                        if (preview.cloudHistoryCount > 0) "历史 ${preview.cloudHistoryCount} 首" else "历史 0 首",
                    ),
                    modifier = Modifier.weight(1f),
                )
            }

            // Scope checkboxes
            Text(
                text = "同步范围",
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )

            SyncToggleRow(
                title = "收藏歌曲",
                checked = scope.syncFavorites,
                onCheckedChange = { update(scope.copy(syncFavorites = it)) },
            )
            SyncToggleRow(
                title = "自建歌单",
                checked = scope.syncPlaylists,
                onCheckedChange = { update(scope.copy(syncPlaylists = it)) },
            )
            SyncToggleRow(
                title = "歌单内排序",
                checked = scope.syncPlaylistOrder,
                onCheckedChange = { update(scope.copy(syncPlaylistOrder = it)) },
            )
            SyncToggleRow(
                title = "播放历史",
                checked = scope.syncHistory,
                onCheckedChange = { update(scope.copy(syncHistory = it)) },
            )
            SyncToggleRow(
                title = "跨设备播放进度",
                checked = scope.syncProgress,
                onCheckedChange = { update(scope.copy(syncProgress = it)) },
            )
            SyncToggleRow(
                title = "播放队列",
                checked = scope.syncQueue,
                onCheckedChange = { update(scope.copy(syncQueue = it)) },
            )
            SyncToggleRow(
                title = "歌词偏移",
                checked = scope.syncLyricOffsets,
                onCheckedChange = { update(scope.copy(syncLyricOffsets = it)) },
            )
            SyncToggleRow(
                title = "音源启停状态",
                checked = scope.syncSources,
                onCheckedChange = { update(scope.copy(syncSources = it)) },
            )
            SyncToggleRow(
                title = "外观与偏好设置",
                checked = scope.syncPreferences,
                onCheckedChange = { update(scope.copy(syncPreferences = it)) },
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

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .navigationBarsPadding(),
            contentPadding = PaddingValues(
                start = 18.dp,
                end = 18.dp,
                top = 10.dp,
                bottom = bottomContentPadding,
            ),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // Header
            item {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularIconButton(
                        icon = CloudyIcons.Back,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column {
                        Text(
                            text = "备份与恢复",
                            fontSize = 20.sp,
                            fontWeight = FontWeight.ExtraBold,
                            color = c.inkPrimary,
                        )
                    }
                }
            }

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

            // Cloud Profile Sync & New-Device Migration Guide
            item {
                GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.CloudSync,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Text(
                            text = "云端配置",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                    }
                    Spacer(Modifier.height(14.dp))
                    SyncActionRow(
                        equalButtons = true,
                        leading = { modifier ->
                            CloudySecondaryButton(
                                label = "同步配置到云端",
                                icon = Icons.Rounded.Sync,
                                enabled = cloudConnected && !busy,
                                onClick = onSyncCloudProfileNow,
                                modifier = modifier,
                            )
                        },
                    ) { modifier ->
                        CloudyPrimaryButton(
                            label = "预览云端恢复",
                            icon = Icons.Rounded.Restore,
                            enabled = cloudConnected && !busy,
                            onClick = onPreviewCloudRestore,
                            modifier = modifier,
                        )
                    }

                    if (cloudRestorePreview != null) {
                        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)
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

            if (preMergeCopies.isNotEmpty()) {
                item {
                    Text("本次连接合并前的曲目清单", color = c.inkPrimary, fontWeight = FontWeight.Bold)
                }
                items(preMergeCopies, key = { it.id }) { copy ->
                    GlassCard(cornerRadius = CloudyCorners.Card, padding = 14.dp) {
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

            // Local Backups Header + Create Action
            item {
                SyncActionRow(leading = { modifier ->
                    Column(modifier) {
                        Text(
                            text = "本地备份与恢复点",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "共 ${localBackups.size} 份本地备份",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                }) { modifier ->
                    CloudyPrimaryButton(
                        label = "立即备份",
                        icon = Icons.Rounded.Backup,
                        enabled = !busy,
                        onClick = onCreateLocalBackup,
                        modifier = modifier,
                    )
                }
            }

            if (localBackups.isEmpty()) {
                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 20.dp) {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.History,
                                contentDescription = null,
                                tint = c.inkMuted,
                                modifier = Modifier.size(28.dp),
                            )
                            Text(
                                text = "暂无本地备份",
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.inkPrimary,
                            )
                        }
                    }
                }
            } else {
                items(localBackups, key = { it.filePath }) { entry ->
                    GlassCard(
                        cornerRadius = CloudyCorners.Card,
                        padding = 14.dp,
                        modifier = Modifier.clip(RoundedCornerShape(CloudyCorners.Card))
                            .clickable(enabled = !busy, role = Role.Button) { onSelectLocalBackup(entry) },
                    ) {
                        SyncActionRow(leading = { modifier ->
                            Column(modifier) {
                                Text(
                                    text = "${entry.label} · v${entry.schemaVersion}",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = "${formatSyncTimestamp(entry.createdAtMs)} · ${formatBytes(entry.sizeBytes)}",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    modifier = Modifier.padding(top = 2.dp),
                                )
                            }
                        }) { modifier ->
                            CloudySecondaryButton(
                                label = "预览恢复",
                                enabled = !busy,
                                modifier = modifier,
                                onClick = null,
                            )
                        }
                    }
                }
            }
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
                        selectedBackupPreview.library?.let { "收藏 ${selectedBackupPreview.favoritesCount} 首 · 歌单 ${selectedBackupPreview.playlistsCount} 个" },
                        "可移植音源 ${selectedBackupPreview.portableSources.size} 个",
                    ).joinToString(" · "),
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
                HorizontalDivider(color = c.hairline)
                if (available.restoreLibrary) SyncToggleRow(
                    title = "收藏与歌单",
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
            .toggleable(value = checked, enabled = enabled, role = Role.Switch, onValueChange = onCheckedChange)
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
private fun SyncMetricChip(
    label: String,
    value: String,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(c.hoverVeil)
            .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card))
            .padding(horizontal = 12.dp, vertical = 10.dp),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            color = c.inkMuted,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = value,
            fontSize = 13.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun CompareCountBox(
    title: String,
    lines: List<String>,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(c.hoverVeil)
            .border(1.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text(
            text = title,
            fontSize = 13.sp,
            fontWeight = FontWeight.Bold,
            color = c.inkPrimary,
        )
        for (line in lines) {
            Text(
                text = line,
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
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
