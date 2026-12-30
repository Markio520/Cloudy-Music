package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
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
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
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
import com.markio520.cloudymusic.ui.components.GroupSwitchRow
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.GroupCard
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.recommend.RecommendationPreferences
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import com.markio520.cloudymusic.ui.components.BarIconButton
import com.markio520.cloudymusic.ui.components.BlurredCoverBackdrop
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.DetailTopBar
import com.markio520.cloudymusic.ui.components.DetailTopBarHeight
import com.markio520.cloudymusic.ui.components.PlayAllBar
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.rememberCollapsedTitle
import com.markio520.cloudymusic.ui.theme.CloudyType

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
    dateMonth: Int = java.time.LocalDate.now().monthValue,
    dateDay: Int = java.time.LocalDate.now().dayOfMonth,
    onShufflePlay: (() -> Unit)? = null,
    bottomContentPadding: androidx.compose.ui.unit.Dp = 104.dp,
    refreshing: Boolean = false,
) {
    val staggerGate = rememberStaggerGate()
    val c = CloudyTheme.colors
    val listState = rememberLazyListState()
    val collapsed = rememberCollapsedTitle(listState, headerItems = 1, thresholdPx = 80)
    var showMenu by remember { mutableStateOf(false) }
    val backdropCover = remember(recommendations) { recommendations.firstOrNull { it.track.coverUri.isNotBlank() }?.track?.coverUri.orEmpty() }

    com.markio520.cloudymusic.ui.components.CloudyRefresh(
        refreshing = refreshing,
        onRefresh = onRefreshBatch,
        enabled = recommendations.isNotEmpty(),
        indicatorTop = DetailTopBarHeight,
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        BlurredCoverBackdrop(coverUri = backdropCover, height = 384.dp, alpha = 0.75f)

        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets(),
            contentPadding = PaddingValues(top = DetailTopBarHeight, bottom = bottomContentPadding),
        ) {
            // Header (design 11): 64dp calendar card + 每日推荐 24 + meta; the note is folded under the title.
            item(key = "daily_header") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 20.dp, end = 20.dp, top = 4.dp),
                    verticalAlignment = Alignment.Bottom,
                ) {
                    DailyDateCard(month = dateMonth, day = dateDay)
                    Spacer(Modifier.width(16.dp))
                    Column(Modifier.weight(1f)) {
                        Text(
                            text = "每日推荐",
                            style = MaterialTheme.typography.displaySmall,
                            color = c.inkPrimary,
                            maxLines = 1,
                        )
                        Text(
                            text = "${recommendations.size} 首 · $dateLabel 更新",
                            fontSize = CloudyType.Secondary,
                            color = c.inkSecondary,
                            maxLines = 1,
                            modifier = Modifier.padding(top = 4.dp),
                        )
                    }
                }
            }

            if (recommendations.isNotEmpty()) {
                item(key = "daily_actions") {
                    PlayAllBar(
                        count = recommendations.size,
                        onPlayAll = onPlayAll,
                        modifier = Modifier.padding(top = 10.dp, bottom = 6.dp),
                    ) {
                        BarIconButton(
                            icon = CloudyIcons.Shuffle,
                            contentDescription = "随机播放",
                            tint = c.inkSecondary,
                            onClick = {
                                if (onShufflePlay != null) onShufflePlay() else {
                                    val idx = recommendations.indices.random()
                                    onPlayTrack(recommendations[idx].track, idx)
                                }
                            },
                        )
                        BarIconButton(
                            icon = CloudyIcons.Refresh,
                            contentDescription = "换一批",
                            tint = c.inkSecondary,
                            onClick = onRefreshBatch,
                        )
                    }
                }
            }

            if (recommendations.isEmpty()) {
                item(key = "daily_empty") {
                    EmptyStateView(
                        icon = CloudyIcons.Sparkle,
                        title = "暂无可推荐的歌曲",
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
                    contentType = { _, _ -> "recommendation" },
                ) { index, item ->
                    RecommendedTrackRow(
                        modifier = Modifier.staggerIn(staggerGate, index),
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

        DetailTopBar(title = "每日推荐", collapsed = collapsed, onBack = onBack) {
            Box {
                BarIconButton(icon = CloudyIcons.More, contentDescription = "更多", onClick = { showMenu = true })
                CloudyMenuSheet(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                    CloudyMenuItem(label = "换一批", icon = CloudyIcons.Refresh, onClick = {
                        showMenu = false
                        onRefreshBatch()
                    })
                    if (onOpenPrefs != null) {
                        CloudyMenuItem(label = "推荐偏好…", icon = CloudyIcons.Sliders, onClick = {
                            showMenu = false
                            onOpenPrefs()
                        })
                    }
                }
            }
        }
    }
}

/** 64dp calendar tile (design 11): month 10.5 over the day number, accent gradient. */
@Composable
private fun DailyDateCard(month: Int, day: Int) {
    Column(
        modifier = Modifier
            .size(64.dp)
            .shadow(12.dp, RoundedCornerShape(14.dp), spotColor = Color(0xFFE14249), ambientColor = Color(0xFFE14249))
            .clip(RoundedCornerShape(14.dp))
            .background(Brush.linearGradient(listOf(Color(0xFFFF9A7A), Color(0xFFE14249), Color(0xFF7A2E54)))),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(
            text = "${month}月",
            fontSize = CloudyType.Badge,
            lineHeight = 13.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = 0.5.sp,
            color = Color.White.copy(alpha = 0.85f),
        )
        Text(
            text = "$day",
            fontSize = CloudyType.Numeral,
            lineHeight = 26.sp,
            fontWeight = FontWeight.Bold,
            color = Color.White,
        )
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

    val sortedDisliked = rememberRows(prefs.dislikedTrackKeys.size, SnapshotRef(prefs.dislikedTrackKeys)) { prefs.dislikedTrackKeys.sorted() }
    val sortedReducedArtists = rememberRows(prefs.reducedArtists.size, SnapshotRef(prefs.reducedArtists)) { prefs.reducedArtists.sorted() }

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
                .navigationBarsPadding(),
        ) {
            PageTopBar(onBack)
            PageTitle("推荐偏好")

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(top = 12.dp, bottom = 40.dp),
            ) {
                item(key = "prefs_switches") {
                    GroupCard {
                        GroupSwitchRow("个性化推荐", prefs.personalizedEnabled, onTogglePersonalized)
                        GroupSwitchRow("记录听歌行为", prefs.recordBehaviorEnabled, onToggleRecordBehavior, divider = true)
                    }
                }

                item(key = "prefs_disliked_tracks") {
                    PrefListHeader("不喜欢的歌曲", prefs.dislikedTrackKeys.size)
                    GroupCard {
                        when {
                            sortedDisliked == null -> androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth())
                            sortedDisliked.isEmpty() -> GroupRow("暂无", titleColor = c.inkMuted)
                            else -> sortedDisliked.forEachIndexed { index, key ->
                                val track = trackLookup[key]
                                GroupRow(
                                    title = listOfNotNull(track?.title ?: key, track?.artist?.takeIf { it.isNotBlank() }).joinToString(" · "),
                                    divider = index > 0,
                                    trailing = { RestoreButton { onRestoreDislikedTrack(key) } },
                                )
                            }
                        }
                    }
                }

                item(key = "prefs_reduced_artists") {
                    PrefListHeader("减少推荐的歌手", prefs.reducedArtists.size)
                    GroupCard {
                        when {
                            sortedReducedArtists == null -> androidx.compose.material3.LinearProgressIndicator(Modifier.fillMaxWidth())
                            sortedReducedArtists.isEmpty() -> GroupRow("暂无", titleColor = c.inkMuted)
                            else -> sortedReducedArtists.forEachIndexed { index, artist ->
                                GroupRow(title = artist, divider = index > 0, trailing = { RestoreButton { onRestoreReducedArtist(artist) } })
                            }
                        }
                    }
                }

                item(key = "prefs_reset") {
                    Spacer(Modifier.height(24.dp))
                    GroupCard {
                        GroupRow("重置推荐偏好…", titleColor = c.dangerInk, chevron = false, onClick = { showResetDialog = true })
                    }
                }
            }
        }
    }

    if (showResetDialog) {
        CloudyDialog(
            title = "确认重置推荐偏好？",
            subtitle = "喜欢与歌单不受影响。",
            onDismissRequest = { showResetDialog = false },
            confirmLabel = "确认重置",
            isDanger = true,
            onConfirm = {
                showResetDialog = false
                onResetPreferences()
            },
        ) {}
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
    modifier: Modifier = Modifier,
) {
    // Design 11: each row keeps only ♥ and ⋯; TrackRow places the short reason by the title. Feedback and
    // 加入歌单 moved into the ⋯ menu, which also leads to the full song action sheet.
    var showMenu by remember { mutableStateOf(false) }
    Box(modifier.fillMaxWidth()) {
        TrackRow(
            track = item.track,
            isPlaying = isCurrent,
            isActuallyPlaying = isActuallyPlaying,
            isFavorite = isFavorite,
            onClick = onClick,
            onToggleFavorite = onToggleFavorite,
            onMoreClick = { showMenu = true },
            recommendationReason = item.reason,
        )
        Box(Modifier.align(Alignment.TopEnd).padding(end = 12.dp, top = 44.dp)) {
            CloudyMenuSheet(expanded = showMenu, onDismissRequest = { showMenu = false }) {
                CloudyMenuItem(label = "加入歌单…", icon = CloudyIcons.PlaylistAdd, onClick = {
                    showMenu = false
                    onAddToPlaylist()
                })
                if (onDislikeTrack != null) {
                    CloudyMenuItem(label = "不喜欢这首歌", icon = CloudyIcons.Dislike, onClick = {
                        showMenu = false
                        onDislikeTrack()
                    })
                }
                if (onReduceArtist != null) {
                    CloudyMenuItem(label = "减少推荐该歌手", icon = CloudyIcons.PersonOff, onClick = {
                        showMenu = false
                        onReduceArtist()
                    })
                }
                CloudyMenuItem(label = "更多操作…", icon = CloudyIcons.MoreV, onClick = {
                    showMenu = false
                    onMoreClick()
                })
            }
        }
    }
}

/** Group caption with its count at the far end. */
@Composable
private fun PrefListHeader(title: String, count: Int) {
    val c = CloudyTheme.colors
    Row(Modifier.fillMaxWidth().padding(start = 36.dp, end = 36.dp, top = 20.dp, bottom = 8.dp)) {
        Text(title, Modifier.weight(1f), fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = c.inkSecondary)
        Text("$count", fontSize = CloudyType.Secondary, color = c.inkSecondary)
    }
}

@Composable
private fun RestoreButton(onClick: () -> Unit) {
    androidx.compose.material3.TextButton(onClick = onClick, modifier = Modifier.sizeIn(minHeight = 48.dp, minWidth = 48.dp)) {
        Text("恢复", color = CloudyTheme.colors.accentInk, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold)
    }
}
