package com.markio520.cloudymusic.ui.components

import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import com.markio520.cloudymusic.ui.icons.Icons
import com.markio520.cloudymusic.ui.icons.rounded.Album
import com.markio520.cloudymusic.ui.icons.rounded.MusicNote
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.offset
import kotlin.math.roundToInt
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import kotlinx.coroutines.launch
import androidx.compose.animation.core.Animatable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.R
import com.markio520.cloudymusic.ui.MainTab
import com.markio520.cloudymusic.ui.theme.CloudyColors
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import kotlin.math.abs

/**
 * Delicate airy top mist wash tinted by the desktop accent (seamless edge-free radial blend).
 */
@Composable
fun TopMistWash(modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    Canvas(
        modifier = modifier
            .fillMaxWidth()
            .height(TopMistHeight),
    ) {
        drawTopMist(c, size)
    }
}

val TopMistHeight = 260.dp

/** Draws the [TopMistWash] gradients into an area of [mistSize] starting at the current origin. */
fun DrawScope.drawTopMist(c: CloudyColors, mistSize: Size) {
    drawRect(
        brush = Brush.verticalGradient(
            0.0f to c.mistTop,
            0.65f to c.mistTop.copy(alpha = c.mistTop.alpha * 0.25f),
            1.0f to Color.Transparent,
            endY = mistSize.height,
        ),
        size = mistSize,
    )
    drawRect(
        brush = Brush.radialGradient(
            colors = listOf(c.mistStrong, Color.Transparent),
            center = Offset(mistSize.width * 0.86f, -mistSize.height * 0.14f),
            radius = minOf(mistSize.width * 0.92f, mistSize.height * 1.14f),
        ),
        size = mistSize,
    )
    drawRect(
        brush = Brush.radialGradient(
            colors = listOf(c.mistSoft, Color.Transparent),
            center = Offset(mistSize.width * 0.12f, -mistSize.height * 0.10f),
            radius = minOf(mistSize.width * 0.78f, mistSize.height * 1.10f),
        ),
        size = mistSize,
    )
}

/**
 * Background for a sticky page header that sits [topOffsetPx] below the top of a [TopMistWash] page:
 * page colour plus the same slice of the mist, so the header blends into the page (no seam) yet still
 * hides rows scrolling underneath it.
 */
fun Modifier.mistHeaderBackground(c: CloudyColors, topOffsetPx: Float): Modifier = drawBehind {
    drawRect(c.background)
    clipRect {
        translate(top = -topOffsetPx) {
            drawTopMist(c, Size(size.width, TopMistHeight.toPx()))
        }
    }
}

/**
 * Dual-state official desktop Cloudy gradient icon.
 */
@Composable
fun CloudyBrandIcon(
    size: Dp = 44.dp,
    cornerRadius: Dp = 14.dp,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    val resId = if (c.isDark) R.drawable.ic_cloudy_brand_dark else R.drawable.ic_cloudy_brand_light
    Image(
        painter = painterResource(id = resId),
        contentDescription = "Cloudy",
        contentScale = ContentScale.Crop,
        modifier = modifier
            .size(size)
            .clip(RoundedCornerShape(cornerRadius)),
    )
}

@Composable
fun GlassCard(
    modifier: Modifier = Modifier,
    cornerRadius: Dp = CloudyCorners.Pane,
    padding: Dp = 16.dp,
    onClick: (() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(cornerRadius)
    val baseMod = modifier
        .clip(shape)
        .background(c.surface)
        .border(1.dp, c.hairline, shape)
        .let { if (onClick != null) it.clickable(onClick = onClick) else it }
    Column(modifier = baseMod.padding(padding), content = content)
}

@Composable
fun CircularIconButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    size: Dp = 34.dp,
    iconSize: Dp = 17.dp,
    tint: Color = CloudyTheme.colors.inkPrimary,
) {
    val c = CloudyTheme.colors
    Box(
        modifier = modifier
            .size(size)
            .clip(CircleShape)
            .background(c.iconBtnSurface)
            .border(1.dp, c.hairline, CircleShape)
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = tint,
            modifier = Modifier.size(iconSize),
        )
    }
}

/**
 * Desktop-exact 30dp tall pill segmented control with 3dp inset.
 */
