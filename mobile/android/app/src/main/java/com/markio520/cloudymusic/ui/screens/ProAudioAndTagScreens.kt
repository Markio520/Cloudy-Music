package com.markio520.cloudymusic.ui.screens

import androidx.compose.foundation.layout.heightIn
import com.markio520.cloudymusic.ui.theme.CloudyType
import com.markio520.cloudymusic.ui.components.CloudyMenuItem
import com.markio520.cloudymusic.ui.components.CloudyMenuSheet
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.SheetCard
import androidx.compose.material3.RadioButtonDefaults
import androidx.compose.material3.RadioButton
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.AnnotatedString
import com.markio520.cloudymusic.ui.components.ArtistLine
import com.markio520.cloudymusic.ui.components.SongTitleLine
import com.markio520.cloudymusic.ui.components.BadgePlacement
import com.markio520.cloudymusic.ui.components.CloudySheet
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.ui.components.CloudyIcons
import com.markio520.cloudymusic.ui.components.GroupCard
import com.markio520.cloudymusic.ui.components.GroupRow
import com.markio520.cloudymusic.ui.components.GroupSwitchRow
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.markio520.cloudymusic.data.audio.AdvancedPlaybackConfig
import com.markio520.cloudymusic.data.audio.AudioOutputDeviceType
import com.markio520.cloudymusic.data.audio.DeviceAudioProfile
import com.markio520.cloudymusic.data.audio.DuplicateCategory
import com.markio520.cloudymusic.data.audio.RealAudioProbe
import com.markio520.cloudymusic.data.audio.ReplayGainMode
import com.markio520.cloudymusic.data.audio.SmartDuplicateAnalyzer
import com.markio520.cloudymusic.data.audio.SmartDuplicateGroup
import com.markio520.cloudymusic.data.audio.VerifiedAudioInfo
import com.markio520.cloudymusic.model.TrackItem
import com.markio520.cloudymusic.ui.components.PlainIconButton
import com.markio520.cloudymusic.ui.components.PageTitle
import com.markio520.cloudymusic.ui.components.PageTopBar
import com.markio520.cloudymusic.ui.components.CloudyDialog
import com.markio520.cloudymusic.ui.components.CloudyPrimaryButton
import com.markio520.cloudymusic.ui.components.CloudySecondaryButton
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.withTapFeedback
import com.markio520.cloudymusic.ui.components.CloudyTextField
import com.markio520.cloudymusic.ui.components.CoverArt
import com.markio520.cloudymusic.ui.components.DesktopSegmentedControl
import com.markio520.cloudymusic.ui.components.GlassCard
import com.markio520.cloudymusic.ui.components.QualityBadge
import com.markio520.cloudymusic.ui.components.TopMistWash
import com.markio520.cloudymusic.ui.components.formatDuration
import com.markio520.cloudymusic.ui.components.sideInsets
import com.markio520.cloudymusic.ui.theme.CloudyCorners
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import java.util.Locale
import kotlin.math.roundToInt

