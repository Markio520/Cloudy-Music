package com.markio520.cloudymusic.ui.components

import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.draw.drawBehind
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.BlurredEdgeTreatment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.FilterQuality
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import coil.request.ImageRequest
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.theme.contrastRatio

/*
 * Shared header pieces for the detail pages (designs 11 每日推荐, 15 歌单, 16 专辑, 17 歌手) and the
 * 「▶ 播放全部 · N 首」 bar also used by 音乐库 → 歌曲 (design 03).
 */

/** Height of the fixed detail top bar (mock `.topbar`). */
val DetailTopBarHeight = 52.dp

/**
 * Blurred, saturated copy of [coverUri] behind the top of a detail page, fading into the page colour
 * (mock: `filter: blur(40px) saturate(1.5)`, opacity .55–.75, gradient to `--bg` from 30%).
 * [height] is measured below the status bar. The cover is decoded at 32 px and scaled up with bilinear
 * filtering, so it is soft even where `Modifier.blur` is a no-op (API 28–30).
 */
@Composable
fun BlurredCoverBackdrop(
    coverUri: String,
    height: Dp,
    modifier: Modifier = Modifier,
    alpha: Float = 0.6f,
) {
    val c = CloudyTheme.colors
    val context = LocalContext.current
    val statusTop = with(LocalDensity.current) { WindowInsets.statusBars.getTop(this).toDp() }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(height + statusTop)
            .clipToBounds(),
    ) {
        var failed by rememberMissingCover(coverUri)
        if (!failed) {
            // Dark covers in the light theme (and the reverse) are shown fainter so the header text stays readable.
            var average by remember(coverUri) { mutableStateOf<Color?>(null) }
            val shownAlpha by animateFloatAsState(
                targetValue = average?.let { readableBackdropAlpha(it, c, alpha) } ?: 0f,
                animationSpec = Motion.tween(if (stillDecor()) 0 else Motion.MEDIUM),
                label = "detailBackdrop",
            )
            val request = remember(coverUri) {
                // Fade the layer once its contrast is known. The palette reader needs the raw drawable.
                ImageRequest.Builder(context).data(coverUri).size(32).allowHardware(false).crossfade(false).build()
            }
            val canBlur = remember(context) { supportsRenderEffectBlur(context) }
            AsyncImage(
                model = request,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                onSuccess = { average = averageColor(it.result.drawable) },
                onError = { failed = true },
                filterQuality = FilterQuality.High,
                colorFilter = remember { ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(1.5f) }) },
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        this.alpha = shownAlpha
                        scaleX = 1.25f
                        scaleY = 1.25f
                    }
                    .then(if (canBlur) Modifier.blur(40.dp, BlurredEdgeTreatment.Unbounded) else Modifier),
            )
        } else {
            TopMistWash()
        }
        Box(
            Modifier
                .fillMaxSize()
                .background(Brush.verticalGradient(0.3f to Color.Transparent, 1f to c.background)),
        )
    }
}

/** Largest alpha up to [design] at which title (4.5:1) and secondary text (3:1) read on cover-over-page. */
internal fun readableBackdropAlpha(cover: Color, c: com.markio520.cloudymusic.ui.theme.CloudyColors, design: Float): Float {
    var alpha = design
    while (alpha > 0.1f) {
        val behind = cover.copy(alpha = alpha).compositeOver(c.background)
        if (contrastRatio(c.inkPrimary.compositeOver(behind), behind) >= 4.5 &&
            contrastRatio(c.inkSecondary.compositeOver(behind), behind) >= 3.0
        ) return alpha
        alpha -= 0.05f
    }
    return alpha.coerceAtLeast(0f)
}

