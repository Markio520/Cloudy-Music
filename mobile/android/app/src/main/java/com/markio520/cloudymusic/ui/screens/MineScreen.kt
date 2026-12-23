package com.markio520.cloudymusic.ui.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.DownloadDone
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.KeyboardArrowUp
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.PushPin
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.PlaylistItem
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.CircularIconButton
import androidx.compose.foundation.combinedClickable
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

@Composable
fun MineScreen(
    ui: MainUiState,
    bottomContentPadding: Dp,
    onOpenQrScanner: () -> Unit,
    onOpenSettings: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onOpenFavorites: () -> Unit,
    onOpenRecent: () -> Unit,
    onOpenLocal: () -> Unit,
    onOpenLossless: () -> Unit,
    onOpenDownloads: () -> Unit = {},
    onOpenScanManage: () -> Unit = {},
    activeDownloadCount: Int = 0,
    onOpenListeningStats: (() -> Unit)? = null,
    onOpenSmartPlaylists: () -> Unit = {},
    onOpenSmartDuplicates: () -> Unit = {},
    onOpenCloudBackup: () -> Unit = {},
    onOpenRecommendPrefs: () -> Unit = {},
    avatarFile: java.io.File? = null,
    onPickAvatar: () -> Unit = {},
    onClearAvatar: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var subTab by remember { mutableIntStateOf(0) } // 0: 我的 1: 听歌统计 (fallback when onOpenListeningStats == null)

    val cloudConnected = ui.cloudDevice != null
    val profile = ui.accountProfile
    val losslessCount = remember(ui.localTracks) {
        ui.localTracks.count { it.qualityBadge == "SQ" || it.qualityBadge == "Hi-Res" }
    }
    val recentCover = remember(ui.recentTracks) {
        ui.recentTracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty()
    }
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
            contentPadding = PaddingValues(start = 18.dp, end = 18.dp, top = 12.dp, bottom = bottomContentPadding),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // Top Bar: 我的 / 听歌统计 + QR Scan & Settings
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(18.dp),
                    ) {
                        Text(
                            text = "我的",
                            fontSize = if (subTab == 0) 22.sp else 16.sp,
                            fontWeight = if (subTab == 0) FontWeight.ExtraBold else FontWeight.SemiBold,
                            color = if (subTab == 0) c.inkPrimary else c.inkSecondary,
                            modifier = Modifier.clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null,
                                onClick = { subTab = 0 },
                            ),
                        )
                        Text(
                            text = "听歌统计",
                            fontSize = if (subTab == 1) 22.sp else 15.5.sp,
                            fontWeight = if (subTab == 1) FontWeight.ExtraBold else FontWeight.SemiBold,
                            color = if (subTab == 1) c.inkPrimary else c.inkSecondary,
                            modifier = Modifier
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = {
                                        if (onOpenListeningStats != null) {
                                            onOpenListeningStats()
                                        } else {
                                            subTab = 1
                                        }
                                    },
                                )
                                .padding(bottom = 1.dp),
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        if (!cloudConnected) {
                            CircularIconButton(
                                icon = Icons.Rounded.QrCodeScanner,
                                contentDescription = "扫码配对私人云",
                                onClick = onOpenQrScanner,
                            )
                        }
                        CircularIconButton(
                            icon = Icons.Rounded.Settings,
                            contentDescription = "外观与设置",
                            onClick = onOpenSettings,
                        )
                    }
                }
            }

            if (subTab == 1 && onOpenListeningStats == null) {
                item {
                    ListeningStatsSection(ui)
                }
            } else {
                // 1. Single Concise 3-State Identity Card
                item {
                    GlassCard(
                        cornerRadius = CloudyCorners.Pane,
                        padding = 14.dp,
                        onClick = onOpenPrivateCloud,
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            val avatarName = profile?.nickname?.ifBlank { profile.username }.orEmpty()
                            Box(modifier = Modifier.size(46.dp)) {
                                UserAvatar(
                                    file = avatarFile,
                                    name = avatarName,
                                    size = 44.dp,
                                    onClick = onPickAvatar,
                                    onLongClick = if (avatarFile != null) onClearAvatar else null,
                                )
                                Box(
                                    modifier = Modifier
                                        .align(Alignment.BottomEnd)
                                        .size(11.dp)
                                        .clip(CircleShape)
                                        .background(c.background)
                                        .padding(2.dp)
                                        .clip(CircleShape)
                                        .background(if (cloudConnected) c.emerald else c.inkMuted),
                                )
                            }
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(7.dp),
                                ) {
                                    val displayName = if (cloudConnected) {
                                        profile?.nickname?.ifBlank { profile.username }?.ifBlank { "家庭成员" } ?: "私人云听众"
                                    } else {
                                        "本地听众"
                                    }
                                    Text(
                                        text = displayName,
                                        fontSize = 16.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Box(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(if (cloudConnected) c.emerald.copy(alpha = 0.14f) else c.hoverVeil)
                                            .padding(horizontal = 8.dp, vertical = 2.dp),
                                    ) {
                                        Text(
                                            text = if (cloudConnected) "私人云已连接" else "仅本地离线",
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = if (cloudConnected) c.emerald else c.inkSecondary,
                                        )
                                    }
                                }
                                Spacer(Modifier.height(3.dp))
                                val subText = if (cloudConnected) {
                                    val devSummary = when {
                                        profile != null && profile.deviceLimit > 0 ->
                                            "${profile.deviceCount}/${profile.deviceLimit} 台设备已授权"
                                        profile != null -> "${profile.deviceCount} 台设备已授权"
                                        else -> "点击管理同步与设备"
                                    }
                                    val onlineHint = if ((profile?.onlineCount ?: 0) > 1) "多端在线 · " else ""
                                    "$onlineHint$devSummary"
                                } else {
                                    "离线播放 · 点击连接私人云"
                                }
                                Text(
                                    text = subText,
                                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp),
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            Icon(
                                imageVector = Icons.Rounded.ChevronRight,
                                contentDescription = null,
                                tint = c.inkMuted,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                    }
                }

                // 2. 2×2 Soft-Tinted Big-Number Matrix
                item {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            MineStatTile(
                                title = "我喜欢",
                                count = ui.favoriteTracks.size,
                                icon = Icons.Rounded.Favorite,
                                iconTint = c.accent,
                                tileBg = c.accentSoft,
                                peekingCoverUri = null,
                                onClick = onOpenFavorites,
                                modifier = Modifier.weight(1f),
                            )
                            MineStatTile(
                                title = "最近播放",
                                count = ui.recentTracks.size,
                                icon = Icons.Rounded.History,
                                iconTint = Color(0xFF3D7BD9),
                                tileBg = c.tileBlue,
                                peekingCoverUri = recentCover.ifBlank { null },
                                onClick = onOpenRecent,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            MineStatTile(
                                title = "本地音乐",
                                count = ui.localTracks.size,
                                icon = Icons.Rounded.MusicNote,
                                iconTint = c.emerald,
                                tileBg = c.tileGreen,
                                peekingCoverUri = null,
                                onClick = onOpenLocal,
                                modifier = Modifier.weight(1f),
                            )
                            MineStatTile(
                                title = "无损本地",
                                count = losslessCount,
                                icon = Icons.Rounded.DownloadDone,
                                iconTint = Color(0xFF7C5CD6),
                                tileBg = c.tileViolet,
                                peekingCoverUri = null,
                                onClick = onOpenLossless,
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }

                // 2.5 Concise 2-Column Utility Grid (Downloads / Scan / Smart Playlists / Duplicates / Backup / Recommend Prefs)
                item {
                    GlassCard(cornerRadius = CloudyCorners.Pane, padding = 12.dp) {
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                MineUtilityCell(
                                    title = "下载与缓存",
                                    subtitle = if (activeDownloadCount > 0) "$activeDownloadCount 个任务进行中" else "离线任务与缓存",
                                    highlightSubtitle = activeDownloadCount > 0,
                                    onClick = onOpenDownloads,
                                    modifier = Modifier.weight(1f),
                                )
                                MineUtilityCell(
                                    title = "扫描与维护",
                                    subtitle = "${ui.scanConfig.folders.size} 个目录",
                                    onClick = onOpenScanManage,
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            HorizontalDivider(color = c.hairline, modifier = Modifier.padding(horizontal = 6.dp, vertical = 4.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                MineUtilityCell(
                                    title = "智能歌单",
                                    subtitle = "自动分类与规则",
                                    onClick = onOpenSmartPlaylists,
                                    modifier = Modifier.weight(1f),
                                )
                                MineUtilityCell(
                                    title = "查重整理",
                                    subtitle = "识别重复与失效",
                                    onClick = onOpenSmartDuplicates,
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            HorizontalDivider(color = c.hairline, modifier = Modifier.padding(horizontal = 6.dp, vertical = 4.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                MineUtilityCell(
                                    title = "备份与恢复",
                                    subtitle = "恢复点与换机迁移",
                                    onClick = onOpenCloudBackup,
                                    modifier = Modifier.weight(1f),
                                )
                                MineUtilityCell(
                                    title = "推荐偏好",
                                    subtitle = "个性化与过滤管理",
                                    onClick = onOpenRecommendPrefs,
                                    modifier = Modifier.weight(1f),
                                )
                            }
                        }
                    }
                }

            }
        }
    }

}

@Composable
private fun MineUtilityCell(
    title: String,
    subtitle: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    highlightSubtitle: Boolean = false,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .clickable(onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 13.5.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
            Text(
                text = subtitle,
                fontSize = 11.5.sp,
                color = if (highlightSubtitle) c.accent else c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
    }
}

@Composable
private fun MineStatTile(
    title: String,
    count: Int,
    icon: ImageVector,
    iconTint: Color,
    tileBg: Color,
    peekingCoverUri: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    GlassCard(
        modifier = modifier,
        cornerRadius = CloudyCorners.Pane,
        padding = 12.dp,
        onClick = onClick,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Box(modifier = Modifier.size(32.dp)) {
                if (!peekingCoverUri.isNullOrBlank()) {
                    CoverArt(coverUri = peekingCoverUri, size = 32.dp, cornerRadius = 10.dp)
                } else Box(
                    modifier = Modifier
                        .size(32.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .background(tileBg),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = icon,
                        contentDescription = null,
                        tint = iconTint,
                        modifier = Modifier.size(20.dp),
                    )
                }
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = title,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.inkPrimary,
                    minLines = if (LocalDensity.current.fontScale > 1.2f) 2 else 1,
                    maxLines = 2,
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "$count",
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 12.5.sp),
                    color = c.inkSecondary,
                )
            }
        }
    }
}

@Composable
private fun ListeningStatsSection(ui: MainUiState) {
    val c = CloudyTheme.colors
    val recent = ui.recentTracks
    if (recent.isEmpty()) {
        EmptyStateView(
            icon = Icons.Rounded.History,
            title = "还没有听歌记录",
            subtitle = "播放歌曲后，这里会显示最近听过的歌曲和歌手。",
        )
        return
    }
    val artists = remember(recent) {
        recent.groupingBy { it.artist.ifBlank { "未知艺术家" } }
            .eachCount()
            .entries
            .sortedByDescending { it.value }
    }
    val losslessPct = recent.count { it.qualityBadge == "Hi-Res" || it.qualityBadge == "SQ" } * 100 / recent.size

    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text("最近聆听概览", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
            Spacer(Modifier.height(12.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                StatMetricItem("听过的歌", "${recent.size}")
                StatMetricItem("歌手", "${artists.size}")
                StatMetricItem("无损占比", "$losslessPct%")
            }
        }
        GlassCard(cornerRadius = CloudyCorners.Pane, padding = 16.dp) {
            Text("常听歌手", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
            Spacer(Modifier.height(10.dp))
            artists.take(5).forEachIndexed { idx, (artist, count) ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "%02d".format(idx + 1),
                        style = MaterialTheme.typography.labelMedium,
                        color = if (idx == 0) c.accent else c.inkMuted,
                        modifier = Modifier.width(26.dp),
                    )
                    Text(
                        text = artist,
                        style = MaterialTheme.typography.titleMedium,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    Text(
                        text = "$count 首",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                    )
                }
            }
        }
    }
}

@Composable
private fun StatMetricItem(label: String, value: String) {
    val c = CloudyTheme.colors
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            text = value,
            style = MaterialTheme.typography.titleLarge.copy(fontFeatureSettings = "tnum"),
            color = c.accent,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            color = c.inkSecondary,
        )
    }
}

/**
 * Account avatar (decisions.md item 4): the user's picked photo, otherwise the first character of
 * the nickname ("我" without one). Tap to choose a photo; long-press removes it.
 */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
fun UserAvatar(
    file: java.io.File?,
    name: String,
    size: Dp,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .background(c.accentSoft)
            .combinedClickable(
                onClickLabel = "更换头像",
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) "移除头像" else null,
                onLongClick = onLongClick,
            ),
        contentAlignment = Alignment.Center,
    ) {
        if (file != null) {
            coil.compose.AsyncImage(
                model = coil.request.ImageRequest.Builder(androidx.compose.ui.platform.LocalContext.current)
                    .data(file)
                    .memoryCacheKey("avatar:${file.lastModified()}")
                    .diskCacheKey("avatar:${file.lastModified()}")
                    .build(),
                contentDescription = "头像",
                contentScale = androidx.compose.ui.layout.ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )
        } else {
            Text(
                text = name.trim().take(1).ifBlank { "我" },
                fontSize = (size.value * 0.42f).sp,
                fontWeight = FontWeight.Bold,
                color = c.accent,
            )
        }
    }
}
