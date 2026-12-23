package com.markio520.cloudymusic.ui.player

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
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
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.automirrored.rounded.QueueMusic
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.DownloadDone
import androidx.compose.material.icons.rounded.Favorite
import androidx.compose.material.icons.rounded.FavoriteBorder
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material.icons.rounded.ThumbDownOffAlt
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.State
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import com.markio520.cloudymusic.ui.components.Motion
import com.markio520.cloudymusic.ui.components.heartBounce
import androidx.compose.animation.slideInVertically
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.animation.core.Spring
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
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
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.PlayerStageStyle
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.playback.PlaybackUiState
import com.markio520.cloudymusic.ui.components.CloudyScrubBar
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/** White lyric ink on scenes: soft wide shadow plus a tight one (mock: 0 2 16 .45, 0 1 3 .3). */
private val LyricShadow = Shadow(Color(0x73000000), Offset(0f, 4f), 22f)
private val TitleShadow = Shadow(Color(0x4D000000), Offset(0f, 2f), 12f)

/** 09 full lyrics: extra veil on top of the 08 player gradient to reach .55 / .45 / .40 / .50 / .65. */
private val FullLyricsVeil = Brush.verticalGradient(
    0f to Color.Black.copy(alpha = 0.22f),
    0.37f to Color.Black.copy(alpha = 0.37f),
    0.55f to Color.Black.copy(alpha = 0.40f),
    0.85f to Color.Transparent,
    1f to Color.Transparent,
)

/**
 * Now Playing (08 / 08b / 09 / 12).
 * - 沉浸场景: full-screen scene, big current lyric + next line at the upper left, compact bottom rows.
 * - Tap an empty area to hide ⌄ / ⋯ and the bottom controls (title and artist stay); tap again to restore.
 * - Tap the lyric to open the full lyric list over a darker scene; tap a line to seek, empty area to return.
 * - 私人 FM uses the same layout with 不喜欢 / 下载 in the bottom row and no previous-track gesture.
 * - 黑胶 and 流光 keep their stages and share the same top bar and bottom rows.
 */