internal fun averageColor(drawable: android.graphics.drawable.Drawable): Color {
    // Coil may reuse a larger player bitmap. Bound the main-thread colour sample to the requested 32px.
    val source = (drawable as? android.graphics.drawable.BitmapDrawable)?.bitmap ?: return Color.Gray
    val bitmap = if (source.width <= 32 && source.height <= 32) source else
        android.graphics.Bitmap.createScaledBitmap(source, minOf(source.width, 32), minOf(source.height, 32), true)
    val pixels = IntArray(bitmap.width * bitmap.height)
    bitmap.getPixels(pixels, 0, bitmap.width, 0, 0, bitmap.width, bitmap.height)
    if (pixels.isEmpty()) return Color.Gray
    var r = 0L
    var g = 0L
    var b = 0L
    for (p in pixels) {
        r += (p shr 16) and 0xFF
        g += (p shr 8) and 0xFF
        b += p and 0xFF
    }
    return Color((r / pixels.size).toInt(), (g / pixels.size).toInt(), (b / pixels.size).toInt())
}

/** True once the list has scrolled past its first [headerItems] items (title moves into the top bar). */
@Composable
fun rememberCollapsedTitle(state: LazyListState, headerItems: Int = 1, thresholdPx: Int = 0): Boolean {
    val collapsed by remember(state, headerItems, thresholdPx) {
        derivedStateOf {
            state.firstVisibleItemIndex >= headerItems ||
                (state.firstVisibleItemIndex == headerItems - 1 && state.firstVisibleItemScrollOffset > thresholdPx)
        }
    }
    return collapsed
}

/**
 * Fixed detail top bar: back on the left, [actions] on the right. When [collapsed] the bar gets the page
 * colour and shows [title] (design 15: 「滚过头部后标题收进顶栏」). Draws under the status bar.
 */
@Composable
fun DetailTopBar(
    title: String,
    collapsed: Boolean,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    tint: Color = CloudyTheme.colors.inkPrimary,
    actions: @Composable RowScope.() -> Unit = {},
) {
    val c = CloudyTheme.colors
    // The bar fades in its page colour while the title rises 8dp into place (and back out on scroll up).
    val t by animateFloatAsState(
        targetValue = if (collapsed) 1f else 0f,
        animationSpec = Motion.tween(Motion.MEDIUM),
        label = "detailTitle",
    )
    val rise = with(LocalDensity.current) { 8.dp.toPx() }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .drawBehind { if (t > 0f) drawRect(c.background.copy(alpha = c.background.alpha * t)) }
            .statusBarsPadding().sideInsets()
            .height(DetailTopBarHeight)
            .padding(horizontal = 8.dp),
    ) {
        Row(Modifier.fillMaxSize(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack, modifier = Modifier.size(48.dp)) {
                Icon(
                    CloudyIcons.Back,
                    contentDescription = "返回",
                    tint = lerp(tint, c.inkPrimary, t),
                    modifier = Modifier.size(22.dp),
                )
            }
            Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                if (t > 0f) {
                    Text(
                        text = title,
                        fontSize = CloudyType.Section,
                        fontWeight = FontWeight.Bold,
                        color = c.inkPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier
                            .padding(start = 4.dp)
                            .graphicsLayer {
                                alpha = t
                                translationY = (1f - t) * rise
                            },
                    )
                }
            }
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp), content = actions)
        }
    }
}

/** 48dp borderless icon button used in top bars and the play-all bar (mock `.ibtn`). */
@Composable
fun BarIconButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    tint: Color = CloudyTheme.colors.inkPrimary,
    enabled: Boolean = true,
    iconSize: Dp = 22.dp,
) {
    IconButton(onClick = onClick, enabled = enabled, modifier = modifier.size(48.dp)) {
        Icon(icon, contentDescription = contentDescription, tint = tint, modifier = Modifier.size(iconSize))
    }
}

/**
 * Detail header (designs 15/16): 132dp cover with soft shadow, then title 20 (2 lines), an accent line
 * (creator / album artist), a muted meta line and an optional folded description.
 */
