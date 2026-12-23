package com.markio520.cloudymusic.ui.player

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Album
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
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
import androidx.compose.material.icons.rounded.SkipPrevious
import androidx.compose.material.icons.rounded.ViewInAr
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.PlayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CloudyScrubBar
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NowPlayingScreen(
    playback: PlaybackUiState,
    isFavorite: Boolean,
    defaultStage: PlayerStageStyle,
    swipeToSkip: Boolean,
    ambient: AmbientPalette,
    onQueueChange: (Boolean) -> Unit,
    onDismiss: () -> Unit,
    onCycleStageStyle: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onPrevious: () -> Unit,
    onSeek: (Long) -> Unit,
    onCyclePlayMode: () -> Unit,
    onToggleFavorite: (TrackItem) -> Unit,
    onAddToPlaylist: (TrackItem) -> Unit,
    lyricsPrefs: com.markio520.cloudymusic.model.LyricsUserPrefs = com.markio520.cloudymusic.model.LyricsUserPrefs(),
    sleepTimerSummary: String = "",
    onOpenMore: (PlayerMoreSubPanel) -> Unit = {},
    onRetryPlayback: () -> Unit = {},
    sceneSource: com.markio520.cloudymusic.data.scene.SceneSource? = null,
    sceneDynamic: Boolean = false,
) {
    val track = playback.currentTrack ?: return
    var temporaryLyrics by remember(defaultStage) { mutableStateOf(false) }
    val stageStyle = if (temporaryLyrics) PlayerStageStyle.LYRICS else defaultStage
    val short = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp < 460
    androidx.activity.compose.BackHandler(enabled = temporaryLyrics) { temporaryLyrics = false }
    val c = CloudyTheme.colors
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()

    var isScrubbing by remember { mutableStateOf(false) }
    var scrubPosition by remember { mutableFloatStateOf(0f) }

    val dragOffsetY = remember { Animatable(0f) }
    val dragOffsetX = remember { Animatable(0f) }

    val animatedPrimary by animateColorAsState(ambient.primaryGlow, tween(650), label = "glow1")
    val animatedSecondary by animateColorAsState(ambient.secondaryGlow, tween(650), label = "glow2")
    val animatedBase by animateColorAsState(ambient.deepBase, tween(650), label = "glowBase")
    val smoothAmbient = AmbientPalette(animatedPrimary, animatedSecondary, animatedBase, ambient.accentLight, ambient.accentDark)

    val lyricPosMs = com.markio520.cloudymusic.model.effectiveLyricPositionMs(
        playback.positionMs,
        lyricsPrefs.offsetFor(track.identityKey),
    )
    val activeLyricIndex = remember(playback.lyrics, lyricPosMs) {
        var idx = -1
        for (i in playback.lyrics.indices) {
            if (playback.lyrics[i].startMs <= lyricPosMs) idx = i else break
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
            .offset { IntOffset(0, dragOffsetY.value.roundToInt()) }
            .pointerInput(stageStyle) {
                // The lyric list handles vertical drags first. The header is always draggable.
                val threshold = 80.dp.toPx()
                detectVerticalDragGestures(
                    onDragEnd = {
                        if (dragOffsetY.value > threshold) onDismiss()
                        scope.launch { dragOffsetY.animateTo(0f, spring()) }
                    },
                    onDragCancel = { scope.launch { dragOffsetY.animateTo(0f, spring()) } },
                    onVerticalDrag = { _, amount ->
                        val offset = (dragOffsetY.value + amount).coerceAtLeast(0f)
                        scope.launch { dragOffsetY.snapTo(offset) }
                    },
                )
            },
    ) {
        // Background layer: chosen scene image (沉浸场景), blurred cover, or deep silk ambient glow
        if (stageStyle == PlayerStageStyle.SCENE && sceneSource != null) {
            com.markio520.cloudymusic.ui.components.SceneBackground(
                source = sceneSource,
                mode = com.markio520.cloudymusic.ui.components.SceneMode.PLAYER,
                dark = true,
                dynamic = sceneDynamic,
            )
        } else if (stageStyle == PlayerStageStyle.SCENE && track.coverUri.isNotBlank()) {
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

        val content = Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()
            .padding(horizontal = if (short) 10.dp else 20.dp)
        val header: @Composable () -> Unit = {
            // Keep title and artist centered between equal margins.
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
                Spacer(Modifier.width(8.dp))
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
                IconButton(onClick = { onToggleFavorite(track) }) {
                    Icon(
                        imageVector = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                        contentDescription = if (isFavorite) "取消红心" else "红心收藏",
                        tint = if (isFavorite) c.accentBright else Color.White.copy(alpha = 0.86f),
                    )
                }
                IconButton(onClick = { onOpenMore(PlayerMoreSubPanel.MENU) }) {
                    Icon(
                        imageVector = Icons.Rounded.MoreVert,
                        contentDescription = "更多播放选项",
                        tint = Color.White.copy(alpha = 0.86f),
                    )
                }
            }

            if (playback.errorMessage != null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 6.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Small))
                        .background(Color(0xCC2B1418))
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(
                            text = playback.errorMessage,
                            fontSize = 12.sp,
                            color = Color.White,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        playback.recoveryHint?.let { hint ->
                            Text(
                                text = hint,
                                fontSize = 11.sp,
                                color = Color.White.copy(alpha = 0.72f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                    Text(
                        text = "重试",
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.accentBright,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable(onClick = onRetryPlayback)
                            .padding(horizontal = 10.dp, vertical = 4.dp),
                    )
                }
            }

            if (sleepTimerSummary.isNotBlank() || kotlin.math.abs(playback.playbackSpeed - 1.0f) > 0.02f) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(bottom = 4.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (sleepTimerSummary.isNotBlank()) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(Color.White.copy(alpha = 0.14f))
                                .clickable { onOpenMore(PlayerMoreSubPanel.SLEEP_TIMER) }
                                .padding(horizontal = 10.dp, vertical = 3.dp),
                        ) {
                            Text(sleepTimerSummary, fontSize = 11.sp, color = Color.White.copy(alpha = 0.9f))
                        }
                    }
                    if (sleepTimerSummary.isNotBlank() && kotlin.math.abs(playback.playbackSpeed - 1.0f) > 0.02f) {
                        Spacer(Modifier.width(8.dp))
                    }
                    if (kotlin.math.abs(playback.playbackSpeed - 1.0f) > 0.02f) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(Color.White.copy(alpha = 0.14f))
                                .clickable { onOpenMore(PlayerMoreSubPanel.SPEED) }
                                .padding(horizontal = 10.dp, vertical = 3.dp),
                        ) {
                            Text(
                                "${"%.2f".format(playback.playbackSpeed).trimEnd('0').trimEnd('.')}×",
                                fontSize = 11.sp,
                                color = Color.White.copy(alpha = 0.9f),
                            )
                        }
                    }
                }
            }

        }
        val stage: @Composable () -> Unit = {
            // Swiping belongs to the stage, separate from transport actions.
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .offset { IntOffset(dragOffsetX.value.roundToInt(), 0) }
                    .pointerInput(swipeToSkip, stageStyle) {
                        if (!swipeToSkip) {
                            // Consume drags beyond touch slop so the stage does not treat them as taps.
                            detectHorizontalDragGestures { change, _ -> change.consume() }
                        } else {
                            val threshold = 56.dp.toPx()
                            detectHorizontalDragGestures(
                                onDragEnd = {
                                    when {
                                        dragOffsetX.value < -threshold -> {
                                            onNext()
                                            scope.launch { dragOffsetX.snapTo(0f) }
                                        }
                                        dragOffsetX.value > threshold -> {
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
                                    val next = (dragOffsetX.value + dragAmount).coerceIn(-threshold * 2, threshold * 2)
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
                                onTapLyrics = { temporaryLyrics = true },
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
                                        onTap = { temporaryLyrics = true },
                                    )
                                    if (!short) {
                                        Spacer(Modifier.height(18.dp))
                                        Text(
                                            text = currentLyric.ifBlank { "轻触查看歌词" },
                                            fontSize = 14.sp,
                                            color = Color.White.copy(alpha = 0.74f),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            textAlign = TextAlign.Center,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(12.dp))
                                                .clickable { temporaryLyrics = true }
                                                .padding(horizontal = 12.dp, vertical = 4.dp),
                                        )
                                    }
                                }
                            }
                        }
                        PlayerStageStyle.LYRICS -> {
                            ImmersiveLyricsView(
                                lines = playback.lyrics,
                                positionMs = lyricPosMs,
                                accentHighlight = c.accentBright,
                                fontScale = lyricsPrefs.fontScale,
                                displayMode = lyricsPrefs.displayMode,
                                onSeek = onSeek,
                                onTapEmpty = { if (temporaryLyrics) temporaryLyrics = false else onCycleStageStyle() },
                            )
                        }
                    }
                }

            }
        }
        val actions: @Composable () -> Unit = {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically) {
                IconButton(
                    modifier = Modifier
                        .background(Color.Black.copy(alpha = 0.34f), CircleShape),
                    onClick = { onAddToPlaylist(track) },
                ) {
                    Icon(Icons.AutoMirrored.Rounded.PlaylistAdd, "添加到歌单", tint = Color.White)
                }

                // Stage selector
                Box(
                    modifier = Modifier
                        .size(width = 62.dp, height = 52.dp)
                        .clip(RoundedCornerShape(CloudyCorners.Card))
                        .background(Color.Black.copy(alpha = 0.34f))
                        .border(0.85.dp, Color.White.copy(alpha = 0.24f), RoundedCornerShape(CloudyCorners.Card))
                        .clickable {
                            haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            if (temporaryLyrics) temporaryLyrics = false else onCycleStageStyle()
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
                            text = if (temporaryLyrics) "返回" else stageStyle.label,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Color.White.copy(alpha = 0.92f),
                        )
                    }
                }

            }
        }
        val controls: @Composable () -> Unit = {
            // The scrubber keeps the full width, even on narrow screens.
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
            }
            Row(
                modifier = Modifier.fillMaxWidth().padding(bottom = 8.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                IconButton(onClick = onCyclePlayMode) {
                    Icon(
                        imageVector = playModeIcon(playback.playMode),
                        contentDescription = "播放模式：${playback.playMode.label}",
                        tint = Color.White.copy(alpha = 0.84f),
                    )
                }
                IconButton(onClick = onPrevious) {
                    Icon(Icons.Rounded.SkipPrevious, "上一首", tint = Color.White, modifier = Modifier.size(32.dp))
                }
                IconButton(
                    onClick = {
                        haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                        onTogglePlay()
                    },
                    modifier = Modifier.size(60.dp).background(Color.White, CircleShape),
                ) {
                    Icon(
                        imageVector = if (playback.isPlaying) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                        contentDescription = if (playback.isPlaying) "暂停" else "播放",
                        tint = Color(0xFF18181E),
                        modifier = Modifier.size(36.dp),
                    )
                }
                IconButton(onClick = onNext) {
                    Icon(Icons.Rounded.SkipNext, "下一首", tint = Color.White, modifier = Modifier.size(32.dp))
                }
                IconButton(onClick = { onQueueChange(true) }) {
                    Icon(Icons.AutoMirrored.Rounded.QueueMusic, "播放队列", tint = Color.White.copy(alpha = 0.84f))
                }
            }
        }
        if (short) {
            Row(content, verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(0.42f)) { stage() }
                Column(Modifier.weight(0.58f), verticalArrangement = Arrangement.Center) {
                    header()
                    actions()
                    controls()
                }
            }
        } else {
            Column(content) {
                header()
                Box(Modifier.weight(1f)) { stage() }
                actions()
                controls()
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
    val mainLine = currentLyric.ifBlank { "轻触查看歌词" }
    val subLine = nextLyric.ifBlank {
        if (currentLyric.isBlank()) track.album else ""
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .clickable(onClick = onTapLyrics)
            .padding(top = 34.dp, end = 12.dp),
        verticalArrangement = Arrangement.Top,
    ) {
        val splitIdx = mainLine.offsetByCodePoints(0, mainLine.codePointCount(0, mainLine.length) / 2)
        val firstPart = if (mainLine.length >= 6) mainLine.substring(0, splitIdx) else mainLine
        val secondPart = if (mainLine.length >= 6) mainLine.substring(splitIdx) else ""
        Text(
            text = buildAnnotatedString {
                withStyle(SpanStyle(fontSize = 31.sp, fontWeight = FontWeight.Black, color = Color.White)) {
                    append(firstPart)
                }
                if (secondPart.isNotBlank()) {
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

    androidx.compose.foundation.layout.BoxWithConstraints(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onTap),
        contentAlignment = Alignment.Center,
    ) {
        val diameter = minOf(maxWidth, maxHeight, 282.dp)
        Box(Modifier.size(diameter), contentAlignment = Alignment.Center) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.06f))
                    .border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    modifier = Modifier
                        .size(diameter * .936f)
                        .graphicsLayer { rotationZ = angle },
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
                            .size(diameter * .567f)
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
                    .padding(end = diameter * .06f)
                    .size(diameter * .39f, diameter * .50f)
                    .graphicsLayer {
                        transformOrigin = TransformOrigin(0.72f, 0.12f)
                        rotationZ = tonearmAngle
                    },
            ) {
                val pivot = Offset(size.width * 0.72f, size.height * .12f)
                val elbow = Offset(size.width * 0.48f, size.height * 0.62f)
                val stylus = Offset(size.width * 0.24f, size.height * 0.86f)
                drawLine(color = Color(0xFFD5DCE8), start = pivot, end = elbow, strokeWidth = 7f, cap = StrokeCap.Round)
                drawLine(color = Color(0xFFB8C1D1), start = elbow, end = stylus, strokeWidth = 6f, cap = StrokeCap.Round)
                drawCircle(color = Color(0xFFE5EAF2), radius = 14f, center = pivot)
                drawCircle(color = Color(0xFF2B3140), radius = 6f, center = pivot)
            }
        }
        }
}

