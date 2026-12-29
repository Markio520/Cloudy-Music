package com.markio520.cloudymusic.ui.screens

import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.core.graphics.drawable.toBitmap
import com.markio520.cloudymusic.system.AppIcon
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.theme.MotionLevel
import com.markio520.cloudymusic.ui.theme.UiPrefs
import com.markio520.cloudymusic.ui.theme.LocalUiPrefs
import com.markio520.cloudymusic.ui.theme.fontScaleChoices
import com.markio520.cloudymusic.ui.theme.readableCoverAccent
import kotlin.math.abs
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** The interface rows read the same appearance state as the root composition. */
@Composable
internal fun InterfaceRows(shown: Set<SettingsRow>, onMessage: (String) -> Unit) {
    val context = LocalContext.current
    val c = CloudyTheme.colors
    val scope = rememberCoroutineScope()
    val prefs = LocalUiPrefs.current ?: remember(context) { UiPrefs(context) }
    val motion = prefs.motion
    val scale = prefs.fontScale
    val font = remember(prefs, prefs.fontRevision) { prefs.fontName }
    var icon by remember { mutableStateOf(AppIcon.current(context)) }
    var menu by rememberSaveable { mutableStateOf<SettingsRow?>(null) }
    val fontPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri: Uri? ->
        if (uri == null) return@rememberLauncherForActivityResult
        scope.launch {
            val ok = withContext(Dispatchers.IO) {
                runCatching {
                    val name = context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)
                        ?.use { if (it.moveToFirst()) it.getString(0) else null }.orEmpty()
                    context.contentResolver.openInputStream(uri)!!.use { prefs.importFont(name, it) }
                }.getOrDefault(false)
            }
            if (!ok) onMessage("请选择 40 MB 以内的 TTF、OTF 或 TTC 字体")
        }
    }
    val first = listOf(SettingsRow.ANIMATION, SettingsRow.FONT_SIZE, SettingsRow.FONT, SettingsRow.ICON).firstOrNull { it in shown }

    if (SettingsRow.ANIMATION in shown) ChoiceRow(
        title = "界面动画",
        divider = false,
        choices = {
            DesktopSegmentedControl(
                items = MotionLevel.entries.map { it to it.label },
                selected = motion,
                onSelect = { if (it != motion) prefs.motion = it },
            )
        },
    )
    if (SettingsRow.FONT_SIZE in shown) Box {
        GroupRow(
            title = "字号",
            subtitle = "在系统字号之上缩放",
            value = fontScaleChoices.minBy { abs(it.first - scale) }.second,
            divider = first != SettingsRow.FONT_SIZE,
            onClick = { menu = SettingsRow.FONT_SIZE },
        )
        CloudyMenuSheet(expanded = menu == SettingsRow.FONT_SIZE, onDismissRequest = { menu = null }, title = "字体大小") {
            fontScaleChoices.forEach { (value, label) ->
                CloudyMenuItem(label, CloudyIcons.Check, selected = scale == value, onClick = {
                    menu = null
                    if (scale != value) prefs.fontScale = value
                })
            }
        }
    }
    if (SettingsRow.FONT in shown) Box {
        GroupRow(title = "字体", value = font.ifEmpty { "系统" }, divider = first != SettingsRow.FONT, onClick = { menu = SettingsRow.FONT })
        CloudyMenuSheet(expanded = menu == SettingsRow.FONT, onDismissRequest = { menu = null }, title = "选择字体") {
            CloudyMenuItem("系统字体", CloudyIcons.Check, selected = font.isEmpty(), onClick = {
                menu = null
                if (font.isNotEmpty()) prefs.useSystemFont()
            })
            CloudyMenuItem("从文件导入…", CloudyIcons.Folder, onClick = {
                menu = null
                runCatching { fontPicker.launch(arrayOf("font/*", "application/x-font-ttf", "application/octet-stream")) }
                    .onFailure { onMessage("没有可用的文件选择器") }
            })
        }
    }
    if (SettingsRow.ICON in shown) Column {
        GroupRow(title = "应用图标", value = icon.label, divider = first != SettingsRow.ICON)
        Row(
            Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            AppIcon.entries.forEach { choice ->
                val active = choice == icon
                val art = remember(choice) { androidx.core.content.ContextCompat.getDrawable(context, choice.icon)!!.toBitmap(144, 144).asImageBitmap() }
                Image(
                    art,
                    contentDescription = null,
                    modifier = Modifier
                        .size(48.dp)
                        .semantics {
                            contentDescription = "图标：${choice.label}"
                            selected = active
                        }
                        .clickable(role = Role.RadioButton) {
                            if (!active) runCatching { AppIcon.choose(context, choice) }
                                .onSuccess { icon = choice }
                                .onFailure { onMessage("未能更换图标") }
                        }
                        .border(2.dp, if (active) c.accent else Color.Transparent, RoundedCornerShape(14.dp))
                        .padding(3.dp)
                        .clip(RoundedCornerShape(11.dp)),
                )
            }
        }
        Text(
            "桌面图标可能稍后才更新，部分桌面要重新放一次图标",
            modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 12.dp),
            fontSize = CloudyType.Secondary,
            color = c.inkMuted,
        )
    }
}