@Composable
fun DetailHeader(
    title: String,
    cover: @Composable (Dp) -> Unit,
    modifier: Modifier = Modifier,
    accentLine: String? = null,
    onAccentLineClick: (() -> Unit)? = null,
    meta: String? = null,
    description: String? = null,
    onTitleClick: (() -> Unit)? = null,
    onCoverClick: (() -> Unit)? = null,
    extra: @Composable ColumnScope.() -> Unit = {},
) {
    val c = CloudyTheme.colors
    val coverSize = if (androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp <
        340 * LocalDensity.current.fontScale
    ) 100.dp else 132.dp
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp),
        verticalAlignment = if (coverSize < 132.dp) Alignment.CenterVertically else Alignment.Bottom,
    ) {
        Box(
            Modifier
                .size(coverSize)
                .cssShadow(RoundedCornerShape(14.dp), CssShadow(Color.Black.copy(alpha = 0.55f), 18.dp, 36.dp, (-16).dp))
                .clip(RoundedCornerShape(14.dp))
                .then(if (onCoverClick != null) Modifier
                    .clickable(onClickLabel = "更换歌单封面", onClick = onCoverClick)
                    .semantics { contentDescription = "更换歌单封面" } else Modifier),
        ) {
            cover(coverSize)
            if (onCoverClick != null) {
                // Says the cover can be changed; the whole cover takes the tap.
                Box(
                    Modifier
                        .align(Alignment.BottomEnd)
                        .padding(8.dp)
                        .size(28.dp)
                        .background(Color(0x80141418), CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Picture, contentDescription = null, tint = Color.White, modifier = Modifier.size(15.dp))
                }
            }
        }
        Spacer(Modifier.width(16.dp))
        Column(Modifier.weight(1f).padding(bottom = 2.dp)) {
            Row(
                modifier = if (onTitleClick != null) Modifier
                    .clickable(onClickLabel = "重命名歌单", onClick = onTitleClick)
                    .heightIn(min = 48.dp) else Modifier,
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = title,
                    modifier = Modifier.weight(1f, fill = false),
                    fontSize = CloudyType.DetailTitle,
                    lineHeight = 27.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.3).sp,
                    color = c.inkPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (onTitleClick != null) {
                    Icon(CloudyIcons.Edit, contentDescription = null, tint = c.inkSecondary, modifier = Modifier.size(15.dp))
                }
            }
            if (!accentLine.isNullOrBlank()) {
                Text(
                    text = accentLine,
                    fontSize = CloudyType.Action,
                    fontWeight = FontWeight.SemiBold,
                    color = c.accentInk,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .padding(top = 4.dp)
                        .then(if (onAccentLineClick != null) Modifier
                            .clickable(onClickLabel = "打开歌手", onClick = onAccentLineClick)
                            .padding(vertical = 14.dp) else Modifier),
                )
            }
            if (!meta.isNullOrBlank()) {
                Text(
                    text = meta,
                    fontSize = CloudyType.Secondary,
                    lineHeight = 18.sp,
                    color = c.inkSecondary,
                    modifier = Modifier.padding(top = 2.dp),
                )
            }
            if (!description.isNullOrBlank()) {
                Text(
                    text = description,
                    fontSize = CloudyType.Secondary,
                    lineHeight = 18.sp,
                    color = c.inkMuted,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 6.dp),
                )
            }
            extra()
        }
    }
}

/** 2×2 cover mosaic for playlists (design 07/15); falls back to one cover when fewer than 4 exist. */
@Composable
fun CoverMosaic(covers: List<String>, size: Dp, cornerRadius: Dp, seed: String, modifier: Modifier = Modifier) {
    val distinct = covers.filter { it.isNotBlank() }.distinct()
    if (distinct.size < 4) {
        CoverArt(coverUri = distinct.firstOrNull().orEmpty(), size = size, cornerRadius = cornerRadius, seed = seed, modifier = modifier)
        return
    }
    Column(modifier.size(size).clip(RoundedCornerShape(cornerRadius))) {
        for (r in 0 until 2) {
            Row {
                for (col in 0 until 2) {
                    CoverArt(coverUri = distinct[r * 2 + col], size = size / 2, cornerRadius = 0.dp)
                }
            }
        }
    }
}