@OptIn(ExperimentalFoundationApi::class)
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
    isPrivateFm: Boolean = false,
    isDownloaded: Boolean = false,
    onDownload: (TrackItem) -> Unit = {},
    onFmDislike: (TrackItem) -> Unit = {},
    /** FM: long-press 不喜欢 → 少推这位歌手 (moved here from the old home FM capsule). */
    onFmReduceArtist: (TrackItem) -> Unit = {},
    /** Drag-down offset, shared with [PlayerExpandHost] which draws it and animates the close. */
    dragState: PlayerDragState = remember { PlayerDragState() },
) {
    val track = playback.currentTrack ?: return
    // Lyrics open: 沉浸场景 shows the full list over the scene (09); 黑胶 temporarily switches to 流光.
    var lyricsOpen by remember(defaultStage) { mutableStateOf(false) }
    var controlsHidden by remember { mutableStateOf(false) }
    val sceneStage = defaultStage == PlayerStageStyle.SCENE
    val stageStyle = if (lyricsOpen && !sceneStage) PlayerStageStyle.LYRICS else defaultStage
    val short = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp < 460
    androidx.activity.compose.BackHandler(enabled = lyricsOpen || controlsHidden) {
        if (controlsHidden) controlsHidden = false else lyricsOpen = false
    }
    val c = CloudyTheme.colors
    val haptics = LocalHapticFeedback.current
    val scope = rememberCoroutineScope()

    var isScrubbing by remember { mutableStateOf(false) }
    var scrubPosition by remember { mutableFloatStateOf(0f) }

    val dragOffsetY = dragState.offset
    val dragOffsetX = remember { Animatable(0f) }

    val animatedPrimary by animateColorAsState(ambient.primaryGlow, tween(650), label = "glow1")
    val animatedSecondary by animateColorAsState(ambient.secondaryGlow, tween(650), label = "glow2")
    val animatedBase by animateColorAsState(ambient.deepBase, tween(650), label = "glowBase")
    val smoothAmbient = AmbientPalette(animatedPrimary, animatedSecondary, animatedBase, ambient.accentLight, ambient.accentDark)

    val lyricPosMs = com.markio520.cloudymusic.model.effectiveLyricPositionMs(
        playback.positionMs,
        lyricsPrefs.offsetFor(track.identityKey),
    )
    val smoothLyricPos = rememberSmoothLyricPosition(lyricPosMs, playback.isPlaying, playback.playbackSpeed)
    val activeLyricIndex = remember(playback.lyrics, lyricPosMs) {
        var idx = -1
        for (i in playback.lyrics.indices) {
            if (playback.lyrics[i].startMs <= lyricPosMs) idx = i else break
        }
        idx
    }

    val effectiveDuration = playback.durationMs.coerceAtLeast(track.durationMs).coerceAtLeast(1L)
    val sliderFraction = if (isScrubbing) {
        scrubPosition
    } else {
        (playback.positionMs.toFloat() / effectiveDuration.toFloat()).coerceIn(0f, 1f)
    }
    val chromeAlpha by animateFloatAsState(if (controlsHidden) 0f else 1f, Motion.tween(Motion.MEDIUM), label = "chrome")
    val veilAlpha by animateFloatAsState(if (sceneStage && lyricsOpen) 1f else 0f, Motion.tween(Motion.LONG), label = "veil")
    val toggleControls = { controlsHidden = !controlsHidden }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(smoothAmbient.deepBase)
            .pointerInput(stageStyle) {
                // The lyric list handles vertical drags first. The header is always draggable.
                // The player follows the finger; release past the threshold (or a quick fling) closes it,
                // and the host then shrinks it back into the disc from where it was left.
                val tracker = VelocityTracker()
                detectVerticalDragGestures(
                    onDragStart = { tracker.resetTracking() },
                    onDragEnd = {
                        val velocity = tracker.calculateVelocity().y
                        if (PlayerMotionMath.shouldDismiss(dragOffsetY.value, velocity, size.height.toFloat(), density)) {
                            onDismiss()
                        } else {
                            scope.launch { dragOffsetY.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow)) }
                        }
                    },
                    onDragCancel = { scope.launch { dragOffsetY.animateTo(0f, spring()) } },
                    onVerticalDrag = { change, amount ->
                        val offset = PlayerMotionMath.dragTo(dragOffsetY.value, amount)
                        // Track the drag distance (the layer moves under the finger, so local positions don't).
                        tracker.addPosition(change.uptimeMillis, androidx.compose.ui.geometry.Offset(0f, offset))
                        scope.launch { dragOffsetY.snapTo(offset) }
                    },
                )
            },
    ) {
        // Background: chosen scene image (沉浸场景), blurred cover fallback, or the deep silk ambient glow.
        if (sceneStage && sceneSource != null) {
            com.markio520.cloudymusic.ui.components.SceneBackground(
                source = sceneSource,
                mode = com.markio520.cloudymusic.ui.components.SceneMode.PLAYER,
                dark = true,
                dynamic = sceneDynamic,
            )
        } else if (sceneStage && track.coverUri.isNotBlank()) {
            // Track change: the blurred cover cross-fades to the next one.
            androidx.compose.animation.Crossfade(
                targetState = track.coverUri,
                animationSpec = Motion.tween(Motion.PLAYER),
                label = "playerCover",
            ) { uri ->
                AsyncImage(
                    model = uri,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize().blur(18.dp),
                )
            }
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
            AmbientGlowCanvas(ambient = smoothAmbient, isScene = sceneStage)
        }
        if (veilAlpha > 0f) {
            Box(Modifier.fillMaxSize().alpha(veilAlpha).background(FullLyricsVeil))
        }

        val content = Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()
        val topBar: @Composable () -> Unit = {
            PlayerTopBar(
                title = if (isPrivateFm) "私人 FM" else track.title,
                subtitle = if (isPrivateFm) listOf(track.title, track.artist).filter { it.isNotBlank() }.joinToString(" · ") else track.artist,
                chromeAlpha = chromeAlpha,
                onDismiss = onDismiss,
                onMore = { onOpenMore(PlayerMoreSubPanel.MENU) },
            )
            if (playback.errorMessage != null) {
                PlaybackErrorBanner(
                    message = playback.errorMessage,
                    hint = playback.recoveryHint,
                    accent = c.accentBright,
                    onRetry = onRetryPlayback,
                )
            }
            val speedOn = kotlin.math.abs(playback.playbackSpeed - 1.0f) > 0.02f
            if ((sleepTimerSummary.isNotBlank() || speedOn) && chromeAlpha > 0f) {
                Row(
                    modifier = Modifier.fillMaxWidth().alpha(chromeAlpha).padding(bottom = 4.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (sleepTimerSummary.isNotBlank()) {
                        StatusChip(sleepTimerSummary) { onOpenMore(PlayerMoreSubPanel.SLEEP_TIMER) }
                    }
                    if (speedOn) {
                        StatusChip("${"%.2f".format(playback.playbackSpeed).trimEnd('0').trimEnd('.')}×") {
                            onOpenMore(PlayerMoreSubPanel.SPEED)
                        }
                    }
                }
            }
        }
        val stage: @Composable () -> Unit = {
            // Swiping belongs to the stage, separate from transport actions. FM has no previous track.
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .offset { IntOffset(dragOffsetX.value.roundToInt(), 0) }
                    .pointerInput(Unit) { detectTapGestures(onTap = { toggleControls() }) }
                    .pointerInput(swipeToSkip, stageStyle, isPrivateFm) {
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
                                        dragOffsetX.value > threshold && !isPrivateFm -> {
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
                    targetState = Triple(stageStyle, lyricsOpen && sceneStage, track.identityKey),
                    transitionSpec = { fadeIn(Motion.tween(Motion.LONG, Motion.Decelerate)) togetherWith fadeOut(Motion.tween(Motion.SHORT, Motion.Accelerate)) },
                    label = "playerStage",
                    modifier = Modifier.fillMaxSize(),
                ) { (style, sceneLyrics, _) ->
                    when {
                        style == PlayerStageStyle.SCENE && sceneLyrics -> {
                            ImmersiveLyricsView(
                                lines = playback.lyrics,
                                positionMs = lyricPosMs,
                                smoothPosition = smoothLyricPos,
                                accentHighlight = c.accentBright,
                                fontScale = lyricsPrefs.fontScale,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = lyricsPrefs.karaokeStyle,
                                sceneStyle = true,
                                onSeek = onSeek,
                                onTapEmpty = { lyricsOpen = false },
                            )
                        }
                        style == PlayerStageStyle.SCENE -> {
                            SceneLyricHeadline(
                                lines = playback.lyrics,
                                activeIndex = activeLyricIndex,
                                smoothPosition = smoothLyricPos,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = lyricsPrefs.karaokeStyle,
                                fontScale = lyricsPrefs.fontScale,
                                compact = short,
                                onOpenLyrics = { lyricsOpen = true },
                            )
                        }
                        style == PlayerStageStyle.VINYL -> {
                            val currentLyric = playback.lyrics.getOrNull(activeLyricIndex)?.text.orEmpty()
                            Box(
                                modifier = Modifier.fillMaxSize(),
                                contentAlignment = Alignment.Center,
                            ) {
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    VinylStage(
                                        coverUri = track.coverUri,
                                        isPlaying = playback.isPlaying,
                                        onTap = { lyricsOpen = true },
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
                                                .clickable { lyricsOpen = true }
                                                .padding(horizontal = 12.dp, vertical = 4.dp),
                                        )
                                    }
                                }
                            }
                        }
                        else -> {
                            ImmersiveLyricsView(
                                lines = playback.lyrics,
                                positionMs = lyricPosMs,
                                smoothPosition = smoothLyricPos,
                                accentHighlight = c.accentBright,
                                fontScale = lyricsPrefs.fontScale,
                                displayMode = lyricsPrefs.displayMode,
                                karaoke = lyricsPrefs.karaokeStyle,
                                sceneStyle = false,
                                onSeek = onSeek,
                                onTapEmpty = { if (lyricsOpen) lyricsOpen = false else toggleControls() },
                            )
                        }
                    }
                }
            }
        }
        val bottom: @Composable () -> Unit = {
            val displayPos = if (isScrubbing) (scrubPosition * effectiveDuration).toLong() else playback.positionMs
            PlayerBottomControls(
                modifier = Modifier.alpha(chromeAlpha),
                enabled = !controlsHidden,
                isPrivateFm = isPrivateFm,
                playModeIcon = playModeIcon(playback.playMode),
                playModeLabel = playback.playMode.label,
                isFavorite = isFavorite,
                isDownloaded = isDownloaded,
                isPlaying = playback.isPlaying,
                positionText = formatPlayerTime(displayPos),
                durationText = formatPlayerTime(effectiveDuration),
                fraction = sliderFraction,
                onScrub = { frac ->
                    isScrubbing = true
                    scrubPosition = frac
                },
                onScrubFinished = {
                    isScrubbing = false
                    onSeek((scrubPosition * effectiveDuration).toLong())
                },
                onCyclePlayMode = onCyclePlayMode,
                onOpenPlayModePanel = { onOpenMore(PlayerMoreSubPanel.PLAY_MODE) },
                onAddToPlaylist = { onAddToPlaylist(track) },
                onToggleFavorite = { onToggleFavorite(track) },
                onOpenQueue = { onQueueChange(true) },
                onDislike = { onFmDislike(track) },
                onReduceArtist = { onFmReduceArtist(track) },
                onDownload = { onDownload(track) },
                onTogglePlay = {
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                    onTogglePlay()
                },
                onNext = onNext,
            )
        }
        if (short) {
            Row(content.padding(horizontal = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.weight(0.46f)) { stage() }
                Column(Modifier.weight(0.54f), verticalArrangement = Arrangement.Center) {
                    topBar()
                    Spacer(Modifier.height(8.dp))
                    bottom()
                }
            }
        } else {
            Column(content) {
                topBar()
                Box(Modifier.weight(1f)) { stage() }
                bottom()
            }
        }
    }
}

