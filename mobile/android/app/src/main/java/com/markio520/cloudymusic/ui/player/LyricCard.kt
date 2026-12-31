package com.markio520.cloudymusic.ui.player

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Shader
import android.graphics.Typeface
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import android.text.TextUtils
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.rememberLoaded
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.graphics.drawable.toBitmap
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.system.SystemShareAndShortcuts
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.theme.AmbientPalette
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal const val MAX_CARD_LINES = 5

/** Taps a line in or out. At least one stays, and not more than [MAX_CARD_LINES] get in. */
internal fun toggleCardLine(chosen: Set<Int>, index: Int): Set<Int> = when {
    index !in chosen -> if (chosen.size < MAX_CARD_LINES) chosen + index else chosen
    chosen.size > 1 -> chosen - index
    else -> chosen
}

/** 歌词卡片: up to five lines on the colours of the cover, handed to the system share sheet as a picture. */
@Composable
internal fun LyricCardSheet(
    track: TrackItem,
    lines: List<LyricLine>,
    from: Int,
    displayMode: LyricDisplayMode,
    palette: AmbientPalette,
    onFailed: () -> Unit,
    onDismiss: () -> Unit,
) {
    val c = CloudyTheme.colors
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var chosen by remember(track.identityKey, lines, from) {
        mutableStateOf(if (from in lines.indices) setOf(from) else emptySet())
    }
    var sharing by remember { mutableStateOf(false) }
    val card by rememberLoaded<Bitmap?>(null, context, track, lines, displayMode, chosen, palette) {
        if (chosen.isEmpty()) return@rememberLoaded null
        val text = chosen.sorted().map { shownLyricText(lines[it], displayMode) }
        try {
            val cover = cardCover(context, track.coverUri)
            withContext(Dispatchers.Default) { drawLyricCard(text, track, cover, palette) }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            onFailed()
            null
        }
    }
    CloudySheet(onDismiss = onDismiss) {
        Row(Modifier.fillMaxWidth().padding(start = 20.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("歌词卡片", fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary, modifier = Modifier.weight(1f))
            TextButton(
                modifier = Modifier.heightIn(min = 48.dp),
                enabled = card != null && !sharing,
                onClick = {
                    val image = card ?: return@TextButton
                    sharing = true
                    scope.launch {
                        val shared = withContext(Dispatchers.IO) { SystemShareAndShortcuts.shareImage(context, image, "分享歌词卡片") }
                        sharing = false
                        if (shared.isSuccess) onDismiss() else onFailed()
                    }
                },
            ) { Text("分享", color = if (card != null && !sharing) c.accentInk else c.inkMuted) }
        }
        // In a short landscape sheet the old fixed preview consumed the entire list.
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val sideBySide = maxWidth >= 480.dp && maxHeight < 360.dp
            val previewHeight = minOf(230.dp, if (sideBySide) maxHeight else maxHeight * 0.5f)
            val previewWidth = if (sideBySide) minOf(maxWidth * 0.42f, previewHeight + 40.dp) else maxWidth
            Box(Modifier.width(previewWidth).height(previewHeight).padding(horizontal = 20.dp), contentAlignment = Alignment.Center) {
                card?.let { Image(it.asImageBitmap(), "卡片预览", Modifier.clip(RoundedCornerShape(10.dp))) }
            }
            LazyColumn(
                state = rememberLazyListState(initialFirstVisibleItemIndex = (from - 1).coerceAtLeast(0)),
                modifier = Modifier.fillMaxWidth()
                    .padding(start = if (sideBySide) previewWidth else 0.dp, top = if (sideBySide) 0.dp else previewHeight)
                    .heightIn(max = 260.dp).padding(top = 10.dp),
            ) {
                itemsIndexed(lines, key = { index, line -> "${line.startMs}_$index" }) { index, line ->
                    val text = shownLyricText(line, displayMode)
                    if (text.isBlank()) return@itemsIndexed
                    val selected = index in chosen
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp)
                            .toggleable(
                                value = selected,
                                enabled = selected || chosen.size < MAX_CARD_LINES,
                                role = Role.Checkbox,
                                onValueChange = { chosen = toggleCardLine(chosen, index) },
                            )
                            .padding(horizontal = 20.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Text(text, fontSize = 14.sp, color = if (selected) c.inkPrimary else c.inkSecondary, modifier = Modifier.weight(1f))
                        if (selected) Icon(CloudyIcons.Check, null, tint = c.accent, modifier = Modifier.size(18.dp))
                    }
                }
            }
        }
    }
}