// =============================================================================
// H02 / H03: ProAudioControlSheet
// =============================================================================

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProAudioControlSheet(
    activeDeviceType: AudioOutputDeviceType,
    selectedDeviceProfile: DeviceAudioProfile,
    playbackConfig: AdvancedPlaybackConfig,
    verifiedAudioInfo: VerifiedAudioInfo? = null,
    onDismiss: () -> Unit,
    onSelectDeviceProfile: (AudioOutputDeviceType) -> Unit,
    onUpdateDeviceProfile: (DeviceAudioProfile) -> Unit,
    onDisableDeviceEffects: (AudioOutputDeviceType) -> Unit,
    onResetDeviceProfile: (AudioOutputDeviceType) -> Unit,
    onUpdatePlaybackConfig: (AdvancedPlaybackConfig) -> Unit,
    equalizer: @Composable () -> Unit = {},
) {
    val c = CloudyTheme.colors
    var tab by rememberSaveable { mutableStateOf(AudioTab.EQUALIZER) }
    val profile = selectedDeviceProfile

    CloudySheet(onDismiss = onDismiss) {
        // Title, device and tabs stay put; only the page of the chosen tab scrolls.
        Column(
            Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            // With large type the tabs take their own line, so none is squeezed.
            val stacked = LocalDensity.current.fontScale > 1.15f
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text("音效", style = MaterialTheme.typography.titleLarge, color = c.inkPrimary)
                if (stacked) Spacer(Modifier.weight(1f))
                else AudioTabs(tab, { tab = it }, Modifier.weight(1f).padding(start = 43.dp))
                PlainIconButton(CloudyIcons.Close, "关闭", onDismiss, iconSize = 20.dp)
            }
            if (stacked) AudioTabs(tab, { tab = it }, Modifier.fillMaxWidth())
            if (verifiedAudioInfo != null) {
                Text(
                    text = listOf(RealAudioProbe.formatStreamVsPreferenceLabel(verifiedAudioInfo), verifiedAudioInfo.summaryNote)
                        .filter { it.isNotBlank() }.joinToString("\n"),
                    style = MaterialTheme.typography.bodyMedium,
                    color = if (verifiedAudioInfo.extensionMismatch) c.warn else c.inkSecondary,
                )
            }
            DesktopSegmentedControl(
                items = AudioOutputDeviceType.entries.map { it to it.label },
                selected = profile.deviceType,
                onSelect = onSelectDeviceProfile,
                modifier = Modifier.fillMaxWidth(),
                fill = true,
            )
            if (profile.deviceType != activeDeviceType) {
                Text("当前输出：${activeDeviceType.label}", style = MaterialTheme.typography.bodySmall, color = c.inkSecondary)
            }
        }
        Column(
            Modifier
                .weight(1f, fill = false)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 18.dp)
                .padding(top = 4.dp, bottom = 16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            when (tab) {
                AudioTab.EQUALIZER -> equalizer()
                AudioTab.LOUDNESS -> {
                    GroupCard(horizontalMargin = 0.dp) {
                        ChoiceRow("响度平衡") {
                            DesktopSegmentedControl(
                                items = ReplayGainMode.entries.map { it to it.label.removeSuffix("响度") },
                                selected = profile.replayGainMode,
                                onSelect = { onUpdateDeviceProfile(profile.copy(replayGainMode = it)) },
                            )
                        }
                        GroupSwitchRow(
                            "防削波限幅保护", profile.preventClipping,
                            { onUpdateDeviceProfile(profile.copy(preventClipping = it)) }, divider = true,
                        )
                        SliderRow("前置增益", String.format(Locale.US, "%+.1f dB", profile.preampDb), divider = true) { modifier ->
                            CloudySlider(
                                value = profile.preampDb,
                                onValueChange = { onUpdateDeviceProfile(profile.copy(preampDb = (it * 2f).roundToInt() / 2f)) },
                                valueRange = -12f..12f,
                                modifier = modifier,
                            )
                        }
                    }
                    Text("响度平衡仅本地文件生效", Modifier.padding(horizontal = 16.dp), style = MaterialTheme.typography.bodySmall, color = c.inkSecondary)
                    GroupCard(horizontalMargin = 0.dp) {
                        GroupRow("一键关闭音效", chevron = false, onClick = { onDisableDeviceEffects(profile.deviceType) })
                        GroupRow("恢复默认", chevron = false, divider = true, onClick = { onResetDeviceProfile(profile.deviceType) })
                    }
                }
                AudioTab.PLAYBACK -> {
                    val crossfadeSec = playbackConfig.crossfadeDurationMs / 1000f
                    GroupCard(horizontalMargin = 0.dp) {
                        SliderRow(
                            "交叉渐变时长",
                            if (playbackConfig.crossfadeDurationMs == 0) "关闭" else "${crossfadeSec.roundToInt()} 秒",
                        ) { modifier ->
                            CloudySlider(
                                value = crossfadeSec,
                                onValueChange = { sec ->
                                    val ms = (sec.roundToInt() * 1000).coerceIn(0, AdvancedPlaybackConfig.MAX_CROSSFADE_MS)
                                    onUpdatePlaybackConfig(playbackConfig.copy(crossfadeDurationMs = ms))
                                },
                                valueRange = 0f..12f,
                                steps = 11,
                                modifier = modifier,
                            )
                        }
                        GroupSwitchRow(
                            "连续专辑无缝衔接", playbackConfig.albumGaplessEnabled,
                            { onUpdatePlaybackConfig(playbackConfig.copy(albumGaplessEnabled = it)) }, divider = true,
                        )
                        GroupSwitchRow(
                            "长音频进度记忆", playbackConfig.longAudioResumeEnabled,
                            { onUpdatePlaybackConfig(playbackConfig.copy(longAudioResumeEnabled = it)) }, divider = true,
                        )
                    }
                    Text("交叉渐变仅本地文件生效", Modifier.padding(horizontal = 16.dp), style = MaterialTheme.typography.bodySmall, color = c.inkSecondary)
                }
            }
        }
    }
}

private enum class AudioTab(val label: String) { EQUALIZER("均衡器"), LOUDNESS("响度"), PLAYBACK("播放") }

