package com.markio520.cloudymusic.ui.player

import android.graphics.BitmapFactory
import android.net.Uri
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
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
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Devices
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.Headphones
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.Lyrics
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Repeat
import androidx.compose.material.icons.rounded.RepeatOne
import androidx.compose.material.icons.rounded.Shuffle
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.ViewInAr
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CloudyDropdownMenu
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyScrubBar
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CoverPaletteExtractor
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.math.roundToInt

/**
 * v2.1 Immersive `onDark` Now Playing Screen:
 * - Zero bottom-left lossless black capsule obstructing artwork
 * - Physics-driven swipe-down -> next track / swipe-up -> previous track (configurable in Settings),
 *   with top-left circular glass `⌄` dedicated to dismissing the screen (zero gesture conflict)
 * - 3 switchable stages via bottom-right 「换景」 glass button:
 *   1. 换景 (Scene): unobstructed ambient cover/atmosphere + large breathing lyrics
 *   2. 黑胶 (Vinyl): micro-grooved obsidian LP + top-right metallic pivot tonearm + single-line lyric
 *   3. 流光 (Lyrics): Go shared core word-by-word timeline highlight + top/bottom edge fade
 * - Compact single-line progress bar + integrated play/pause & next + action row + queue drawer
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NowPlayingScreen(
    playback: PlaybackUiState,
    isFavorite: Boolean,
    stageStyle: PlayerStageStyle,
    swipeDownNextTrack: Boolean,
    cloudConnected: Boolean,
    onDismiss: () -> Unit,
    onCycleStageStyle: () -> Unit,
    onSelectStageStyle: (PlayerStageStyle) -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: () -> Unit,
    onSeek: (Long) -> Unit,
    onCyclePlayMode: () -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    onOpenPrivateCloud: () -> Unit,
    onSelectQueueIndex: (Int) -> Unit,
    onRemoveQueueIndex: (Int) -> Unit,
    onAmbientExtracted: (AmbientPalette) -> Unit = {},
) {
    val track = playback.currentTrack ?: return
    val c = CloudyTheme.colors
    val context = LocalContext.current
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()

    var showQueueSheet by remember { mutableStateOf(false) }
    var showMoreMenu by remember { mutableStateOf(false) }
    var isScrubbing by remember { mutableStateOf(false) }
    var scrubPosition by remember { mutableFloatStateOf(0f) }

    val dragOffsetY = remember { Animatable(0f) }
    val dragOffsetX = remember { Animatable(0f) }

    var ambient by remember(track.identityKey) {
        mutableStateOf(CoverPaletteExtractor.fallbackFor(track.title + track.artist))
    }
    LaunchedEffect(track.coverUri, track.identityKey) {
        val fallback = CoverPaletteExtractor.fallbackFor(track.title + track.artist)
        ambient = fallback
        onAmbientExtracted(fallback)
        if (track.coverUri.startsWith("content://")) {
            val extracted = withContext(Dispatchers.IO) {
                runCatching {
                    context.contentResolver.openInputStream(Uri.parse(track.coverUri))?.use { stream ->
                        val opts = BitmapFactory.Options().apply { inSampleSize = 4 }
                        val bmp = BitmapFactory.decodeStream(stream, null, opts)
                        val pal = CoverPaletteExtractor.extractFromBitmap(bmp)
                        bmp?.recycle()
                        pal
                    }
                }.getOrNull()
            }
            if (extracted != null) {
                ambient = extracted
                onAmbientExtracted(extracted)
            }
        }
    }

    val animatedPrimary by animateColorAsState(ambient.primaryGlow, tween(650), label = "glow1")
    val animatedSecondary by animateColorAsState(ambient.secondaryGlow, tween(650), label = "glow2")
    val animatedBase by animateColorAsState(ambient.deepBase, tween(650), label = "glowBase")
    val smoothAmbient = AmbientPalette(animatedPrimary, animatedSecondary, animatedBase, ambient.accentLight, ambient.accentDark)

    val activeLyricIndex = remember(playback.lyrics, playback.positionMs) {
        var idx = -1
        for (i in playback.lyrics.indices) {
            if (playback.lyrics[i].startMs <= playback.positionMs) idx = i else break
        }
        idx
    }
    val currentLyric = playback.lyrics.getOrNull(activeLyricIndex)?.text.orEmpty()
    val nextLyric = playback.lyrics.getOrNull(activeLyricIndex + 1)?.text.orEmpty()

    val effectiveDuration = playback.durationMs.coerceAtLeast(track.durationMs).coerceAtLeast(1L)
    val sliderFraction = if (isScrubbing) {
        scrubPosition
    } else {
        (playback.positionMs.toFloat() / effectiveDuration.toFloat()).coerceIn(0f, 1f)
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(smoothAmbient.deepBase)
            .offset {
                val yOff = if (swipeDownNextTrack) {
                    (dragOffsetY.value * 0.28f).roundToInt()
                } else {
                    dragOffsetY.value.roundToInt().coerceAtLeast(0)
                }
                IntOffset(0, yOff)
            }
            .pointerInput(swipeDownNextTrack, stageStyle) {
                if (stageStyle != PlayerStageStyle.LYRICS) {
                    detectVerticalDragGestures(
                        onDragEnd = {
                            if (swipeDownNextTrack) {
                                when {
                                    dragOffsetY.value > 110f -> {
                                        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                        onNext()
                                        scope.launch { dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow)) }
                                    }
                                    dragOffsetY.value < -110f -> {
                                        haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                        onPrevious()
                                        scope.launch { dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow)) }
                                    }
                                    else -> {
                                        scope.launch { dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow)) }
                                    }
                                }
                            } else {
                                if (dragOffsetY.value > 220f) {
                                    onDismiss()
                                } else {
                                    scope.launch { dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow)) }
                                }
                            }
                        },
                        onDragCancel = {
                            scope.launch { dragOffsetY.animateTo(0f, spring()) }
                        },
                        onVerticalDrag = { _, dragAmount ->
                            val next = if (swipeDownNextTrack) {
                                (dragOffsetY.value + dragAmount).coerceIn(-260f, 260f)
                            } else {
                                (dragOffsetY.value + dragAmount).coerceAtLeast(0f)
                            }
                            scope.launch { dragOffsetY.snapTo(next) }
                        },
                    )
                }
            },
    ) {
        // Background layer: Scene full-bleed blurred/graded cover OR Deep silk ambient glow
        if (stageStyle == PlayerStageStyle.SCENE && track.coverUri.isNotBlank()) {
            AsyncImage(
                model = track.coverUri,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .fillMaxSize()
                    .blur(18.dp),
            )
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(
                        Brush.verticalGradient(
                            0.0f to Color(0x990C111E),
                            0.42f to Color(0x4D0D1322),
                            0.75f to Color(0xB3090C14),
                            1.0f to Color(0xF007090F),
                        ),
                    ),
            )
        } else {
            AmbientGlowCanvas(ambient = smoothAmbient, isScene = stageStyle == PlayerStageStyle.SCENE)
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp),
        ) {
            // Top bar: Left ⌄ glass button | Center Title + Artist + micro quality | Right Stage/Lyrics glass buttons
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 8.dp, bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OnDarkGlassCircleButton(
                    icon = Icons.Rounded.KeyboardArrowDown,
                    contentDescription = "收起播放页",
                    onClick = onDismiss,
                )
                Spacer(Modifier.width(12.dp))
                Column(
                    modifier = Modifier.weight(1f),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        text = track.title,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Bold,
                        color = Color.White,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(2.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(
                            text = track.artist,
                            fontSize = 12.sp,
                            color = Color.White.copy(alpha = 0.74f),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        QualityBadge(label = track.qualityBadge, onDark = true)
                    }
                }
                Spacer(Modifier.width(8.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OnDarkGlassCircleButton(
                        icon = Icons.Rounded.Headphones,
                        contentDescription = "切换舞台",
                        onClick = onCycleStageStyle,
                    )
                    OnDarkGlassCircleButton(
                        icon = Icons.Rounded.Lyrics,
                        contentDescription = "流光歌词",
                        onClick = {
                            onSelectStageStyle(
                                if (stageStyle == PlayerStageStyle.LYRICS) PlayerStageStyle.SCENE else PlayerStageStyle.LYRICS,
                            )
                        },
                    )
                }
            }

            // Center Stage with horizontal swipe track switching + bottom-right 「换景」 button
            Box(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .offset { IntOffset(dragOffsetX.value.roundToInt(), 0) }
                    .pointerInput(track.identityKey, stageStyle) {
                        if (stageStyle != PlayerStageStyle.LYRICS) {
                            detectHorizontalDragGestures(
                                onDragEnd = {
                                    when {
                                        dragOffsetX.value < -130f -> {
                                            onNext()
                                            scope.launch { dragOffsetX.snapTo(0f) }
                                        }
                                        dragOffsetX.value > 130f -> {
                                            onPrevious()
                                            scope.launch { dragOffsetX.snapTo(0f) }
                                        }
                                        else -> scope.launch { dragOffsetX.animateTo(0f, spring()) }
                                    }
                                },
                                onDragCancel = {
                                    scope.launch { dragOffsetX.animateTo(0f, spring()) }
                                },
                                onHorizontalDrag = { _, dragAmount ->
                                    val next = (dragOffsetX.value + dragAmount).coerceIn(-240f, 240f)
                                    scope.launch { dragOffsetX.snapTo(next) }
                                },
                            )
                        }
                    },
            ) {
                AnimatedContent(
                    targetState = Pair(stageStyle, track.identityKey),
                    transitionSpec = { fadeIn(tween(260)) togetherWith fadeOut(tween(200)) },
                    label = "playerStage",
                    modifier = Modifier.fillMaxSize(),
                ) { (style, _) ->
                    when (style) {
                        PlayerStageStyle.SCENE -> {
                            SceneAtmosphereStage(
                                track = track,
                                currentLyric = currentLyric,
                                nextLyric = nextLyric,
                                onTapLyrics = { onSelectStageStyle(PlayerStageStyle.LYRICS) },
                            )
                        }
                        PlayerStageStyle.VINYL -> {
                            Box(
                                modifier = Modifier.fillMaxSize(),
                                contentAlignment = Alignment.Center,
                            ) {
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    VinylStage(
                                        coverUri = track.coverUri,
                                        isPlaying = playback.isPlaying,
                                        onTap = { onSelectStageStyle(PlayerStageStyle.LYRICS) },
                                    )
                                    Spacer(Modifier.height(18.dp))
                                    Text(
                                        text = currentLyric.ifBlank { "${track.title} · ${track.artist}" },
                                        fontSize = 14.sp,
                                        color = Color.White.copy(alpha = 0.74f),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        textAlign = TextAlign.Center,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(12.dp))
                                            .clickable { onSelectStageStyle(PlayerStageStyle.LYRICS) }
                                            .padding(horizontal = 12.dp, vertical = 4.dp),
                                    )
                                }
                            }
                        }
                        PlayerStageStyle.LYRICS -> {
                            ImmersiveLyricsView(
                                lines = playback.lyrics,
                                positionMs = playback.positionMs,
                                accentHighlight = c.accentBright,
                                onSeek = onSeek,
                                onTapEmpty = { onSelectStageStyle(PlayerStageStyle.SCENE) },
                            )
                        }
                    }
                }

                // Bottom-right floating 「换景」 square frosted button
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(bottom = 10.dp)
                        .size(width = 50.dp, height = 52.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(Color.Black.copy(alpha = 0.34f))
                        .border(0.85.dp, Color.White.copy(alpha = 0.24f), RoundedCornerShape(CloudyCorners.Card))
                        .clickable {
                            haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            onCycleStageStyle()
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Icon(
                            imageVector = when (stageStyle) {
                                PlayerStageStyle.SCENE -> Icons.Rounded.ViewInAr
                                PlayerStageStyle.VINYL -> Icons.Rounded.Album
                                PlayerStageStyle.LYRICS -> Icons.Rounded.Lyrics
                            },
                            contentDescription = "切换舞台",
                            tint = Color.White,
                            modifier = Modifier.size(19.dp),
                        )
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = stageStyle.label,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color.White.copy(alpha = 0.92f),
                        )
                    }
                }
            }

            // Action Row: PlayMode + Queue (left) | Cloud Handoff + Heart + More (right)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    IconButton(onClick = onCyclePlayMode, modifier = Modifier.size(38.dp)) {
                        val modeIcon = when (playback.playMode) {
                            PlayMode.SEQUENTIAL -> Icons.Rounded.Repeat
                            PlayMode.REPEAT_ONE -> Icons.Rounded.RepeatOne
                            PlayMode.SHUFFLE -> Icons.Rounded.Shuffle
                        }
                        Icon(
                            imageVector = modeIcon,
                            contentDescription = "切换播放模式",
                            tint = Color.White.copy(alpha = 0.84f),
                            modifier = Modifier.size(21.dp),
                        )
                    }
                    IconButton(onClick = { showQueueSheet = true }, modifier = Modifier.size(38.dp)) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Rounded.QueueMusic,
                            contentDescription = "播放队列",
                            tint = Color.White.copy(alpha = 0.84f),
                            modifier = Modifier.size(22.dp),
                        )
                    }
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    IconButton(onClick = onOpenPrivateCloud, modifier = Modifier.size(38.dp)) {
                        Icon(
                            imageVector = Icons.Rounded.Devices,
                            contentDescription = "跨端接续与私人云",
                            tint = if (cloudConnected) c.emerald else Color.White.copy(alpha = 0.78f),
                            modifier = Modifier.size(20.dp),
                        )
                    }
                    IconButton(
                        onClick = {
                            haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                            onToggleFavorite(track)
                        },
                        modifier = Modifier.size(38.dp),
                    ) {
                        Icon(
                            imageVector = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                            contentDescription = if (isFavorite) "取消红心" else "红心收藏",
                            tint = if (isFavorite) c.accentBright else Color.White.copy(alpha = 0.80f),
                            modifier = Modifier.size(22.dp),
                        )
                    }
                    Box {
                        IconButton(onClick = { showMoreMenu = true }, modifier = Modifier.size(38.dp)) {
                            Icon(
                                imageVector = Icons.Rounded.MoreVert,
                                contentDescription = "更多",
                                tint = Color.White.copy(alpha = 0.80f),
                                modifier = Modifier.size(21.dp),
                            )
                        }
                        CloudyDropdownMenu(
                            expanded = showMoreMenu,
                            onDismissRequest = { showMoreMenu = false },
                        ) {
                            CloudyMenuItem(
                                label = "添加到歌单",
                                icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                                onClick = {
                                    showMoreMenu = false
                                    onAddToPlaylist(track)
                                },
                            )
                            CloudyMenuItem(
                                label = "切换舞台（${stageStyle.label}）",
                                icon = Icons.Rounded.ViewInAr,
                                onClick = {
                                    showMoreMenu = false
                                    onCycleStageStyle()
                                },
                            )
                            CloudyMenuItem(
                                label = "上一首",
                                icon = Icons.Rounded.SkipNext,
                                onClick = {
                                    showMoreMenu = false
                                    onPrevious()
                                },
                            )
                        }
                    }
                }
            }

            // Compact Single-Line Progress Bar + Integrated Pause/Play & Next
            val displayPos = if (isScrubbing) (scrubPosition * effectiveDuration).toLong() else playback.positionMs
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 2.dp, bottom = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = formatDuration(displayPos),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.sp),
                    color = Color.White.copy(alpha = 0.72f),
                )
                CloudyScrubBar(
                    value = sliderFraction,
                    onValueChange = { frac ->
                        isScrubbing = true
                        scrubPosition = frac
                    },
                    onValueChangeFinished = {
                        isScrubbing = false
                        onSeek((scrubPosition * effectiveDuration).toLong())
                    },
                    modifier = Modifier
                        .weight(1f)
                        .padding(horizontal = 10.dp),
                )
                Text(
                    text = formatDuration(effectiveDuration),
                    style = MaterialTheme.typography.labelMedium.copy(fontSize = 11.sp),
                    color = Color.White.copy(alpha = 0.72f),
                )
                Spacer(Modifier.width(6.dp))
                IconButton(
                    onClick = {
                        haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                        onTogglePlay()
                    },
                    modifier = Modifier.size(36.dp),
                ) {
                    Icon(
                        imageVector = if (playback.isPlaying) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                        contentDescription = if (playback.isPlaying) "暂停" else "播放",
                        tint = Color.White,
                        modifier = Modifier.size(26.dp),
                    )
                }
                IconButton(onClick = onNext, modifier = Modifier.size(34.dp)) {
                    Icon(
                        imageVector = Icons.Rounded.SkipNext,
                        contentDescription = "下一首",
                        tint = Color.White,
                        modifier = Modifier.size(24.dp),
                    )
                }
            }

            // Subtle Swipe-Down Next Track Hint
            if (swipeDownNextTrack) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 8.dp)
                        .clickable { onNext() },
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "下滑切换下一首",
                        fontSize = 11.sp,
                        color = Color.White.copy(alpha = 0.56f),
                    )
                    Icon(
                        imageVector = Icons.Rounded.KeyboardArrowDown,
                        contentDescription = null,
                        tint = Color.White.copy(alpha = 0.56f),
                        modifier = Modifier.size(14.dp),
                    )
                }
            } else {
                Spacer(Modifier.height(10.dp))
            }
        }
    }

    if (showQueueSheet) {
        ModalBottomSheet(
            onDismissRequest = { showQueueSheet = false },
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
            containerColor = Color(0xFF18181E),
            contentColor = Color.White,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .navigationBarsPadding()
                    .padding(horizontal = 20.dp, vertical = 8.dp),
            ) {
                Text(
                    text = "当前播放队列 (${playback.queue.size})",
                    style = MaterialTheme.typography.titleLarge,
                    color = Color.White,
                )
                Spacer(Modifier.height(12.dp))
                LazyColumn(
                    modifier = Modifier.height(360.dp),
                    contentPadding = PaddingValues(bottom = 16.dp),
                ) {
                    itemsIndexed(playback.queue) { idx, item ->
                        val active = idx == playback.currentIndex
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .clickable {
                                    onSelectQueueIndex(idx)
                                    showQueueSheet = false
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "%02d".format(idx + 1),
                                style = MaterialTheme.typography.labelMedium,
                                color = if (active) c.accentBright else Color.White.copy(alpha = 0.45f),
                                modifier = Modifier.width(28.dp),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = item.title,
                                    style = MaterialTheme.typography.titleMedium,
                                    color = if (active) c.accentBright else Color.White,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = item.artist,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = Color.White.copy(alpha = 0.6f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            IconButton(onClick = { onRemoveQueueIndex(idx) }) {
                                Icon(
                                    imageVector = Icons.Rounded.Close,
                                    contentDescription = "移除",
                                    tint = Color.White.copy(alpha = 0.5f),
                                    modifier = Modifier.size(18.dp),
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
private fun OnDarkGlassCircleButton(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
) {
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(CircleShape)
            .background(Color.White.copy(alpha = 0.14f))
            .border(0.75.dp, Color.White.copy(alpha = 0.18f), CircleShape)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = Color.White.copy(alpha = 0.92f),
            modifier = Modifier.size(19.dp),
        )
    }
}

@Composable
private fun AmbientGlowCanvas(ambient: AmbientPalette, isScene: Boolean) {
    Canvas(modifier = Modifier.fillMaxSize()) {
        if (isScene) {
            drawRect(
                brush = Brush.verticalGradient(
                    0.0f to lerp(ambient.primaryGlow, Color(0xFF1D3E6E), 0.45f),
                    0.45f to lerp(ambient.secondaryGlow, Color(0xFF3E618C), 0.35f),
                    0.78f to ambient.secondaryGlow,
                    1.0f to ambient.deepBase,
                ),
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(Color(0x55FFD8B4), Color.Transparent),
                    center = Offset(size.width * 0.52f, size.height * 0.48f),
                    radius = size.width * 0.68f,
                ),
            )
        } else {
            drawRect(
                brush = Brush.verticalGradient(
                    listOf(ambient.primaryGlow, ambient.secondaryGlow, ambient.deepBase),
                ),
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(ambient.primaryGlow.copy(alpha = 0.58f), Color.Transparent),
                    center = Offset(size.width * 0.22f, size.height * 0.24f),
                    radius = size.width * 0.85f,
                ),
            )
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(ambient.secondaryGlow.copy(alpha = 0.45f), Color.Transparent),
                    center = Offset(size.width * 0.82f, size.height * 0.68f),
                    radius = size.width * 0.78f,
                ),
            )
        }
    }
}

/**
 * Unobstructed atmospheric Scene stage with large breathing sky lyrics.
 */
