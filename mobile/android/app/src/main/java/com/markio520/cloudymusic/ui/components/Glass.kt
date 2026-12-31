package com.markio520.cloudymusic.ui.components

import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlurEffect
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.addOutline
import androidx.compose.ui.graphics.drawOutline
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.layer.GraphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionOnScreen
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.toSize
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.ui.theme.CloudyColors
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlin.math.max
import kotlin.math.roundToInt

/**
 * CSS-like visual primitives for the final design (mock `kit.py`): `box-shadow`, and `.glass`
 * panes with `backdrop-filter: blur() saturate()`.
 *
 * Glass works like this: the page content is drawn once into a [Backdrop] layer
 * ([Modifier.backdropSource]); a glass pane later draws the part of that layer behind itself through
 * a blurred + saturated child layer (API 31+ RenderEffect), then its tint and 0.5dp inner edge.
 * On API 28–30 there is no RenderEffect: the pane shows a pre-blurred copy of the scene photo when
 * the page provides one ([Backdrop.fallbackScene], home / player), otherwise only its tint, made a
 * little denser so the content behind does not read as noise.
 */

/** One CSS `box-shadow` (outer): x/y offset, blur radius, spread, colour. */
@Stable
data class CssShadow(
    val color: Color,
    val offsetY: Dp,
    val blur: Dp,
    val spread: Dp = 0.dp,
    val offsetX: Dp = 0.dp,
)

object CloudyShadows {
    /** `--shadow: 0 18px 44px -12px rgba(0,0,0,.45)` — glass capsule / sheets. */
    val Glass = CssShadow(Color.Black.copy(alpha = 0.45f), 18.dp, 44.dp, (-12).dp)
    /** Home tiles: `0 10px 20px -12px rgba(0,0,0,.45)`. */
    val Tile = CssShadow(Color.Black.copy(alpha = 0.45f), 10.dp, 20.dp, (-12).dp)
    /** Round white play buttons on scenes: `0 6px 16px -6px rgba(0,0,0,.4)`. */
    val PlayButton = CssShadow(Color.Black.copy(alpha = 0.40f), 6.dp, 16.dp, (-6).dp)
    /** Segmented-control capsule (light): `0 1px 2px rgba(0,0,0,.08), 0 2px 8px -2px rgba(0,0,0,.08)`. */
    val SegCap = listOf(
        CssShadow(Color.Black.copy(alpha = 0.08f), 1.dp, 2.dp),
        CssShadow(Color.Black.copy(alpha = 0.08f), 2.dp, 8.dp, (-2).dp),
    )
    /** Switch knob: `0 1px 3px rgba(0,0,0,.25)`. */
    val Knob = CssShadow(Color.Black.copy(alpha = 0.25f), 1.dp, 3.dp)
}

/**
 * Draws [shadows] like CSS `box-shadow` (outer only: nothing is painted under the element itself,
 * so translucent glass stays clean). Uses `Paint.setShadowLayer`, which is hardware accelerated on
 * every supported API level (28+).
 */
fun Modifier.cssShadow(shape: Shape, vararg shadows: CssShadow): Modifier =
    cssShadow(shape, shadows.asList())

fun Modifier.cssShadow(shape: Shape, shadows: List<CssShadow>): Modifier =
    if (shadows.isEmpty()) this else drawWithCache {
        val own = Path().apply { addOutline(shape.createOutline(size, layoutDirection, this@drawWithCache)) }
        val layers = shadows.mapNotNull { s ->
            val spread = s.spread.toPx()
            val w = size.width + spread * 2
            val h = size.height + spread * 2
            if (w <= 0f || h <= 0f) return@mapNotNull null
            val outline = shape.createOutline(Size(w, h), layoutDirection, this)
            // CSS blur radius B is a Gaussian with sigma B/2; Skia maps a shadow-layer radius r to sigma 0.57735r+0.5.
            val sigma = s.blur.toPx() / 2f
            val radius = max(0.01f, (sigma - 0.5f) / 0.57735f)
            val paint = Paint()
            paint.asFrameworkPaint().apply {
                isAntiAlias = true
                color = android.graphics.Color.TRANSPARENT
                setShadowLayer(radius, s.offsetX.toPx(), s.offsetY.toPx(), s.color.toArgb())
            }
            Triple(spread, outline, paint)
        }
        onDrawBehind {
            clipPath(own, ClipOp.Difference) {
                drawIntoCanvas { canvas ->
                    for ((spread, outline, paint) in layers) {
                        canvas.save()
                        canvas.translate(-spread, -spread)
                        canvas.drawOutline(outline, paint)
                        canvas.restore()
                    }
                }
            }
        }
    }