/** 52 high: ⌄ (44) · centered title 15/600 + subtitle 11.5 · ⋯ (44). Side buttons fade with the controls. */
@Composable
private fun PlayerTopBar(
    title: String,
    subtitle: String,
    chromeAlpha: Float,
    onDismiss: () -> Unit,
    onMore: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth().height(52.dp).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        IconButton(
            onClick = onDismiss,
            enabled = chromeAlpha > 0.5f,
            modifier = Modifier.size(44.dp).alpha(chromeAlpha),
        ) {
            Icon(Icons.Rounded.KeyboardArrowDown, "收起播放页", tint = Color.White, modifier = Modifier.size(26.dp))
        }
        Column(
            modifier = Modifier.weight(1f).padding(horizontal = 6.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = title,
                style = TextStyle(fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Color.White, shadow = TitleShadow),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle.isNotBlank()) {
                Text(
                    text = subtitle,
                    style = TextStyle(fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.75f), shadow = TitleShadow),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        IconButton(
            onClick = onMore,
            enabled = chromeAlpha > 0.5f,
            modifier = Modifier.size(44.dp).alpha(chromeAlpha),
        ) {
            Icon(Icons.Rounded.MoreHoriz, "更多播放选项", tint = Color.White, modifier = Modifier.size(24.dp))
        }
    }
}

@Composable
private fun PlaybackErrorBanner(message: String, hint: String?, accent: Color, onRetry: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 20.dp, bottom = 6.dp)
            .clip(RoundedCornerShape(CloudyCorners.Small))
            .background(Color(0xCC2B1418))
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(Modifier.weight(1f)) {
            Text(message, fontSize = 12.sp, color = Color.White, maxLines = 2, overflow = TextOverflow.Ellipsis)
            hint?.let {
                Text(it, fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.72f), maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        Text(
            text = "重试",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.Bold,
            color = accent,
            modifier = Modifier
                .clip(CircleShape)
                .clickable(onClick = onRetry)
                .padding(horizontal = 10.dp, vertical = 4.dp),
        )
    }
}

@Composable
private fun StatusChip(text: String, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .clip(CircleShape)
            .background(Color.White.copy(alpha = 0.14f))
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 3.dp),
    ) {
        Text(text, fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.9f))
    }
}

