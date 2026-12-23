@file:OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)

package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.PersonOff
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.ThumbDownOffAlt
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.data.cloud.RemoteContinuationInfo
import com.markio520.cloudymusic.data.recommend.RecommendedTrack
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.model.albumsMatching
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.EmptyMusicLibrary
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.isActive

@Composable
fun DiscoverScreen(
    ui: MainUiState,
    currentPlayingKey: String?,
    isPlaying: Boolean,
    bottomContentPadding: Dp,
    onOpenLibrary: () -> Unit,
    onOpenSearch: () -> Unit,
    onPlayPrivateFm: () -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenRecentAlbums: (List<TrackItem>) -> Unit,
    onOpenDailyMore: (List<TrackItem>) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onOpenTrackActions: ((TrackItem) -> Unit)? = null,
    onAddMusic: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
    recommendedTracks: List<RecommendedTrack>,
    playStats: Map<String, com.markio520.cloudymusic.data.stats.TrackPlayStats>,
    onRefreshDaily: () -> Unit = {},
    onOpenDailyList: (() -> Unit)? = null,
    onOpenSmartPlaylists: () -> Unit = {},
    onOpenArtist: (String) -> Unit = {},
    onOpenAlbumDetail: ((String, String) -> Unit)? = null,
    remoteContinuation: RemoteContinuationInfo? = null,
    onContinueRemotePlayback: (RemoteContinuationInfo) -> Unit = {},
    onRematchRemotePlayback: (RemoteContinuationInfo) -> Unit = {},
    onFmDislike: () -> Unit = {},
    onFmReduceArtist: () -> Unit = {},
) {
    val c = CloudyTheme.colors
    val allTracks = remember(ui.recentTracks, ui.localTracks, ui.favoriteTracks) {
        val map = LinkedHashMap<String, TrackItem>()
        ui.recentTracks.forEach { map[it.identityKey] = it }
        ui.favoriteTracks.forEach { map.putIfAbsent(it.identityKey, it) }
        ui.localTracks.forEach { map.putIfAbsent(it.identityKey, it) }
        map.values.filter { it.playable }
    }

    val dailyTracks = remember(recommendedTracks) { recommendedTracks.map { it.track } }
    val dailyReasonMap = remember(recommendedTracks) {
        recommendedTracks.associate { it.track.identityKey to it.reason }
    }
    val visibleDailyTracks = remember(dailyTracks) { dailyTracks.take(5) }

    val albums = remember(allTracks, ui.recentTracks) { allTracks.albumsMatching(ui.recentTracks) }
    val frequentArtists = remember(ui.localTracks, playStats) {
        ui.localTracks.flatMap { track ->
            val count = playStats[track.identityKey]?.effectivePlayCount ?: 0
            if (count == 0 || track.artist.isBlank() || track.artist == "未知艺术家") emptyList()
            else com.markio520.cloudymusic.data.discovery.SmartDiscoveryEngine.splitArtists(track.artist)
                .map { name -> Triple(name, count, track.coverUri) }
        }.groupBy { it.first }.map { (name, plays) ->
            Triple(name, plays.sumOf { it.second }, plays.firstOrNull { it.third.isNotBlank() }?.third.orEmpty())
        }.sortedByDescending { it.second }.take(8)
    }
    val showFm = allTracks.any { it.playable }
    val secondaryDiscCover = remember(allTracks) {
        allTracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty()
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
            contentPadding = PaddingValues(bottom = bottomContentPadding),
        ) {
            // Top Nav: 发现 / 音乐库
            stickyHeader {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(c.background)
                        .padding(start = 18.dp, end = 18.dp, top = 12.dp, bottom = 16.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(18.dp),
                    ) {
                        Text(
                            text = "发现",
                            fontSize = 22.sp,
                            fontWeight = FontWeight.ExtraBold,
                            letterSpacing = (-0.4).sp,
                            color = c.inkPrimary,
                        )
                        Text(
                            text = "音乐库",
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkSecondary,
                            modifier = Modifier
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = onOpenLibrary,
                                )
                                .padding(bottom = 1.dp),
                        )
                    }
                    CircularIconButton(
                        icon = Icons.Rounded.Search,
                        contentDescription = "搜索",
                        onClick = onOpenSearch,
                    )
                }
            }

            // Cross-Device Continuation Card (C04) — only shown when remote continuation exists
            if (remoteContinuation != null) {
                item(key = "remote_continuation") {
                    CrossDeviceContinueCard(
                        continuation = remoteContinuation,
                        onContinuePlay = onContinueRemotePlayback,
                        onRematch = onRematchRemotePlayback,
                        modifier = Modifier.padding(horizontal = 18.dp),
                    )
                    Spacer(Modifier.height(16.dp))
                }
            }

            // Hero Card: Layered Frosted Private FM Card + Dual Peeking Vinyl Discs
            if (showFm) {
                item(key = "private_fm_hero") {
                    PrivateFmHeroSection(
                        isPlaying = ui.isPrivateFm && isPlaying,
                        secondaryCoverUri = secondaryDiscCover,
                        onClick = onPlayPrivateFm,
                    )
                    if (ui.isPrivateFm) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(start = 18.dp, end = 18.dp, top = 10.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            FmFeedbackPill(
                                icon = Icons.Rounded.ThumbDownOffAlt,
                                label = "不喜欢当前歌曲",
                                onClick = onFmDislike,
                            )
                            FmFeedbackPill(
                                icon = Icons.Rounded.PersonOff,
                                label = "少推这位歌手",
                                onClick = onFmReduceArtist,
                            )
                        }
                    }
                    Spacer(Modifier.height(18.dp))
                }
            }

            // Smart Playlists Quick Entry Strip (I01/I02)
            if (allTracks.isNotEmpty()) {
                item(key = "smart_playlists_strip") {
                    GlassCard(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 18.dp),
                        cornerRadius = CloudyCorners.Card,
                        padding = 12.dp,
                        onClick = onOpenSmartPlaylists,
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(32.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(c.accentSoft),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(
                                        imageVector = Icons.Rounded.AutoAwesome,
                                        contentDescription = null,
                                        tint = c.accent,
                                        modifier = Modifier.size(17.dp),
                                    )
                                }
                                Column {
                                    Text(
                                        text = "智能歌单",
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = c.inkPrimary,
                                    )
                                    Text(
                                        text = "无损精选、常回听、拾遗与自定义规则",
                                        fontSize = 11.5.sp,
                                        color = c.inkSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                            }
                            Icon(
                                imageVector = Icons.Rounded.ChevronRight,
                                contentDescription = null,
                                tint = c.inkMuted,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(20.dp))
                }
            }

            // Section: 每日推荐
            if (ui.isScanningLocal && allTracks.isEmpty()) {
                item {
                    SectionTitleRow(
                        title = "每日推荐",
                        onPlayAll = null,
                        actionLabel = null,
                        onActionClick = null,
                        trailingLabel = null,
                        onTrailingClick = null,
                    )
                }
                items(4) { TrackRowSkeleton() }
            } else if (allTracks.isEmpty()) {
                item {
                    EmptyMusicLibrary(onAddMusic, onOpenPrivateCloud)
                }
            } else {
                if (visibleDailyTracks.isNotEmpty()) {
                    item(key = "daily_header") {
                        SectionTitleRow(
                            title = "每日推荐",
                            onPlayAll = { onPlayTracks(dailyTracks, 0) },
                            actionLabel = "换一批",
                            onActionClick = onRefreshDaily,
                            trailingLabel = "查看列表",
                            onTrailingClick = {
                                if (onOpenDailyList != null) {
                                    onOpenDailyList()
                                } else {
                                    onOpenDailyMore(dailyTracks)
                                }
                            },
                        )
                    }

                    itemsIndexed(visibleDailyTracks, key = { _, t -> "daily_${t.identityKey}" }) { idx, track ->
                        val reason = dailyReasonMap[track.identityKey]
                        Column(modifier = Modifier.padding(horizontal = 10.dp)) {
                            TrackRow(
                                track = track,
                                recommendationReason = reason.orEmpty(),
                                isPlaying = track.identityKey == currentPlayingKey,
                                isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                                isFavorite = track.identityKey in ui.favoriteKeys,
                                onClick = { onPlayTracks(dailyTracks, idx) },
                                onToggleFavorite = { onToggleFavorite(track) },
                                onPlayNext = { onPlayNext(track) },
                                onAddToPlaylist = { onRequestAddToPlaylist(track) },
                                onMoreClick = onOpenTrackActions?.let { cb -> { cb(track) } },
                            )
                        }
                    }
                }

                // Section: Frameless 3-Column 最近听过的专辑 Gallery
                if (albums.isNotEmpty()) {
                    item(key = "recent_albums") {
                        Spacer(Modifier.height(20.dp))
                        SectionTitleRow(
                            title = "最近听过的专辑",
                            onPlayAll = null,
                            actionLabel = null,
                            onActionClick = null,
                            trailingLabel = "全部",
                            onTrailingClick = { onOpenRecentAlbums(albums.flatMap { it.tracks }) },
                        )
                        Spacer(Modifier.height(4.dp))
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 18.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            val topThree = albums.take(3)
                            topThree.forEach { album ->
                                AlbumGalleryCard(
                                    title = album.name,
                                    subtitle = "",
                                    coverUri = album.coverUri,
                                    qualityBadge = null,
                                    showPlayOverlay = false,
                                    onClick = {
                                        if (onOpenAlbumDetail != null) {
                                            onOpenAlbumDetail(album.name, album.artist)
                                        } else {
                                            onOpenAlbum(album)
                                        }
                                    },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            repeat((3 - topThree.size).coerceAtLeast(0)) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }

                // Section: 常听歌手 (natural collapse when empty)
                if (frequentArtists.isNotEmpty()) {
                    item(key = "frequent_artists") {
                        Spacer(Modifier.height(22.dp))
                        SectionTitleRow(
                            title = "常听歌手",
                            onPlayAll = null,
                            actionLabel = null,
                            onActionClick = null,
                            trailingLabel = null,
                            onTrailingClick = null,
                        )
                        LazyRow(
                            contentPadding = PaddingValues(horizontal = 18.dp),
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            items(frequentArtists, key = { "fav_artist_${it.first}" }) { (artistName, count, coverUri) ->
                                Column(
                                    modifier = Modifier
                                        .width(84.dp)
                                        .clip(RoundedCornerShape(CloudyCorners.Card))
                                        .clickable { onOpenArtist(artistName) }
                                        .padding(vertical = 4.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                ) {
                                    CoverArt(
                                        coverUri = coverUri,
                                        size = 64.dp,
                                        cornerRadius = 32.dp,
                                    )
                                    Spacer(Modifier.height(6.dp))
                                    Text(
                                        text = artistName,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = c.inkPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = "$count 次",
                                        fontSize = 11.sp,
                                        color = c.inkMuted,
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

@Composable
private fun FmFeedbackPill(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(c.surface)
            .border(1.dp, c.hairline, CircleShape)
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        Icon(icon, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(14.dp))
        Text(label, fontSize = 12.sp, fontWeight = FontWeight.Medium, color = c.inkSecondary)
    }
}

@Composable
private fun SectionTitleRow(
    title: String,
    onPlayAll: (() -> Unit)?,
    actionLabel: String?,
    onActionClick: (() -> Unit)?,
    trailingLabel: String?,
    onTrailingClick: (() -> Unit)?,
) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 18.dp, end = 18.dp, bottom = 10.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = title,
                fontSize = 18.5.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = (-0.3).sp,
                color = c.inkPrimary,
            )
            if (onPlayAll != null) {
                Box(
                    modifier = Modifier
                        .size(24.dp)
                        .clip(CircleShape)
                        .background(c.iconBtnSurface)
                        .border(1.dp, c.hairline, CircleShape)
                        .clickable(onClick = onPlayAll),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.PlayArrow,
                        contentDescription = "播放全部",
                        tint = c.inkPrimary,
                        modifier = Modifier.size(14.dp),
                    )
                }
            }
        }
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (actionLabel != null && onActionClick != null) {
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(c.hoverVeil)
                        .clickable(onClick = onActionClick)
                        .padding(horizontal = 9.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Refresh,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(13.dp),
                    )
                    Text(
                        text = actionLabel,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = c.accent,
                    )
                }
            }
            if (trailingLabel != null && onTrailingClick != null) {
                Row(
                    modifier = Modifier
                        .clip(CircleShape)
                        .clickable(onClick = onTrailingClick)
                        .padding(horizontal = 4.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = trailingLabel,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium,
                        color = c.inkSecondary,
                    )
                    Icon(
                        imageVector = Icons.Rounded.ChevronRight,
                        contentDescription = null,
                        tint = c.inkSecondary,
                        modifier = Modifier.size(15.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun PrivateFmHeroSection(
    isPlaying: Boolean,
    secondaryCoverUri: String,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    var discAngle by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(isPlaying) {
        var last = System.nanoTime()
        while (isActive && isPlaying) {
            val now = androidx.compose.runtime.withFrameNanos { it }
            discAngle = (discAngle + (now - last) / 1_000_000_000f * 15f) % 360f
            last = now
        }
    }

    val vinylDeep = lerp(Color(0xFF0E1017), c.accent, 0.35f)
    val vinylHi = c.accentBright.copy(alpha = 0.78f)

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 18.dp)
            .height(160.dp)
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick,
            ),
    ) {
        // Peeking Album Disc 2 (rightmost)
        Box(
            modifier = Modifier
                .align(Alignment.CenterStart)
                .offset(x = 248.dp)
                .size(118.dp)
                .clip(CircleShape)
                .background(
                    Brush.linearGradient(listOf(c.surfaceElevated, c.accent.copy(alpha = 0.28f))),
                )
                .border(1.dp, Color.White.copy(alpha = 0.22f), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (secondaryCoverUri.isNotBlank()) {
                AsyncImage(
                    model = secondaryCoverUri,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            }
            Box(
                modifier = Modifier
                    .size(28.dp)
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.80f)),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(c.accent),
                )
            }
        }

        // Peeking Translucent Accent Vinyl Disc 1
        Box(
            modifier = Modifier
                .align(Alignment.CenterStart)
                .offset(x = 114.dp)
                .size(134.dp)
                .graphicsLayer { rotationZ = discAngle }
                .clip(CircleShape)
                .background(
                    Brush.radialGradient(
                        colors = listOf(vinylHi, c.accent, vinylDeep),
                    ),
                ),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(7.dp)
                    .border(1.dp, Color.White.copy(alpha = 0.24f), CircleShape),
            )
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(20.dp)
                    .border(1.dp, Color.White.copy(alpha = 0.14f), CircleShape),
            )
            Box(
                modifier = Modifier
                    .size(44.dp)
                    .clip(CircleShape)
                    .background(Color.Black.copy(alpha = 0.22f))
                    .border(1.dp, Color.White.copy(alpha = 0.28f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    modifier = Modifier
                        .size(10.dp)
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.92f)),
                )
            }
        }

        // Foreground Frosted 私人 FM Card
        Box(
            modifier = Modifier
                .align(Alignment.CenterStart)
                .width(170.dp)
                .height(158.dp)
                .clip(RoundedCornerShape(CloudyCorners.Pane))
                .background(c.fmCardSurface)
                .border(1.dp, c.glassBorder, RoundedCornerShape(CloudyCorners.Pane))
                .padding(16.dp),
        ) {
            Box(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .offset(x = 28.dp, y = 28.dp)
                    .size(110.dp)
                    .background(
                        Brush.radialGradient(listOf(c.accentGlow, Color.Transparent)),
                        CircleShape,
                    ),
            )

            Column(
                modifier = Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.SpaceBetween,
            ) {
                Column {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            text = "私人 FM",
                            fontSize = 19.sp,
                            fontWeight = FontWeight.ExtraBold,
                            letterSpacing = (-0.3).sp,
                            color = c.inkPrimary,
                        )
                        Box(
                            modifier = Modifier
                                .size(20.dp)
                                .clip(CircleShape)
                                .background(c.accentSoft),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Favorite,
                                contentDescription = null,
                                tint = c.accent,
                                modifier = Modifier.size(11.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = "贴合红心品味\n随心漫游曲库",
                        fontSize = 11.5.sp,
                        lineHeight = 17.sp,
                        color = c.inkSecondary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.Bottom,
                ) {
                    if (isPlaying) {
                        AnimatedEqBars(isPlaying = true, color = c.accent, barCount = 5, maxHeight = 14.dp)
                    } else {
                        Spacer(Modifier.width(1.dp))
                    }
                    Box(
                        modifier = Modifier
                            .width(38.dp)
                            .height(28.dp)
                            .clip(CircleShape)
                            .background(c.accent),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.PlayArrow,
                            contentDescription = "播放私人 FM",
                            tint = c.accentOnSolid,
                            modifier = Modifier.size(17.dp),
                        )
                    }
                }
            }
        }
    }
}
