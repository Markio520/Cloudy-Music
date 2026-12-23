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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.MusicOff
import androidx.compose.material.icons.rounded.PersonOff
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Radio
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.RestartAlt
import androidx.compose.material.icons.rounded.ThumbDownOffAlt
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme

// =============================================================================
// 1. DailyRecommendScreen (R02)
// =============================================================================

@Composable
fun DailyRecommendScreen(
    dateLabel: String,
    recommendations: List<RecommendedTrack>,
    currentTrackKey: String?,
    isPlaying: Boolean,
    favoriteKeys: Set<String>,
    personalizedEnabled: Boolean = true,
    onBack: () -> Unit,
    onPlayAll: () -> Unit,
    onRefreshBatch: () -> Unit,
    onPlayTrack: (TrackItem, Int) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    onMoreClick: (TrackItem) -> Unit,
    onDislikeTrack: (TrackItem) -> Unit,
    onReduceArtist: (String) -> Unit,
    onOpenPrefs: (() -> Unit)? = null,
    onScanLibrary: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
        ) {
            // Top navigation bar
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "每日推荐",
                        style = MaterialTheme.typography.titleLarge,
                        color = c.inkPrimary,
                        maxLines = 1,
                    )
                    Text(
                        text = dateLabel,
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkSecondary,
                        maxLines = 1,
                    )
                }
                if (onOpenPrefs != null) {
                    CircularIconButton(
                        icon = Icons.Rounded.Tune,
                        contentDescription = "推荐偏好",
                        onClick = onOpenPrefs,
                    )
                }
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 104.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                // Editorial header card
                item(key = "daily_header") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Box(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .background(c.accentSoft)
                                    .padding(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text(
                                    text = if (personalizedEnabled) "离线偏好模型" else "精选发现模式",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = c.accent,
                                )
                            }
                            Text(
                                text = "${recommendations.size} 首可播",
                                style = MaterialTheme.typography.labelMedium,
                                color = c.inkSecondary,
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        Text(
                            text = if (personalizedEnabled) {
                                "根据你的收藏、收听时长与最近偏好在本地离线生成，兼顾常听好歌与曲库新鲜发现。"
                            } else {
                                "个性化推荐已关闭，当前仅按曲库精选为你挑选音乐。"
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                        Spacer(Modifier.height(14.dp))
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (recommendations.isNotEmpty()) {
                                Surface(
                                    modifier = Modifier
                                        .clip(CircleShape)
                                        .clickable(onClick = onPlayAll),
                                    color = c.accent,
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 16.dp, vertical = 9.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    ) {
                                        Icon(
                                            imageVector = Icons.Rounded.PlayArrow,
                                            contentDescription = null,
                                            tint = c.accentOnSolid,
                                            modifier = Modifier.size(18.dp),
                                        )
                                        Text(
                                            text = "播放全部",
                                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                            color = c.accentOnSolid,
                                        )
                                    }
                                }
                            }
                            Surface(
                                modifier = Modifier
                                    .clip(CircleShape)
                                    .border(1.dp, c.hairline, CircleShape)
                                    .clickable(onClick = onRefreshBatch),
                                color = c.surfaceElevated,
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 9.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Rounded.Refresh,
                                        contentDescription = null,
                                        tint = c.inkPrimary,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Text(
                                        text = "换一批",
                                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                        color = c.inkPrimary,
                                    )
                                }
                            }
                        }
                    }
                }

                if (recommendations.isEmpty()) {
                    item(key = "daily_empty") {
                        EmptyStateView(
                            icon = Icons.Rounded.AutoAwesome,
                            title = "暂无可推荐的歌曲",
                            subtitle = "本地曲库中还没有可用的音频，或相关曲目已被你在推荐偏好中屏蔽。",
                            actionLabel = if (onScanLibrary != null) "扫描本地音乐" else null,
                            onAction = onScanLibrary,
                            secondaryActionLabel = if (onOpenPrefs != null) "管理推荐偏好" else null,
                            onSecondaryAction = onOpenPrefs,
                        )
                    }
                } else {
                    itemsIndexed(
                        items = recommendations,
                        key = { _, item -> item.track.identityKey },
                    ) { index, item ->
                        RecommendedTrackRow(
                            item = item,
                            isCurrent = item.track.identityKey == currentTrackKey,
                            isActuallyPlaying = item.track.identityKey == currentTrackKey && isPlaying,
                            isFavorite = item.track.identityKey in favoriteKeys,
                            onClick = { onPlayTrack(item.track, index) },
                            onToggleFavorite = { onToggleFavorite(item.track) },
                            onAddToPlaylist = { onAddToPlaylist(item.track) },
                            onMoreClick = { onMoreClick(item.track) },
                            onDislikeTrack = { onDislikeTrack(item.track) },
                            onReduceArtist = if (item.track.artist.isNotBlank()) {
                                { onReduceArtist(item.track.artist) }
                            } else {
                                null
                            },
                        )
                    }
                }
            }
        }
    }
}