@Composable
private fun SceneAtmosphereStage(
    track: TrackItem,
    currentLyric: String,
    nextLyric: String,
    onTapLyrics: () -> Unit,
) {
    val mainLine = currentLyric.ifBlank { track.title }
    val subLine = nextLyric.ifBlank {
        if (currentLyric.isBlank()) "${track.artist}${if (track.album.isNotBlank()) " · ${track.album}" else ""}" else ""
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .clickable(onClick = onTapLyrics)
            .padding(top = 34.dp, end = 12.dp),
        verticalArrangement = Arrangement.Top,
    ) {
        val splitIdx = (mainLine.length / 2).coerceIn(1, mainLine.length)
        val firstPart = if (mainLine.length >= 6) mainLine.substring(0, splitIdx) else mainLine
        val secondPart = if (mainLine.length >= 6) mainLine.substring(splitIdx) else ""
        Text(
            text = buildAnnotatedString {
                withStyle(SpanStyle(fontSize = 31.sp, fontWeight = FontWeight.Black, color = Color.White)) {
                    append(firstPart)
                }
                if (secondPart.isNotBlank()) {
                    append(" ")
                    withStyle(SpanStyle(fontSize = 23.sp, fontWeight = FontWeight.Bold, color = Color.White.copy(alpha = 0.92f))) {
                        append(secondPart)
                    }
                }
            },
            lineHeight = 40.sp,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
        )
        if (subLine.isNotBlank()) {
            Spacer(Modifier.height(10.dp))
            Text(
                text = subLine,
                fontSize = 14.5.sp,
                lineHeight = 22.sp,
                color = Color.White.copy(alpha = 0.74f),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun VinylStage(
    coverUri: String,
    isPlaying: Boolean,
    onTap: () -> Unit,
) {
    var angle by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(isPlaying) {
        var lastNanos = System.nanoTime()
        while (isActive && isPlaying) {
            delay(16L)
            val now = System.nanoTime()
            val dtSec = (now - lastNanos) / 1_000_000_000f
            lastNanos = now
            angle = (angle + dtSec * 22f) % 360f
        }
    }

    val tonearmAngle by animateFloatAsState(
        targetValue = if (isPlaying) 22f else 0f,
        animationSpec = tween(durationMillis = 420, easing = FastOutSlowInEasing),
        label = "tonearm",
    )

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onTap),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(282.dp)
                .clip(CircleShape)
                .background(Color.White.copy(alpha = 0.06f))
                .border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                modifier = Modifier
                    .size(264.dp)
                    .rotate(angle),
                contentAlignment = Alignment.Center,
            ) {
                Canvas(modifier = Modifier.fillMaxSize()) {
                    val r = size.minDimension / 2f
                    drawCircle(
                        brush = Brush.radialGradient(
                            colors = listOf(Color(0xFF1F222C), Color(0xFF0E1016), Color(0xFF191C24), Color(0xFF0B0C10)),
                            radius = r,
                        ),
                    )
                    drawCircle(
                        brush = Brush.sweepGradient(
                            colors = listOf(
                                Color.Transparent,
                                Color.White.copy(alpha = 0.09f),
                                Color.Transparent,
                                Color.White.copy(alpha = 0.07f),
                                Color.Transparent,
                            ),
                        ),
                    )
                    for (step in 1..9) {
                        val grooveR = r * (0.66f + step * 0.034f)
                        drawCircle(
                            color = Color.White.copy(alpha = if (step % 2 == 0) 0.055f else 0.03f),
                            radius = grooveR,
                            style = Stroke(width = 1.1f),
                        )
                    }
                }
                Box(
                    modifier = Modifier
                        .size(160.dp)
                        .clip(CircleShape)
                        .background(Color(0xFF1D2230))
                        .border(2.dp, Color.White.copy(alpha = 0.16f), CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    if (coverUri.isNotBlank()) {
                        AsyncImage(
                            model = coverUri,
                            contentDescription = null,
                            contentScale = ContentScale.Crop,
                            modifier = Modifier.fillMaxSize(),
                        )
                    } else {
                        Icon(
                            imageVector = Icons.Rounded.MusicNote,
                            contentDescription = null,
                            tint = Color.White.copy(alpha = 0.45f),
                            modifier = Modifier.size(54.dp),
                        )
                    }
                    Box(
                        modifier = Modifier
                            .size(16.dp)
                            .clip(CircleShape)
                            .background(Color(0xFF0E1016))
                            .border(1.5.dp, Color.White.copy(alpha = 0.35f), CircleShape),
                    )
                }
            }
        }

        // Metallic Tonearm overlay with top-right mechanical pivot
        Canvas(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(end = 18.dp)
                .size(width = 110.dp, height = 140.dp)
                .graphicsLayer {
                    transformOrigin = TransformOrigin(0.72f, 0.12f)
                    rotationZ = tonearmAngle
                },
        ) {
            val pivot = Offset(size.width * 0.72f, 16f)
            val elbow = Offset(size.width * 0.48f, size.height * 0.62f)
            val stylus = Offset(size.width * 0.24f, size.height * 0.86f)
            drawLine(color = Color(0xFFD5DCE8), start = pivot, end = elbow, strokeWidth = 7f, cap = StrokeCap.Round)
            drawLine(color = Color(0xFFB8C1D1), start = elbow, end = stylus, strokeWidth = 6f, cap = StrokeCap.Round)
            drawCircle(color = Color(0xFFE5EAF2), radius = 14f, center = pivot)
            drawCircle(color = Color(0xFF2B3140), radius = 6f, center = pivot)
        }
    }
}

@Composable
private fun ImmersiveLyricsView(
    lines: List<LyricLine>,
    positionMs: Long,
    accentHighlight: Color,
    onSeek: (Long) -> Unit,
    onTapEmpty: () -> Unit,
) {
    if (lines.isEmpty()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .clickable(onClick = onTapEmpty),
            verticalArrangement = Arrangement.Center,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = "纯音乐或暂无歌词",
                style = MaterialTheme.typography.titleLarge,
                color = Color.White.copy(alpha = 0.80f),
            )
            Spacer(Modifier.height(8.dp))
            Text(
                text = "轻触返回换景舞台",
                style = MaterialTheme.typography.bodyMedium,
                color = Color.White.copy(alpha = 0.50f),
            )
        }
        return
    }

    val activeIndex = remember(lines, positionMs) {
        var idx = -1
        for (i in lines.indices) {
            if (lines[i].startMs <= positionMs) idx = i else break
        }
        idx
    }

    val listState = rememberLazyListState()
    var lastUserScrollAt by remember { mutableLongStateOf(0L) }

    LaunchedEffect(listState.isScrollInProgress) {
        if (listState.isScrollInProgress) lastUserScrollAt = System.currentTimeMillis()
    }

    LaunchedEffect(activeIndex) {
        if (activeIndex >= 0 && System.currentTimeMillis() - lastUserScrollAt > 3500L) {
            listState.animateScrollToItem((activeIndex - 2).coerceAtLeast(0))
        }
    }

    LazyColumn(
        state = listState,
        modifier = Modifier
            .fillMaxSize()
            .graphicsLayer(compositingStrategy = CompositingStrategy.Offscreen)
            .drawWithContent {
                drawContent()
                drawRect(
                    brush = Brush.verticalGradient(
                        0.0f to Color.Transparent,
                        0.15f to Color.Black,
                        0.85f to Color.Black,
                        1.0f to Color.Transparent,
                    ),
                    blendMode = BlendMode.DstIn,
                )
            },
        contentPadding = PaddingValues(vertical = 84.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        itemsIndexed(lines) { index, line ->
            val isActive = index == activeIndex
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .clickable {
                        lastUserScrollAt = 0L
                        onSeek(line.startMs)
                    }
                    .padding(horizontal = 6.dp, vertical = 5.dp),
            ) {
                if (isActive && line.words.isNotEmpty()) {
                    val annotated = buildAnnotatedString {
                        for (word in line.words) {
                            val spanDur = (word.endMs - word.startMs).coerceAtLeast(1L)
                            val frac = ((positionMs - word.startMs).toFloat() / spanDur.toFloat()).coerceIn(0f, 1f)
                            val wordColor = when {
                                frac <= 0f -> Color.White.copy(alpha = 0.34f)
                                frac < 1f -> lerp(accentHighlight, Color.White, frac)
                                else -> Color.White
                            }
                            withStyle(SpanStyle(color = wordColor, fontWeight = FontWeight.Bold)) {
                                append(word.text)
                            }
                        }
                    }
                    Text(
                        text = annotated,
                        fontSize = 24.sp,
                        lineHeight = 35.sp,
                        textAlign = TextAlign.Start,
                    )
                } else {
                    Text(
                        text = line.text,
                        fontSize = if (isActive) 24.sp else 17.sp,
                        lineHeight = if (isActive) 35.sp else 26.sp,
                        fontWeight = if (isActive) FontWeight.Bold else FontWeight.Normal,
                        color = if (isActive) Color.White else Color.White.copy(alpha = 0.38f),
                    )
                }
                if (line.translation.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = line.translation,
                        fontSize = if (isActive) 15.sp else 13.sp,
                        color = if (isActive) Color.White.copy(alpha = 0.76f) else Color.White.copy(alpha = 0.28f),
                    )
                }
            }
        }
    }
}
