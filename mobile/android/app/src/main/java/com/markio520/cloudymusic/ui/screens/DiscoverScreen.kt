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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.CloudQueue
import androidx.compose.material.icons.rounded.DarkMode
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.LightMode
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.UploadFile
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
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
import androidx.compose.ui.draw.rotate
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
import com.markio520.cloudymusic.model.AlbumSummary
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.MainUiState
import com.markio520.cloudymusic.ui.components.AlbumGalleryCard
import com.markio520.cloudymusic.ui.components.AnimatedEqBars
import com.markio520.cloudymusic.ui.components.CircularIconButton
import com.markio520.cloudymusic.ui.components.EmptyStateView
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.TrackRow
import com.markio520.cloudymusic.ui.components.TrackRowSkeleton
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.delay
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
    onToggleTheme: (Boolean) -> Unit,
    onPlayTracks: (List<TrackItem>, Int) -> Unit,
    onOpenDailyMore: (List<TrackItem>) -> Unit,
    onOpenAlbum: (AlbumSummary) -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onPlayNext: (TrackItem) -> Unit,
    onRequestAddToPlaylist: (TrackItem) -> Unit,
    onScanLocal: () -> Unit,
    onImportSaf: () -> Unit,
    onImportFolder: () -> Unit,
    onImportPlaylist: () -> Unit,
    onOpenPrivateCloud: () -> Unit,
) {
    val c = CloudyTheme.colors
    val allTracks = remember(ui.recentTracks, ui.localTracks, ui.favoriteTracks) {
        val map = LinkedHashMap<String, TrackItem>()
        ui.recentTracks.forEach { map[it.identityKey] = it }
        ui.favoriteTracks.forEach { map.putIfAbsent(it.identityKey, it) }
        ui.localTracks.forEach { map.putIfAbsent(it.identityKey, it) }
        map.values.toList()
    }

    val dailyPicks = remember(allTracks) { allTracks.take(6) }
    val albums = remember(allTracks) {
        allTracks
            .groupBy { it.album.ifBlank { "未知专辑" } }
            .entries
            .map { (albumName, tracks) ->
                AlbumSummary(
                    name = albumName,
                    artist = tracks.firstOrNull()?.artist ?: "未知艺术家",
                    coverUri = tracks.firstOrNull { it.coverUri.isNotBlank() }?.coverUri.orEmpty(),
                    qualityBadge = tracks.firstOrNull()?.qualityBadge ?: "SQ",
                    tracks = tracks,
                )
            }
            .sortedByDescending { it.tracks.size }
    }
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
            // Top Nav: 发现 / 音乐库 / 私人FM + Search & Theme Toggle
            item {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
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
                        Text(
                            text = "私人FM",
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.inkSecondary,
                            modifier = Modifier
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null,
                                    onClick = onPlayPrivateFm,
                                )
                                .padding(bottom = 1.dp),
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularIconButton(
                            icon = Icons.Rounded.Search,
                            contentDescription = "搜索",
                            onClick = onOpenSearch,
                        )
                        CircularIconButton(
                            icon = if (c.isDark) Icons.Rounded.LightMode else Icons.Rounded.DarkMode,
                            contentDescription = "切换浅色/深色",
                            onClick = { onToggleTheme(c.isDark) },
                        )
                    }
                }
            }

            // Hero Card: Layered Frosted Private FM Card + Dual Peeking Vinyl Discs
            item {
                PrivateFmHeroSection(
                    isPlaying = isPlaying,
                    secondaryCoverUri = secondaryDiscCover,
                    onClick = onPlayPrivateFm,
                )
                Spacer(Modifier.height(22.dp))
            }

            // Section: 每日推荐 (Direct title + play circle, NO redundant eyebrow/subtitle)
            if (ui.isScanningLocal && allTracks.isEmpty()) {
                item {
                    SectionTitleRow(title = "每日推荐", onPlayAll = null, trailingLabel = null, onTrailingClick = null)
                }
                items(4) { TrackRowSkeleton() }
            } else if (allTracks.isEmpty()) {
                item {
                    EmptyStateView(
                        icon = Icons.Rounded.FolderOpen,
                        title = "纯净无损，离线即听",
                        subtitle = "无需登录或联网。一键扫描本机音频、导入本地文件夹、SAF 选歌、导入歌单或连接私人云即可开始播放。",
                        actionLabel = "扫描本机音乐",
                        onAction = onScanLocal,
                        secondaryActionLabel = "导入文件夹",
                        onSecondaryAction = onImportFolder,
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.surface)
                                .border(1.dp, c.hairline, CircleShape)
                                .clickable(onClick = onImportSaf)
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.FolderOpen, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(14.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("SAF 选歌", style = MaterialTheme.typography.labelMedium, color = c.inkPrimary)
                        }
                        Spacer(Modifier.width(8.dp))
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.surface)
                                .border(1.dp, c.hairline, CircleShape)
                                .clickable(onClick = onImportPlaylist)
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.UploadFile, contentDescription = null, tint = c.accent, modifier = Modifier.size(14.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("导入歌单", style = MaterialTheme.typography.labelMedium, color = c.inkPrimary)
                        }
                        Spacer(Modifier.width(8.dp))
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(c.surface)
                                .border(1.dp, c.hairline, CircleShape)
                                .clickable(onClick = onOpenPrivateCloud)
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.CloudQueue, contentDescription = null, tint = c.emerald, modifier = Modifier.size(14.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("连接私人云", style = MaterialTheme.typography.labelMedium, color = c.inkPrimary)
                        }
                    }
                }
            } else {
                item {
                    SectionTitleRow(
                        title = "每日推荐",
                        onPlayAll = { onPlayTracks(dailyPicks, 0) },
                        trailingLabel = "更多",
                        onTrailingClick = { onOpenDailyMore(allTracks) },
                    )
                }

                itemsIndexed(dailyPicks.take(5), key = { _, t -> "daily_${t.identityKey}" }) { idx, track ->
                    Box(modifier = Modifier.padding(horizontal = 10.dp)) {
                        TrackRow(
                            track = track,
                            isPlaying = track.identityKey == currentPlayingKey,
                            isActuallyPlaying = track.identityKey == currentPlayingKey && isPlaying,
                            isFavorite = track.identityKey in ui.favoriteKeys,
                            onClick = { onPlayTracks(dailyPicks, idx) },
                            onToggleFavorite = { onToggleFavorite(track) },
                            onPlayNext = { onPlayNext(track) },
                            onAddToPlaylist = { onRequestAddToPlaylist(track) },
                        )
                    }
                }

                // Section: Frameless 3-Column 常听专辑 Gallery
                if (albums.isNotEmpty()) {
                    item {
                        Spacer(Modifier.height(20.dp))
                        SectionTitleRow(
                            title = "常听专辑",
                            onPlayAll = null,
                            trailingLabel = "全部",
                            onTrailingClick = onOpenLibrary,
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
                                    onClick = { onOpenAlbum(album) },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                            repeat((3 - topThree.size).coerceAtLeast(0)) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SectionTitleRow(
    title: String,
    onPlayAll: (() -> Unit)?,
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
            delay(16L)
            val now = System.nanoTime()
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
                .rotate(discAngle)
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
            // Subtle bottom-right accent radial glow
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
                    AnimatedEqBars(
                        isPlaying = isPlaying,
                        color = c.accent,
                        barCount = 5,
                        maxHeight = 14.dp,
                    )
                    Box(
                        modifier = Modifier
                            .width(38.dp)
                            .height(28.dp)
                            .clip(CircleShape)
                            .background(c.accent)
                            .clickable(onClick = onClick),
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
