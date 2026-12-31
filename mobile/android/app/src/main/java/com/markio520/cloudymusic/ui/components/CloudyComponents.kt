package com.markio520.cloudymusic.ui.components

import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.material3.LocalTextStyle
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.stateDescription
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
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.layout.offset
import kotlin.math.roundToInt
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import kotlinx.coroutines.launch
import androidx.compose.animation.core.Animatable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.MeasurePolicy
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onPlaced
import androidx.compose.ui.layout.positionInParent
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
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.isSpecified
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import coil.compose.AsyncImage
import com.markio520.cloudymusic.data.local.LocalAudioScanner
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
    Spacer(
        modifier = modifier
            .fillMaxWidth()
            .height(TopMistHeight)
            .drawWithCache {
                val brushes = if (size.width > 0f && size.height > 0f) createTopMistBrushes(c, size) else null
                onDrawBehind {
                    if (brushes != null) drawTopMistBrushes(brushes)
                }
            },
    )
}

val TopMistHeight = 260.dp

private class TopMistBrushes(
    val vertical: Brush,
    val strongRadial: Brush,
    val softRadial: Brush,
    val mistSize: Size,
)

private fun createTopMistBrushes(c: CloudyColors, mistSize: Size): TopMistBrushes = TopMistBrushes(
    vertical = Brush.verticalGradient(
        0.0f to c.mistTop,
        0.65f to c.mistTop.copy(alpha = c.mistTop.alpha * 0.25f),
        1.0f to Color.Transparent,
        endY = mistSize.height,
    ),
    strongRadial = Brush.radialGradient(
        colors = listOf(c.mistStrong, Color.Transparent),
        center = Offset(mistSize.width * 0.86f, -mistSize.height * 0.14f),
        radius = minOf(mistSize.width * 0.92f, mistSize.height * 1.14f),
    ),
    softRadial = Brush.radialGradient(
        colors = listOf(c.mistSoft, Color.Transparent),
        center = Offset(mistSize.width * 0.12f, -mistSize.height * 0.10f),
        radius = minOf(mistSize.width * 0.78f, mistSize.height * 1.10f),
    ),
    mistSize = mistSize,
)

private fun DrawScope.drawTopMistBrushes(brushes: TopMistBrushes) {
    drawRect(brush = brushes.vertical, size = brushes.mistSize)
    drawRect(brush = brushes.strongRadial, size = brushes.mistSize)
    drawRect(brush = brushes.softRadial, size = brushes.mistSize)
}

/** Draws the [TopMistWash] gradients into an area of [mistSize] starting at the current origin. */
fun DrawScope.drawTopMist(c: CloudyColors, mistSize: Size) {
    if (mistSize.width <= 0f || mistSize.height <= 0f) return
    drawTopMistBrushes(createTopMistBrushes(c, mistSize))
}

/**
 * Background for a sticky page header that sits [topOffsetPx] below the top of a [TopMistWash] page:
 * page colour plus the same slice of the mist, so the header blends into the page (no seam) yet still
 * hides rows scrolling underneath it.
 */
fun Modifier.mistHeaderBackground(c: CloudyColors, topOffsetPx: Float): Modifier = drawWithCache {
    val mistSize = Size(size.width, TopMistHeight.toPx())
    val brushes = if (mistSize.width > 0f && mistSize.height > 0f) createTopMistBrushes(c, mistSize) else null
    onDrawBehind {
        drawRect(c.background)
        if (brushes != null) {
            clipRect {
                translate(top = -topOffsetPx) {
                    drawTopMistBrushes(brushes)
                }
            }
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
    minHeight: Dp = 30.dp,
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
    var rowHeight by remember { mutableIntStateOf(0) }
    Box(
        modifier = modifier
            .then(if (fill) Modifier.fillMaxWidth() else Modifier)
            .heightIn(min = minHeight)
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
                        .heightIn(min = (minHeight - 6.dp).coerceAtLeast(24.dp))
                        .onPlaced { slots[value] = it.positionInParent().x to it.size.width.toFloat() }
                        .clip(CircleShape)
                        .selectable(
                            selected = active,
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = androidx.compose.ui.semantics.Role.Tab,
                            onClick = { onSelect(value) },
                        )
                        // Equal-width tabs already share all available space. Keep it for their labels.
                        // Large type on a narrow phone needs the room for the labels, or the last one is cut.
                        .padding(horizontal = if (fill) 1.dp else if (icons[value] != null) 9.dp else if (density.fontScale > 1.15f) 8.dp else 12.dp),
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
                        modifier = if (fill) Modifier.fillMaxWidth() else Modifier,
                        fontSize = CloudyType.Control,
                        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
                        color = ink,
                        textAlign = TextAlign.Center,
                        maxLines = if (fill) 2 else 1,
                    )
                }
            }
        }
    }
}