@Composable
fun <T> DesktopSegmentedControl(
    items: List<Pair<T, String>>,
    selected: T,
    onSelect: (T) -> Unit,
    modifier: Modifier = Modifier,
    fill: Boolean = false,
    /** Optional icon per item (e.g. 网格 / 列表 toggle on 音乐库 → 专辑); shown instead of the label. */
    icons: Map<T, ImageVector> = emptyMap(),
) {
    val c = CloudyTheme.colors
    val reduce = LocalReduceMotion.current
    // Each segment reports its x / width; one indicator pill slides between them.
    val slots = remember { androidx.compose.runtime.mutableStateMapOf<T, Pair<Float, Float>>() }
    val indicatorX = remember { Animatable(0f) }
    val indicatorW = remember { Animatable(0f) }
    val target = slots[selected]
    LaunchedEffect(target) {
        val (x, w) = target ?: return@LaunchedEffect
        if (indicatorW.value == 0f || reduce) {
            indicatorX.snapTo(x)
            indicatorW.snapTo(w)
        } else {
            launch { indicatorX.animateTo(x, Motion.tween(Motion.MEDIUM)) }
            indicatorW.animateTo(w, Motion.tween(Motion.MEDIUM))
        }
    }
    val density = LocalDensity.current
    // 24dp normally; grows with large system fonts instead of cutting the labels.
    var rowHeight by remember { mutableStateOf(0) }
    Box(
        modifier = modifier
            .then(if (fill) Modifier.fillMaxWidth() else Modifier)
            .heightIn(min = 30.dp)
            .clip(CircleShape)
            .background(c.segTrack)
            .padding(3.dp),
    ) {
        if (indicatorW.value > 0f) {
            Box(
                Modifier
                    .offset { IntOffset(indicatorX.value.roundToInt(), 0) }
                    .width(with(density) { indicatorW.value.toDp() })
                    .height(with(density) { rowHeight.toDp() })
                    .then(if (!c.isDark) Modifier.cssShadow(CircleShape, CloudyShadows.SegCap) else Modifier)
                    .clip(CircleShape)
                    .background(c.segActive),
            )
        }
        Row(
            modifier = (if (fill) Modifier.fillMaxWidth() else Modifier).selectableGroup().onSizeChanged { rowHeight = it.height },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            items.forEach { (value, label) ->
                val active = value == selected
                Box(
                    modifier = Modifier
                        .then(if (fill) Modifier.weight(1f) else Modifier)
                        .heightIn(min = 24.dp)
                        .onPlaced { slots[value] = it.positionInParent().x to it.size.width.toFloat() }
                        .clip(CircleShape)
                        .selectable(
                            selected = active,
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = androidx.compose.ui.semantics.Role.Tab,
                            onClick = { onSelect(value) },
                        )
                        .padding(horizontal = if (icons[value] != null) 9.dp else 12.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    val icon = icons[value]
                    val ink by androidx.compose.animation.animateColorAsState(
                        if (active) c.inkPrimary else c.inkSecondary, Motion.tween(Motion.MEDIUM), label = "segInk",
                    )
                    if (icon != null) {
                        Icon(icon, contentDescription = label.ifBlank { null }, tint = ink, modifier = Modifier.size(14.dp))
                    } else Text(
                        text = label,
                        fontSize = CloudyType.Control,
                        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                        color = ink,
                        maxLines = 1,
                    )
                }
            }
        }
    }
}

/**
 * Ultra-clean editorial micro quality outline tag (`SQ`, `Hi-Res`, `WAV`, `HQ`).
 */
@Composable
fun QualityBadge(
    label: String,
    modifier: Modifier = Modifier,
    onDark: Boolean = false,
) {
    val c = CloudyTheme.colors
    val borderCol = if (onDark) Color.White.copy(alpha = 0.28f) else c.sqBorder
    val textCol = if (onDark) Color.White.copy(alpha = 0.88f) else c.accent
    Box(
        modifier = modifier
            .clip(RoundedCornerShape(4.dp))
            .border(0.85.dp, borderCol, RoundedCornerShape(4.dp))
            .padding(horizontal = 4.dp, vertical = 1.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            fontSize = CloudyType.Badge,
            lineHeight = 13.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = 0.1.sp,
            color = textCol,
            maxLines = 1,
        )
    }
}

@Composable
fun AnimatedEqBars(
    isPlaying: Boolean,
    color: Color,
    modifier: Modifier = Modifier,
    barCount: Int = 3,
    maxHeight: Dp = 13.dp,
) {
    // No animation while paused, covered by the full player, or with system animations off.
    val moving = isPlaying && !LocalReduceMotion.current && !LocalCoveredByPlayer.current
    val heights: List<androidx.compose.runtime.State<Float>> = if (moving) {
        val infinite = rememberInfiniteTransition(label = "eqBars")
        listOf(
            infinite.animateFloat(0.28f, 1.0f, infiniteRepeatable(tween(520), RepeatMode.Reverse), label = "eq1"),
            infinite.animateFloat(0.92f, 0.30f, infiniteRepeatable(tween(640), RepeatMode.Reverse), label = "eq2"),
            infinite.animateFloat(0.45f, 0.95f, infiniteRepeatable(tween(480), RepeatMode.Reverse), label = "eq3"),
        )
    } else emptyList()
    val barWidth = 2.2.dp
    val gap = 2.dp
    // Heights are read while drawing only, so the row holding the bars does not recompose every frame.
    androidx.compose.foundation.Canvas(modifier.width(barWidth * barCount + gap * (barCount - 1)).height(maxHeight)) {
        for (i in 0 until barCount) {
            val frac = when {
                !isPlaying -> 0.34f
                heights.isEmpty() -> EqStillHeights[i % EqStillHeights.size]
                else -> heights[i % heights.size].value * if (i < heights.size) 1f else 0.85f
            }
            val h = size.height * frac
            val w = barWidth.toPx()
            drawRoundRect(
                color = color,
                topLeft = Offset(i * (w + gap.toPx()), size.height - h),
                size = androidx.compose.ui.geometry.Size(w, h),
                cornerRadius = androidx.compose.ui.geometry.CornerRadius(w / 2f),
            )
        }
    }
}

private val EqStillHeights = floatArrayOf(0.55f, 0.9f, 0.7f, 0.45f)

private val artGradientSeedsLight = listOf(
    listOf(Color(0xFFF7E2E5), Color(0xFFEBC3CA)),
    listOf(Color(0xFFE3ECFA), Color(0xFFC9DCF5)),
    listOf(Color(0xFFE1F3EC), Color(0xFFC2E5D7)),
    listOf(Color(0xFFF6EAD9), Color(0xFFEAD4B5)),
    listOf(Color(0xFFECE5FA), Color(0xFFD8CAF2)),
    listOf(Color(0xFFE1F2F4), Color(0xFFC2E2E7)),
)

private val artGradientSeedsDark = listOf(
    listOf(Color(0xFF3A2329), Color(0xFF26181D)),
    listOf(Color(0xFF212E45), Color(0xFF161F30)),
    listOf(Color(0xFF1D352E), Color(0xFF142420)),
    listOf(Color(0xFF3A2E21), Color(0xFF261E16)),
    listOf(Color(0xFF2E2644), Color(0xFF1E192E)),
    listOf(Color(0xFF1D3338), Color(0xFF142226)),
)

@Composable
fun CoverArt(
    coverUri: String,
    size: Dp,
    cornerRadius: Dp = CloudyCorners.Card,
    modifier: Modifier = Modifier,
    seed: String = "",
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(cornerRadius)
    val paletteList = if (c.isDark) artGradientSeedsDark else artGradientSeedsLight
    val gradColors = if (seed.isNotBlank()) {
        paletteList[abs(seed.hashCode()) % paletteList.size]
    } else {
        listOf(c.surfaceElevated, c.accent.copy(alpha = if (c.isDark) 0.22f else 0.16f))
    }

    Box(
        modifier = modifier
            .size(size)
            .clip(shape)
            .background(Brush.linearGradient(gradColors))
            .border(0.5.dp, c.hairline, shape),
        contentAlignment = Alignment.Center,
    ) {
        var failed by remember(coverUri) { mutableStateOf(false) }
        if (coverUri.isNotBlank() && !failed) {
            AsyncImage(
                model = coverUri,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                onError = { failed = true },
                modifier = Modifier.matchParentSize(),
            )
        } else {
            Icon(
                imageVector = Icons.Rounded.MusicNote,
                contentDescription = null,
                tint = if (c.isDark) Color.White.copy(alpha = 0.42f) else c.inkPrimary.copy(alpha = 0.28f),
                modifier = Modifier.size(size * 0.40f),
            )
        }
    }
}

/**
 * Song row (mock `.song`: 54 high, 42dp cover r8, title 15 with the quality badge right after it,
 * `歌手 · 专辑` 12.5 muted, heart + ⋯ 40dp buttons). Recommendation reasons replace the album in the
 * second line, in the accent colour (design 11).
 */
internal fun recommendationLabel(reason: String): String? = when {
    reason == "近期新加入曲库" -> "新入库"
    reason.startsWith("常听歌手") -> "常听歌手"
    reason.startsWith("常听专辑") -> "常听专辑"
    reason == "经常收听的曲目" || reason == "最近常听" -> "常听"
    reason == "曾反复单曲循环" -> "常循环"
    reason.startsWith("好久没听") -> "好久没听"
    reason.startsWith("同一歌手") -> "同歌手"
    reason.startsWith("来自同一专辑") -> "同专辑"
    reason.startsWith("相似风格") -> "相似风格"
    reason == "经常和这首歌连续收听" -> "常连听"
    else -> null
}

/**
 * Badge shown in song lists: only Hi-Res / SQ (and 待匹配 for unmatched imports). Plain MP3 320 (HQ),
 * format names and LOCAL are not tagged (design 03).
 */
fun TrackItem.listBadge(installedSources: Set<String>? = null): String? =
    if (sourceMissing(installedSources)) "音源已移除" else qualityBadge.takeIf { it == "Hi-Res" || it == "SQ" || it == "待匹配" }

/** Ids of all installed sources; null while they are not known. */
val LocalInstalledSources = androidx.compose.runtime.staticCompositionLocalOf<Set<String>?> { null }

/** A light tint behind the row of the playing song. */
private fun Modifier.playingTint(playing: Boolean, accent: Color): Modifier =
    if (playing) background(accent.copy(alpha = 0.07f)) else this

private fun TrackItem.rowSubtitle(withAlbum: Boolean): String = buildList {
    if (unsupported) add("这台手机放不了")
    if (artist.isNotBlank()) add(artist)
    if (withAlbum && album.isNotBlank()) add(album)
}.joinToString(" · ")

/** Default row padding: content starts at 20dp like the page, icons end 6dp from the edge. */
val TrackRowPadding = PaddingValues(start = 20.dp, end = 6.dp)

@Composable
internal fun TrackTitle(title: String, current: Boolean, badge: String? = null) {
    val c = CloudyTheme.colors
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(
            text = title,
            modifier = Modifier.weight(1f, fill = false),
            fontSize = CloudyType.Body,
            lineHeight = 21.sp,
            fontWeight = if (current) FontWeight.SemiBold else FontWeight.Normal,
            color = if (current) c.accent else c.inkPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (badge != null) {
            Spacer(Modifier.width(6.dp))
            QualityBadge(label = badge)
        }
    }
}

@Composable
private fun TrackSubtitle(text: String, accentTail: String? = null) {
    val c = CloudyTheme.colors
    val annotated = androidx.compose.ui.text.buildAnnotatedString {
        append(text)
        if (!accentTail.isNullOrBlank()) {
            if (text.isNotEmpty()) append(" · ")
            pushStyle(androidx.compose.ui.text.SpanStyle(color = c.accent))
            append(accentTail)
            pop()
        }
    }
    Text(
        text = annotated,
        fontSize = CloudyType.Secondary,
        lineHeight = 18.sp,
        color = c.inkSecondary,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
    )
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun TrackRow(
    track: TrackItem,
    isPlaying: Boolean,
    isActuallyPlaying: Boolean = isPlaying,
    isFavorite: Boolean,
    onClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    onPlayNext: (() -> Unit)? = null,
    onAddToPlaylist: (() -> Unit)? = null,
    onRemove: (() -> Unit)? = null,
    onMoreClick: (() -> Unit)? = null,
    recommendationReason: String = "",
    contentPadding: PaddingValues = TrackRowPadding,
    /** In place of the menu, for example to select a range. */
    onLongClick: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var showActionSheet by remember { mutableStateOf(false) }
    val hasMenu = onMoreClick != null || onPlayNext != null || onAddToPlaylist != null || onRemove != null
    val openMenu = { if (onMoreClick != null) onMoreClick() else showActionSheet = true }
    val reasonLabel = recommendationReason.takeIf { it.isNotBlank() }?.let { recommendationLabel(it) ?: it }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .playingTint(isPlaying, c.accent)
            .combinedClickable(
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) "选到这里" else if (hasMenu) "更多操作" else null,
                onLongClick = onLongClick ?: openMenu.takeIf { hasMenu },
            )
            .padding(contentPadding)
            .padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(modifier = Modifier.size(42.dp)) {
            CoverArt(coverUri = track.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
            if (isPlaying) {
                Box(
                    modifier = Modifier
                        .matchParentSize()
                        .clip(RoundedCornerShape(CloudyCorners.Small))
                        .background(Color.Black.copy(alpha = 0.35f)),
                    contentAlignment = Alignment.Center,
                ) {
                    AnimatedEqBars(isPlaying = isActuallyPlaying, color = Color.White, barCount = 3, maxHeight = 14.dp)
                }
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            TrackTitle(track.title, isPlaying, track.listBadge(LocalInstalledSources.current))
            TrackSubtitle(
                text = track.rowSubtitle(withAlbum = reasonLabel == null),
                accentTail = reasonLabel,
            )
        }
        IconButton(onClick = onToggleFavorite, modifier = Modifier.size(40.dp)) {
            Icon(
                imageVector = if (isFavorite) CloudyIcons.HeartFilled else CloudyIcons.Heart,
                contentDescription = if (isFavorite) "取消喜欢" else "喜欢",
                tint = if (isFavorite) c.heart else c.inkMuted,
                modifier = Modifier.heartBounce(isFavorite).size(20.dp),
            )
        }
        if (hasMenu) {
            IconButton(
                onClick = openMenu,
                modifier = Modifier.size(40.dp),
            ) {
                Icon(
                    imageVector = CloudyIcons.MoreV,
                    contentDescription = "更多操作",
                    tint = c.inkMuted,
                    modifier = Modifier.size(20.dp),
                )
            }
        }
    }

    if (showActionSheet) {
        CloudyTrackActionSheet(
            track = track,
            isFavorite = isFavorite,
            onDismiss = { showActionSheet = false },
            onPlayNow = onClick,
            onPlayNext = onPlayNext,
            onToggleFavorite = onToggleFavorite,
            onAddToPlaylist = onAddToPlaylist,
            onRemove = onRemove,
        )
    }
}

/** 4:12 style (design 16), hours only when needed. */
internal fun formatShortDuration(ms: Long): String {
    val total = (ms.coerceAtLeast(0L) / 1000L)
    val h = total / 3600L
    val m = (total % 3600L) / 60L
    val sec = total % 60L
    return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}

/**
 * Numbered song row (design 16 专辑详情: number column instead of a cover, duration on the right) with
 * an optional cover + artist line for other lists, and a reorder mode with move up / down buttons.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun IndexedTrackRow(
    index: Int,
    track: TrackItem,
    isPlaying: Boolean,
    isActuallyPlaying: Boolean,
    isFavorite: Boolean = false,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onClick: () -> Unit,
    onPlayNext: (() -> Unit)? = null,
    onToggleFavorite: (() -> Unit)? = null,
    onAddToPlaylist: (() -> Unit)? = null,
    onRemove: (() -> Unit)? = null,
    onMoreClick: (() -> Unit)? = null,
    showCover: Boolean = false,
    showArtist: Boolean = false,
    contentPadding: PaddingValues = TrackRowPadding,
    onLongClick: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    var showActionSheet by remember { mutableStateOf(false) }
    val hasMenu = onMoreClick != null || onPlayNext != null || onToggleFavorite != null || onAddToPlaylist != null || onRemove != null
    val openMenu = { if (onMoreClick != null) onMoreClick() else showActionSheet = true }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .playingTint(isPlaying, c.accent)
            .combinedClickable(
                enabled = enabled,
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) "选到这里" else if (hasMenu) "更多操作" else null,
                onLongClick = onLongClick ?: openMenu.takeIf { hasMenu },
            )
            .padding(contentPadding)
            .padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier.width(24.dp),
            contentAlignment = Alignment.Center,
        ) {
            if (isPlaying) {
                AnimatedEqBars(isPlaying = isActuallyPlaying, color = c.accent, barCount = 3, maxHeight = 13.dp)
            } else {
                Text(
                    text = "${index + 1}",
                    fontSize = CloudyType.Action,
                    color = c.inkMuted,
                    maxLines = 1,
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        if (showCover) {
            CoverArt(coverUri = track.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
            Spacer(Modifier.width(12.dp))
        }
        Column(modifier = Modifier.weight(1f)) {
            TrackTitle(track.title, isPlaying, track.listBadge(LocalInstalledSources.current))
            if (showArtist || track.unsupported) TrackSubtitle(if (showArtist) track.rowSubtitle(withAlbum = false) else "这台手机放不了")
        }
        Text(
            text = if (track.playable) formatShortDuration(track.durationMs) else "—",
            fontSize = CloudyType.Secondary,
            color = c.inkMuted,
            modifier = Modifier.padding(start = 8.dp),
        )
        if (hasMenu) {
            IconButton(
                onClick = openMenu,
                modifier = Modifier.size(40.dp),
            ) {
                Icon(
                    imageVector = CloudyIcons.MoreV,
                    contentDescription = "更多",
                    tint = c.inkMuted,
                    modifier = Modifier.size(20.dp),
                )
            }
        }
    }

    if (showActionSheet) {
        CloudyTrackActionSheet(
            track = track,
            isFavorite = isFavorite,
            onDismiss = { showActionSheet = false },
            onPlayNow = onClick,
            onPlayNext = onPlayNext,
            onToggleFavorite = onToggleFavorite,
            onAddToPlaylist = onAddToPlaylist,
            onRemove = onRemove,
        )
    }
}

internal enum class DiscAction(val label: String) {
    ADD_MUSIC("添加音乐"),
    PLAY("播放"),
    PAUSE("暂停"),
    EXPAND("展开播放页"),
}

/**
 * Tap and long press of the disc: a tap does what the disc shows (＋, ▶ or the turning cover), a long press the
 * other thing. [active] includes loading, so a second tap while a song loads does not stop it again.
 */
internal fun discActions(hasTrack: Boolean, active: Boolean): Pair<DiscAction, DiscAction?> = when {
    !hasTrack -> DiscAction.ADD_MUSIC to null
    active -> DiscAction.EXPAND to DiscAction.PAUSE
    else -> DiscAction.PLAY to DiscAction.EXPAND
}

/**
 * Final-design bottom navigation (10-迷你播放与导航): a floating glass capsule with five slots —
 * 首页 / 音乐库 / [now-playing disc + progress ring] / 搜索 / 我的.
 * The disc does what it shows, see [discActions]; when paused it dims and shows ▶; with no track it
 * becomes an "添加音乐" button.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun CapsuleBottomBar(
    selectedTab: MainTab,
    currentTrack: TrackItem?,
    isPlaying: Boolean,
    /** Playing or loading: a tap on play has already been taken. */
    isActive: Boolean,
    progress: () -> Float,
    onSelectTab: (MainTab) -> Unit,
    onAddMusic: () -> Unit,
    onTogglePlay: () -> Unit,
    onOpenPlayer: () -> Unit,
    modifier: Modifier = Modifier,
    /** Bounds of the disc in root coordinates; the player expands out of it. */
    onDiscBounds: (androidx.compose.ui.geometry.Rect) -> Unit = {},
) {
    val c = CloudyTheme.colors
    val coverUri = currentTrack?.coverUri.orEmpty()
    var coverFailed by remember(coverUri) { mutableStateOf(false) }
    val hasCover = coverUri.isNotBlank() && !coverFailed
    // 20 s per turn while playing, holds while paused, still when system animations are off.
    val angle = rememberDiscRotation(isPlaying && hasCover, key = coverUri)
    val ringState = animatedProgress(progress)
    val (tap, longPress) = discActions(currentTrack != null, isActive)
    val run = { action: DiscAction ->
        when (action) {
            DiscAction.ADD_MUSIC -> onAddMusic()
            DiscAction.PLAY, DiscAction.PAUSE -> onTogglePlay()
            DiscAction.EXPAND -> onOpenPlayer()
        }
    }

    Row(
        modifier = modifier
            .navigationBarsPadding()
            .padding(start = 16.dp, end = 16.dp, bottom = 14.dp)
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            // `.nav.glass`: blurred backdrop + tint, 0.5dp inner edge, 0 18 44 -12 shadow.
            .glass(CircleShape, glassPane())
            .padding(horizontal = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BottomBarItem(CloudyIcons.Home, "首页", selectedTab == MainTab.HOME) { onSelectTab(MainTab.HOME) }
        BottomBarItem(CloudyIcons.Library, "音乐库", selectedTab == MainTab.LIBRARY) { onSelectTab(MainTab.LIBRARY) }

        Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
            Box(
                modifier = Modifier
                    .size(54.dp)
                    .onGloballyPositioned { onDiscBounds(it.boundsInRoot()) }
                    .pressScale(currentTrack != null)
                    .drawBehind {
                        val stroke = 2.5.dp.toPx()
                        val inset = stroke / 2f
                        val arcSize = androidx.compose.ui.geometry.Size(size.width - stroke, size.height - stroke)
                        drawArc(c.hairline, 0f, 360f, false, Offset(inset, inset), arcSize, style = Stroke(stroke))
                        val ring = ringState.value
                        if (currentTrack != null && ring > 0f) {
                            drawArc(
                                c.accent, -90f, 360f * ring, false, Offset(inset, inset), arcSize,
                                style = Stroke(stroke, cap = StrokeCap.Round),
                            )
                        }
                    }
                    .padding(5.dp)
                    .clip(CircleShape)
                    .background(if (currentTrack == null) c.accentSoft else Color(0xFF1A1B22))
                    .combinedClickable(
                        role = androidx.compose.ui.semantics.Role.Button,
                        onClickLabel = tap.label,
                        onClick = { run(tap) },
                        onLongClickLabel = longPress?.label,
                        onLongClick = longPress?.let { { run(it) } },
                    )
                    .semantics {
                        contentDescription = if (currentTrack == null) "添加音乐"
                        else "${currentTrack.title}，${if (isActive) "播放中" else "已暂停"}"
                    },
                contentAlignment = Alignment.Center,
            ) {
                when {
                    currentTrack == null -> Icon(
                        CloudyIcons.Add,
                        contentDescription = null,
                        tint = c.accent,
                        modifier = Modifier.size(20.dp),
                    )
                    hasCover -> AsyncImage(
                        model = coverUri,
                        contentDescription = null,
                        contentScale = ContentScale.Crop,
                        onError = { coverFailed = true },
                        modifier = Modifier.fillMaxSize().graphicsLayer { rotationZ = angle.value },
                    )
                    else -> Icon(
                        Icons.Rounded.MusicNote,
                        contentDescription = null,
                        tint = Color.White.copy(alpha = 0.8f),
                        modifier = Modifier.size(22.dp),
                    )
                }
                if (currentTrack != null && !isActive) {
                    Box(
                        modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.28f)),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(CloudyIcons.Play, contentDescription = null, tint = Color.White, modifier = Modifier.size(16.dp))
                    }
                }
            }
        }

        BottomBarItem(CloudyIcons.Search, "搜索", selectedTab == MainTab.SEARCH) { onSelectTab(MainTab.SEARCH) }
        BottomBarItem(CloudyIcons.Mine, "我的", selectedTab == MainTab.MINE) { onSelectTab(MainTab.MINE) }
    }
}

