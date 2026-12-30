package com.markio520.cloudymusic.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.model.AccentPreset
import com.markio520.cloudymusic.model.SurfaceMaterial
import com.markio520.cloudymusic.model.ThemePreference
import kotlin.math.pow

/**
 * Desktop-aligned four-tier corner tokens (`docs/desktop/ui.md`: 8 / 14 / 20 / 26 dp + 999 capsule).
 */
object CloudyCorners {
    val Small = 8.dp
    val Card = 14.dp
    val Pane = 20.dp
    val Dialog = 26.dp
    val Pill = 999.dp
}

/**
 * Desktop-aligned Cloudy Music design tokens:
 * - Light base #F1F3F6 / Dark base #141416 with a subtle accent tint
 * - 8 desktop presets + Cover dynamic accent
 * - 3-tier surface materials: SOLID / FROSTED / LIQUID
 * - WCAG AA verified ink & accent-on-solid contrast
 */
@Immutable
data class CloudyColors(
    val isDark: Boolean,
    val material: SurfaceMaterial,
    val background: Color,
    val surface: Color,
    val surfaceElevated: Color,
    val fmCardSurface: Color,
    val pillSurface: Color,
    val navBarSurface: Color,
    val iconBtnSurface: Color,
    val glassSurface: Color,
    val glassBorder: Color,
    val hairline: Color,
    val hoverVeil: Color,
    val segTrack: Color,
    val segActive: Color,
    val inkPrimary: Color,
    val inkSecondary: Color,
    val inkMuted: Color,
    val accent: Color,
    val accentInk: Color,
    val dangerInk: Color,
    val accentBright: Color,
    val accentSoft: Color,
    val accentGlow: Color,
    val sqBorder: Color,
    val accentOnSolid: Color,
    val mistStrong: Color,
    val mistSoft: Color,
    val mistTop: Color,
    val vinylGold: Color,
    val emerald: Color,
    val warn: Color,
    val danger: Color,
    val dangerSoft: Color,
    val heart: Color,
    val tileBlue: Color,
    val tileGreen: Color,
    val tileViolet: Color,
)

private fun lum(c: Color): Double {
    fun linear(channel: Float): Double {
        val x = channel.toDouble()
        return if (x <= 0.04045) x / 12.92 else ((x + 0.055) / 1.055).pow(2.4)
    }
    return 0.2126 * linear(c.red) + 0.7152 * linear(c.green) + 0.0722 * linear(c.blue)
}

/** WCAG contrast ratio of two opaque colours, 1..21. */
internal fun contrastRatio(a: Color, b: Color): Double {
    val la = lum(a) + 0.05
    val lb = lum(b) + 0.05
    return maxOf(la, lb) / minOf(la, lb)
}

fun inkOnAccent(accent: Color): Color {
    val darkInk = Color(0xFF1F1E1D)
    val l = lum(accent) + 0.05
    return if (l / (lum(darkInk) + 0.05) > 1.05 / l) darkInk else Color.White
}

/** Coloured small text on the corresponding tinted action chip and plain page. */
private fun actionInk(color: Color, surface: Color, dark: Boolean, tint: Float = 0.14f): Color {
    val behind = color.copy(alpha = tint).compositeOver(surface)
    val target = if (dark) Color.White else Color.Black
    for (step in 0..25) {
        val candidate = lerp(color, target, step / 25f)
        if (contrastRatio(candidate, behind) >= 4.5) return candidate
    }
    return target
}

private fun pageBackground(isDark: Boolean, accent: Color): Color =
    lerp(if (isDark) Color(0xFF141416) else Color(0xFFF1F3F6), accent, if (isDark) 0.036f else 0.018f)

/** Darkens (light theme) or lightens (dark theme) a cover colour until text in it reads at 4.5:1 on the page. */
internal fun readableCoverAccent(cover: Color, isDark: Boolean): Color {
    val end = if (isDark) Color.White else Color.Black
    for (step in 0..50) {
        val candidate = lerp(cover, end, step / 50f)
        if (contrastRatio(candidate, pageBackground(isDark, candidate)) >= 4.5) return candidate
    }
    return end
}