/**
 * Bottom rows (08 / 12). Row 1: left 播放模式 + 加到歌单 (FM: 不喜欢 + 加到歌单), right 红心 + 播放队列
 * (FM: 红心 + 下载). Row 2: time · thin progress · total · pause · next. Long-press 播放模式 for the list.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun PlayerBottomControls(
    modifier: Modifier,
    enabled: Boolean,
    isPrivateFm: Boolean,
    playModeIcon: androidx.compose.ui.graphics.vector.ImageVector,
    playModeLabel: String,
    isFavorite: Boolean,
    isDownloaded: Boolean,
    isPlaying: Boolean,
    positionText: String,
    durationText: String,
    fraction: Float,
    onScrub: (Float) -> Unit,
    onScrubFinished: () -> Unit,
    onCyclePlayMode: () -> Unit,
    onOpenPlayModePanel: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onToggleFavorite: () -> Unit,
    onOpenQueue: () -> Unit,
    onDislike: () -> Unit,
    onReduceArtist: () -> Unit,
    onDownload: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
) {
    val soft = Color.White.copy(alpha = 0.88f)
    Column(modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 22.dp)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
            if (isPrivateFm) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(CircleShape)
                        .combinedClickable(
                            enabled = enabled,
                            onClickLabel = "不喜欢",
                            onLongClickLabel = "少推这位歌手",
                            onClick = onDislike,
                            onLongClick = onReduceArtist,
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Rounded.ThumbDownOffAlt, "不喜欢（长按少推这位歌手）", tint = soft, modifier = Modifier.size(20.dp))
                }
            } else {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(CircleShape)
                        .combinedClickable(
                            enabled = enabled,
                            onClickLabel = "切换播放模式",
                            onLongClickLabel = "选择播放模式",
                            onClick = onCyclePlayMode,
                            onLongClick = onOpenPlayModePanel,
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(playModeIcon, "播放模式：$playModeLabel", tint = soft, modifier = Modifier.size(20.dp))
                }
            }
            BarIcon(Icons.AutoMirrored.Rounded.PlaylistAdd, "加到歌单", soft, enabled, onAddToPlaylist)
            Spacer(Modifier.weight(1f))
            BarIcon(
                icon = if (isFavorite) Icons.Rounded.Favorite else Icons.Rounded.FavoriteBorder,
                description = if (isFavorite) "取消红心" else "红心收藏",
                tint = if (isFavorite) Color(0xFFFF6B72) else soft,
                enabled = enabled,
                onClick = onToggleFavorite,
                iconModifier = Modifier.heartBounce(isFavorite),
            )
            if (isPrivateFm) {
                BarIcon(
                    icon = if (isDownloaded) Icons.Rounded.DownloadDone else Icons.Rounded.Download,
                    description = if (isDownloaded) "已下载" else "下载",
                    tint = soft,
                    enabled = enabled,
                    onClick = onDownload,
                )
            } else {
                BarIcon(Icons.AutoMirrored.Rounded.QueueMusic, "播放队列", soft, enabled, onOpenQueue)
            }
        }
        Row(
            modifier = Modifier.fillMaxWidth().padding(start = 12.dp, end = 6.dp, top = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val timeStyle = MaterialTheme.typography.labelMedium.copy(fontSize = 11.5.sp, color = Color.White.copy(alpha = 0.8f))
            Text(positionText, style = timeStyle, modifier = Modifier.width(34.dp), maxLines = 1)
            CloudyScrubBar(
                value = fraction,
                onValueChange = { if (enabled) onScrub(it) },
                onValueChangeFinished = { if (enabled) onScrubFinished() },
                inactiveColor = Color.White.copy(alpha = 0.3f),
                activeColor = Color.White,
                modifier = Modifier.weight(1f).padding(horizontal = 6.dp),
            )
            Text(durationText, style = timeStyle.copy(textAlign = TextAlign.End), modifier = Modifier.width(34.dp), maxLines = 1)
            Spacer(Modifier.width(8.dp))
            Box(
                modifier = Modifier.size(40.dp).clip(CircleShape).clickable(enabled = enabled, onClick = onTogglePlay),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = if (isPlaying) Icons.Rounded.Pause else Icons.Rounded.PlayArrow,
                    contentDescription = if (isPlaying) "暂停" else "播放",
                    tint = Color.White,
                    modifier = Modifier.size(32.dp),
                )
            }
            Box(
                modifier = Modifier.size(width = 34.dp, height = 40.dp).clip(CircleShape).clickable(enabled = enabled, onClick = onNext),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Rounded.SkipNext, "下一首", tint = Color.White, modifier = Modifier.size(26.dp))
            }
        }
    }
}

@Composable
private fun BarIcon(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    tint: Color,
    enabled: Boolean,
    onClick: () -> Unit,
    iconModifier: Modifier = Modifier,
) {
    IconButton(onClick = onClick, enabled = enabled, modifier = Modifier.size(44.dp)) {
        Icon(icon, description, tint = tint, modifier = iconModifier.size(20.dp))
    }
}

/** Lyric text for the chosen display mode (原文 / 翻译 / 音译 / 双语 → 原文 as the main line). */
private fun primaryLyricText(line: LyricLine, mode: LyricDisplayMode): String = when (mode) {
    LyricDisplayMode.TRANSLATION -> line.translation.ifBlank { line.text }
    LyricDisplayMode.ROMAN -> line.roman.ifBlank { line.text }
    else -> line.text
}