/** 主题色 → 自定义: hue, saturation and brightness. */
@Composable
fun CustomAccentSheet(initial: Long, onPick: (Long) -> Unit, onDismiss: () -> Unit) {
    val c = CloudyTheme.colors
    val start = remember { FloatArray(3).also { android.graphics.Color.colorToHSV(initial.toInt(), it) } }
    var hue by rememberSaveable { mutableFloatStateOf(start[0]) }
    var saturation by rememberSaveable { mutableFloatStateOf(start[1]) }
    var value by rememberSaveable { mutableFloatStateOf(start[2]) }
    val picked = Color.hsv(hue.coerceIn(0f, 360f), saturation, value)
    CloudySheet(onDismiss = onDismiss) {
        Column(
            Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(start = 24.dp, end = 24.dp, bottom = 16.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("自定义主题色", fontSize = CloudyType.Section, color = c.inkPrimary, modifier = Modifier.weight(1f))
                Box(Modifier.size(36.dp).clip(CircleShape).background(picked))
            }
            Spacer(Modifier.height(4.dp))
            listOf(
                Triple("色相", hue, 0f..360f),
                Triple("饱和度", saturation, 0f..1f),
                Triple("明度", value, 0f..1f),
            ).forEachIndexed { index, (label, current, range) ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text(label, fontSize = CloudyType.Secondary, color = c.inkSecondary)
                    val number = if (index == 0) "${current.toInt()}°" else "${(current * 100).toInt()}%"
                    Text(number, fontSize = CloudyType.Secondary, color = c.inkSecondary)
                }
                CloudySlider(
                    value = current,
                    gradientColors = when (index) {
                        0 -> (0..6).map { Color.hsv(it * 60f, 1f, 1f) }
                        1 -> listOf(Color.hsv(hue, 0f, value), Color.hsv(hue, 1f, value))
                        else -> listOf(Color.Black, Color.hsv(hue, saturation, 1f))
                    },
                    onValueChange = {
                        when (index) {
                            0 -> hue = it
                            1 -> saturation = it
                            else -> value = it
                        }
                    },
                    valueRange = range,
                    modifier = Modifier.height(48.dp).semantics { contentDescription = label },
                )
            }
            val used = readableCoverAccent(picked, c.isDark)
            Text("主题色预览", fontSize = CloudyType.Secondary, color = used)
            Spacer(Modifier.height(8.dp))
            CloudyPrimaryButton(
                "使用此颜色",
                onClick = {
                    onPick(picked.toArgb().toLong() and 0xFFFFFFFFL)
                    onDismiss()
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