fun buildCloudyColors(
    isDark: Boolean,
    accentPreset: AccentPreset = AccentPreset.CLASSIC_RED,
    material: SurfaceMaterial = SurfaceMaterial.LIQUID,
    coverAccentLight: Color? = null,
    coverAccentDark: Color? = null,
    customAccent: Color? = null,
): CloudyColors {
    val accent = when {
        accentPreset == AccentPreset.CUSTOM && customAccent != null -> readableCoverAccent(customAccent, isDark)
        accentPreset == AccentPreset.COVER && isDark && coverAccentDark != null -> readableCoverAccent(coverAccentDark, isDark = true)
        accentPreset == AccentPreset.COVER && !isDark && coverAccentLight != null -> readableCoverAccent(coverAccentLight, isDark = false)
        isDark -> Color(accentPreset.darkHex)
        else -> Color(accentPreset.lightHex)
    }
    val accentBright = when {
        accentPreset == AccentPreset.CUSTOM && customAccent != null -> readableCoverAccent(customAccent, isDark = true)
        accentPreset == AccentPreset.COVER && coverAccentDark != null -> readableCoverAccent(coverAccentDark, isDark = true)
        else -> Color(accentPreset.darkHex)
    }

    val bgBreath = pageBackground(isDark, accent)
    val paneBreath = if (isDark) lerp(Color(0xFF222226), accent, 0.055f) else Color.White

    val cardBg: Color
    val pillBg: Color
    val iconBtnBg: Color
    val fmCardBg: Color
    when (material) {
        SurfaceMaterial.LIQUID -> {
            // Mock `--card`: rgba(255,255,255,.72) light / rgba(255,255,255,.05) dark.
            cardBg = if (isDark) Color(0x0DFFFFFF) else Color(0xB8FFFFFF)
            pillBg = if (isDark) Color(0xC71C1C22) else Color(0xCCFFFFFF)
            iconBtnBg = if (isDark) Color(0x14FFFFFF) else Color(0xC2FFFFFF)
            fmCardBg = if (isDark) Color(0xA824242C) else Color(0xB8FFFFFF)
        }
        SurfaceMaterial.FROSTED -> {
            cardBg = if (isDark) Color(0xD6222228) else Color(0xE0FFFFFF)
            pillBg = if (isDark) Color(0xE61E1E24) else Color(0xEBFAFAFC)
            iconBtnBg = if (isDark) Color(0x1AFFFFFF) else Color(0xE6F4F4F6)
            fmCardBg = if (isDark) Color(0xDB24242A) else Color(0xDBFFFFFF)
        }
        SurfaceMaterial.SOLID -> {
            cardBg = paneBreath
            pillBg = if (isDark) Color(0xFF232328) else Color(0xFFFFFFFF)
            iconBtnBg = if (isDark) Color(0xFF242429) else Color(0xFFF1F1F4)
            fmCardBg = paneBreath
        }
    }

    val navBg = when (material) {
        SurfaceMaterial.SOLID -> if (isDark) Color(0xFF1B1B1F) else Color(0xFFFFFFFF)
        SurfaceMaterial.FROSTED -> if (isDark) Color(0xF018181C) else Color(0xF2FFFFFF)
        SurfaceMaterial.LIQUID -> if (isDark) Color(0xE016161A) else Color(0xE0FFFFFF)
    }

    // Danger actions also sit on raised device rows. Use the less contrasting of the two surfaces.
    val danger = Color(0xFFE5484D)
    val dangerAlpha = if (isDark) 0.18f else 0.12f
    val card = cardBg.compositeOver(bgBreath)
    val dangerSurface = if ((lum(card) > lum(paneBreath)) == isDark) card else paneBreath
    return CloudyColors(
        isDark = isDark,
        material = material,
        background = bgBreath,
        surface = cardBg,
        surfaceElevated = paneBreath,
        fmCardSurface = fmCardBg,
        pillSurface = pillBg,
        navBarSurface = navBg,
        iconBtnSurface = iconBtnBg,
        glassSurface = pillBg,
        glassBorder = if (isDark) Color(0x21FFFFFF) else Color(0xE0FFFFFF),
        // Mock `--line` / `--card-edge`: 7% (dark cards 9%).
        hairline = if (isDark) Color(0x12FFFFFF) else Color(0x12000000),
        hoverVeil = if (isDark) Color(0x0EFFFFFF) else Color(0x09000000),
        segTrack = if (isDark) Color(0x12FFFFFF) else Color(0x0E000000),
        segActive = if (isDark) Color(0x2BFFFFFF) else Color(0xFFFFFFFF),
        inkPrimary = if (isDark) Color(0xFFF5F5F7) else Color(0xFF1D1D1F),
        inkSecondary = if (isDark) Color(0xADEBEBF5) else Color(0xC73C3C43),
        inkMuted = if (isDark) Color(0x80EBEBF5) else Color(0x943C3C43),
        accent = accent,
        accentInk = actionInk(accent, if (isDark) card else bgBreath, isDark),
        dangerInk = actionInk(danger, dangerSurface, isDark, maxOf(0.14f, dangerAlpha)),
        accentBright = accentBright,
        accentSoft = accent.copy(alpha = if (isDark) 0.18f else 0.10f),
        accentGlow = accent.copy(alpha = if (isDark) 0.34f else 0.24f),
        sqBorder = accent.copy(alpha = if (isDark) 0.45f else 0.36f),
        accentOnSolid = inkOnAccent(accent),
        // Final mocks (03–26) use a flat page background: no accent wash in dark mode, only a faint one in light.
        mistStrong = accent.copy(alpha = if (isDark) 0f else 0.05f),
        mistSoft = accent.copy(alpha = if (isDark) 0f else 0.03f),
        mistTop = accent.copy(alpha = if (isDark) 0f else 0.02f),
        vinylGold = if (isDark) Color(0xFFE8C684) else Color(0xFF8C5F11),
        emerald = if (isDark) Color(0xFF30A46C) else Color(0xFF18794E),
        warn = if (isDark) Color(0xFFFBBF24) else Color(0xFFB45309),
        danger = danger,
        dangerSoft = danger.copy(alpha = dangerAlpha),
        heart = accent,
        tileBlue = if (isDark) Color(0x333D7BD9) else Color(0x213D7BD9),
        tileGreen = if (isDark) Color(0x3330A46C) else Color(0x1F18794E),
        tileViolet = if (isDark) Color(0x337C5CD6) else Color(0x1F6A4BC2),
    )
}