/** The pages of the sound sheet as text labels, the chosen one underlined (same style as the search range). */
@Composable
private fun AudioTabs(selected: AudioTab, onSelect: (AudioTab) -> Unit, modifier: Modifier) {
    val c = CloudyTheme.colors
    Row(modifier.selectableGroup()) {
        AudioTab.entries.forEach { tab ->
            val active = tab == selected
            Column(
                Modifier.weight(1f, fill = false).width(64.dp).heightIn(min = 48.dp)
                    .selectable(selected = active, role = Role.Tab, onClick = { onSelect(tab) }),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                // Balances the underline, so the label stays level with the title.
                Spacer(Modifier.height(8.dp))
                Text(
                    tab.label,
                    fontSize = CloudyType.Action,
                    fontWeight = if (active) FontWeight.Bold else FontWeight.Normal,
                    color = if (active) c.inkPrimary else c.inkMuted,
                    maxLines = 1,
                )
                Box(
                    Modifier.padding(top = 3.dp, bottom = 2.dp).size(width = 18.dp, height = 3.dp)
                        .clip(RoundedCornerShape(2.dp))
                        .background(if (active) c.accent else Color.Transparent),
                )
            }
        }
    }
}

/** Label, slider and value on one line; large text moves the slider below. */
@Composable
private fun SliderRow(label: String, value: String, divider: Boolean = false, slider: @Composable (Modifier) -> Unit) {
    val c = CloudyTheme.colors
    val stacked = LocalDensity.current.fontScale > 1.15f
    if (divider) HorizontalDivider(Modifier.padding(start = 16.dp), thickness = 0.5.dp, color = c.hairline)
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Text(label, if (stacked) Modifier.weight(1f) else Modifier, fontSize = CloudyType.Body, color = c.inkPrimary)
            if (!stacked) slider(Modifier.weight(1f))
            Text(value, style = MaterialTheme.typography.labelMedium, color = c.inkSecondary)
        }
        if (stacked) slider(Modifier.fillMaxWidth())
    }
}

// =============================================================================
// H05: SmartDuplicateManagerScreen
// =============================================================================

