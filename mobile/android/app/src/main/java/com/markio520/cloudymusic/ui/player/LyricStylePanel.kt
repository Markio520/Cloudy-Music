package com.markio520.cloudymusic.ui.player

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.core.LyricLine
import com.markio520.cloudymusic.core.LyricWord
import com.markio520.cloudymusic.model.KaraokeStyle
import com.markio520.cloudymusic.model.LyricDisplayMode
import com.markio520.cloudymusic.model.LyricMotionConfig
import com.markio520.cloudymusic.model.LyricMotionStyle
import com.markio520.cloudymusic.model.LyricsUserPrefs
import com.markio520.cloudymusic.model.lyricIndexAt
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.LocalCalmMotion
import com.markio520.cloudymusic.ui.components.LocalReduceMotion
import com.markio520.cloudymusic.ui.components.stillDecor
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import kotlinx.coroutines.delay

/** Why a style shows less than it could, or null. The choice itself stays. */
internal fun lyricStyleNote(
    style: LyricMotionStyle, prefs: LyricsUserPrefs, reduce: Boolean, calm: Boolean,
    lines: List<LyricLine> = emptyList(), plain: Boolean = false,
): String? {
    val byWord = style == LyricMotionStyle.SOFT_BAND || style == LyricMotionStyle.LIFT || style == LyricMotionStyle.AFTERGLOW
    return when {
        style == LyricMotionStyle.CLASSIC -> null
        plain && lines.isNotEmpty() -> "这首歌的歌词没有时间，动效不显示。"
        reduce -> "动画已关闭，只有静态高亮。"
        byWord && prefs.wholeLine -> "已开启「整行亮起」，逐字效果不显示。"
        byWord && lines.isNotEmpty() && lines.none { it.timed && it.words.isNotEmpty() } -> "这首歌只有整句时间，逐字效果不显示。"
        calm -> "界面动画为「精简」，动效已减弱。"
        prefs.karaokeStyle == KaraokeStyle.OFF -> "「逐字动效」已关闭，动效已减弱。"
        else -> null
    }
}

/**
 * Picks how the player's lyrics move, the same from the player and from 设置 → 歌词. A choice shows at once
 * ([onTry]) and is kept only by 保存; leaving any other way puts back what was there.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun LyricStylePanel(
    prefs: LyricsUserPrefs,
    onTry: (String?) -> Unit,
    onSave: (String) -> Unit,
    onClose: () -> Unit,
    lines: List<LyricLine> = emptyList(),
    plain: Boolean = false,
) {
    val c = CloudyTheme.colors
    val saved = remember { LyricMotionStyle.fromStorage(prefs.motionStyle) }
    var picked by remember { mutableStateOf(saved) }
    val attempt by rememberUpdatedState(onTry)
    DisposableEffect(Unit) { onDispose { attempt(null) } }
    fun pick(style: LyricMotionStyle) {
        picked = style
        onTry(style.id)
    }

    SubPanelHeader("歌词动效", onBack = onClose)
    LyricStylePreview(picked, prefs)
    Text(
        lyricStyleNote(picked, prefs, LocalReduceMotion.current, LocalCalmMotion.current, lines, plain) ?: picked.hint,
        fontSize = 12.5.sp, color = c.inkSecondary,
    )
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        LyricMotionStyle.entries.forEach { style ->
            val active = picked == style
            Box(
                Modifier.clip(CircleShape).background(if (active) c.accent else c.hoverVeil)
                    .selectable(active, role = Role.RadioButton) { pick(style) }
                    .sizeIn(minWidth = 48.dp, minHeight = 48.dp).wrapContentHeight()
                    .padding(horizontal = 14.dp, vertical = 7.dp),
            ) { Text(style.label, fontSize = 13.sp, color = if (active) c.accentOnSolid else c.inkPrimary) }
        }
    }
    // The same capsules as the dialogs; 取消 and 保存 stay together when the row has to wrap.
    FlowRow(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(10.dp, Alignment.End),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        val height = Modifier.heightIn(min = 48.dp)
        CloudySecondaryButton("恢复默认", { pick(LyricMotionStyle.CLASSIC) }, height, enabled = picked != LyricMotionStyle.CLASSIC)
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            CloudySecondaryButton("取消", onClose, height)
            CloudyPrimaryButton("保存", {
                onSave(picked.id)
                onClose()
            }, height, enabled = picked != saved)
        }
    }
}

/** [LyricStylePanel] on its own, for the settings page. */
@Composable
internal fun LyricStyleSheet(prefs: LyricsUserPrefs, onSave: (String) -> Unit, onDismiss: () -> Unit) = CloudySheet(onDismiss) {
    Column(
        Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 6.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) { LyricStylePanel(prefs, onTry = {}, onSave = onSave, onClose = onDismiss) }
}

