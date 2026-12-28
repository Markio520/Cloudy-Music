package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionOnScreen
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CssShadow
import com.markio520.cloudymusic.ui.components.GlassStyle
import com.markio520.cloudymusic.ui.components.LocalSheetBackdrop
import com.markio520.cloudymusic.ui.components.dialogEnter
import com.markio520.cloudymusic.ui.components.glass
import com.markio520.cloudymusic.ui.theme.CloudyTheme

/** Which first-run dialog is showing (preview c1 / c2). */
enum class ConsentStep { WELCOME, REQUIRED }

/**
 * First-run consent (preview c1 / c2): a centred card over the app that back and outside taps cannot
 * dismiss. 《用户协议》《隐私政策》 open the in-app pages; returning from them shows the dialog again.
 */
@Composable
fun ConsentDialog(
    step: ConsentStep,
    onAgree: () -> Unit,
    onDisagree: () -> Unit,
    onExit: () -> Unit,
    onReview: () -> Unit,
    onOpenTerms: () -> Unit,
    onOpenPrivacy: () -> Unit,
    saving: Boolean = false,
    saveFailed: Boolean = false,
) {
    val c = CloudyTheme.colors
    val shape = RoundedCornerShape(26.dp)
    Dialog(
        onDismissRequest = {},
        properties = DialogProperties(
            dismissOnBackPress = false,
            dismissOnClickOutside = false,
            usePlatformDefaultWidth = false,
        ),
    ) {
        val window = (LocalView.current.parent as? DialogWindowProvider)?.window
        SideEffect { window?.setDimAmount(0.42f) }
        val style = if (c.isDark) {
            GlassStyle(Color(44, 38, 41).copy(alpha = 0.98f), Color.White.copy(alpha = 0.10f), listOf(DialogShadow))
        } else {
            GlassStyle(Color(250, 247, 248).copy(alpha = 0.98f), Color.White.copy(alpha = 0.70f), listOf(DialogShadow))
        }
        val title = if (c.isDark) c.inkPrimary else Color(0xFF1D1A1C)
        val body = if (c.isDark) c.inkSecondary else Color(0xFF55505A)
        BoxWithConstraints(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        val stacked = consentButtonsStacked(maxWidth, LocalDensity.current.fontScale)
        Column(
            Modifier
                // Vertical room for the shadow: a dialog window clips whatever draws outside it.
                .padding(horizontal = 32.dp, vertical = consentMargin(maxHeight))
                .widthIn(max = 480.dp)
                .fillMaxWidth()
                .dialogEnter()
                .glass(shape, style, LocalSheetBackdrop.current)
                .clip(shape)
                .padding(start = 24.dp, end = 24.dp, top = 26.dp, bottom = 20.dp),
        ) {
            Text(
                if (step == ConsentStep.WELCOME) "欢迎使用 Cloudy Music" else "需要你的同意",
                fontSize = 20.sp,
                lineHeight = 28.sp,
                fontWeight = FontWeight.SemiBold,
                color = title,
            )
            val links = TextLinkStyles(SpanStyle(color = c.accentInk))
            val text = buildAnnotatedString {
                if (saveFailed && step == ConsentStep.WELCOME) {
                    append("未能保存同意状态，请检查存储空间后重试。\n")
                }
                append(
                    if (step == ConsentStep.WELCOME) {
                        "Cloudy Music 是本地音乐播放器，不提供任何音乐内容，不收集你的个人信息。请阅读并同意"
                    } else {
                        "不同意将无法使用本软件。你可以再次查看"
                    },
                )
                withLink(LinkAnnotation.Clickable("terms", links) { onOpenTerms() }) { append("《用户协议》") }
                append("和")
                withLink(LinkAnnotation.Clickable("privacy", links) { onOpenPrivacy() }) { append("《隐私政策》") }
                append(if (step == ConsentStep.WELCOME) "后开始使用。" else "。")
            }
            Text(
                text,
                // Long text scrolls; the buttons below always stay reachable.
                modifier = Modifier.padding(top = 12.dp).weight(1f, fill = false).verticalScroll(rememberScrollState()),
                fontSize = 14.sp,
                lineHeight = 23.sp,
                color = body,
            )
            Spacer(Modifier.height(24.dp))
            val welcome = step == ConsentStep.WELCOME
            val secondary: @Composable (Modifier) -> Unit = {
                CloudySecondaryButton(if (welcome) "不同意" else "退出", if (welcome) onDisagree else onExit, it.heightIn(min = 48.dp).guardConsentTap(step), enabled = !saving)
            }
            val primary: @Composable (Modifier) -> Unit = {
                val label = if (saving) "正在保存…" else if (welcome) "同意并继续" else "返回查看"
                CloudyPrimaryButton(label, if (welcome) onAgree else onReview, it.heightIn(min = 48.dp).guardConsentTap(step), enabled = !saving)
            }
            if (stacked) {
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    primary(Modifier.fillMaxWidth())
                    secondary(Modifier.fillMaxWidth())
                }
            } else {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    secondary(Modifier.weight(1f))
                    primary(Modifier.weight(1f))
                }
            }
        }
        }
    }
}

/**
 * Review and Agree (likewise Decline and Exit) reuse a button slot. Its screen position may
 * shift when the explanation changes height. Suppress only a repeated tap in the same place
 * across steps. Keyboard and accessibility actions never pass through this pointer handler.
 */
@Composable
private fun Modifier.guardConsentTap(step: ConsentStep): Modifier {
    val currentStep by rememberUpdatedState(step)
    val origin = remember { mutableStateOf(Offset.Zero) }
    return onGloballyPositioned { origin.value = it.positionOnScreen() }.pointerInput(Unit) {
        var previousStep: ConsentStep? = null
        var previousUp = 0L
        var previousPoint = Offset.Zero
        awaitEachGesture {
            val down = awaitFirstDown(pass = PointerEventPass.Initial)
            val tappedStep = currentStep
            val point = origin.value + down.position
            if (previousStep != null && previousStep != tappedStep &&
                down.uptimeMillis - previousUp in 0L..viewConfiguration.doubleTapTimeoutMillis &&
                (point - previousPoint).getDistance() <= viewConfiguration.touchSlop
            ) {
                down.consume()
                return@awaitEachGesture
            }
            val up = waitForUpOrCancellation(pass = PointerEventPass.Initial) ?: return@awaitEachGesture
            previousStep = tappedStep
            previousUp = up.uptimeMillis
            previousPoint = point
        }
    }
}

/** Outer vertical margin of the card: roomy on a normal phone, small in landscape / split screen. */
internal fun consentMargin(windowHeight: Dp): Dp = if (windowHeight < 560.dp) 20.dp else 72.dp

/** Whether 「同意并继续」 (5 × 14sp + 32dp padding) no longer fits half of the card's button row. */
internal fun consentButtonsStacked(windowWidth: Dp, fontScale: Float): Boolean {
    val cardInner = minOf(windowWidth - 64.dp, 480.dp) - 48.dp
    return (cardInner - 10.dp) / 2 < 70.dp * fontScale + 34.dp
}

/** `box-shadow: 0 20px 50px rgba(0,0,0,.2)`. */
private val DialogShadow = CssShadow(Color.Black.copy(alpha = 0.20f), 20.dp, 50.dp)