@Composable
fun SmartDuplicateManagerScreen(
    groups: List<SmartDuplicateGroup>,
    onBack: () -> Unit,
    onKeepTrackAndRemoveOthers: (
        group: SmartDuplicateGroup,
        keepTrack: TrackItem,
        removeTracks: List<TrackItem>,
    ) -> Unit,
    onRemoveCopies: (List<TrackItem>) -> Unit,
    onPreview: (TrackItem) -> Unit,
) {
    val c = CloudyTheme.colors
    var selectedCategory by remember { mutableStateOf<DuplicateCategory?>(null) }
    val selectedKeepMap = remember { mutableStateMapOf<String, String>() }
    var pendingConfirm by remember { mutableStateOf<Triple<SmartDuplicateGroup, TrackItem, List<TrackItem>>?>(null) }

    val copies = remember(groups) { SmartDuplicateAnalyzer.redundantCopies(groups) }
    var confirmCopies by remember { mutableStateOf(false) }
    var choosingCategory by remember { mutableStateOf(false) }
    val filteredGroups = remember(groups, selectedCategory) {
        if (selectedCategory == null) groups else groups.filter { it.category == selectedCategory }
    }
    val categoryCounts = remember(groups) {
        groups.groupingBy { it.category }.eachCount()
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(c.background),
    ) {
        TopMistWash()

        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding().sideInsets()
                .navigationBarsPadding(),
        ) {
            PageTopBar(onBack)
            PageTitle("查重整理", subtitle = "发现 ${groups.size} 组")

            // One row for the category; the menu lists all of them with their counts.
            if (groups.isNotEmpty()) SheetCard(
                listOf({
                    val name = selectedCategory?.label ?: "全部"
                    val count = selectedCategory?.let { categoryCounts[it] ?: 0 } ?: groups.size
                    GroupRow("分类", value = "$name（$count）", onClick = { choosingCategory = true })
                }),
                Modifier.padding(horizontal = 20.dp, vertical = 8.dp),
            )
            CloudyMenuSheet(expanded = choosingCategory, onDismissRequest = { choosingCategory = false }, title = "分类") {
                (listOf<DuplicateCategory?>(null) + DuplicateCategory.entries).forEach { cat ->
                    val count = cat?.let { categoryCounts[it] ?: 0 } ?: groups.size
                    CloudyMenuItem("${cat?.label ?: "全部"}（$count）", icon = null, selected = selectedCategory == cat, checkable = true, onClick = {
                        selectedCategory = cat
                        choosingCategory = false
                    })
                }
            }

            if (filteredGroups.isEmpty()) {
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .padding(32.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Icon(
                            imageVector = CloudyIcons.Library,
                            contentDescription = null,
                            tint = c.inkMuted,
                            modifier = Modifier.size(44.dp),
                        )
                        Spacer(Modifier.height(10.dp))
                        Text(
                            text = if (groups.isEmpty()) "未发现重复曲目" else "该分类下暂无重复曲目",
                            style = MaterialTheme.typography.titleMedium,
                            color = c.inkSecondary,
                        )
                    }
                }
            } else {
                LazyColumn(
                    modifier = Modifier.weight(1f),
                    contentPadding = PaddingValues(horizontal = 20.dp, vertical = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    if (copies.isNotEmpty() && selectedCategory in setOf(null, DuplicateCategory.EXACT_FILE)) item(key = "copies") {
                        CloudyPrimaryButton(
                            label = "完全相同的全部按推荐处理（移出 ${copies.size} 项）",
                            onClick = { confirmCopies = true },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    items(filteredGroups, key = { it.id }) { group ->
                        val suggestedKeep = remember(group) {
                            SmartDuplicateAnalyzer.suggestBestTrackToKeep(group) ?: group.tracks.first()
                        }
                        val chosenKeepId = selectedKeepMap[group.id] ?: suggestedKeep.identityKey
                        val chosenKeep = group.tracks.firstOrNull { it.identityKey == chosenKeepId } ?: suggestedKeep

                        DuplicateGroupCard(
                            group = group,
                            suggestedKeepKey = suggestedKeep.identityKey,
                            selectedKeepKey = chosenKeep.identityKey,
                            onSelectKeep = { key -> selectedKeepMap[group.id] = key },
                            onPreview = onPreview,
                            onRequestKeepAndRemove = {
                                val toRemove = group.tracks.filterNot { it.identityKey == chosenKeep.identityKey }
                                if (toRemove.isNotEmpty()) {
                                    pendingConfirm = Triple(group, chosenKeep, toRemove)
                                }
                            },
                        )
                    }
                }
            }
        }
    }

    if (confirmCopies) {
        CloudyDialog(
            title = "移出 ${copies.size} 项重复？",
            subtitle = "每组保留推荐的一项，手机里的文件不会被删除。",
            onDismissRequest = { confirmCopies = false },
            confirmLabel = "移出",
            isDanger = true,
            onConfirm = {
                confirmCopies = false
                onRemoveCopies(copies)
            },
        ) {}
    }

    // Manual confirmation dialog before removing redundant entries from library list
    pendingConfirm?.let { (group, keepTrack, removeTracks) ->
        CloudyDialog(
            title = "保留所选曲目？",
            subtitle = "手机里的文件不会被删除。",
            onDismissRequest = { pendingConfirm = null },
            confirmLabel = "确认保留并移出其余",
            isDanger = true,
            onConfirm = {
                pendingConfirm = null
                onKeepTrackAndRemoveOthers(group, keepTrack, removeTracks)
            },
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = "将移出以下 ${removeTracks.size} 项：",
                    style = MaterialTheme.typography.labelMedium,
                    color = c.inkSecondary,
                )
                removeTracks.take(4).forEach { item ->
                    Text(
                        text = "• ${item.title} - ${item.artist} (${formatTrackTechMeta(item)})",
                        style = MaterialTheme.typography.bodyMedium,
                        color = c.inkPrimary,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                if (removeTracks.size > 4) {
                    Text(
                        text = "… 等共 ${removeTracks.size} 项",
                        style = MaterialTheme.typography.labelMedium,
                        color = c.inkMuted,
                    )
                }
            }
        }
    }
}

@Composable
private fun DuplicateGroupCard(
    group: SmartDuplicateGroup,
    suggestedKeepKey: String,
    selectedKeepKey: String,
    onSelectKeep: (String) -> Unit,
    onPreview: (TrackItem) -> Unit,
    onRequestKeepAndRemove: () -> Unit,
) {
    val c = CloudyTheme.colors
    Column(Modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(group.category.label, fontSize = CloudyType.Secondary, fontWeight = FontWeight.SemiBold, color = c.inkSecondary)
            Text("${group.tracks.size} 项", fontSize = CloudyType.Secondary, color = c.inkSecondary)
        }
        Text(
            text = group.reason,
            fontSize = CloudyType.Small,
            color = c.inkMuted,
            modifier = Modifier.padding(start = 14.dp, end = 14.dp, top = 2.dp, bottom = 6.dp),
        )
        SheetCard(
            group.tracks.map { track ->
                @Composable {
                val isSelected = track.identityKey == selectedKeepKey
                val isSuggested = track.identityKey == suggestedKeepKey
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .semantics { selected = isSelected }
                        .clickable(role = Role.RadioButton) { onSelectKeep(track.identityKey) }
                        .padding(horizontal = 12.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(
                        selected = isSelected,
                        onClick = null,
                        colors = RadioButtonDefaults.colors(selectedColor = c.accent, unselectedColor = c.inkMuted),
                    )
                    Spacer(Modifier.width(9.dp))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(10.dp))
                            .clickable(onClickLabel = "试听", role = androidx.compose.ui.semantics.Role.Button) { onPreview(track) },
                        contentAlignment = Alignment.Center,
                    ) {
                        CoverArt(
                            coverUri = track.coverUri,
                            size = 40.dp,
                            cornerRadius = 10.dp,
                            seed = track.title + track.artist,
                        )
                        Box(Modifier.size(20.dp).clip(CircleShape).background(Color.Black.copy(alpha = 0.45f)), contentAlignment = Alignment.Center) {
                            Icon(CloudyIcons.Play, contentDescription = "试听「${track.title}」", tint = Color.White, modifier = Modifier.size(11.dp))
                        }
                    }
                    Spacer(Modifier.width(10.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        val titleStyle = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.SemiBold, color = c.inkPrimary)
                        BadgePlacement(track.title, titleStyle, track.qualityBadge) { titleBadge, artistBadge ->
                            SongTitleLine(AnnotatedString(track.title), titleStyle, titleBadge)
                            Spacer(Modifier.height(2.dp))
                            val suggested: @Composable () -> Unit = {
                                Text(
                                    text = "推荐保留",
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = c.emerald,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(4.dp))
                                        .background(c.emerald.copy(alpha = 0.14f))
                                        .padding(horizontal = 5.dp, vertical = 1.dp),
                                )
                            }
                            ArtistLine(artistBadge) { modifier ->
                                Text(
                                    // A badge moved down here takes the album's place.
                                    text = "${track.artist}${if (artistBadge == null && track.album.isNotBlank()) " · ${track.album}" else ""}",
                                    modifier = modifier,
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = c.inkSecondary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (isSuggested && artistBadge == null) {
                                    Spacer(Modifier.width(6.dp))
                                    suggested()
                                }
                            }
                            if (isSuggested && artistBadge != null) suggested()
                        }
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = formatTrackTechMeta(track),
                            style = MaterialTheme.typography.labelMedium,
                            color = c.inkMuted,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                }
            } + @Composable {
                Box(
                    Modifier.fillMaxWidth().heightIn(min = 52.dp).clickable(role = Role.Button, onClick = onRequestKeepAndRemove),
                    contentAlignment = Alignment.Center,
                ) {
                    Text("保留所选，移出其余", fontSize = CloudyType.Action, fontWeight = FontWeight.SemiBold, color = c.accentInk)
                }
            },
        )
    }
}