/** Page content recorded once per frame so glass panes can show it blurred. */
@Stable
class Backdrop internal constructor(internal val layer: GraphicsLayer) {
    /** Top-left of the recorded content on screen. */
    internal var origin by mutableStateOf(Offset.Zero)
    internal var size by mutableStateOf(IntSize.Zero)
    /** True once the source has drawn at least once. */
    internal var recorded by mutableStateOf(false)

    /**
     * API 28–30 only: an already-blurred copy of the full-screen scene photo (cropped like the scene)
     * that glass shows instead of a live blur. Set by [SceneBackground].
     */
    var fallbackScene by mutableStateOf<ImageBitmap?>(null)
}

/** What capsule nav / mini player blur: the page underneath. */
val LocalBackdrop = staticCompositionLocalOf<Backdrop?> { null }

/**
 * Where a home [SceneBackground] publishes its pre-blurred scene on API 28–30, so the nav / mini glass
 * above the page can show it in place of a live blur. Pages get the nav's [Backdrop] here.
 */
val LocalSceneFallbackSink = staticCompositionLocalOf<Backdrop?> { null }

/** What sheets and dialogs blur (they live in their own windows): the whole screen, player included. */
val LocalSheetBackdrop = staticCompositionLocalOf<Backdrop?> { null }

@Composable
fun rememberBackdrop(): Backdrop {
    val layer = rememberGraphicsLayer()
    return remember(layer) { Backdrop(layer) }
}

/** Records this node's content into [backdrop] (and still draws it normally). */
fun Modifier.backdropSource(backdrop: Backdrop, recordLayer: Boolean = true): Modifier = this
    .onGloballyPositioned {
        backdrop.origin = it.positionOnScreen()
        backdrop.size = it.size
    }
    .then(
        if (recordLayer) {
            Modifier.drawWithContent {
                backdrop.layer.record { this@drawWithContent.drawContent() }
                backdrop.recorded = true
                drawLayer(backdrop.layer)
            }
        } else {
            Modifier
        },
    )

/** A `.glass` recipe: tint, 0.5dp inner edge, outer shadows, backdrop blur radius and saturation. */
@Stable
data class GlassStyle(
    val tint: Color,
    val edge: Color,
    val shadows: List<CssShadow> = listOf(CloudyShadows.Glass),
    val blur: Dp = 30.dp,
    val saturation: Float = 1.8f,
    /** Colour laid over the blurred backdrop before the tint (CSS: a scrim between page and pane). */
    val scrim: Color = Color.Transparent,
    val edgeWidth: Dp = 0.5.dp,
    val blurMarginFactor: Float = 3f,
)

object GlassStyles {
    fun pane(c: CloudyColors): GlassStyle = when (c.material) {
        SurfaceMaterial.SOLID -> GlassStyle(
            tint = c.surfaceElevated, edge = c.hairline, blur = 0.dp, saturation = 1f,
            shadows = CloudyShadows.SegCap,
        )
        SurfaceMaterial.FROSTED -> GlassStyle(
            tint = c.surfaceElevated.copy(alpha = if (c.isDark) 0.86f else 0.88f),
            edge = c.hairline, blur = 36.dp, saturation = 1.08f,
            blurMarginFactor = 2f,
        )
        SurfaceMaterial.LIQUID -> GlassStyle(
            tint = c.pillSurface.copy(alpha = if (c.isDark) 0.68f else 0.70f),
            edge = c.glassBorder, blur = 24.dp, saturation = 1.55f,
        )
    }

    /** `.ondark` glass (player): rgba(30,30,36,.55) + 12% white edge. */
    val OnDark = GlassStyle(Color(30, 30, 36).copy(alpha = 0.55f), Color.White.copy(alpha = 0.12f))

    /** Light floating panels over the player (08c / 08d): near-opaque rgba(250,247,248,.94–.95). */
    fun playerPanel(alpha: Float = 0.94f) = GlassStyle(Color(250, 247, 248).copy(alpha = alpha), Color.White.copy(alpha = 0.70f))

