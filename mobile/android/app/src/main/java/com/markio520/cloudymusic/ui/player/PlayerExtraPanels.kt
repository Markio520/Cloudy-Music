package com.markio520.cloudymusic.ui.player

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.ImeAction
import com.markio520.cloudymusic.ui.components.CloudyTextField
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.markio520.cloudymusic.data.LyricVersion
import com.markio520.cloudymusic.model.LyricColor
import com.markio520.cloudymusic.system.RingtoneKind
import com.markio520.cloudymusic.system.Ringtones
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.withSwitchFeedback
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/** One of 歌手 / 专辑 / 歌曲信息 under the song in ⋯. */
@Composable
internal fun SongChip(icon: ImageVector, label: String, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = modifier
            .heightIn(min = 40.dp)
            .clip(CircleShape)
            .background(c.hoverVeil)
            .clickable(onClick = onClick),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = c.inkPrimary, modifier = Modifier.size(15.dp))
        Spacer(Modifier.width(6.dp))
        Text(label, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.inkPrimary, maxLines = 1)
    }
}

@Composable
internal fun SwitchLine(title: String, checked: Boolean, modifier: Modifier = Modifier, onChange: (Boolean) -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)
            .toggleable(value = checked, role = Role.Switch, onValueChange = withSwitchFeedback(onChange))
            .then(modifier),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(title, fontSize = CloudyType.Body, color = c.inkPrimary, modifier = Modifier.weight(1f))
        CloudySwitch(checked = checked, onCheckedChange = null)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun LyricColorLine(selected: LyricColor, modifier: Modifier = Modifier, onSelect: (LyricColor) -> Unit) {
    val c = CloudyTheme.colors
    FlowRow(modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text("当前行颜色", fontSize = CloudyType.Body, color = c.inkPrimary, modifier = Modifier.align(Alignment.CenterVertically))
        Row {
            LyricColor.entries.forEach { color ->
                Box(
                    Modifier.size(48.dp).clip(CircleShape)
                        .selectable(selected = color == selected, role = Role.RadioButton) { onSelect(color) }
                        .semantics { contentDescription = "歌词颜色：${color.label}" },
                    contentAlignment = Alignment.Center,
                ) {
                    Box(
                        Modifier.size(34.dp)
                            .border(2.dp, if (color == selected) c.accent else Color.Transparent, CircleShape)
                            .padding(4.dp)
                            .clip(CircleShape)
                            .background(Color(color.argb))
                            .border(0.5.dp, c.inkMuted, CircleShape),
                    )
                }
            }
        }
    }
}

@Composable
internal fun LinkLine(title: String, subtitle: String = "", checked: Boolean = false, inCard: Boolean = false, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    Row(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(onClick = onClick)
            .padding(horizontal = if (inCard) 16.dp else 0.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                title, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis,
                color = if (checked) c.accentInk else c.inkPrimary,
            )
            if (subtitle.isNotBlank()) Text(subtitle, style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum"), fontSize = 12.sp, color = c.inkSecondary, maxLines = 2)
        }
        if (checked) {
            Icon(CloudyIcons.Check, contentDescription = "正在使用", tint = c.accent, modifier = Modifier.size(18.dp))
        } else {
            Icon(CloudyIcons.ChevronRight, contentDescription = null, tint = c.inkMuted, modifier = Modifier.size(16.dp))
        }
    }
}