private val QualityBadgePadding = 4.dp

private val QualityBadgeStyle
    get() = TextStyle(fontSize = CloudyType.Badge, lineHeight = 13.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 0.1.sp)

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
    val textCol = if (onDark) Color.White.copy(alpha = 0.88f) else c.accentInk
    Box(
        modifier = modifier
            .clip(RoundedCornerShape(4.dp))
            .border(0.85.dp, borderCol, RoundedCornerShape(4.dp))
            .padding(horizontal = QualityBadgePadding, vertical = 1.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            style = LocalTextStyle.current.merge(QualityBadgeStyle),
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
    val moving = isPlaying && !stillDecor() && !LocalCoveredByPlayer.current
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

// Taking abs before the remainder would leave Int.MIN_VALUE negative.
internal fun coverSeedIndex(seed: String): Int = abs(seed.hashCode() % artGradientSeedsLight.size)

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
internal fun rememberMissingCover(coverUri: String): androidx.compose.runtime.MutableState<Boolean> {
    val missing = remember(coverUri) {
        mutableStateOf(coverUri.isBlank() || LocalAudioScanner.missingArtwork.contains(coverUri))
    }
    // A permission may be restored in Settings. Don't retry on the observer's initial RESUME.
    if (missing.value && coverUri.isNotBlank() && !LocalAudioScanner.missingArtwork.contains(coverUri)) {
        val lifecycle = LocalLifecycleOwner.current.lifecycle
        DisposableEffect(lifecycle, coverUri) {
            var paused = !lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
            val observer = LifecycleEventObserver { _, event ->
                if (event == Lifecycle.Event.ON_PAUSE) paused = true
                if (event == Lifecycle.Event.ON_RESUME && paused) missing.value = false
            }
            lifecycle.addObserver(observer)
            onDispose { lifecycle.removeObserver(observer) }
        }
    }
    return missing
}

@Composable
fun CoverArt(
    coverUri: String,
    size: Dp,
    cornerRadius: Dp = CloudyCorners.Card,
    modifier: Modifier = Modifier,
    seed: String = "",
    fallbackIcon: ImageVector? = null,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(cornerRadius)
    val paletteList = if (c.isDark) artGradientSeedsDark else artGradientSeedsLight
    val gradColors = if (seed.isNotBlank()) {
        paletteList[coverSeedIndex(seed)]
    } else {
        listOf(c.surfaceElevated, c.accent.copy(alpha = if (c.isDark) 0.22f else 0.16f))
    }

    var missing by rememberMissingCover(coverUri)
    Box(
        modifier = modifier
            .size(size)
            .background(Brush.linearGradient(gradColors), shape)
            .border(0.5.dp, c.hairline, shape),
        contentAlignment = Alignment.Center,
    ) {
        if (!missing) {
            AsyncImage(
                model = coverUri,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                onError = { missing = true },
                modifier = Modifier.matchParentSize().clip(shape),
            )
        } else {
            Icon(
                imageVector = fallbackIcon ?: CloudyIcons.Note,
                contentDescription = null,
                tint = when {
                    fallbackIcon != null -> c.inkPrimary.copy(alpha = 0.85f)
                    c.isDark -> Color.White.copy(alpha = 0.42f)
                    else -> c.inkPrimary.copy(alpha = 0.28f)
                },
                modifier = Modifier.size(size * 0.40f),
            )
        }
    }
}

/** Short labels for the title row. Eligibility (including the seven-day limit) belongs to the engine. */
internal fun recommendationLabel(reason: String): String? = when {
    reason == "近期新加入曲库" -> "新入库"
    reason == "曲库精选发现" -> "精选"
    reason == "你喜欢的歌曲" || reason == "你收藏的歌曲" -> "已喜欢"
    reason == "经常完整听完" -> "常听全曲"
    reason.startsWith("曲库中尚未听过") -> "未听过"
    reason.startsWith("曲库中较少播放") -> "少播放"
    reason.startsWith("根据你刚喜欢的歌手") -> "同歌手"
    reason == "根据你的本地听歌偏好推荐" -> "合口味"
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
internal fun Modifier.playingTint(playing: Boolean, accent: Color): Modifier =
    if (playing) background(accent.copy(alpha = 0.07f)) else this

private fun TrackItem.rowSubtitle(withAlbum: Boolean): String = buildList {
    if (unsupported) add("这台手机放不了")
    if (artist.isNotBlank()) add(artist)
    if (withAlbum && album.isNotBlank()) add(album)
}.joinToString(" · ")

/** Default row padding: content starts at 20dp like the page, icons end 6dp from the edge. */
val TrackRowPadding = PaddingValues(start = 20.dp, end = 6.dp)

/** A badge that would leave a longer title less than this beside it moves to the artist line. */
private const val TITLE_MIN_CHARS = 6

private val BadgeGap = 6.dp
private val MinTitleSample = "汉".repeat(TITLE_MIN_CHARS)
private val badgeMeasurePaint = android.text.TextPaint()
private val badgeMeasureTypefaces = mutableMapOf<Int, android.graphics.Typeface>()

private fun measureTypeface(weight: Int): android.graphics.Typeface =
    if (weight == FontWeight.Normal.weight) {
        android.graphics.Typeface.DEFAULT
    } else {
        badgeMeasureTypefaces.getOrPut(weight) {
            android.graphics.Typeface.create(android.graphics.Typeface.DEFAULT, weight, false)
        }
    }

private fun measureSingleLineWidthPx(text: String, style: TextStyle, density: Density): Float {
    if (text.isEmpty()) return 0f
    val fontSizePx = with(density) {
        (if (style.fontSize.isSpecified) style.fontSize else 14.sp).toPx()
    }
    val paint = badgeMeasurePaint
    paint.reset()
    paint.textSize = fontSizePx
    paint.typeface = measureTypeface(style.fontWeight?.weight ?: FontWeight.Normal.weight)
    if (style.letterSpacing.isSp && style.fontSize.isSp && style.fontSize.value > 0f) {
        paint.letterSpacing = style.letterSpacing.value / style.fontSize.value
    }
    return paint.measureText(text)
}

private fun shouldMoveBadgeToArtistLine(
    title: String,
    titleStyle: TextStyle,
    badge: String,
    badgeStyle: TextStyle,
    maxWidthPx: Int,
    density: Density,
): Boolean {
    val badgeWidth = measureSingleLineWidthPx(badge, badgeStyle, density)
    val room = maxWidthPx - badgeWidth - with(density) { (BadgeGap + QualityBadgePadding * 2).toPx() }
    val minTitleWidth = measureSingleLineWidthPx(MinTitleSample, titleStyle, density)
    if (room >= minTitleWidth) return false
    return measureSingleLineWidthPx(title, titleStyle, density) > room
}

/**
 * Lays out a song's title and artist lines. [content] gets the badge that follows the title, or else
 * the badge that large text or a narrow screen pushes to the end of the artist line.
 */
@Composable
internal fun BadgePlacement(
    title: String,
    titleStyle: TextStyle,
    badge: String?,
    content: @Composable ColumnScope.(titleBadge: String?, artistBadge: String?) -> Unit,
) {
    if (badge == null) {
        Column { content(null, null) }
        return
    }
    val badgeStyle = LocalTextStyle.current.merge(QualityBadgeStyle)
    var moved by remember { mutableStateOf(false) }
    val measurePolicy = remember(title, titleStyle, badge, badgeStyle) {
        MeasurePolicy { measurables, constraints ->
            val nextMoved = if (constraints.hasBoundedWidth) {
                shouldMoveBadgeToArtistLine(title, titleStyle, badge, badgeStyle, constraints.maxWidth, this)
            } else {
                false
            }
            if (moved != nextMoved) {
                moved = nextMoved
            }
            val placeable = measurables.first().measure(constraints)
            layout(placeable.width, placeable.height) {
                placeable.placeRelative(0, 0)
            }
        }
    }
    Layout(
        content = {
            Column { content(badge.takeUnless { moved }, badge.takeIf { moved }) }
        },
        measurePolicy = measurePolicy,
    )
}

/** Measure the badge first and let the title use the remaining row, without stretching short titles. */
@Composable
internal fun SongTitleLine(title: AnnotatedString, style: TextStyle, badge: String?) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(
            text = title,
            modifier = Modifier.weight(1f, fill = false),
            style = style,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (badge != null) {
            Spacer(Modifier.width(BadgeGap))
            QualityBadge(label = badge)
        }
    }
}

/** The artist line, ending in [badge] when there is one; the text gives way to the badge. */
@Composable
internal fun ArtistLine(badge: String?, text: @Composable (Modifier) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        text(Modifier.weight(1f, fill = false))
        if (badge != null) {
            Spacer(Modifier.width(BadgeGap))
            QualityBadge(label = badge)
        }
    }
}

@Composable
private fun trackTitleStyle(current: Boolean): TextStyle = LocalTextStyle.current.merge(
    TextStyle(
        fontSize = CloudyType.Body,
        lineHeight = 21.sp,
        fontWeight = if (current) FontWeight.SemiBold else FontWeight.Normal,
        color = if (current) CloudyTheme.colors.accentInk else CloudyTheme.colors.inkPrimary,
    ),
)

@Composable
private fun TrackSubtitle(text: AnnotatedString, modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    Text(
        text = text,
        modifier = modifier,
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
    onLongClickLabel: String = "选到这里",
    onLongClick: (() -> Unit)? = null,
    /** False collapses the ♡/⋮ actions (multi-select: avoids mis-taps next to the checkbox). */
    showRowActions: Boolean = true,
    /** 音乐库 uses 3dp for the 54dp rows of its design. */
    verticalPadding: Dp = 6.dp,
    /** Search results mark the matched words in title and subtitle. */
    highlight: (String) -> AnnotatedString = ::AnnotatedString,
) {
    val c = CloudyTheme.colors
    var showActionSheet by remember { mutableStateOf(false) }
    val hasMenu = showRowActions && (onMoreClick != null || onPlayNext != null || onAddToPlaylist != null || onRemove != null)
    val openMenu = { if (onMoreClick != null) onMoreClick() else showActionSheet = true }
    val reasonLabel = recommendationReason.takeIf { it.isNotBlank() }?.let(::recommendationLabel)

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .playingTint(isPlaying, c.accent)
            .combinedClickable(
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) onLongClickLabel else if (hasMenu) "更多操作" else null,
                onLongClick = onLongClick ?: openMenu.takeIf { hasMenu },
            )
            .padding(contentPadding)
            .padding(vertical = verticalPadding),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(modifier = Modifier.size(42.dp)) {
            CoverArt(coverUri = track.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
            if (isPlaying) {
                Box(
                    modifier = Modifier
                        .matchParentSize()
                        .background(Color.Black.copy(alpha = 0.35f), RoundedCornerShape(CloudyCorners.Small)),
                    contentAlignment = Alignment.Center,
                ) {
                    AnimatedEqBars(isPlaying = isActuallyPlaying, color = Color.White, barCount = 3, maxHeight = 14.dp)
                }
            }
        }
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            // The quality/source badge follows the title. A competing reason moves to the
            // second line so even at 320dp the two labels cannot crowd out the title.
            val badge = track.listBadge(LocalInstalledSources.current)
            val titleStyle = trackTitleStyle(isPlaying)
            BadgePlacement(track.title, titleStyle, badge ?: reasonLabel) { titleBadge, artistBadge ->
                SongTitleLine(highlight(track.title), titleStyle, titleBadge)
                val secondReason = reasonLabel.takeIf { badge != null }
                val fallbackReason = recommendationReason.takeIf { reasonLabel == null && it.isNotBlank() }
                // A badge moved down here takes the album's place.
                val subtitle = listOfNotNull(track.rowSubtitle(withAlbum = artistBadge == null), fallbackReason)
                    .filter { it.isNotBlank() }.joinToString(" · ")
                ArtistLine(artistBadge ?: secondReason) { TrackSubtitle(highlight(subtitle), it) }
                if (artistBadge != null && secondReason != null) QualityBadge(secondReason)
            }
        }
        if (showRowActions) {
            IconButton(onClick = withTapFeedback(onToggleFavorite), modifier = Modifier.size(48.dp)) {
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
                    modifier = Modifier.size(48.dp),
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
    modifier: Modifier = Modifier,
    isFavorite: Boolean = false,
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
    onLongClickLabel: String = "选到这里",
    onLongClick: (() -> Unit)? = null,
    /** False when the caller tints a wider row itself. */
    tinted: Boolean = true,
) {
    val c = CloudyTheme.colors
    var showActionSheet by remember { mutableStateOf(false) }
    val hasMenu = onMoreClick != null || onPlayNext != null || onToggleFavorite != null || onAddToPlaylist != null || onRemove != null
    val openMenu = { if (onMoreClick != null) onMoreClick() else showActionSheet = true }

    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .playingTint(isPlaying && tinted, c.accent)
            .combinedClickable(
                enabled = enabled,
                onClick = onClick,
                onLongClickLabel = if (onLongClick != null) onLongClickLabel else if (hasMenu) "更多操作" else null,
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
                    style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
                    fontSize = CloudyType.Action,
                    color = c.inkMuted,
                    maxLines = 1,
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        // Large type on a narrow phone: the cover gives its room to the title, which would keep three letters.
        if (showCover && LocalConfiguration.current.screenWidthDp >= 270 * LocalDensity.current.fontScale) {
            CoverArt(coverUri = track.coverUri, size = 42.dp, cornerRadius = CloudyCorners.Small, seed = track.title + track.artist)
            Spacer(Modifier.width(12.dp))
        }
        Column(modifier = Modifier.weight(1f)) {
            val titleStyle = trackTitleStyle(isPlaying)
            BadgePlacement(track.title, titleStyle, track.listBadge(LocalInstalledSources.current)) { titleBadge, artistBadge ->
                SongTitleLine(AnnotatedString(track.title), titleStyle, titleBadge)
                if (showArtist || track.unsupported || artistBadge != null) {
                    ArtistLine(artistBadge) {
                        TrackSubtitle(AnnotatedString(if (showArtist) track.rowSubtitle(withAlbum = false) else if (track.unsupported) "这台手机放不了" else ""), it)
                    }
                }
            }
        }
        Text(
            text = if (track.playable) formatShortDuration(track.durationMs) else "—",
            style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"),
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

internal enum class DiscSwipe { PREVIOUS, NEXT }

// Horizontal drag detection has already crossed the system touch slop.
internal fun discSwipe(distanceDp: Float): DiscSwipe? = when {
    distanceDp <= -12f -> DiscSwipe.NEXT
    distanceDp >= 12f -> DiscSwipe.PREVIOUS
    else -> null
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun CapsuleBottomBar(
    selectedTab: MainTab,
    onSelectTab: (MainTab) -> Unit,
    modifier: Modifier = Modifier,
    track: TrackItem? = null,
    hasLocalTracks: Boolean = false,
    isPlaying: Boolean = false,
    progress: () -> Float = { 0f },
    onOpenPlayer: () -> Unit = {},
    onTogglePlay: () -> Unit = {},
    onPrevious: () -> Unit = {},
    onNext: () -> Unit = {},
    onAddMusic: () -> Unit = {},
    onShuffle: () -> Unit = {},
    onCoverBounds: (androidx.compose.ui.geometry.Rect) -> Unit = {},
) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .navigationBarsPadding()
            .widthIn(max = 600.dp)
            .padding(start = 12.dp, end = 12.dp, bottom = 14.dp)
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            .glass(CircleShape, glassPane().copy(shadows = listOf(CloudyShadows.Tile)))
            .padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        BottomBarItem(CloudyIcons.Home, "首页", selectedTab == MainTab.HOME) { onSelectTab(MainTab.HOME) }
        BottomBarItem(CloudyIcons.Library, "音乐库", selectedTab == MainTab.LIBRARY) { onSelectTab(MainTab.LIBRARY) }
        Box(Modifier.size(58.dp), contentAlignment = Alignment.Center) {
            if (track == null) {
                IconButton(
                    onClick = if (hasLocalTracks) onShuffle else onAddMusic,
                    modifier = Modifier.size(50.dp).background(c.accent, CircleShape),
                ) {
                    Icon(
                        if (hasLocalTracks) CloudyIcons.Play else CloudyIcons.Add,
                        contentDescription = if (hasLocalTracks) "随机播放" else "添加音乐",
                        tint = c.accentOnSolid, modifier = Modifier.size(26.dp),
                    )
                }
            } else {
                PlaybackDisc(
                    track, isPlaying, progress, onCoverBounds, coverSize = 52.dp,
                    modifier = Modifier.clip(CircleShape)
                        .semantics {
                            contentDescription = "打开播放页"
                            stateDescription = track.title + if (isPlaying) "，播放中" else "，已暂停"
                        }
                        .pointerInput(track.identityKey, onPrevious, onNext) {
                            var distance = 0f
                            detectHorizontalDragGestures(
                                onDragStart = { distance = 0f },
                                onDragEnd = {
                                    when (discSwipe(distance / density)) {
                                        DiscSwipe.PREVIOUS -> onPrevious()
                                        DiscSwipe.NEXT -> onNext()
                                        null -> Unit
                                    }
                                },
                            ) { _, dx -> distance += dx }
                        }
                        .combinedClickable(
                            role = Role.Button, onClick = onOpenPlayer,
                            onLongClickLabel = if (isPlaying) "暂停" else "播放", onLongClick = onTogglePlay,
                        ),
                    showPauseBadge = true,
                )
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
        BoxWithConstraints {
            val style = LocalTextStyle.current.copy(
                fontSize = CloudyType.Badge, lineHeight = 14.sp, letterSpacing = 0.sp,
                fontWeight = if (active) FontWeight.SemiBold else FontWeight.Normal,
            )
            val measurer = rememberTextMeasurer()
            val naturalWidth = measurer.measure(label, style, maxLines = 1).size.width
            // Keep the full tab hit target, but size the label to its glyphs and a pixel of air on each side.
            val scale = ((constraints.maxWidth - 2).coerceAtLeast(1) / naturalWidth.coerceAtLeast(1).toFloat()).coerceAtMost(1f)
            Text(
                text = label, style = style, fontSize = CloudyType.Badge * scale,
                modifier = Modifier.width(with(LocalDensity.current) { (naturalWidth + 2).toDp() }),
                textAlign = TextAlign.Center,
                color = if (active) c.accentInk else tint,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun PlaybackDisc(
    track: TrackItem,
    isPlaying: Boolean,
    progress: () -> Float,
    onCoverBounds: (androidx.compose.ui.geometry.Rect) -> Unit,
    coverSize: Dp,
    modifier: Modifier = Modifier,
    showPauseBadge: Boolean = false,
) {
    val c = CloudyTheme.colors
    val angle = rememberDiscRotation(isPlaying, track.identityKey)
    val ringState = androidx.compose.runtime.key(track.identityKey) { animatedProgress(progress) }
    Box(
        modifier = modifier
            .size(coverSize + 6.dp)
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
                .size(coverSize)
                .onGloballyPositioned { onCoverBounds(it.boundsInRoot()) }
                .graphicsLayer { rotationZ = angle.value }
                .background(Color(0xFF1A1B22), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            CoverArt(
                coverUri = track.coverUri, size = coverSize, cornerRadius = coverSize / 2,
                seed = track.identityKey, fallbackIcon = CloudyIcons.Note,
            )
        }
        if (showPauseBadge && !isPlaying) {
            Box(Modifier.size(coverSize).background(Color.Black.copy(alpha = 0.26f), CircleShape))
            Icon(
                CloudyIcons.Play, contentDescription = null, tint = c.accentOnSolid,
                modifier = Modifier.offset(13.dp, 13.dp).size(19.dp).background(c.accent, CircleShape).padding(4.dp),
            )
        }
    }
}

/** Standalone mini player at the foot of secondary pages. */
@Composable
fun FloatingMiniPlayer(
    track: TrackItem,
    isPlaying: Boolean,
    progress: () -> Float,
    onOpenPlayer: () -> Unit,
    onTogglePlay: () -> Unit,
    onNext: () -> Unit,
    onOpenQueue: () -> Unit,
    modifier: Modifier = Modifier,
    /** Gap below the capsule. */
    bottomGap: Dp = 14.dp,
    /** Bounds of the cover in root coordinates; the player expands out of it. */
    onCoverBounds: (androidx.compose.ui.geometry.Rect) -> Unit = {},
) {
    val c = CloudyTheme.colors

    // `.mini.glass` (design 10): 60dp capsule, 12dp from the sides; cover inside a 50dp progress ring.
    Row(
        modifier = modifier
            .widthIn(max = 640.dp)
            .fillMaxWidth()
            .padding(start = 12.dp, end = 12.dp, bottom = bottomGap)
            .heightIn(min = 60.dp)
            .glass(CircleShape, glassPane().copy(shadows = CloudyShadows.SegCap))
            .clip(CircleShape)
            .clickable(onClickLabel = "打开播放页", onClick = onOpenPlayer)
            .padding(start = 4.dp, end = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PlaybackDisc(track, isPlaying, progress, onCoverBounds, coverSize = 44.dp)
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
        IconButton(onClick = withTapFeedback(onTogglePlay), modifier = Modifier.width(40.dp).height(48.dp)) {
            Icon(
                imageVector = if (isPlaying) CloudyIcons.Pause else CloudyIcons.Play,
                contentDescription = if (isPlaying) "暂停" else "播放",
                tint = c.inkPrimary,
                modifier = Modifier.size(20.dp),
            )
        }
        IconButton(onClick = onNext, modifier = Modifier.width(40.dp).height(48.dp)) {
            Icon(
                imageVector = CloudyIcons.Next,
                contentDescription = "下一首",
                tint = c.inkPrimary,
                modifier = Modifier.size(20.dp),
            )
        }
        IconButton(onClick = onOpenQueue, modifier = Modifier.width(40.dp).height(48.dp)) {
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
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    qualityBadge: String? = null,
    showPlayOverlay: Boolean = false,
    onPlayClick: (() -> Unit)? = null,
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
                        (if (c.isDark) artGradientSeedsDark else artGradientSeedsLight)[coverSeedIndex(title)],
                    ),
                )
                .border(0.5.dp, c.hairline, RoundedCornerShape(CloudyCorners.Card)),
        ) {
            var missing by rememberMissingCover(coverUri)
            if (!missing) {
                AsyncImage(
                    model = coverUri,
                    contentDescription = title,
                    contentScale = ContentScale.Crop,
                    onError = { missing = true },
                    modifier = Modifier.fillMaxSize(),
                )
            } else {
                Box(
                    modifier = Modifier.fillMaxSize(),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = CloudyIcons.Disc,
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

/** Grey glyph and one line; the actions, when there are any, are 48dp text buttons. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun EmptyStateView(
    title: String,
    modifier: Modifier = Modifier,
    icon: ImageVector = CloudyIcons.Disc,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
    secondaryActionLabel: String? = null,
    onSecondaryAction: (() -> Unit)? = null,
) {
    val c = CloudyTheme.colors
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 28.dp, vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Icon(icon, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(32.dp))
        Spacer(Modifier.height(14.dp))
        Text(
            text = title,
            fontSize = CloudyType.Body,
            color = c.inkSecondary,
            textAlign = TextAlign.Center,
        )
        if (actionLabel != null && onAction != null) {
            Spacer(Modifier.height(8.dp))
            androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally)) {
                EmptyStateAction(actionLabel, onAction)
                if (secondaryActionLabel != null && onSecondaryAction != null) {
                    EmptyStateAction(secondaryActionLabel, onSecondaryAction)
                }
            }
        }
    }
}

@Composable
private fun EmptyStateAction(label: String, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .heightIn(min = 48.dp)
            .clip(CircleShape)
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .padding(horizontal = 16.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(label, fontSize = CloudyType.Value, fontWeight = FontWeight.SemiBold, color = CloudyTheme.colors.accentInk)
    }
}

@Composable
fun TrackRowSkeleton(modifier: Modifier = Modifier) {
    val c = CloudyTheme.colors
    val infinite = rememberInfiniteTransition(label = "shimmer")
    val shimmerAlpha = infinite.animateFloat(
        initialValue = 0.6f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 900, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "shimmerAlpha",
    )
    // One step darker than the page (lighter in the dark theme), so the bars read while loading.
    val baseFill = c.inkPrimary.copy(alpha = if (c.isDark) 0.14f else 0.10f)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp)
            .graphicsLayer { alpha = shimmerAlpha.value },
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(RoundedCornerShape(13.dp))
                .background(baseFill),
        )
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Box(
                modifier = Modifier
                    .fillMaxWidth(0.58f)
                    .height(14.dp)
                    .clip(RoundedCornerShape(7.dp))
                    .background(baseFill),
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth(0.38f)
                    .height(11.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(baseFill),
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
