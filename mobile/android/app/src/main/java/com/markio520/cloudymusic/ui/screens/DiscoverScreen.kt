@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
import com.markio520.cloudymusic.ui.components.pressScale
import com.markio520.cloudymusic.ui.components.heartBounce
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyMusicLibrary
import com.markio520.cloudymusic.ui.components.SceneBackground
import com.markio520.cloudymusic.ui.components.SceneMode
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.time.LocalDateTime
import kotlinx.coroutines.delay

/** Where the 每日推荐 label sits, as a fraction of the screen height (HB1/HB2: 316dp of 915dp). */
private const val HERO_TOP_FRACTION = 0.345f
private val HEADER_HEIGHT = 44.dp
private val HeartRed = Color(0xFFFF5A64)

/**
 * 首页 (01 / 02): the chosen scene fills the page behind everything (progressive blur, light / dark
 * wash), the content scrolls over it. Greeting + avatar, the 每日推荐 line with a white play button,
 * four entry tiles (我喜欢 / 私人 FM / 最近添加 / 无损音乐) and three 最近播放 rows.
 *
 * Old home sections moved out (decisions.md item 1): 常听歌手 / 专辑 → 音乐库 歌手 / 专辑 segments,
 * 智能歌单 → 音乐库 歌单 segment, FM feedback → FM player (不喜欢, long-press 少推这位歌手),
 * 远端续播 → the slim row above 最近播放 (only when a remote position exists).
 */
