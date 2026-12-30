@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.layout.heightIn
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.components.staggerIn
import com.markio520.cloudymusic.ui.components.rememberStaggerGate
import com.markio520.cloudymusic.ui.components.pressScale
import com.markio520.cloudymusic.ui.components.cssShadow
import com.markio520.cloudymusic.ui.components.CloudyShadows
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.data.scene.SceneSource
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.PlaylistItem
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
private const val HERO_TOP_FRACTION = 0.225f
private val HEADER_HEIGHT = 52.dp
private val HeartRed = Color(0xFFFF5A64)

/**
 * 首页 (01 / 02): the chosen scene fills the page behind everything (progressive blur, light / dark
 * wash), the content scrolls over it. Greeting + avatar, the 每日推荐 line with a white play button,
 * four entry tiles (我喜欢 / 私人 FM / 最近添加 / 无损音乐) and three 最近播放 rows.
 *
 * Old home sections moved out (decisions.md item 1): 常听歌手 / 专辑 → 音乐库 歌手 / 专辑 segments,
 * 智能歌单 → 音乐库 歌单 segment, FM feedback → FM player (不喜欢, long-press 少推这位歌手).
 */
@Composable
fun DiscoverScreen(
    ui: MainUiState,
    home: HomeLibrary,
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
    /** Long-press on the scene / header opens 换场景. */
    onOpenScenePicker: () -> Unit = {},
    onScan: () -> Unit = onAddMusic,
    currentTrack: TrackItem? = null,
    onContinue: (TrackItem) -> Unit = {},
    onOpenMostPlayed: () -> Unit = {},
    onOpenPlaylist: (PlaylistItem) -> Unit = {},
) {
    val staggerGate = rememberStaggerGate()
    val c = CloudyTheme.colors
    val ink = if (c.isDark) Color.White else Color(0xFF1D1D1F)
    val sub = if (c.isDark) Color.White.copy(alpha = 0.82f) else Color(0xFF1D1D1F).copy(alpha = 0.76f)

    // Greeting and date follow the clock (re-checked every minute).
    val now by produceState(LocalDateTime.now()) {
        while (true) {
            delay(60_000)
            val next = LocalDateTime.now()
            if (next.hour != value.hour || next.toLocalDate() != value.toLocalDate()) value = next
        }
    }

    val library = ui.localTracks
    val dailyTracks = remember(recommendedTracks) { recommendedTracks.map { it.track } }
    val recentAdded = home.recentAdded
    val counts = HomeTileCounts(ui.favoriteTracks.size, recentAdded.size, home.lossless)
    val recentPlays = remember(ui.recentTracks) { ui.recentTracks.take(3) }
    val covers = Triple(
        dailyTracks.lastOrNull { it.coverUri.isNotBlank() }?.coverUri ?: home.anyCover,
        home.recentCover,
        home.losslessCover,
    )
    val libraryEmpty = library.isEmpty()
    val scanningEmpty = libraryEmpty && (ui.isScanningLocal || !ui.libraryReady)
    val longPressScene = Modifier.pointerInput(onOpenScenePicker) {
        detectTapGestures(onLongPress = { onOpenScenePicker() })
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        SceneBackground(source = sceneSource, mode = SceneMode.HOME, dark = c.isDark, dynamic = sceneDynamic)

        val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        // With nothing to recommend yet the picture steps back so 导入 is on the first screen.
        // Keep the artist line on the shaded sky even when the font grows on short screens.
        val scale = LocalDensity.current.fontScale
        val heroTop = if (libraryEmpty) maxHeight * 0.2f else minOf(
            maxHeight * HERO_TOP_FRACTION,
            maxHeight * 0.33f - with(LocalDensity.current) { (if (dailyTracks.isEmpty()) 48.sp else 68.sp).toDp() },
        )
        val heroGap = (heroTop - statusTop - HEADER_HEIGHT).coerceAtLeast(12.dp)
        val tightTiles = maxWidth < 320.dp * scale
        val narrow = maxWidth < 244.dp * scale
        val tileInset = if (narrow) 6.dp else if (tightTiles) 12.dp else 20.dp
        val gap = if (narrow) 4.dp else if (tightTiles) 6.dp else 13.dp
        val tileSize = ((maxWidth - tileInset * 2 - gap * 3) / 4).coerceAtMost(56.dp)

        LazyColumn(
            modifier = Modifier.fillMaxSize().statusBarsPadding().sideInsets(),
            contentPadding = PaddingValues(bottom = bottomContentPadding + 12.dp),
        ) {
            item(key = "home_header") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = HEADER_HEIGHT)
                        .then(longPressScene)
                        .padding(start = 20.dp, end = 12.dp, top = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = homeGreeting(now.hour),
                        modifier = Modifier.weight(1f).semantics {
                            onLongClick("更换场景") { onOpenScenePicker(); true }
                        },
                        style = sceneTextStyle(blur = 8.dp, alpha = 0.3f),
                        fontSize = 20.sp,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = (-0.2).sp,
                        color = Color.White,
                    )
                    val profile = ui.accountProfile
                    UserAvatar(
                        file = avatarFile,
                        name = if (ui.cloudDevice == null) ui.localNickname else profile?.nickname?.ifBlank { profile.username }.orEmpty(),
                        size = 32.dp,
                        onClick = onOpenMine,
                        onClickLabel = "打开我的",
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
                            .padding(start = tileInset, end = tileInset, top = 20.dp),
                        horizontalArrangement = Arrangement.spacedBy(gap),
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
                                Icon(CloudyIcons.HeartFilled, null, tint = Color.White, modifier = Modifier.size(24.dp))
                            }
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "私人 FM", "漫游", ink, sub, onPlayPrivateFm) {
                            CoverArt(covers.first, tileSize, cornerRadius = 14.dp, seed = "home-fm", fallbackIcon = CloudyIcons.Wave)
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
                            CoverArt(covers.second, tileSize, cornerRadius = 14.dp, seed = "home-recent", fallbackIcon = CloudyIcons.Clock)
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "无损音乐", tileCountLabel(counts.lossless), ink, sub, onOpenLossless) {
                            CoverArt(covers.third, tileSize, cornerRadius = 14.dp, seed = "home-lossless", fallbackIcon = CloudyIcons.Disc)
                        }
                    }
                }
            } else if (scanningEmpty) {
                item(key = "home_scanning") { Spacer(Modifier.height(12.dp)) }
                items(4) { TrackRowSkeleton(Modifier.padding(horizontal = 10.dp)) }
            } else {
                item(key = "home_empty") { EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud, onScan) }
            }

            val resume = currentTrack ?: ui.recentTracks.firstOrNull { it.playable }
            if (resume != null) {
                item(key = "home_continue") {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 12.dp)
                            .clip(RoundedCornerShape(16.dp)).background(ink.copy(alpha = 0.07f))
                            .clickable(role = Role.Button) { onContinue(resume) }.padding(10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        CoverArt(resume.coverUri, 44.dp, cornerRadius = 10.dp, seed = resume.identityKey)
                        Column(Modifier.weight(1f)) {
                            Text(if (isPlaying) "正在播放" else "继续播放", color = sub, fontSize = 12.sp)
                            Text(listOf(resume.title, resume.artist).filter { it.isNotBlank() }.joinToString(" · "), color = ink, fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        Icon(if (isPlaying) CloudyIcons.Wave else CloudyIcons.Play, null, tint = ink, modifier = Modifier.size(22.dp))
                    }
                }
            }
            if (!libraryEmpty || ui.playlists.isNotEmpty()) {
                item(key = "home_playlists") {
                    Text("我的歌单", Modifier.padding(horizontal = 20.dp, vertical = 10.dp), color = ink,
                        fontSize = 16.sp, fontWeight = FontWeight.Bold)
                    LazyRow(
                        contentPadding = PaddingValues(horizontal = 20.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        if (!libraryEmpty) item {
                            HomePlaylist("常听", home.anyCover, "most-played", ink, onOpenMostPlayed)
                        }
                        items(ui.playlists, key = { it.id }) { playlist ->
                            HomePlaylist(playlist.name, playlist.coverUri, playlist.id, ink) { onOpenPlaylist(playlist) }
                        }
                    }
                }
            }

            if (recentPlays.isNotEmpty()) {
                item(key = "home_recent_header") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(start = 20.dp, end = 12.dp, top = 24.dp, bottom = 6.dp),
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
                                .clickable(onClickLabel = "查看全部最近播放", onClick = onOpenRecentPlays)
                                .padding(horizontal = 12.dp, vertical = 16.dp),
                        )
                    }
                }
                itemsIndexed(recentPlays, key = { i, t -> "home_recent_${i}_${t.identityKey}" }) { index, track ->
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

@Composable
private fun HomePlaylist(name: String, cover: String, seed: String, ink: Color, onClick: () -> Unit) {
    Column(
        Modifier.width(96.dp).clip(RoundedCornerShape(12.dp)).clickable(role = Role.Button, onClick = onClick),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        CoverArt(cover, 96.dp, cornerRadius = 12.dp, seed = seed, fallbackIcon = CloudyIcons.Playlist)
        Text(name, fontSize = 14.sp, color = ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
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
            color = Color.White,
        )
        Row(Modifier.fillMaxWidth().padding(top = 2.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(
                Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(10.dp))
                    .clickable(onClickLabel = "打开每日推荐", role = Role.Button, onClick = onOpen)
                    .heightIn(min = 48.dp),
                verticalArrangement = Arrangement.Center,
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
                        color = Color.White,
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
                        .size(48.dp)
                        .cssShadow(CircleShape, CloudyShadows.PlayButton)
                        .clip(CircleShape)
                        .background(Color.White)
                        .clickable(onClickLabel = "播放每日推荐", onClick = onPlay),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Play, "播放每日推荐", tint = Color(0xFF1D1D1F), modifier = Modifier.size(24.dp))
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
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                role = Role.Button,
                onClick = onClick,
            ),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier
                .size(size)
                .cssShadow(shape, CloudyShadows.Tile)
                .clip(shape),
            content = art,
        )
        Text(
            text = title,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = ink,
            lineHeight = 20.sp,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            modifier = Modifier.fillMaxWidth().padding(top = 7.dp).heightIn(
                min = with(LocalDensity.current) { if (size < 40.dp * fontScale) 40.sp.toDp() else 0.dp },
            ),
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
            .heightIn(min = 56.dp)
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
                color = if (isCurrent) c.accentInk else ink,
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
                .size(48.dp)
                .clip(CircleShape)
                .clickable(onClickLabel = if (isFavorite) "取消喜欢" else "喜欢", onClick = withTapFeedback(onToggleFavorite)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) HeartRed else sub,
                modifier = Modifier.heartBounce(isFavorite).size(20.dp),
            )
        }
    }
}