@Composable
private fun ImmersiveLyricsView(
    lines: List<LyricLine>,
    positionMs: Long,
    accentHighlight: Color,
    fontScale: Float = 1.0f,
    displayMode: com.markio520.cloudymusic.model.LyricDisplayMode = com.markio520.cloudymusic.model.LyricDisplayMode.BILINGUAL,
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
                text = "轻触返回封面",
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
                val activeSize = (24f * fontScale).sp
                val inactiveSize = (17f * fontScale).sp
                val activeLineHeight = (35f * fontScale).sp
                val inactiveLineHeight = (26f * fontScale).sp
                val primaryText = when (displayMode) {
                    com.markio520.cloudymusic.model.LyricDisplayMode.TRANSLATION ->
                        line.translation.ifBlank { line.text }
                    com.markio520.cloudymusic.model.LyricDisplayMode.ROMAN ->
                        line.roman.ifBlank { line.text }
                    else -> line.text
                }
                if (isActive && line.words.isNotEmpty() &&
                    (displayMode == com.markio520.cloudymusic.model.LyricDisplayMode.ORIGINAL ||
                        displayMode == com.markio520.cloudymusic.model.LyricDisplayMode.BILINGUAL)
                ) {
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
                        fontSize = activeSize,
                        lineHeight = activeLineHeight,
                        textAlign = TextAlign.Start,
                    )
                } else {
                    Text(
                        text = primaryText,
                        fontSize = if (isActive) activeSize else inactiveSize,
                        lineHeight = if (isActive) activeLineHeight else inactiveLineHeight,
                        fontWeight = if (isActive) FontWeight.Bold else FontWeight.Normal,
                        color = if (isActive) Color.White else Color.White.copy(alpha = 0.38f),
                    )
                }
                if (displayMode == com.markio520.cloudymusic.model.LyricDisplayMode.BILINGUAL) {
                    val sub = line.translation.ifBlank { line.roman }
                    if (sub.isNotBlank()) {
                        Spacer(Modifier.height(4.dp))
                        Text(
                            text = sub,
                            fontSize = if (isActive) (15f * fontScale).sp else (13f * fontScale).sp,
                            color = if (isActive) Color.White.copy(alpha = 0.76f) else Color.White.copy(alpha = 0.28f),
                        )
                    }
                }
            }
        }
    }
}