@Composable
fun DiscoverScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    sceneSource: SceneSource,
    sceneDynamic: Boolean,
    recommendedTracks: List<RecommendedTrack>,
    avatarFile: java.io.File?,
    onOpenMine: () -> Unit,
    onPlayDaily: (List<TrackItem>) -> Unit,
    onOpenDailyList: () -> Unit,
    onOpenFavorites: () -> Unit,
    onPlayPrivateFm: () -> Unit,
    /** Tracks added in the last [RECENT_ADDED_WINDOW_DAYS] days (may be empty). */
    onOpenRecentAdded: (List<TrackItem>) -> Unit,
    onOpenLossless: () -> Unit,
    onOpenRecentPlays: () -> Unit,
    onPlayRecent: (List<TrackItem>, Int) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onOpenTrackActions: (TrackItem) -> Unit,
    onAddMusic: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    remoteContinuation: RemoteContinuationInfo? = null,
    onContinueRemotePlayback: (RemoteContinuationInfo) -> Unit = {},
    onRematchRemotePlayback: (RemoteContinuationInfo) -> Unit = {},
    /** Long-press on the scene / header opens 换场景. */
    onOpenScenePicker: () -> Unit = {},
) {
    val staggerGate = rememberStaggerGate()
    val c = CloudyTheme.colors
    val ink = if (c.isDark) Color.White else Color(0xFF1D1D1F)
    val sub = if (c.isDark) Color.White.copy(alpha = 0.7f) else Color(0xFF1D1D1F).copy(alpha = 0.6f)

    // Greeting and date follow the clock (re-checked every minute).
    val now by produceState(LocalDateTime.now()) {
        while (true) {
            delay(60_000)
            val next = LocalDateTime.now()
            if (next.hour != value.hour || next.toLocalDate() != value.toLocalDate()) value = next
        }
    }
    val nowMs = remember(now.toLocalDate()) { System.currentTimeMillis() }

    val library = ui.localTracks
    val dailyTracks = remember(recommendedTracks) { recommendedTracks.map { it.track } }
    val recentAdded = remember(library, nowMs) { recentlyAddedTracks(library, nowMs) }
    val counts = remember(library, ui.favoriteTracks.size, nowMs) { homeTileCounts(library, ui.favoriteTracks.size, nowMs) }
    val recentPlays = remember(ui.recentTracks) { ui.recentTracks.take(3) }
    val covers = remember(library, dailyTracks, recentAdded) {
        val withCover = library.filter { it.coverUri.isNotBlank() }
        Triple(
            (dailyTracks.lastOrNull { it.coverUri.isNotBlank() } ?: withCover.firstOrNull())?.coverUri.orEmpty(),
            (recentAdded.firstOrNull { it.coverUri.isNotBlank() } ?: withCover.maxByOrNull { it.addedAt })?.coverUri.orEmpty(),
            withCover.firstOrNull { it.isLossless }?.coverUri.orEmpty(),
        )
    }
    val libraryEmpty = library.isEmpty()
    val scanningEmpty = libraryEmpty && (ui.isScanningLocal || !ui.libraryReady)
    val longPressScene = Modifier.pointerInput(onOpenScenePicker) {
        detectTapGestures(onLongPress = { onOpenScenePicker() })
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        SceneBackground(source = sceneSource, mode = SceneMode.HOME, dark = c.isDark, dynamic = sceneDynamic)

        val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        val heroGap = (maxHeight * HERO_TOP_FRACTION - statusTop - HEADER_HEIGHT).coerceAtLeast(24.dp)
        // 4 tiles + 3 × 13dp gaps inside 20dp side padding: 83dp on a 412dp-wide screen.
        val tileSize = ((maxWidth - 40.dp - 39.dp) / 4).coerceAtLeast(56.dp)

        LazyColumn(
            modifier = Modifier.fillMaxSize().statusBarsPadding(),
            contentPadding = PaddingValues(bottom = bottomContentPadding + 12.dp),
        ) {
            item(key = "home_header") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(HEADER_HEIGHT)
                        .then(longPressScene)
                        .padding(start = 20.dp, end = 20.dp, top = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = homeGreeting(now.hour),
                        modifier = Modifier.weight(1f),
                        style = sceneTextStyle(blur = 8.dp, alpha = 0.3f),
                        fontSize = 20.sp,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = (-0.2).sp,
                        color = Color.White,
                    )
                    val profile = ui.accountProfile
                    UserAvatar(
                        file = avatarFile,
                        name = profile?.nickname?.ifBlank { profile.username }.orEmpty(),
                        size = 32.dp,
                        onClick = onOpenMine,
                        onScene = true,
                    )
                }
            }

            // The clear upper part of the scene; long-press here changes it.
            item(key = "home_scene_gap") {
                Box(Modifier.fillMaxWidth().height(heroGap).then(longPressScene))
            }

            if (!libraryEmpty) {
                item(key = "home_daily") {
                    DailyHero(
                        headline = dailyHeadline(now.toLocalDate()),
                        title = dailyTitle(dailyTracks).ifBlank { "今日推荐生成中" },
                        artists = dailyArtists(dailyTracks),
                        canPlay = dailyTracks.isNotEmpty(),
                        onOpen = onOpenDailyList,
                        onPlay = { onPlayDaily(dailyTracks) },
                    )
                }
                item(key = "home_tiles") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 20.dp, end = 20.dp, top = 34.dp),
                        horizontalArrangement = Arrangement.spacedBy(13.dp),
                    ) {
                        val tilePx = with(LocalDensity.current) { tileSize.toPx() }
                        EntryTile(Modifier.weight(1f), tileSize, "我喜欢", tileCountLabel(counts.favorites), ink, sub, onOpenFavorites) {
                            Box(
                                Modifier
                                    .fillMaxSize()
                                    .background(Brush.linearGradient(listOf(Color(0xFFF2545B), Color(0xFFB3122E))))
                                    .background(
                                        Brush.radialGradient(
                                            0f to Color(0xFFFF9AA2),
                                            0.6f to Color.Transparent,
                                            center = Offset(tilePx * 0.3f, tilePx * 0.25f),
                                            radius = tilePx,
                                        ),
                                    ),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(Icons.Rounded.Favorite, null, tint = Color.White, modifier = Modifier.size(28.dp))
                            }
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "私人 FM", "漫游", ink, sub, onPlayPrivateFm) {
                            CoverArt(covers.first, tileSize, cornerRadius = 14.dp, seed = "home-fm")
                            if (ui.isPrivateFm && isPlaying) {
                                AnimatedEqBars(
                                    isPlaying = true,
                                    color = Color.White,
                                    barCount = 4,
                                    maxHeight = 14.dp,
                                    modifier = Modifier.align(Alignment.BottomStart).padding(8.dp),
                                )
                            }
                        }
                        EntryTile(
                            Modifier.weight(1f), tileSize, "最近添加", tileCountLabel(counts.recentAdded), ink, sub,
                            { onOpenRecentAdded(recentAdded) },
                        ) {
                            CoverArt(covers.second, tileSize, cornerRadius = 14.dp, seed = "home-recent")
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "无损音乐", tileCountLabel(counts.lossless), ink, sub, onOpenLossless) {
                            CoverArt(covers.third, tileSize, cornerRadius = 14.dp, seed = "home-lossless")
                        }
                    }
                }
            } else if (scanningEmpty) {
                item(key = "home_scanning") { Spacer(Modifier.height(12.dp)) }
                items(4) { TrackRowSkeleton(Modifier.padding(horizontal = 10.dp)) }
            } else {
                item(key = "home_empty") { EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud) }
            }

            if (remoteContinuation != null) {
                item(key = "home_remote_continue") {
                    RemoteContinueRow(
                        continuation = remoteContinuation,
                        ink = ink,
                        onClick = {
                            if (remoteContinuation.needsRematch) onRematchRemotePlayback(remoteContinuation)
                            else onContinueRemotePlayback(remoteContinuation)
                        },
                    )
                }
            }

            if (recentPlays.isNotEmpty()) {
                item(key = "home_recent_header") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 20.dp, end = 12.dp, top = if (remoteContinuation != null) 14.dp else 24.dp, bottom = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "最近播放",
                            modifier = Modifier.weight(1f),
                            fontSize = 16.sp,
                            fontWeight = FontWeight.Bold,
                            letterSpacing = (-0.2).sp,
                            color = ink,
                        )
                        Text(
                            text = "全部",
                            fontSize = 13.sp,
                            color = sub,
                            modifier = Modifier
                                .clip(CircleShape)
                                .clickable(onClick = onOpenRecentPlays)
                                .padding(horizontal = 8.dp, vertical = 6.dp),
                        )
                    }
                }
                itemsIndexed(recentPlays, key = { _, t -> "home_recent_${t.identityKey}" }) { index, track ->
                    RecentRow(
                        modifier = Modifier.staggerIn(staggerGate, index),
                        track = track,
                        isCurrent = track.identityKey == currentPlayingKey,
                        isFavorite = track.identityKey in ui.favoriteKeys,
                        ink = ink,
                        sub = sub,
                        onClick = { onPlayRecent(ui.recentTracks, index) },
                        onLongClick = { onOpenTrackActions(track) },
                        onToggleFavorite = { onToggleFavorite(track) },
                    )
                }
            }
        }
    }
}