// =============================================================================
// Private Helpers
// =============================================================================

@Composable
private fun LabeledField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
) {
    val c = CloudyTheme.colors
    Text(
        text = label,
        style = MaterialTheme.typography.labelMedium,
        color = c.inkSecondary,
    )
    Spacer(Modifier.height(5.dp))
    CloudyTextField(
        value = value,
        onValueChange = onValueChange,
        placeholder = placeholder,
    )
}


private fun deviceIcon(type: AudioOutputDeviceType): ImageVector = when (type) {
    AudioOutputDeviceType.SPEAKER -> CloudyIcons.Speaker
    AudioOutputDeviceType.WIRED_HEADSET -> CloudyIcons.Headphones
    AudioOutputDeviceType.BLUETOOTH -> CloudyIcons.Bluetooth
}

private fun formatTrackTechMeta(track: TrackItem): String = buildString {
    val sourceLabel = when {
        track.sourceId != "local" && track.sourceId.isNotBlank() -> track.sourceId
        track.identityKey.startsWith("local:ms:") -> "本机扫描"
        track.identityKey.startsWith("local:saf:") -> "手动导入"
        else -> "本地"
    }
    append(sourceLabel)
    if (track.format.isNotBlank()) append(" · ${track.format.uppercase(Locale.ROOT)}")
    if (track.sampleRateHz > 0) append(" · ${track.sampleRateHz / 1000}kHz")
    if (track.bitrateKbps > 0) append(" · ${track.bitrateKbps}kbps")
    if (track.durationMs > 0L) append(" · ${formatDuration(track.durationMs)}")
}