private fun sample(text: String, start: Long, each: Long, last: Long): LyricLine {
    val words = text.mapIndexed { i, ch ->
        val from = start + i * each
        LyricWord(ch.toString(), from, from + if (i == text.lastIndex) last else each)
    }
    return LyricLine(start, words.last().endMs, text, timed = true, words = words)
}

/** Written for this, with a quick line between two that end on a long note. */
private val sampleLines = listOf(
    sample("把月光折进信里", 300, 230, 1_500),
    sample("寄给明天的你", 3_600, 170, 500),
    sample("慢慢地拆开", 5_300, 240, 1_800),
)
private const val SAMPLE_MS = 8_600L
private const val REPORT_MS = 160L

/** One style at work on a few words, on a clock of its own: the player hears nothing of it. */
@Composable
internal fun LyricStylePreview(style: LyricMotionStyle, prefs: LyricsUserPrefs) {
    val still = LocalReduceMotion.current
    val time = remember(style) { mutableLongStateOf(if (still) 2_000L else 0L) }
    if (!still) LaunchedEffect(time) {
        val start = withFrameNanos { it }
        while (true) {
            delay(REPORT_MS)
            // By frames, so that it rests while the app is out of sight.
            time.longValue = (withFrameNanos { it } - start) / 1_000_000 % SAMPLE_MS
        }
    }
    val main = TextStyle(fontSize = 22.sp, lineHeight = 32.sp, fontWeight = FontWeight.Bold, color = Color(prefs.color.argb))
    Box(
        Modifier.fillMaxWidth().height(132.dp).clip(RoundedCornerShape(CloudyCorners.Card))
            .background(Brush.linearGradient(listOf(Color(0xFF2B3550), Color(0xFF45405E), Color(0xFF1E2233))))
            .clearAndSetSemantics { contentDescription = "${style.label}预览" }
            .padding(start = 18.dp, end = 18.dp, top = 28.dp),
    ) {
        if (style == LyricMotionStyle.CLASSIC) {
            ClassicPreview(prefs, main, playing = !still) { time.longValue }
        } else {
            val config = LyricMotionConfig.resolve(
                style.id, prefs.karaokeStyle, prefs.wholeLine, LocalReduceMotion.current, LocalCalmMotion.current,
            )
            key(style) {
                LyricMotionHeadline(
                    sampleLines, LyricMotionSource(config, !still, 1f) { time.longValue }, LyricDisplayMode.ORIGINAL,
                    main, main, Color(prefs.color.argb), null,
                )
            }
        }
    }
}

@Composable
private fun ClassicPreview(prefs: LyricsUserPrefs, main: TextStyle, playing: Boolean, report: () -> Long) {
    val quiet = stillDecor()
    val position = rememberSmoothLyricPosition(report, playing && !quiet, 1f)
    val index = lyricIndexAt(sampleLines, position.value).coerceAtLeast(0)
    val next = sampleLines.getOrNull(index + 1)
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (prefs.wholeLine || quiet || prefs.karaokeStyle == KaraokeStyle.OFF) Text(sampleLines[index].text, style = main)
        else key(index) {
            KaraokeLine(
                sampleLines[index], next?.startMs, position, main, prefs.karaokeStyle.intensity,
                dimAlpha = 0.45f, fadeOutWhenSung = false,
            )
        }
        if (next != null) Text(next.text, style = main.copy(fontSize = 16.sp, color = Color.White.copy(alpha = 0.6f)))
    }
}