/** White scene text with the soft drop shadow used across the home mocks. */
@Composable
private fun sceneTextStyle(blur: Dp, alpha: Float): TextStyle {
    val px = with(LocalDensity.current) { blur.toPx() to 1.dp.toPx() }
    return TextStyle(shadow = Shadow(Color.Black.copy(alpha = alpha), Offset(0f, px.second), px.first))
}

@Composable
private fun DailyHero(
    headline: String,
    title: String,
    artists: String,
    canPlay: Boolean,
    onOpen: () -> Unit,
    onPlay: () -> Unit,
) {
    val shadowed = sceneTextStyle(blur = 10.dp, alpha = 0.35f)
    Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp)) {
        Text(
            text = headline,
            style = shadowed,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = Color.White.copy(alpha = 0.85f),
        )
        Row(Modifier.fillMaxWidth().padding(top = 2.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(
                Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(10.dp))
                    .clickable(onClickLabel = "打开每日推荐", onClick = onOpen),
            ) {
                Text(
                    text = title,
                    style = shadowed,
                    fontSize = 22.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.2).sp,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (artists.isNotEmpty()) {
                    Text(
                        text = artists,
                        style = shadowed,
                        fontSize = 12.5.sp,
                        color = Color.White.copy(alpha = 0.85f),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }
            }
            if (canPlay) {
                Spacer(Modifier.width(12.dp))
                Box(
                    modifier = Modifier
                        .size(46.dp)
                        .shadow(8.dp, CircleShape, ambientColor = Color.Black.copy(alpha = 0.4f), spotColor = Color.Black.copy(alpha = 0.4f))
                        .clip(CircleShape)
                        .background(Color.White)
                        .clickable(onClickLabel = "播放每日推荐", onClick = onPlay),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Rounded.PlayArrow, "播放每日推荐", tint = Color(0xFF1D1D1F), modifier = Modifier.size(24.dp))
                }
            }
        }
    }
}

