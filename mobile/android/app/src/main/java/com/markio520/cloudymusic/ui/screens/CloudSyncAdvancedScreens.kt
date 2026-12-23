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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Backup
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudDone
import androidx.compose.material.icons.rounded.CloudSync
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Restore
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material.icons.rounded.WarningAmber
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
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
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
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
    syncing: Boolean = false,
    onUpdateScope: (CloudSyncScopePrefs) -> Unit,
    onSyncNow: () -> Unit,
    onOpenBackupRestore: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors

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
                        tint = c.danger,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(
                        text = "同步暂未完成（连续失败 ${autoSyncStatus.consecutiveFailures} 次）",
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.danger,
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
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (autoSyncStatus.nextRetryAtMs > 0L) {
                            "下次自动重试：${formatSyncTimestamp(autoSyncStatus.nextRetryAtMs)}"
                        } else {
                            "等待网络恢复后重试"
                        },
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                    )
                    CloudyPrimaryButton(
                        label = if (syncing) "同步中…" else "立即重试",
                        icon = Icons.Rounded.Sync,
                        enabled = !syncing,
                        onClick = onSyncNow,
                    )
                }
            }
        }

        // Auto-Sync Policy & Status Card (C03)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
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
                        text = "自动同步策略",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                    )
                }
                if (syncing) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(16.dp),
                        strokeWidth = 2.dp,
                        color = c.accent,
                    )
                } else {
                    CloudySecondaryButton(
                        label = "立即同步",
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
                subtitle = "变更将延迟合并提交，网络恢复或回到前台时自动补同步",
                checked = scopePrefs.autoSyncEnabled,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(autoSyncEnabled = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "仅在 Wi-Fi 下自动同步",
                subtitle = "移动网络下暂缓自动同步，节省流量",
                checked = scopePrefs.wifiOnlySync,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(wifiOnlySync = it)) },
            )
        }

        // Core Sync Scope Card (C01 - Default On)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text(
                text = "核心曲库同步（默认开启）",
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            Text(
                text = "仅同步歌单与收藏元数据，不上传任何本地音频文件或绝对路径",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                modifier = Modifier.padding(top = 2.dp, bottom = 12.dp),
            )

            SyncToggleRow(
                title = "我喜欢的音乐",
                subtitle = "跨设备双向同步收藏列表",
                checked = scopePrefs.syncFavorites,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncFavorites = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "自建歌单",
                subtitle = "同步歌单名称与曲目增删",
                checked = scopePrefs.syncPlaylists,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncPlaylists = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "歌单内曲目排序",
                subtitle = "保留你在各设备调整的歌曲顺序",
                checked = scopePrefs.syncPlaylistOrder,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncPlaylistOrder = it)) },
            )
        }

        // Extended & Cross-Device Scope Card (C01 - Privacy-First Default Off)
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text(
                text = "扩展与跨设备同步（按需开启）",
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )
            Text(
                text = "为保护隐私，以下非必要项目默认关闭，可按需单独启用",
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
                modifier = Modifier.padding(top = 2.dp, bottom = 12.dp),
            )

            SyncToggleRow(
                title = "最近播放历史",
                subtitle = "在多设备间同步最近收听记录",
                checked = scopePrefs.syncHistory,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncHistory = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "跨设备播放进度",
                subtitle = "提供接续播放卡片，绝不自动唤醒或抢占当前播放",
                checked = scopePrefs.syncProgress,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncProgress = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "播放队列",
                subtitle = "同步当前待播列表用于跨设备接续",
                checked = scopePrefs.syncQueue,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncQueue = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "歌词时间轴偏移",
                subtitle = "同步单曲手动校准后的歌词提前/延后偏移",
                checked = scopePrefs.syncLyricOffsets,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncLyricOffsets = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "可移植音源列表",
                subtitle = "仅同步已签名音源 ID 与指纹，不包含任何凭据或脚本",
                checked = scopePrefs.syncSources,
                onCheckedChange = { onUpdateScope(scopePrefs.copy(syncSources = it)) },
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp), color = c.hairline)
            SyncToggleRow(
                title = "外观与播放偏好",
                subtitle = "同步深浅色与歌词翻译偏好",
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
                                text = "个人备份与换机恢复",
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = c.inkPrimary,
                            )
                            Text(
                                text = "管理本地恢复点与云端配置备份",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                        }
                    }
                    Icon(
                        imageVector = Icons.Rounded.ChevronRight,
                        contentDescription = null,
                        tint = c.inkMuted,
                    )
                }
            }
        }
    }
}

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
        subtitle = "核对本机与云端数量并确认同步范围",
        onDismissRequest = onDismiss,
        confirmLabel = "创建恢复点并合并",
        onConfirm = { onConfirm(scope) },
        dismissLabel = "暂不合并",
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(max = 400.dp)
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

            // Safety restore point banner
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(CloudyCorners.Card))
                    .background(c.emerald.copy(alpha = if (c.isDark) 0.16f else 0.10f))
                    .border(
                        1.dp,
                        c.emerald.copy(alpha = 0.30f),
                        RoundedCornerShape(CloudyCorners.Card),
                    )
                    .padding(12.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Icon(
                    imageVector = Icons.Rounded.Shield,
                    contentDescription = null,
                    tint = c.emerald,
                    modifier = Modifier
                        .padding(top = 1.dp)
                        .size(18.dp),
                )
                Text(
                    text = preview.mergeHint,
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkPrimary,
                )
            }

            // Scope checkboxes
            Text(
                text = "选择本次要同步的范围",
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Bold,
                color = c.inkPrimary,
            )

            SyncToggleRow(
                title = "收藏歌曲",
                subtitle = "推荐开启",
                checked = scope.syncFavorites,
                onCheckedChange = { update(scope.copy(syncFavorites = it)) },
            )
            SyncToggleRow(
                title = "自建歌单",
                subtitle = "推荐开启",
                checked = scope.syncPlaylists,
                onCheckedChange = { update(scope.copy(syncPlaylists = it)) },
            )
            SyncToggleRow(
                title = "歌单内排序",
                subtitle = "开启自建歌单后生效",
                checked = scope.syncPlaylistOrder,
                onCheckedChange = { update(scope.copy(syncPlaylistOrder = it)) },
            )
            SyncToggleRow(
                title = "播放历史",
                subtitle = "默认关闭",
                checked = scope.syncHistory,
                onCheckedChange = { update(scope.copy(syncHistory = it)) },
            )
            SyncToggleRow(
                title = "跨设备播放进度",
                subtitle = "默认关闭",
                checked = scope.syncProgress,
                onCheckedChange = { update(scope.copy(syncProgress = it)) },
            )
            SyncToggleRow(
                title = "播放队列",
                subtitle = "仅传输曲目信息",
                checked = scope.syncQueue,
                onCheckedChange = { update(scope.copy(syncQueue = it)) },
            )
            SyncToggleRow(
                title = "歌词偏移",
                subtitle = "不传输歌词文件",
                checked = scope.syncLyricOffsets,
                onCheckedChange = { update(scope.copy(syncLyricOffsets = it)) },
            )
            SyncToggleRow(
                title = "音源启停状态",
                subtitle = "仅限已安装且签名指纹一致的音源",
                checked = scope.syncSources,
                onCheckedChange = { update(scope.copy(syncSources = it)) },
            )
            SyncToggleRow(
                title = "外观与偏好设置",
                subtitle = "默认关闭",
                checked = scope.syncPreferences,
                onCheckedChange = { update(scope.copy(syncPreferences = it)) },
            )
        }
    }
}