val DarkCloudyColors = buildCloudyColors(isDark = true)
val LightCloudyColors = buildCloudyColors(isDark = false)

val LocalCloudyColors = staticCompositionLocalOf { LightCloudyColors }

/**
 * Final-design type scale (mock 00-设计规范, 1 CSS px = 1 sp):
 * page title 24 · detail title 20 · dialog 18 · section 16 · list body 15 ·
 * secondary 12.5 · small 11.5 · badge 10.5. Use these instead of ad-hoc `fontSize` literals.
 */
object CloudyType {
    val PageTitle = 24.sp
    val DetailTitle = 20.sp
    val DialogTitle = 18.sp
    val Section = 16.sp
    val Body = 15.sp
    /** 「播放全部」, album card titles, detail sub-lines (mock t14). */
    val Action = 14.sp
    /** Row values, captions and capsule-button labels (mock `.t14`, `.srow .val`). */
    val Value = 14.sp
    val Control = 13.sp
    val Secondary = 12.5.sp
    val Small = 11.5.sp
    val Badge = 10.5.sp
    /** Big numerals inside small tiles (每日推荐 date card, design 11). */
    val Numeral = 22.sp
}

val CloudyTypography = Typography(
    // Page title (音乐库 / 搜索 / 我的)
    displaySmall = TextStyle(
        fontWeight = FontWeight.Bold,
        fontSize = CloudyType.PageTitle,
        lineHeight = 32.sp,
        letterSpacing = (-0.4).sp,
    ),
    // Detail title (playlist / album / artist headers)
    headlineMedium = TextStyle(
        fontWeight = FontWeight.Bold,
        fontSize = CloudyType.DetailTitle,
        lineHeight = 27.sp,
        letterSpacing = (-0.3).sp,
    ),
    // Section title
    titleLarge = TextStyle(
        fontWeight = FontWeight.Bold,
        fontSize = CloudyType.Section,
        lineHeight = 22.sp,
        letterSpacing = (-0.2).sp,
    ),
    // List row title
    titleMedium = TextStyle(
        fontWeight = FontWeight.SemiBold,
        fontSize = CloudyType.Body,
        lineHeight = 21.sp,
    ),
    bodyLarge = TextStyle(
        fontWeight = FontWeight.Normal,
        fontSize = CloudyType.Body,
        lineHeight = 21.sp,
    ),
    // Secondary line (artist · album, descriptions)
    bodyMedium = TextStyle(
        fontWeight = FontWeight.Normal,
        fontSize = CloudyType.Secondary,
        lineHeight = 18.sp,
    ),
    // Small text (durations, counters, meta)
    labelMedium = TextStyle(
        fontWeight = FontWeight.Medium,
        fontSize = CloudyType.Small,
        lineHeight = 16.sp,
        fontFeatureSettings = "tnum",
    ),
    // Badges (Hi-Res / SQ, tags, nav labels)
    labelSmall = TextStyle(
        fontWeight = FontWeight.SemiBold,
        fontSize = CloudyType.Badge,
        lineHeight = 14.sp,
        letterSpacing = 0.1.sp,
        fontFeatureSettings = "tnum",
    ),
)