/** 设为铃声: asks for 「修改系统设置」 first, then offers 来电 / 闹钟. */
@Composable
internal fun RingtonePanelContent(onBack: () -> Unit, onSet: (RingtoneKind) -> Unit) {
    val context = LocalContext.current
    val c = CloudyTheme.colors
    var allowed by remember { mutableStateOf(Ringtones.canWrite(context)) }
    var refused by remember { mutableStateOf(false) }
    // The user grants it on a system page: look again on the way back.
    LifecycleResumeEffect(context) {
        allowed = Ringtones.canWrite(context)
        onPauseOrDispose {}
    }
    SubPanelHeader("设为铃声", onBack = onBack)
    if (allowed) {
        Text("整首歌会复制一份到系统的铃声文件夹，再设为默认铃声。", fontSize = 12.5.sp, color = c.inkSecondary)
        RingtoneKind.entries.forEach { kind -> LinkLine("设为${kind.label}") { onSet(kind) } }
    } else {
        Text("需要先在系统页面里允许 Cloudy「修改系统设置」，回来后即可设置。", fontSize = 12.5.sp, color = c.inkSecondary)
        TextButton(onClick = {
            refused = runCatching { context.startActivity(Ringtones.permissionIntent(context)) }.isFailure
        }) { Text("去授权", color = c.accentInk) }
        if (refused) Text("打不开授权页，请到系统设置的应用权限里开启。", fontSize = 12.5.sp, color = c.accentInk)
    }
}

/** 换一个版本: what the file and the enabled sources have, searchable by hand. */
@Composable
internal fun LyricVersionsPanelContent(
    defaultQuery: String,
    load: suspend (String) -> List<LyricVersion>,
    loadPicked: suspend () -> String,
    onPick: (String) -> Unit,
    onChooseFile: () -> Unit,
    onBack: () -> Unit,
) {
    val c = CloudyTheme.colors
    var query by remember(defaultQuery) { mutableStateOf(defaultQuery) }
    var asked by remember(defaultQuery) { mutableStateOf(defaultQuery to 0) }
    var found by remember(defaultQuery) { mutableStateOf<List<LyricVersion>?>(null) }
    var picked by remember(defaultQuery) { mutableStateOf("") }
    var preview by remember(asked) { mutableStateOf<LyricVersion?>(null) }
    val focus = androidx.compose.ui.platform.LocalFocusManager.current
    fun search() {
        focus.clearFocus()
        asked = query.trim() to asked.second + 1
    }
    LaunchedEffect(asked) {
        found = null
        picked = loadPicked()
        found = load(asked.first)
    }
    SubPanelHeader("换一个歌词版本", onBack = onBack)
    Row(verticalAlignment = Alignment.CenterVertically) {
        CloudyTextField(
            value = query,
            onValueChange = { query = it },
            placeholder = "歌名或歌手",
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { search() }),
            modifier = Modifier.weight(1f),
        )
        TextButton(onClick = ::search, modifier = Modifier.heightIn(min = 48.dp)) {
            Text("搜索", color = c.accentInk)
        }
    }
    val versions = found
    when {
        versions == null -> Text("正在查找…", fontSize = 13.sp, color = c.inkSecondary)
        versions.isEmpty() -> Text(
            "没有找到歌词。在线版本来自已启用的音源，没有音源时只能用文件里的歌词。",
            fontSize = 13.sp, color = c.inkSecondary,
        )
        else -> Column {
            versions.forEach { version ->
                val tags = listOfNotNull("逐字".takeIf { version.byWord }, "翻译".takeIf { version.translated })
                val open = preview == version
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.weight(1f)) {
                        LinkLine(
                            title = version.title,
                            subtitle = (listOf(version.detail) + tags).filter { it.isNotBlank() }.joinToString(" · "),
                            checked = picked == version.text,
                        ) {
                            picked = version.text
                            onPick(version.text)
                        }
                    }
                    TextButton(
                        onClick = { preview = if (open) null else version },
                        modifier = Modifier.heightIn(min = 48.dp).semantics {
                            contentDescription = if (open) "收起${version.title}歌词" else "预览${version.title}歌词"
                        },
                    ) {
                        Text(if (open) "收起" else "预览", color = c.accentInk)
                    }
                }
                if (open) {
                    Text(
                        version.preview,
                        modifier = Modifier.fillMaxWidth().heightIn(max = 220.dp)
                            .verticalScroll(rememberScrollState()).padding(vertical = 8.dp),
                        color = c.inkPrimary, fontSize = 14.sp, lineHeight = 23.sp,
                    )
                }
            }
        }
    }
    if (picked.isNotBlank()) {
        LinkLine("恢复默认歌词") {
            picked = ""
            onPick("")
        }
    }
    LinkLine("从手机里选歌词文件", onClick = onChooseFile)
}