// =============================================================================
// 2. SimilarTracksScreen (R04)
// =============================================================================

@Composable
fun SimilarTracksScreen(
    seedTrack: TrackItem,
    similarTracks: List<RecommendedTrack>,
    currentTrackKey: String?,
    isPlaying: Boolean,
    favoriteKeys: Set<String>,
    onBack: () -> Unit,
    onStartRoam: (List<TrackItem>) -> Unit,
    onPlayTrack: (TrackItem, Int) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    onMoreClick: (TrackItem) -> Unit,
) {
    val c = CloudyTheme.colors

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding(),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Text(
                    text = "相似音乐",
                    style = MaterialTheme.typography.titleLarge,
                    color = c.inkPrimary,
                    maxLines = 1,
                )
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 104.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                // Seed track card
                item(key = "seed_header") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        Text(
                            text = "当前种子曲目",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.accent,
                        )
                        Spacer(Modifier.height(10.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            CoverArt(
                                coverUri = seedTrack.coverUri,
                                size = 62.dp,
                                cornerRadius = CloudyCorners.Card,
                                seed = seedTrack.title + seedTrack.artist,
                            )
                            Spacer(Modifier.width(14.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = seedTrack.title,
                                    style = MaterialTheme.typography.titleMedium.copy(
                                        fontSize = 16.sp,
                                        fontWeight = FontWeight.Bold,
                                    ),
                                    color = c.inkPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Spacer(Modifier.height(4.dp))
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    QualityBadge(label = seedTrack.qualityBadge)
                                    Spacer(Modifier.width(6.dp))
                                    Text(
                                        text = buildString {
                                            append(seedTrack.artist)
                                            if (seedTrack.album.isNotBlank()) {
                                                append(" · ")
                                                append(seedTrack.album)
                                            }
                                        },
                                        style = MaterialTheme.typography.bodyMedium,
                                        color = c.inkSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                        }
                        Spacer(Modifier.height(14.dp))
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(CircleShape)
                                .clickable {
                                    val roamQueue = buildList {
                                        add(seedTrack)
                                        similarTracks.forEach { add(it.track) }
                                    }
                                    onStartRoam(roamQueue)
                                },
                            color = c.accent,
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.Center,
                            ) {
                                Icon(
                                    imageVector = Icons.Rounded.Radio,
                                    contentDescription = null,
                                    tint = c.accentOnSolid,
                                    modifier = Modifier.size(18.dp),
                                )
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    text = "从此曲创建漫游播放",
                                    style = MaterialTheme.typography.labelMedium.copy(
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.SemiBold,
                                    ),
                                    color = c.accentOnSolid,
                                )
                            }
                        }
                    }
                }

                if (similarTracks.isEmpty()) {
                    item(key = "similar_empty") {
                        EmptyStateView(
                            icon = Icons.Rounded.Album,
                            title = "暂无可靠关联的相似曲目",
                            subtitle = "本地曲库中暂未找到与《${seedTrack.title}》同歌手、同专辑、同风格或常连续收听的歌曲，系统不会强行凑数。",
                        )
                    }
                } else {
                    item(key = "similar_section_title") {
                        Text(
                            text = "找到 ${similarTracks.size} 首关联曲目",
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkSecondary,
                            modifier = Modifier.padding(start = 6.dp, top = 6.dp, bottom = 2.dp),
                        )
                    }
                    itemsIndexed(
                        items = similarTracks,
                        key = { _, item -> item.track.identityKey },
                    ) { index, item ->
                        RecommendedTrackRow(
                            item = item,
                            isCurrent = item.track.identityKey == currentTrackKey,
                            isActuallyPlaying = item.track.identityKey == currentTrackKey && isPlaying,
                            isFavorite = item.track.identityKey in favoriteKeys,
                            onClick = { onPlayTrack(item.track, index) },
                            onToggleFavorite = { onToggleFavorite(item.track) },
                            onAddToPlaylist = { onAddToPlaylist(item.track) },
                            onMoreClick = { onMoreClick(item.track) },
                            onDislikeTrack = null,
                            onReduceArtist = null,
                        )
                    }
                }
            }
        }
    }
}