/**
 * One action bar for lists (mock: 32dp accent circle + 「播放全部」 14/600 + count 12.5 faint, small
 * icons on the right). [height] 56 on 音乐库, 44 on detail pages.
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun PlayAllBar(
    count: Int?,
    onPlayAll: () -> Unit,
    modifier: Modifier = Modifier,
    label: String = "播放全部",
    height: Dp = 44.dp,
    enabled: Boolean = true,
    /** A round 随机播放 button after play-all. */
    onShuffle: (() -> Unit)? = null,
    endPadding: Dp = 10.dp,
    actions: @Composable RowScope.() -> Unit = {},
) {
    val c = CloudyTheme.colors
    // Measure the two groups independently. If they don't fit together, keep every action on
    // a second line instead of measuring the final button at whatever width is left.
    FlowRow(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = height)
            .padding(start = 20.dp, end = endPadding),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalArrangement = Arrangement.Center,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Row(
                modifier = Modifier
                    .pressScale(enabled)
                    .clip(CircleShape)
                    .clickable(enabled = enabled, onClick = onPlayAll)
                    .heightIn(min = 48.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    modifier = Modifier
                        .size(32.dp)
                        .clip(CircleShape)
                        .background(if (enabled) c.accent else c.hoverVeil),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Play, contentDescription = null, tint = if (enabled) c.accentOnSolid else c.inkMuted, modifier = Modifier.size(16.dp))
                }
                Text(
                    text = label,
                    fontSize = CloudyType.Action,
                    fontWeight = FontWeight.SemiBold,
                    color = c.inkPrimary,
                    maxLines = 1,
                    modifier = Modifier.padding(start = 10.dp),
                )
                if (count != null) {
                    Text(
                        text = "${formatCount(count)} 首",
                        fontSize = CloudyType.Secondary,
                        color = c.inkMuted,
                        maxLines = 1,
                        modifier = Modifier.padding(start = 10.dp, end = 6.dp),
                    )
                }
            }
            if (onShuffle != null) {
                Box(
                    modifier = Modifier
                        .padding(start = 4.dp)
                        .size(48.dp)
                        .pressScale(enabled)
                        .clip(CircleShape)
                        .clickable(enabled = enabled, onClick = onShuffle)
                        .padding(6.dp)
                        .background(c.hoverVeil, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(CloudyIcons.Shuffle, contentDescription = "随机播放", tint = if (enabled) c.inkPrimary else c.inkMuted, modifier = Modifier.size(17.dp))
                }
            }
        }
        Row(verticalAlignment = Alignment.CenterVertically, content = actions)
    }
}

/** 1284 → "1,284" (design 03). */
fun formatCount(n: Int): String = "%,d".format(n)

/** Muted 「↕ 添加时间」 sort label used next to play-all / count rows (mock `.row.t13.mut`). [active] (a
 * filter or non-default sort is applied) turns it accent-red, so the single sort/filter entry still shows state. */
@Composable
fun SortLabel(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, active: Boolean = false) {
    val c = CloudyTheme.colors
    val tint = if (active) c.accentInk else c.inkSecondary
    Row(
        modifier = modifier
            .clip(CircleShape)
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .heightIn(min = 48.dp)
            .padding(horizontal = 6.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(
            CloudyIcons.Sort,
            contentDescription = null,
            tint = tint,
            modifier = Modifier.size(16.dp),
        )
        Text(text, fontSize = CloudyType.Control, color = tint, maxLines = 1)
    }
}

/** Total list length for header meta lines: 「2 小时 18 分」 / 「42 分钟」 (designs 15 / 16). */
fun formatTotalLength(totalMs: Long): String {
    val totalMin = (totalMs.coerceAtLeast(0L) + 30_000L) / 60_000L
    val hours = totalMin / 60L
    val minutes = totalMin % 60L
    return when {
        hours > 0L && minutes > 0L -> "$hours 小时 $minutes 分"
        hours > 0L -> "$hours 小时"
        else -> "${minutes.coerceAtLeast(1L)} 分钟"
    }
}