private suspend fun cardCover(context: Context, uri: String): Bitmap? {
    if (uri.isBlank()) return null
    val request = ImageRequest.Builder(context).data(uri).size(COVER * 2).allowHardware(false).build()
    return (context.imageLoader.execute(request) as? SuccessResult)?.drawable?.toBitmap()
}

private const val WIDTH = 1080
private const val MARGIN = 96
private const val COVER = 132

private fun drawLyricCard(lines: List<String>, track: TrackItem, cover: Bitmap?, palette: AmbientPalette): Bitmap {
    fun paint(size: Float, bold: Boolean, alpha: Int) = TextPaint(Paint.ANTI_ALIAS_FLAG).apply {
        textSize = size
        typeface = if (bold) Typeface.DEFAULT_BOLD else Typeface.DEFAULT
        color = android.graphics.Color.WHITE
        this.alpha = alpha
    }
    val lyric = lines.joinToString("\n\n").let { text ->
        StaticLayout.Builder.obtain(text, 0, text.length, paint(54f, true, 255), WIDTH - 2 * MARGIN)
            .setAlignment(Layout.Alignment.ALIGN_NORMAL)
            .setLineSpacing(0f, 1.25f)
            .build()
    }
    val height = maxOf(WIDTH, MARGIN + lyric.height + MARGIN + COVER + MARGIN)
    val out = Bitmap.createBitmap(WIDTH, height, Bitmap.Config.ARGB_8888)
    val canvas = Canvas(out)
    canvas.drawPaint(Paint().apply {
        shader = LinearGradient(
            0f, 0f, 0f, height.toFloat(),
            intArrayOf(palette.primaryGlow.toArgb(), palette.secondaryGlow.toArgb(), palette.deepBase.toArgb()), null, Shader.TileMode.CLAMP,
        )
    })
    // White text stays readable on light covers too.
    canvas.drawColor(android.graphics.Color.argb(90, 0, 0, 0))
    val footer = (height - MARGIN - COVER).toFloat()
    canvas.save()
    canvas.translate(MARGIN.toFloat(), (MARGIN + (footer - 2 * MARGIN - lyric.height) / 2).coerceAtLeast(MARGIN.toFloat()))
    lyric.draw(canvas)
    canvas.restore()
    var textLeft = MARGIN.toFloat()
    if (cover != null) {
        val scale = COVER.toFloat() / minOf(cover.width, cover.height)
        val picture = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG).apply {
            shader = BitmapShader(cover, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP).apply {
                setLocalMatrix(Matrix().apply {
                    setScale(scale, scale)
                    postTranslate(MARGIN + (COVER - cover.width * scale) / 2, footer + (COVER - cover.height * scale) / 2)
                })
            }
        }
        canvas.drawRoundRect(MARGIN.toFloat(), footer, (MARGIN + COVER).toFloat(), footer + COVER, 18f, 18f, picture)
        textLeft += COVER + 32
    }
    val room = WIDTH - MARGIN - textLeft
    fun fitted(text: String, paint: TextPaint) = TextUtils.ellipsize(text, paint, room, TextUtils.TruncateAt.END).toString()
    paint(38f, true, 255).let { canvas.drawText(fitted(track.title, it), textLeft, footer + 56, it) }
    paint(30f, false, 190).let { canvas.drawText(fitted(track.artist, it), textLeft, footer + 104, it) }
    return out
}
