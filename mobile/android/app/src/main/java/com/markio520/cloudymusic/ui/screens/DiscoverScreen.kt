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
import androidx.compose.foundation.border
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
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.layout.ContentScale
import coil.compose.AsyncImage
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.vector.ImageVector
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

/** Where the 每日推荐 hero sits, as a fraction of the screen height (Plan A+ airy scenic top). */
private const val HERO_TOP_FRACTION = 0.31f
private val HEADER_HEIGHT = 56.dp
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
        SceneBackground(source = sceneSource, mode = SceneMode.HOME, dark = c.isDark, dynamic = sceneDynamic, heroShade = !libraryEmpty)

        val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
        // With nothing to recommend yet the picture steps back so 导入 is on the first screen.
        // Keep the artist line on the shaded sky even when the font grows on short screens.
        val scale = LocalDensity.current.fontScale
        val heroTop = if (libraryEmpty) maxHeight * 0.2f else minOf(
            maxHeight * HERO_TOP_FRACTION,
            maxHeight * 0.38f - with(LocalDensity.current) { (if (dailyTracks.isEmpty()) 58.sp else 78.sp).toDp() },
        )
        val heroGap = (heroTop - statusTop - HEADER_HEIGHT).coerceAtLeast(10.dp)
        val tightTiles = maxWidth < 320.dp * scale
        val narrow = maxWidth < 244.dp * scale
        val tileInset = if (narrow) 6.dp else if (tightTiles) 12.dp else 20.dp
        val gap = if (narrow) 4.dp else if (tightTiles) 6.dp else 13.dp
        val tileSize = ((maxWidth - tileInset * 2 - gap * 3) / 4).coerceAtMost(58.dp)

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
                        .padding(start = 20.dp, end = 12.dp, top = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(
                        modifier = Modifier.weight(1f).semantics {
                            onLongClick("更换场景") { onOpenScenePicker(); true }
                        },
                    ) {
                        Text(
                            text = homeGreeting(now.hour),
                            style = sceneTextStyle(blur = 10.dp, alpha = 0.26f),
                            fontSize = 22.sp,
                            fontWeight = FontWeight.Bold,
                            letterSpacing = (-0.3).sp,
                            color = Color.White,
                        )
                        Text(
                            text = homeDateSubtitle(now.toLocalDate()),
                            style = sceneTextStyle(blur = 8.dp, alpha = 0.24f),
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = Color.White.copy(alpha = 0.84f),
                        )
                    }
                    val profile = ui.accountProfile
                    UserAvatar(
                        file = avatarFile,
                        name = if (ui.cloudDevice == null) ui.localNickname else profile?.nickname?.ifBlank { profile.username }.orEmpty(),
                        size = 34.dp,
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
                            .padding(start = tileInset, end = tileInset, top = 24.dp),
                        horizontalArrangement = Arrangement.spacedBy(gap),
                    ) {
                        val tilePx = with(LocalDensity.current) { tileSize.toPx() }
                        val tileShape = RoundedCornerShape(16.dp)
                        EntryTile(Modifier.weight(1f), tileSize, "我喜欢", tileCountLabel(counts.favorites), ink, sub, onOpenFavorites) {
                            Box(
                                Modifier
                                    .fillMaxSize()
                                    .background(Brush.linearGradient(listOf(Color(0xFFF55762), Color(0xFFC41836))))
                                    .background(
                                        Brush.radialGradient(
                                            0f to Color(0xFFFFAEB6).copy(alpha = 0.92f),
                                            0.58f to Color.Transparent,
                                            center = Offset(tilePx * 0.28f, tilePx * 0.22f),
                                            radius = tilePx,
                                        ),
                                    )
                                    .border(0.75.dp, Color.White.copy(alpha = 0.28f), tileShape),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(CloudyIcons.HeartFilled, null, tint = Color.White, modifier = Modifier.size(24.dp))
                            }
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "私人 FM", "漫游", ink, sub, onPlayPrivateFm) {
                            val hasCover = CrystalCoverTile(
                                coverUri = covers.first,
                                icon = CloudyIcons.Wave,
                                dark = c.isDark,
                                tintLight = Color(0xFF2B6CE0),
                                tintDark = Color(0xFF7EB8FF),
                                glowLight = Color(0xFF569EF5),
                                glowDark = Color(0xFF5CA8FF),
                                tilePx = tilePx,
                                shape = tileShape,
                            )
                            if (ui.isPrivateFm && isPlaying) {
                                AnimatedEqBars(
                                    isPlaying = true,
                                    color = if (hasCover || c.isDark) Color.White else Color(0xFF2B6CE0),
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
                            CrystalCoverTile(
                                coverUri = covers.second,
                                icon = CloudyIcons.Clock,
                                dark = c.isDark,
                                tintLight = Color(0xFFC97A16),
                                tintDark = Color(0xFFF6BC6E),
                                glowLight = Color(0xFFF2A84C),
                                glowDark = Color(0xFFFABA62),
                                tilePx = tilePx,
                                shape = tileShape,
                            )
                        }
                        EntryTile(Modifier.weight(1f), tileSize, "无损音乐", tileCountLabel(counts.lossless), ink, sub, onOpenLossless) {
                            CrystalCoverTile(
                                coverUri = covers.third,
                                icon = CloudyIcons.Disc,
                                dark = c.isDark,
                                tintLight = Color(0xFF178C5E),
                                tintDark = Color(0xFF62DCA8),
                                glowLight = Color(0xFF34BA86),
                                glowDark = Color(0xFF40D498),
                                tilePx = tilePx,
                                shape = tileShape,
                            )
                        }
                    }
                }
            } else if (scanningEmpty) {
                item(key = "home_scanning") { Spacer(Modifier.height(12.dp)) }
                items(4) { TrackRowSkeleton(Modifier.padding(horizontal = 10.dp)) }
            } else {
                item(key = "home_empty") { EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud, onScan) }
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

/**
 * Quick-entry tile artwork: displays the real album cover when [coverUri] loads cleanly, and falls
 * back to the Plan A+ frosted crystal icon surface whenever the cover is blank or missing.
 * Returns true if a real cover image is displayed.
 */
@Composable
private fun CrystalCoverTile(
    coverUri: String,
    icon: ImageVector,
    dark: Boolean,
    tintLight: Color,
    tintDark: Color,
    glowLight: Color,
    glowDark: Color,
    tilePx: Float,
    shape: RoundedCornerShape,
): Boolean {
    var failed by remember(coverUri) { mutableStateOf(coverUri.isBlank()) }
    var loaded by remember(coverUri) { mutableStateOf(false) }
    val baseBg = if (dark) Color.White.copy(alpha = 0.085f) else Color.White.copy(alpha = 0.84f)
    val glowColor = if (dark) glowDark.copy(alpha = 0.24f) else glowLight.copy(alpha = 0.22f)
    val edge = if (dark) Color.White.copy(alpha = 0.14f) else Color.White.copy(alpha = 0.96f)
    val tint = if (dark) tintDark else tintLight
    Box(
        Modifier
            .fillMaxSize()
            .background(baseBg)
            .background(
                Brush.radialGradient(
                    0f to glowColor,
                    0.68f to Color.Transparent,
                    center = Offset(tilePx * 0.28f, tilePx * 0.22f),
                    radius = tilePx * 0.95f,
                ),
            )
            .border(1.dp, edge, shape),
        contentAlignment = Alignment.Center,
    ) {
        if (!loaded || failed) {
            Icon(icon, null, tint = tint, modifier = Modifier.size(23.dp))
        }
        if (!failed) {
            AsyncImage(
                model = coverUri,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                onSuccess = { loaded = true },
                onError = { failed = true; loaded = false },
                modifier = Modifier.fillMaxSize().clip(shape),
            )
        }
    }
    return loaded && !failed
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
        Row(
            modifier = Modifier
                .clip(CircleShape)
                .background(Color.White.copy(alpha = 0.20f))
                .border(0.75.dp, Color.White.copy(alpha = 0.30f), CircleShape)
                .padding(start = 8.dp, end = 10.dp, top = 3.dp, bottom = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Box(Modifier.size(5.5.dp).clip(CircleShape).background(Color.White))
            Text(
                text = headline,
                style = sceneTextStyle(blur = 6.dp, alpha = 0.24f),
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                color = Color.White,
            )
        }
        Row(Modifier.fillMaxWidth().padding(top = 6.dp), verticalAlignment = Alignment.CenterVertically) {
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
                    letterSpacing = (-0.3).sp,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (artists.isNotEmpty()) {
                    Text(
                        text = artists,
                        style = shadowed,
                        fontSize = 12.5.sp,
                        color = Color.White.copy(alpha = 0.92f),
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
                        .size(52.dp)
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.20f))
                        .border(0.75.dp, Color.White.copy(alpha = 0.30f), CircleShape)
                        .clickable(onClickLabel = "播放每日推荐", onClick = onPlay)
                        .padding(4.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .cssShadow(CircleShape, CloudyShadows.PlayButton)
                            .clip(CircleShape)
                            .background(Color.White),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(CloudyIcons.Play, "播放每日推荐", tint = Color(0xFF181A20), modifier = Modifier.size(22.dp))
                    }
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
    val shape = RoundedCornerShape(16.dp)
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