/** Karaoke runs on the original text only; translation / romanization lines stay static. */
private fun karaokeApplies(karaoke: KaraokeStyle, mode: LyricDisplayMode, line: LyricLine): Boolean =
    karaoke != KaraokeStyle.OFF && line.text.isNotBlank() &&
        (mode == LyricDisplayMode.ORIGINAL || mode == LyricDisplayMode.BILINGUAL ||
            (mode == LyricDisplayMode.TRANSLATION && line.translation.isBlank()) ||
            (mode == LyricDisplayMode.ROMAN && line.roman.isBlank()))

/**
 * 08: current line 27/800 (line height 40) with per-character karaoke, next line 16/600 at 60%,
 * starting 92 dp under the top bar, 28 dp side margins. Tapping the lyric opens the full list (09);
 * taps elsewhere fall through to the stage (toggle controls).
 */
@Composable
private fun SceneLyricHeadline(
    lines: List<LyricLine>,
    activeIndex: Int,
    smoothPosition: State<Long>,
    displayMode: LyricDisplayMode,
    karaoke: KaraokeStyle,
    fontScale: Float,
    compact: Boolean,
    onOpenLyrics: () -> Unit,
) {
    val current = lines.getOrNull(activeIndex)
    val next = lines.getOrNull(activeIndex + 1)
    val mainStyle = TextStyle(
        fontSize = (27f * fontScale).sp,
        lineHeight = (40f * fontScale).sp,
        fontWeight = FontWeight.ExtraBold,
        letterSpacing = 0.5.sp,
        color = Color.White,
        shadow = LyricShadow,
    )
    val subStyle = TextStyle(
        fontSize = (16f * fontScale).sp,
        lineHeight = (24f * fontScale).sp,
        fontWeight = FontWeight.SemiBold,
        color = Color.White.copy(alpha = 0.6f),
        shadow = LyricShadow,
    )
    val noTap = remember { MutableInteractionSource() }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            // AnimatedContent hands its fillMaxSize constraints down; without this the tap target
            // covers the whole stage and a tap on empty space opens the lyrics instead of hiding the controls (08b).
            .wrapContentHeight(Alignment.Top)
            .padding(start = 28.dp, end = 28.dp, top = if (compact) 12.dp else 92.dp)
            .clickable(interactionSource = noTap, indication = null, onClick = onOpenLyrics),
    ) {
        when {
            lines.isEmpty() -> Text("纯音乐，请欣赏", style = subStyle)
            current == null -> {
                // Before the first line: show what comes next, dimmed.
                Text(primaryLyricText(lines.first(), displayMode), style = subStyle, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            else -> {
                AnimatedContent(
                    targetState = current,
                    transitionSpec = {
                        (fadeIn(Motion.tween(Motion.MEDIUM, Motion.Decelerate)) +
                            slideInVertically(Motion.tween(Motion.MEDIUM, Motion.Decelerate)) { it / 6 }) togetherWith
                            fadeOut(Motion.tween(Motion.QUICK, Motion.Accelerate))
                    },
                    label = "sceneLyric",
                ) { line ->
                    if (karaokeApplies(karaoke, displayMode, line)) {
                        KaraokeLine(
                            line = line,
                            nextStartMs = lines.getOrNull(lines.indexOf(line) + 1)?.startMs,
                            position = smoothPosition,
                            style = mainStyle,
                            intensity = karaoke.intensity,
                        )
                    } else {
                        Text(primaryLyricText(line, displayMode).ifBlank { "♪" }, style = mainStyle, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    }
                }
                val sub = when {
                    displayMode == LyricDisplayMode.BILINGUAL && current.translation.isNotBlank() -> current.translation
                    next != null -> primaryLyricText(next, displayMode)
                    else -> ""
                }
                if (sub.isNotBlank()) {
                    Spacer(Modifier.height(14.dp))
                    androidx.compose.animation.Crossfade(sub, animationSpec = Motion.tween(Motion.MEDIUM), label = "sceneLyricNext") { text ->
                        Text(text, style = subStyle, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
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

/**
 * Scrolling lyric list. [sceneStyle] = 09 over the scene: left aligned, inactive 17/600 at 50%,
 * the current line 20/800 kept near the vertical center; otherwise the 流光 look (24 / 17).
 * The current line uses the karaoke animation when enabled. Tap a line to seek; tap empty space
 * for [onTapEmpty]. Auto-follow pauses for 3.5 s after the user scrolls.
 */
@Composable
private fun ImmersiveLyricsView(
    lines: List<LyricLine>,
    positionMs: Long,
    smoothPosition: State<Long>,
    accentHighlight: Color,
    fontScale: Float = 1.0f,
    displayMode: LyricDisplayMode = LyricDisplayMode.BILINGUAL,
    karaoke: KaraokeStyle = KaraokeStyle.LARGE,
    sceneStyle: Boolean = false,
    onSeek: (Long) -> Unit,
    onTapEmpty: () -> Unit,
) {
    if (lines.isEmpty()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .pointerInput(Unit) { detectTapGestures(onTap = { onTapEmpty() }) },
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
                text = "轻触返回",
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

    BoxWithConstraints(Modifier.fillMaxSize()) {
        // Top padding puts the item scrolled to at ~38% height, so the current line sits near the center.
        val leadPadding = maxHeight * 0.38f
        LaunchedEffect(activeIndex) {
            if (activeIndex >= 0 && System.currentTimeMillis() - lastUserScrollAt > 3500L) {
                listState.animateScrollToItem(activeIndex)
            }
        }
        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .pointerInput(Unit) { detectTapGestures(onTap = { onTapEmpty() }) }
                .graphicsLayer(compositingStrategy = CompositingStrategy.Offscreen)
                .drawWithContent {
                    drawContent()
                    drawRect(
                        brush = Brush.verticalGradient(
                            0.0f to Color.Transparent,
                            (if (sceneStyle) 0.12f else 0.15f) to Color.Black,
                            (if (sceneStyle) 0.82f else 0.85f) to Color.Black,
                            1.0f to Color.Transparent,
                        ),
                        blendMode = BlendMode.DstIn,
                    )
                },
            contentPadding = PaddingValues(
                start = if (sceneStyle) 22.dp else 14.dp,
                end = if (sceneStyle) 22.dp else 14.dp,
                top = leadPadding,
                bottom = maxHeight * 0.5f,
            ),
            verticalArrangement = Arrangement.spacedBy(if (sceneStyle) 10.dp else 20.dp),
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
                    val activeSize = ((if (sceneStyle) 20f else 24f) * fontScale).sp
                    val inactiveSize = (17f * fontScale).sp
                    val activeLineHeight = ((if (sceneStyle) 28f else 35f) * fontScale).sp
                    val inactiveLineHeight = ((if (sceneStyle) 28f else 26f) * fontScale).sp
                    val shadow = if (sceneStyle) LyricShadow else null
                    val activeStyle = TextStyle(
                        fontSize = activeSize,
                        lineHeight = activeLineHeight,
                        fontWeight = if (sceneStyle) FontWeight.ExtraBold else FontWeight.Bold,
                        color = Color.White,
                        shadow = shadow,
                    )
                    val primaryText = primaryLyricText(line, displayMode)
                    when {
                        isActive && karaokeApplies(karaoke, displayMode, line) -> {
                            KaraokeLine(
                                line = line,
                                nextStartMs = lines.getOrNull(index + 1)?.startMs,
                                position = smoothPosition,
                                style = activeStyle,
                                intensity = karaoke.intensity,
                                dimAlpha = 0.45f,
                                fadeOutWhenSung = false,
                            )
                        }
                        isActive && !sceneStyle && line.words.isNotEmpty() &&
                            (displayMode == LyricDisplayMode.ORIGINAL || displayMode == LyricDisplayMode.BILINGUAL) -> {
                            // 流光 with the animation off: per-word colour sweep as before.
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
                            Text(text = annotated, fontSize = activeSize, lineHeight = activeLineHeight, textAlign = TextAlign.Start)
                        }
                        isActive -> Text(primaryText, style = activeStyle)
                        else -> Text(
                            text = primaryText,
                            style = TextStyle(
                                fontSize = inactiveSize,
                                lineHeight = inactiveLineHeight,
                                fontWeight = if (sceneStyle) FontWeight.SemiBold else FontWeight.Normal,
                                color = Color.White.copy(alpha = if (sceneStyle) 0.5f else 0.38f),
                                shadow = shadow,
                            ),
                        )
                    }
                    if (displayMode == LyricDisplayMode.BILINGUAL) {
                        val sub = line.translation.ifBlank { line.roman }
                        if (sub.isNotBlank()) {
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = sub,
                                style = TextStyle(
                                    fontSize = if (isActive) (15f * fontScale).sp else (13f * fontScale).sp,
                                    color = if (isActive) Color.White.copy(alpha = 0.76f) else Color.White.copy(alpha = if (sceneStyle) 0.4f else 0.28f),
                                    shadow = shadow,
                                ),
                            )
                        }
                    }
                }
            }
        }
    }
}

/** Player time labels follow the mock (1:16 / 4:12); hours only when needed. */
internal fun formatPlayerTime(ms: Long): String {
    val total = (ms / 1000L).coerceAtLeast(0L)
    val h = total / 3600L
    val m = (total % 3600L) / 60L
    val sec = total % 60L
    return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}