// =============================================================================
// C04: Cross-Device Continuation Card
// =============================================================================

@Composable
fun CrossDeviceContinueCard(
    continuation: RemoteContinuationInfo,
    onContinuePlay: (RemoteContinuationInfo) -> Unit,
    onRematch: (RemoteContinuationInfo) -> Unit,
    onDismiss: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val sourceDevice = continuation.deviceName.ifBlank { "其他已授权设备" }
    val posText = formatDurationMs(continuation.positionMs)
    val durText = if (continuation.song.duration > 0L) {
        " / ${formatDurationMs(continuation.song.duration)}"
    } else {
        ""
    }

    GlassCard(
        modifier = modifier.fillMaxWidth(),
        cornerRadius = CloudyCorners.Pane,
        padding = 16.dp,
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(c.accentSoft),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Devices,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(16.dp),
                    )
                }
                Column {
                    Text(
                        text = "来自 $sourceDevice 的接续播放",
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = c.accent,
                    )
                    if (continuation.updatedAtMs > 0L) {
                        Text(
                            text = "更新于 ${formatSyncTimestamp(continuation.updatedAtMs)}",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkMuted,
                        )
                    }
                }
            }
            if (onDismiss != null) {
                Box(
                    modifier = Modifier
                        .size(28.dp)
                        .clip(CircleShape)
                        .clickable(onClick = onDismiss),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "关闭接续卡片",
                        tint = c.inkMuted,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }
        }

        Spacer(Modifier.height(12.dp))

        Text(
            text = continuation.song.title.ifBlank { "未知曲目" },
            fontSize = 16.sp,
            fontWeight = FontWeight.Bold,
            color = c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = buildString {
                append(continuation.song.artist.ifBlank { "未知歌手" })
                if (continuation.song.album.isNotBlank()) {
                    append(" · ")
                    append(continuation.song.album)
                }
            },
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkSecondary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 2.dp),
        )

        Spacer(Modifier.height(10.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "进度 $posText$durText",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkPrimary,
                )
                Text(
                    text = if (continuation.needsRematch) {
                        "本机未找到对应音频，请手动重新匹配"
                    } else if (continuation.queueSongs.size > 1) {
                        "已匹配本机曲库 · 队列共 ${continuation.queueSongs.size} 首"
                    } else {
                        "已匹配本机曲库 · 点击后才开始播放"
                    },
                    style = MaterialTheme.typography.labelMedium,
                    color = if (continuation.needsRematch) c.warn else c.emerald,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.width(10.dp))
            if (continuation.needsRematch) {
                CloudySecondaryButton(
                    label = "重新匹配",
                    icon = Icons.Rounded.Search,
                    onClick = { onRematch(continuation) },
                )
            } else {
                CloudyPrimaryButton(
                    label = "继续播放",
                    icon = Icons.Rounded.PlayArrow,
                    onClick = { onContinuePlay(continuation) },
                )
            }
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
    var cloudScope by remember { mutableStateOf(BackupRestoreScope(restoreSyncScope = false)) }
    var localScope by remember(selectedBackupEntry) { mutableStateOf(BackupRestoreScope()) }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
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
                        icon = Icons.AutoMirrored.Rounded.ArrowBack,
                        contentDescription = "返回",
                        onClick = onBack,
                    )
                    Spacer(Modifier.width(12.dp))
                    Column {
                        Text(
                            text = "个人备份与恢复",
                            fontSize = 20.sp,
                            fontWeight = FontWeight.ExtraBold,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "不含凭据、Cookie 与本机绝对路径 · 恢复前自动保存回滚点",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            }

            if (!statusMessage.isNullOrBlank()) {
                item {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(CloudyCorners.Card))
                            .background(c.accentSoft)
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.CloudDone,
                            contentDescription = null,
                            tint = c.accent,
                            modifier = Modifier.size(18.dp),
                        )
                        Text(
                            text = statusMessage,
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkPrimary,
                        )
                    }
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
                            text = "云端配置同步与换机恢复",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                    }
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = if (cloudConnected) {
                            "按勾选范围同步深浅色、歌词翻译和签名音源启停状态。已有配置可先预览再手动恢复。"
                        } else {
                            "未连接私人云时仍可完全离线使用本地备份；连接私人云后可进行跨设备配置恢复。"
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkSecondary,
                    )

                    Spacer(Modifier.height(12.dp))
                    MigrationGuideStep(step = "1", text = "在新设备登录私人云，完成设备授权")
                    Spacer(Modifier.height(6.dp))
                    MigrationGuideStep(step = "2", text = "点击「预览云端恢复」核对可恢复项目与范围")
                    Spacer(Modifier.height(6.dp))
                    MigrationGuideStep(step = "3", text = "恢复前自动保存当前状态，异常时自动回滚")

                    Spacer(Modifier.height(14.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        CloudySecondaryButton(
                            label = "同步配置到云端",
                            icon = Icons.Rounded.Sync,
                            enabled = cloudConnected && !busy,
                            onClick = onSyncCloudProfileNow,
                            modifier = Modifier.weight(1f),
                        )
                        CloudyPrimaryButton(
                            label = "预览云端恢复",
                            icon = Icons.Rounded.Restore,
                            enabled = cloudConnected && !busy,
                            onClick = onPreviewCloudRestore,
                            modifier = Modifier.weight(1f),
                        )
                    }

                    if (cloudRestorePreview != null) {
                        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp), color = c.hairline)
                        val profile = cloudRestorePreview.profile
                        val sourceCount = profile?.sources?.size ?: 0
                        val hasPrefs = profile?.preferences != null
                        Text(
                            text = "云端可恢复内容预览",
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Bold,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = buildString {
                                append("曲库标识：${cloudRestorePreview.library.ifBlank { "默认" }}")
                                append(" · 外观偏好：${if (hasPrefs) "可用" else "无"}")
                                append(" · 可移植音源：$sourceCount 个")
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                            modifier = Modifier.padding(top = 4.dp, bottom = 10.dp),
                        )

                        SyncToggleRow(
                            title = "恢复外观与播放偏好",
                            subtitle = "覆盖当前主题与歌词显示设置",
                            checked = cloudScope.restorePreferences,
                            onCheckedChange = { cloudScope = cloudScope.copy(restorePreferences = it) },
                        )
                        Spacer(Modifier.height(8.dp))
                        SyncToggleRow(
                            title = "恢复可移植音源清单",
                            subtitle = "按音源 ID 与签名指纹恢复启停状态",
                            checked = cloudScope.restoreSources,
                            onCheckedChange = { cloudScope = cloudScope.copy(restoreSources = it) },
                        )
                        Spacer(Modifier.height(12.dp))
                        CloudyPrimaryButton(
                            label = "确认从云端恢复（自动保存当前状态）",
                            enabled = !busy && cloudScope.hasAnySelected(),
                            onClick = { onConfirmRestoreCloud(cloudScope) },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            }

            if (preMergeCopies.isNotEmpty()) {
                item {
                    Text("本次连接合并前的曲目清单", color = c.inkPrimary, fontWeight = FontWeight.Bold)
                    Text("按本机仍存在的歌曲另建歌单，保留现有曲库", color = c.inkSecondary)
                }
                items(preMergeCopies, key = { it.id }) { copy ->
                    CloudySecondaryButton(
                        label = "恢复为新歌单 · " + copy.title,
                        enabled = !busy,
                        onClick = { onRestorePreMerge(copy) },
                    )
                }
            }

            // Local Backups Header + Create Action
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Column {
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
                    CloudyPrimaryButton(
                        label = "立即备份",
                        icon = Icons.Rounded.Backup,
                        enabled = !busy,
                        onClick = onCreateLocalBackup,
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
                            Text(
                                text = "点击上方「立即备份」保存当前偏好与同步范围",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkSecondary,
                            )
                        }
                    }
                }
            } else {
                items(localBackups, key = { it.filePath }) { entry ->
                    GlassCard(
                        cornerRadius = CloudyCorners.Card,
                        padding = 14.dp,
                        onClick = { onSelectLocalBackup(entry) },
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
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
                            CloudySecondaryButton(
                                label = "预览恢复",
                                onClick = { onSelectLocalBackup(entry) },
                            )
                        }
                    }
                }
            }
        }
    }

    // Local Backup Restore Preview Dialog
    if (selectedBackupEntry != null && selectedBackupPreview != null) {
        CloudyDialog(
            title = "恢复前预览",
            subtitle = "${selectedBackupEntry.label} · ${formatSyncTimestamp(selectedBackupPreview.createdAtMs)}",
            onDismissRequest = onDismissPreview,
            confirmLabel = "保存当前状态并恢复",
            confirmEnabled = !busy && localScope.hasAnySelected(),
            onConfirm = { onConfirmRestoreLocal(selectedBackupEntry, localScope) },
            dismissLabel = "取消",
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().heightIn(max = 390.dp).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text(
                    text = "备份概况：收藏 ${selectedBackupPreview.favoritesCount} 首 · 歌单 ${selectedBackupPreview.playlistsCount} 个 · 可移植音源 ${selectedBackupPreview.portableSources.size} 个",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                )
                Text(
                    text = "恢复前将自动保存一份当前状态到本地恢复点；若恢复中途异常将自动回滚。",
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.emerald,
                )
                HorizontalDivider(color = c.hairline)
                SyncToggleRow(
                    title = "外观与播放偏好",
                    subtitle = "主题：${selectedBackupPreview.preferences.appearance} · 材质：${selectedBackupPreview.preferences.surfaceMaterial}",
                    checked = localScope.restorePreferences,
                    onCheckedChange = { localScope = localScope.copy(restorePreferences = it) },
                )
                SyncToggleRow(
                    title = "同步范围配置",
                    subtitle = "恢复云端同步勾选与 Wi-Fi 限制策略",
                    checked = localScope.restoreSyncScope,
                    onCheckedChange = { localScope = localScope.copy(restoreSyncScope = it) },
                )
                SyncToggleRow(
                    title = "可移植音源列表",
                    subtitle = "共 ${selectedBackupPreview.portableSources.size} 个已签名音源引用",
                    checked = localScope.restoreSources,
                    onCheckedChange = { localScope = localScope.copy(restoreSources = it) },
                )
            }
        }
    }
}

// =============================================================================
// Private UI Helpers
// =============================================================================

@Composable
private fun SyncToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onCheckedChange(!checked) }
            .padding(vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
            Text(
                text = title,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                color = c.inkPrimary,
            )
            if (subtitle.isNotBlank()) {
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    modifier = Modifier.padding(top = 1.dp),
                )
            }
        }
        CloudySwitch(
            checked = checked,
            onCheckedChange = onCheckedChange,
        )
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

@Composable
private fun MigrationGuideStep(
    step: String,
    text: String,
) {
    val c = CloudyTheme.colors
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Box(
            modifier = Modifier
                .size(20.dp)
                .clip(CircleShape)
                .background(c.accentSoft),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = step,
                fontSize = 11.sp,
                fontWeight = FontWeight.Bold,
                color = c.accent,
            )
        }
        Text(
            text = text,
            style = MaterialTheme.typography.bodyMedium,
            color = c.inkPrimary,
        )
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