    /** `.glass.dlg`: rgba(250,247,248,.9) light / rgba(44,38,41,.9) dark. */
    fun dialog(c: CloudyColors): GlassStyle = if (c.isDark) {
        GlassStyle(Color(44, 38, 41).copy(alpha = 0.90f), Color.White.copy(alpha = 0.10f))
    } else {
        GlassStyle(Color(250, 247, 248).copy(alpha = 0.90f), Color.White.copy(alpha = 0.70f))
    }
}

@Composable
fun glassPane(): GlassStyle = GlassStyles.pane(CloudyTheme.colors)

/**
 * Paints a glass pane behind this node's content: outer shadow, blurred + saturated backdrop
 * (from [LocalBackdrop]), tint and inner edge. Content is not clipped; add `clip(shape)` yourself if needed.
 */
fun Modifier.glass(shape: Shape, style: GlassStyle, source: Backdrop? = null): Modifier = composed {
    val backdrop = if (style.blur > 0.dp && style.tint.alpha < 1f) source ?: LocalBackdrop.current else null
    val context = LocalContext.current
    val live = backdrop != null && remember { supportsRenderEffectBlur(context) }
    val blurLayer = if (live) rememberGraphicsLayer() else null
    var screenPos by remember { mutableStateOf(Offset.Zero) }
    this
        .cssShadow(shape, style.shadows)
        .then(if (backdrop != null) Modifier.onGloballyPositioned { screenPos = it.positionOnScreen() } else Modifier)
        .drawWithCache {
            val outline = shape.createOutline(size, layoutDirection, this)
            val path = Path().apply { addOutline(outline) }
            val radius = style.blur.toPx() / 2f // CSS blur(r) is a Gaussian with sigma r/2
            val margin = (radius * style.blurMarginFactor).roundToInt()
            val blurSize = IntSize(size.width.roundToInt() + margin * 2, size.height.roundToInt() + margin * 2)
            blurLayer?.renderEffect = BlurEffect(radius, radius, TileMode.Clamp)
            blurLayer?.colorFilter = saturationFilter(style.saturation)
            // The layer refers to the page's layer: it follows the page and is only recorded again when the pane moves.
            var recordedAt = Offset.Unspecified
            onDrawBehind {
            var showedBackdrop = false
            if (backdrop != null) {
                val offset = backdrop.origin - screenPos
                if (blurLayer != null && backdrop.recorded) {
                    if (recordedAt != offset) {
                        blurLayer.record(blurSize) {
                            translate(offset.x + margin, offset.y + margin) { drawLayer(backdrop.layer) }
                        }
                        recordedAt = offset
                    }
                    clipPath(path) { translate(-margin.toFloat(), -margin.toFloat()) { drawLayer(blurLayer) } }
                    showedBackdrop = true
                } else {
                    val scene = backdrop.fallbackScene
                    val target = backdrop.size
                    if (scene != null && target.width > 0 && target.height > 0) {
                        clipPath(path) {
                            translate(offset.x, offset.y) { drawCropped(scene, target.toSize()) }
                        }
                        showedBackdrop = true
                    }
                }
            }
            if (style.scrim.alpha > 0f) drawOutline(outline, style.scrim)
            val tint = if (showedBackdrop || style.tint.alpha >= 0.9f) style.tint
            else style.tint.copy(alpha = (style.tint.alpha + 0.16f).coerceAtMost(0.96f))
            drawOutline(outline, tint)
            if (style.edge.alpha > 0f) {
                val stroke = style.edgeWidth.toPx()
                clipPath(path) { drawOutline(outline, style.edge, style = Stroke(stroke * 2f)) }
            }
            }
        }
}

private fun saturationFilter(s: Float): ColorFilter? =
    if (s == 1f) null else ColorFilter.colorMatrix(ColorMatrix().apply { setToSaturation(s) })

/** Draws [bitmap] scaled to cover [target] (like ContentScale.Crop, centred). */
private fun DrawScope.drawCropped(bitmap: ImageBitmap, target: Size) {
    val scale = max(target.width / bitmap.width, target.height / bitmap.height)
    val w = bitmap.width * scale
    val h = bitmap.height * scale
    val left = (target.width - w) / 2f
    val top = (target.height - h) / 2f
    drawImage(
        image = bitmap,
        dstOffset = androidx.compose.ui.unit.IntOffset(left.roundToInt(), top.roundToInt()),
        dstSize = IntSize(w.roundToInt(), h.roundToInt()),
    )
}