@Composable
private fun androidx.compose.foundation.layout.RowScope.BottomBarItem(
    icon: ImageVector,
    label: String,
    active: Boolean,
    onClick: () -> Unit,
) {
    val c = CloudyTheme.colors
    val tint = if (active) c.accent else c.inkSecondary
    Column(
        modifier = Modifier
            .weight(1f)
            .selectable(
                selected = active,
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                role = androidx.compose.ui.semantics.Role.Tab,
                onClick = onClick,
            )
            .padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = tint, modifier = Modifier.size(22.dp))
        Spacer(Modifier.height(3.dp))
        Text(
            text = label,
            fontSize = CloudyType.Badge,
            lineHeight = 14.sp,
            fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
            color = tint,
            maxLines = 1,
            softWrap = false,
        )
    }
}

/**
 * Desktop-origin floating mini player capsule used on sub-pages (e.g. Playlist Detail).
 */
@Composable
fun FloatingMiniPlayer(
    track: TrackItem,
    isPlaying: Boolean,
    progress: () -> Float,
    onOpenPlayer: () -> Unit,
    onTogglePlay: () -> Unit,
    onOpenQueue: () -> Unit,
    modifier: Modifier = Modifier,
    /** Bounds of the cover in root coordinates; the player expands out of it. */
    onCoverBounds: (androidx.compose.ui.geometry.Rect) -> Unit = {},
) {
    val c = CloudyTheme.colors
    val angle = rememberDiscRotation(isPlaying)
    val ringState = animatedProgress(progress)

    // `.mini.glass` (design 10): 60dp capsule, 12dp from the sides; cover inside a 50dp progress ring.
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 12.dp, end = 12.dp, bottom = 14.dp)
            .heightIn(min = 60.dp)
            .glass(CircleShape, glassPane())
            .clip(CircleShape)
            .clickable(onClick = onOpenPlayer)
            .padding(start = 4.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(50.dp)
                .drawBehind {
                    val stroke = 2.2.dp.toPx()
                    val inset = stroke / 2f
                    val arc = androidx.compose.ui.geometry.Size(size.width - stroke, size.height - stroke)
                    drawArc(c.hairline, 0f, 360f, false, Offset(inset, inset), arc, style = Stroke(stroke))
                    val ring = ringState.value
                    if (ring > 0f) {
                        drawArc(c.accent, -90f, 360f * ring, false, Offset(inset, inset), arc, style = Stroke(stroke, cap = StrokeCap.Round))
                    }
                },
            contentAlignment = Alignment.Center,
        ) {
            Box(
                modifier = Modifier
                    .size(44.dp)
                    .onGloballyPositioned { onCoverBounds(it.boundsInRoot()) }
                    .graphicsLayer { rotationZ = angle.value }
                    .clip(CircleShape)
                    .background(Color(0xFF1A1B22)),
                contentAlignment = Alignment.Center,
            ) {
                CoverArt(coverUri = track.coverUri, size = 44.dp, cornerRadius = 22.dp)
            }
        }
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = track.title,
                fontSize = CloudyType.Action,
                fontWeight = FontWeight.SemiBold,
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = track.artist,
                fontSize = CloudyType.Secondary,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        IconButton(onClick = onTogglePlay, modifier = Modifier.size(44.dp)) {
            Icon(
                imageVector = if (isPlaying) CloudyIcons.Pause else CloudyIcons.Play,
                contentDescription = if (isPlaying) "暂停" else "播放",
                tint = c.inkPrimary,
                modifier = Modifier.size(20.dp),
            )
        }
        IconButton(onClick = onOpenQueue, modifier = Modifier.size(44.dp)) {
            Icon(
                imageVector = CloudyIcons.Playlist,
                contentDescription = "队列",
                tint = c.inkPrimary,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}

@Composable
fun AlbumGalleryCard(
    title: String,
    subtitle: String,
    coverUri: String,
    qualityBadge: String? = null,
    showPlayOverlay: Boolean = false,
    onClick: () -> Unit,
    onPlayClick: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    // No clip on the whole card: its rounded bottom-left corner used to shave the first glyph of the
    // subtitle (e.g. "Echo Lane"). Only the cover is rounded.
    Column(
        modifier = modifier.pressScale().clickable(onClick = onClick),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(RoundedCornerShape(CloudyCorners.Card))
                .background(
                    Brush.linearGradient(
                        (if (c.isDark) artGradientSeedsDark else artGradientSeedsLight)[abs(title.hashCode()) % artGradientSeedsLight.size],
                    ),
                )
                .border(0.5.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card)),
        ) {
            if (coverUri.isNotBlank()) {
                AsyncImage(
                    model = coverUri,
                    contentDescription = title,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                )
            } else {
                Box(
                    modifier = Modifier.fillMaxSize(),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.Album,
                        contentDescription = null,
                        tint = if (c.isDark) Color.White.copy(alpha = 0.36f) else c.inkPrimary.copy(alpha = 0.24f),
                        modifier = Modifier.size(34.dp),
                    )
                }
            }
            if (showPlayOverlay) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(8.dp)
                        .size(28.dp)
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.44f))
                        .border(0.75.dp, Color.White.copy(alpha = 0.28f), CircleShape)
                        .clickable { (onPlayClick ?: onClick)() },
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = CloudyIcons.Play,
                        contentDescription = "播放专辑",
                        tint = Color.White,
                        modifier = Modifier.size(16.dp),
                    )
                }
            }
        }
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
            Text(
                text = title,
                fontSize = CloudyType.Action,
                lineHeight = 20.sp,
                fontWeight = FontWeight.SemiBold,
                color = c.inkPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
            if (!qualityBadge.isNullOrBlank()) {
                QualityBadge(label = qualityBadge)
            }
        }
        if (subtitle.isNotBlank()) {
            Text(
                text = subtitle,
                fontSize = CloudyType.Secondary,
                lineHeight = 18.sp,
                color = c.inkSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
fun EmptyStateView(
    icon: ImageVector = Icons.Rounded.Album,
    title: String,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
    secondaryActionLabel: String? = null,
    onSecondaryAction: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 28.dp, vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            modifier = Modifier
                .size(64.dp)
                .clip(CircleShape)
                .background(c.accentSoft),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = c.accent,
                modifier = Modifier.size(30.dp),
            )
        }
        Spacer(Modifier.height(14.dp))
        Text(
            text = title,
            style = MaterialTheme.typography.titleLarge,
            color = c.inkPrimary,
            textAlign = TextAlign.Center,
        )
        if (actionLabel != null && onAction != null) {
            Spacer(Modifier.height(18.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                Surface(
                    modifier = Modifier
                        .clip(CircleShape)
                        .clickable(onClick = onAction),
                    color = c.accent,
                ) {
                    Text(
                        text = actionLabel,
                        style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                        color = c.accentOnSolid,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 10.dp),
                    )
                }
                if (secondaryActionLabel != null && onSecondaryAction != null) {
                    Surface(
                        modifier = Modifier
                            .clip(CircleShape)
                            .border(1.dp, c.hairline, CircleShape)
                            .clickable(onClick = onSecondaryAction),
                        color = c.surface,
                    ) {
                        Text(
                            text = secondaryActionLabel,
                            style = MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold),
                            color = c.inkPrimary,
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun TrackRowSkeleton(modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val infinite = rememberInfiniteTransition(label = "shimmer")
    val alpha by infinite.animateFloat(
        initialValue = 0.24f,
        targetValue = 0.56f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 900, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "shimmerAlpha",
    )
    val fill = c.surfaceElevated.copy(alpha = alpha)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(RoundedCornerShape(13.dp))
                .background(fill),
        )
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Box(
                modifier = Modifier
                    .fillMaxWidth(0.58f)
                    .height(14.dp)
                    .clip(RoundedCornerShape(7.dp))
                    .background(fill),
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth(0.38f)
                    .height(11.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(fill),
            )
        }
    }
}

fun formatDuration(ms: Long): String {
    val totalSec = (ms / 1000L).coerceAtLeast(0L)
    val min = totalSec / 60L
    val sec = totalSec % 60L
    return "%02d:%02d".format(min, sec)
}