// =============================================================================
// 3. RecommendationPrefsScreen (R05)
// =============================================================================

@Composable
fun RecommendationPrefsScreen(
    prefs: RecommendationPreferences,
    trackLookup: Map<String, TrackItem>,
    onBack: () -> Unit,
    onTogglePersonalized: (Boolean) -> Unit,
    onToggleRecordBehavior: (Boolean) -> Unit,
    onRestoreDislikedTrack: (String) -> Unit,
    onRestoreReducedArtist: (String) -> Unit,
    onResetPreferences: () -> Unit,
) {
    val c = CloudyTheme.colors
    var showResetDialog by remember { mutableStateOf(false) }

    val sortedDisliked = remember(prefs.dislikedTrackKeys) { prefs.dislikedTrackKeys.sorted() }
    val sortedReducedArtists = remember(prefs.reducedArtists) { prefs.reducedArtists.sorted() }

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
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularIconButton(
                    icon = Icons.AutoMirrored.Rounded.ArrowBack,
                    contentDescription = "返回",
                    onClick = onBack,
                )
                Spacer(Modifier.width(12.dp))
                Text(
                    text = "推荐偏好",
                    style = MaterialTheme.typography.titleLarge,
                    color = c.inkPrimary,
                )
            }

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 40.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                // Switches card
                item(key = "prefs_switches") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        PrefSwitchRow(
                            title = "个性化推荐",
                            subtitle = "完全在本机离线计算每日推荐与私人 FM，不上传任何听歌数据",
                            checked = prefs.personalizedEnabled,
                            onCheckedChange = onTogglePersonalized,
                        )
                        HorizontalDivider(
                            modifier = Modifier.padding(vertical = 12.dp),
                            color = c.hairline,
                        )
                        PrefSwitchRow(
                            title = "记录听歌行为",
                            subtitle = "用于本机统计和推荐。关闭后仍保留最近播放，历史同步由私人云设置单独控制。",
                            checked = prefs.recordBehaviorEnabled,
                            onCheckedChange = onToggleRecordBehavior,
                        )
                    }
                }

                // Disliked tracks card
                item(key = "prefs_disliked_tracks") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.MusicOff,
                                contentDescription = null,
                                tint = c.inkSecondary,
                                modifier = Modifier.size(18.dp),
                            )
                            Text(
                                text = "不喜欢的歌曲 (${sortedDisliked.size})",
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                                color = c.inkPrimary,
                            )
                        }
                        Spacer(Modifier.height(10.dp))
                        if (sortedDisliked.isEmpty()) {
                            Text(
                                text = "暂无标记不喜欢的歌曲",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkMuted,
                            )
                        } else {
                            sortedDisliked.forEachIndexed { idx, key ->
                                if (idx > 0) {
                                    HorizontalDivider(
                                        modifier = Modifier.padding(vertical = 8.dp),
                                        color = c.hairline,
                                    )
                                }
                                val track = trackLookup[key]
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = track?.title ?: key,
                                            style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                                            color = c.inkPrimary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        if (track != null && track.artist.isNotBlank()) {
                                            Text(
                                                text = track.artist,
                                                style = MaterialTheme.typography.bodyMedium,
                                                color = c.inkSecondary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                    }
                                    Spacer(Modifier.width(10.dp))
                                    RestoreChipButton(onClick = { onRestoreDislikedTrack(key) })
                                }
                            }
                        }
                    }
                }

                // Reduced artists card
                item(key = "prefs_reduced_artists") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.PersonOff,
                                contentDescription = null,
                                tint = c.inkSecondary,
                                modifier = Modifier.size(18.dp),
                            )
                            Text(
                                text = "减少推荐的歌手 (${sortedReducedArtists.size})",
                                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                                color = c.inkPrimary,
                            )
                        }
                        Spacer(Modifier.height(10.dp))
                        if (sortedReducedArtists.isEmpty()) {
                            Text(
                                text = "暂无减少推荐的歌手",
                                style = MaterialTheme.typography.bodyMedium,
                                color = c.inkMuted,
                            )
                        } else {
                            sortedReducedArtists.forEachIndexed { idx, artist ->
                                if (idx > 0) {
                                    HorizontalDivider(
                                        modifier = Modifier.padding(vertical = 8.dp),
                                        color = c.hairline,
                                    )
                                }
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = artist,
                                        style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.Medium),
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f),
                                    )
                                    Spacer(Modifier.width(10.dp))
                                    RestoreChipButton(onClick = { onRestoreReducedArtist(artist) })
                                }
                            }
                        }
                    }
                }

                // Reset preferences card
                item(key = "prefs_reset") {
                    GlassCard(
                        modifier = Modifier.fillMaxWidth(),
                        cornerRadius = CloudyCorners.Pane,
                        padding = 16.dp,
                    ) {
                        Text(
                            text = "重置推荐偏好",
                            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                            color = c.inkPrimary,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = "清空不喜欢的歌曲、减少推荐的歌手及近期推荐历史，仅重置推荐偏好，不会影响你的收藏、歌单或本地音频文件。",
                            style = MaterialTheme.typography.bodyMedium,
                            color = c.inkSecondary,
                        )
                        Spacer(Modifier.height(12.dp))
                        Surface(
                            modifier = Modifier
                                .clip(CircleShape)
                                .border(1.dp, c.danger.copy(alpha = 0.35f), CircleShape)
                                .clickable { showResetDialog = true },
                            color = c.dangerSoft,
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                            ) {
                                Icon(
                                    imageVector = Icons.Rounded.RestartAlt,
                                    contentDescription = null,
                                    tint = c.danger,
                                    modifier = Modifier.size(17.dp),
                                )
                                Text(
                                    text = "重置推荐偏好",
                                    style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                                    color = c.danger,
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (showResetDialog) {
        AlertDialog(
            onDismissRequest = { showResetDialog = false },
            containerColor = c.surfaceElevated,
            titleContentColor = c.inkPrimary,
            textContentColor = c.inkSecondary,
            shape = RoundedCornerShape(CloudyCorners.Dialog),
            title = {
                Text(
                    text = "确认重置推荐偏好？",
                    style = MaterialTheme.typography.titleLarge,
                )
            },
            text = {
                Text(
                    text = "将恢复默认推荐开关，并清空「不喜欢的歌曲」「减少推荐的歌手」及近期每日推荐记录。\n\n此操作不会清空你的收藏歌曲、自建歌单或本地音频文件。",
                    style = MaterialTheme.typography.bodyMedium,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showResetDialog = false
                        onResetPreferences()
                    },
                ) {
                    Text(
                        text = "确认重置",
                        color = c.danger,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            },
            dismissButton = {
                TextButton(onClick = { showResetDialog = false }) {
                    Text(text = "取消", color = c.inkSecondary)
                }
            },
        )
    }
}

// =============================================================================
// Shared Internal UI Building Blocks
// =============================================================================

@Composable
private fun RecommendedTrackRow(
    item: RecommendedTrack,
    isCurrent: Boolean,
    isActuallyPlaying: Boolean,
    isFavorite: Boolean,
    onClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onMoreClick: () -> Unit,
    onDislikeTrack: (() -> Unit)?,
    onReduceArtist: (() -> Unit)?,
) {
    val c = CloudyTheme.colors
    val track = item.track
    var showFeedbackMenu by remember { mutableStateOf(false) }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(CloudyCorners.Card))
            .background(if (isCurrent) c.accentSoft.copy(alpha = 0.55f) else c.surface)
            .border(1.dp, if (isCurrent) c.accent.copy(alpha = 0.25f) else c.hairline, RoundedCornerShape(CloudyCorners.Card))
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(modifier = Modifier.size(50.dp)) {
            CoverArt(
                coverUri = track.coverUri,
                size = 50.dp,
                cornerRadius = 13.dp,
                seed = track.title + track.artist,
            )
            if (isCurrent) {
                Box(
                    modifier = Modifier
                        .matchParentSize()
                        .clip(RoundedCornerShape(13.dp))
                        .background(Color.Black.copy(alpha = 0.36f)),
                    contentAlignment = Alignment.Center,
                ) {
                    AnimatedEqBars(
                        isPlaying = isActuallyPlaying,
                        color = Color.White,
                        barCount = 3,
                        maxHeight = 14.dp,
                    )
                }
            }
        }

        Spacer(Modifier.width(12.dp))

        Column(modifier = Modifier.weight(1f)) {
            com.markio520.cloudymusic.ui.components.TrackTitle(track.title, isCurrent, item.reason)
            Spacer(Modifier.height(2.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                QualityBadge(label = track.qualityBadge)
                Spacer(Modifier.width(6.dp))
                Text(
                    text = buildString {
                        append(track.artist)
                        if (track.album.isNotBlank()) {
                            append(" · ")
                            append(track.album)
                        }
                    },
                    style = MaterialTheme.typography.bodyMedium,
                    color = c.inkSecondary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        IconButton(onClick = onToggleFavorite, modifier = Modifier.size(34.dp)) {
            Icon(
                imageVector = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) c.heart else c.inkMuted,
                modifier = Modifier.size(18.dp),
            )
        }

        IconButton(onClick = onAddToPlaylist, modifier = Modifier.size(32.dp)) {
            Icon(
                imageVector = Icons.AutoMirrored.Rounded.PlaylistAdd,
                contentDescription = "加入歌单",
                tint = c.inkMuted,
                modifier = Modifier.size(19.dp),
            )
        }

        if (onDislikeTrack != null || onReduceArtist != null) {
            Box {
                IconButton(
                    onClick = { showFeedbackMenu = true },
                    modifier = Modifier.size(32.dp),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.ThumbDownOffAlt,
                        contentDescription = "减少类似推荐",
                        tint = c.inkMuted,
                        modifier = Modifier.size(17.dp),
                    )
                }
                DropdownMenu(
                    expanded = showFeedbackMenu,
                    onDismissRequest = { showFeedbackMenu = false },
                ) {
                    if (onDislikeTrack != null) {
                        DropdownMenuItem(
                            text = { Text("不喜欢这首歌") },
                            onClick = {
                                showFeedbackMenu = false
                                onDislikeTrack()
                            },
                        )
                    }
                    if (onReduceArtist != null) {
                        DropdownMenuItem(
                            text = { Text("减少推荐该歌手") },
                            onClick = {
                                showFeedbackMenu = false
                                onReduceArtist()
                            },
                        )
                    }
                }
            }
        }

        IconButton(onClick = onMoreClick, modifier = Modifier.size(30.dp)) {
            Icon(
                imageVector = Icons.Rounded.MoreVert,
                contentDescription = "更多操作",
                tint = c.inkMuted,
                modifier = Modifier.size(17.dp),
            )
        }
    }
}

@Composable
private fun PrefSwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                color = c.inkPrimary,
            )
            Spacer(Modifier.height(3.dp))
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodyMedium,
                color = c.inkSecondary,
            )
        }
        Spacer(Modifier.width(12.dp))
        Switch(
            checked = checked,
            onCheckedChange = onCheckedChange,
            colors = SwitchDefaults.colors(
                checkedThumbColor = c.accentOnSolid,
                checkedTrackColor = c.accent,
            ),
        )
    }
}

@Composable
private fun RestoreChipButton(onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Surface(
        modifier = Modifier
            .clip(CircleShape)
            .border(1.dp, c.hairline, CircleShape)
            .clickable(onClick = onClick),
        color = c.surfaceElevated,
    ) {
        Text(
            text = "恢复",
            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
            color = c.accent,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
        )
    }
}