@Composable
fun CloudyMusicTheme(
    preference: ThemePreference,
    accentPreset: AccentPreset = AccentPreset.CLASSIC_RED,
    material: SurfaceMaterial = SurfaceMaterial.LIQUID,
    coverAccentLight: Color? = null,
    coverAccentDark: Color? = null,
    customAccent: Color? = null,
    /** The imported font, null for the system's. */
    fontFamily: FontFamily? = null,
    content: @Composable () -> Unit,
) {
    val useDark = when (preference) {
        ThemePreference.DARK -> true
        ThemePreference.LIGHT -> false
        ThemePreference.SYSTEM -> isSystemInDarkTheme()
    }
    val colors = remember(useDark, accentPreset, material, coverAccentLight, coverAccentDark, customAccent) {
        buildCloudyColors(useDark, accentPreset, material, coverAccentLight, coverAccentDark, customAccent)
    }
    val m3Scheme = m3SchemeFor(colors)

    CompositionLocalProvider(LocalCloudyColors provides colors) {
        val typography = remember(fontFamily) { if (fontFamily == null) CloudyTypography else CloudyTypography.withFont(fontFamily) }
        MaterialTheme(colorScheme = m3Scheme, typography = typography) {
            // Bare labels inherit the body ratio (21 / 15), including after a font-size override.
            // Explicit typography and individual line heights still take precedence.
            CompositionLocalProvider(LocalTextStyle provides typography.bodyLarge.copy(lineHeight = 1.4.em)) {
                content()
            }
        }
    }
}

/**
 * Material components (snackbar, progress track, date picker, menus) take their colours from here. Every
 * slot they read is filled, so none of the library's violet defaults shows through.
 */
internal fun m3SchemeFor(colors: CloudyColors): ColorScheme {
    val page = colors.background
    val panel = colors.surfaceElevated
    // Opaque greys one step off the page, for tracks and tinted containers.
    val sunk = colors.inkPrimary.copy(alpha = if (colors.isDark) 0.10f else 0.07f).compositeOver(page)
    val soft = colors.accentSoft.compositeOver(panel)
    val base = if (colors.isDark) darkColorScheme() else lightColorScheme()
    return base.copy(
        primary = colors.accent,
        onPrimary = colors.accentOnSolid,
        primaryContainer = soft,
        onPrimaryContainer = colors.inkPrimary,
        inversePrimary = colors.accentInk,
        secondary = colors.accent,
        onSecondary = colors.accentOnSolid,
        secondaryContainer = sunk,
        onSecondaryContainer = colors.inkPrimary,
        tertiary = colors.accent,
        onTertiary = colors.accentOnSolid,
        tertiaryContainer = soft,
        onTertiaryContainer = colors.inkPrimary,
        background = page,
        onBackground = colors.inkPrimary,
        surface = panel,
        onSurface = colors.inkPrimary,
        surfaceVariant = panel,
        onSurfaceVariant = colors.inkSecondary,
        surfaceTint = panel,
        // The snackbar follows the light or dark theme instead of inverting it.
        inverseSurface = panel,
        inverseOnSurface = colors.inkPrimary,
        surfaceBright = panel,
        surfaceDim = page,
        surfaceContainerLowest = panel,
        surfaceContainerLow = panel,
        surfaceContainer = panel,
        surfaceContainerHigh = panel,
        surfaceContainerHighest = sunk,
        outline = colors.hairline,
        outlineVariant = colors.hairline,
        error = colors.danger,
    )
}

private fun Typography.withFont(family: FontFamily): Typography {
    fun TextStyle.inFamily() = copy(fontFamily = family)
    return Typography(
        displayLarge = displayLarge.inFamily(), displayMedium = displayMedium.inFamily(), displaySmall = displaySmall.inFamily(),
        headlineLarge = headlineLarge.inFamily(), headlineMedium = headlineMedium.inFamily(), headlineSmall = headlineSmall.inFamily(),
        titleLarge = titleLarge.inFamily(), titleMedium = titleMedium.inFamily(), titleSmall = titleSmall.inFamily(),
        bodyLarge = bodyLarge.inFamily(), bodyMedium = bodyMedium.inFamily(), bodySmall = bodySmall.inFamily(),
        labelLarge = labelLarge.inFamily(), labelMedium = labelMedium.inFamily(), labelSmall = labelSmall.inFamily(),
    )
}

object CloudyTheme {
    val colors: CloudyColors
        @Composable get() = LocalCloudyColors.current
}