@Composable
private fun EntryTile(
    modifier: Modifier,
    size: Dp,
    title: String,
    meta: String,
    ink: Color,
    sub: Color,
    onClick: () -> Unit,
    art: @Composable androidx.compose.foundation.layout.BoxScope.() -> Unit,
) {
    val shape = RoundedCornerShape(14.dp)
    Column(
        modifier
            .pressScale()
            .clip(RoundedCornerShape(16.dp))
            .clickable(onClickLabel = title, onClick = onClick),
    ) {
        Box(
            Modifier
                .size(size)
                .shadow(8.dp, shape, ambientColor = Color.Black.copy(alpha = 0.45f), spotColor = Color.Black.copy(alpha = 0.45f))
                .clip(shape),
            content = art,
        )
        Text(
            text = title,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = ink,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 7.dp),
        )
        Text(text = meta, fontSize = 11.5.sp, color = sub, maxLines = 1)
    }
}

@Composable
private fun RecentRow(
    track: TrackItem,
    isCurrent: Boolean,
    isFavorite: Boolean,
    ink: Color,
    sub: Color,
    onClick: () -> Unit,
    onLongClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 4.dp)
            .height(56.dp)
            .clip(RoundedCornerShape(12.dp))
            .combinedClickable(onClick = onClick, onLongClickLabel = "更多操作", onLongClick = onLongClick)
            .padding(start = 16.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        CoverArt(track.coverUri, 42.dp, cornerRadius = 8.dp, seed = track.identityKey)
        Column(Modifier.weight(1f)) {
            Text(
                text = track.title.ifBlank { "未知曲目" },
                fontSize = 15.sp,
                color = if (isCurrent) c.accent else ink,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val line = artistAlbumLine(track)
            if (line.isNotEmpty()) {
                Text(text = line, fontSize = 12.5.sp, color = sub, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        Box(
            Modifier
                .size(40.dp)
                .clip(CircleShape)
                .clickable(onClickLabel = if (isFavorite) "取消红心" else "红心收藏", onClick = onToggleFavorite),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                contentDescription = if (isFavorite) "已红心" else "红心",
                tint = if (isFavorite) HeartRed else sub,
                modifier = Modifier.heartBounce(isFavorite).size(20.dp),
            )
        }
    }
}

/** 远端续播 as one slim row above 最近播放 (decisions.md item 1); only rendered when a remote position exists. */
@Composable
private fun RemoteContinueRow(
    continuation: RemoteContinuationInfo,
    ink: Color,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val device = continuation.deviceName.ifBlank { "其他设备" }
    val title = continuation.song.title.ifBlank { "未知曲目" }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 16.dp, end = 16.dp, top = 22.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(if (c.isDark) Color.White.copy(alpha = 0.08f) else Color.White.copy(alpha = 0.55f))
            .clickable(onClick = onClick)
            .height(44.dp)
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(Icons.Rounded.Devices, null, tint = c.accent, modifier = Modifier.size(16.dp))
        Text(
            text = "$device 上的「$title」",
            fontSize = 12.5.sp,
            color = ink,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Text(
            text = if (continuation.needsRematch) "重新匹配" else "继续播放",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = c.accent,
        )
    }
}
