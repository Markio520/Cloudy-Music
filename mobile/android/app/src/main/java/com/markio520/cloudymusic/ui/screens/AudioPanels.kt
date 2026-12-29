package com.markio520.cloudymusic.ui.screens

import kotlin.math.roundToInt
import com.markio520.cloudymusic.ui.rememberLoaded
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.components.CloudySwitch
import com.markio520.cloudymusic.ui.components.CloudySlider
import com.markio520.cloudymusic.playback.withEffectValue
import com.markio520.cloudymusic.playback.effectValue
import com.markio520.cloudymusic.playback.AudioEffectState
import com.markio520.cloudymusic.playback.AudioEffectPreset
import com.markio520.cloudymusic.playback.AudioEffectManager
import androidx.compose.ui.unit.sp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.material3.Text
import androidx.compose.material3.MaterialTheme
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.clickable
import androidx.compose.foundation.background
import androidx.compose.runtime.*
import androidx.compose.ui.platform.LocalContext
import com.markio520.cloudymusic.CloudyApp
import com.markio520.cloudymusic.data.audio.*
import com.markio520.cloudymusic.model.TrackItem
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@Composable
fun ProAudioPanel(onDismiss: () -> Unit) {
    val context = LocalContext.current
    val app = context.applicationContext as CloudyApp
    val scope = rememberCoroutineScope()
    val writes = remember { Dispatchers.IO.limitedParallelism(1) }
    val playback = app.playback
    val audio = app.proAudio
    val device by audio.activeDeviceType.collectAsState()
    val profiles by audio.deviceProfiles.collectAsState()
    val config by audio.playbackConfig.collectAsState()
    val player by playback.state.collectAsState()
    val track = player.currentTrack
    var selected by remember(device) { mutableStateOf(device) }
    val verified by rememberLoaded<VerifiedAudioInfo?>(null, app, track) {
        if (track == null) return@rememberLoaded null
        withContext(Dispatchers.IO) {
            RealAudioProbe.probeUri(app, track.uri, app.repository.getAudioQualityPreference())
        }
    }
    val stream by playback.streamInfo.collectAsState()
    val info = if (verified?.isActualStreamVerified == true) verified
        else stream?.takeIf { it.first == track?.identityKey }?.second?.copy(userPreference = verified?.userPreference) ?: verified
    // The device in use is edited live; another one only in its stored profile.
    val editor = remember(selected, device) {
        if (selected == device) playback.audioEffects else AudioEffectManager(
            getState = { key, default -> audio.getDeviceProfile(selected).effectValue(key, default) },
            putState = { key, value -> scope.launch(writes) { audio.editDeviceProfile(selected) { it.withEffectValue(key, value) } } },
            layout = playback.audioEffects.state.value,
        )
    }
    val effects by editor.state.collectAsState()
    LaunchedEffect(Unit) { playback.audioEffects.retryIfRefused() }
    fun rewrite(change: () -> Unit) {
        scope.launch {
            withContext(writes) { change() }
            editor.reload()
        }
    }
    ProAudioControlSheet(
        activeDeviceType = device,
        selectedDeviceProfile = profiles[selected] ?: DeviceAudioProfile.defaultFor(selected),
        playbackConfig = config,
        verifiedAudioInfo = info,
        onDismiss = onDismiss,
        onSelectDeviceProfile = { selected = it },
        onUpdateDeviceProfile = { scope.launch(writes) { audio.updateDeviceProfile(it) } },
        onDisableDeviceEffects = { rewrite { audio.disableProfileEffects(it) } },
        onResetDeviceProfile = { rewrite { audio.resetProfileToDefault(it) } },
        onUpdatePlaybackConfig = { scope.launch(writes) { audio.updatePlaybackConfig(it) } },
        equalizer = {
            EqualizerContent(
                state = effects,
                onToggleEnabled = editor::setEnabled,
                onSelectPreset = editor::selectPreset,
                onSetBand = editor::setBandLevel,
                onSetBassBoost = editor::setBassBoostStrength,
                onSetBalance = editor::setChannelBalance,
            )
        },
    )
}

@Composable
fun SmartDuplicates(tracks: List<TrackItem>, onBack: () -> Unit, onPreview: (TrackItem) -> Unit, onRemove: (List<TrackItem>) -> Unit) {
    val groups by rememberLoaded<List<SmartDuplicateGroup>>(emptyList(), tracks) {
        withContext(Dispatchers.Default) { SmartDuplicateAnalyzer.analyze(tracks) }
    }
    SmartDuplicateManagerScreen(groups, onBack, { _, _, removed -> onRemove(removed) }, onRemove, onPreview)
}

@Composable
internal fun EqualizerContent(
    state: AudioEffectState,
    onToggleEnabled: (Boolean) -> Unit,
    onSelectPreset: (AudioEffectPreset) -> Unit,
    onSetBand: (Int, Int) -> Unit,
    onSetBassBoost: (Int) -> Unit,
    onSetBalance: (Float) -> Unit,
) {
    val c = CloudyTheme.colors
    // CloudySlider already dims its own track and thumb.
    val controlsAlpha = if (state.enabled) 1f else 0.45f
    val labelColor = c.inkPrimary.copy(alpha = c.inkPrimary.alpha * controlsAlpha)
    val secondary = c.inkSecondary.copy(alpha = c.inkSecondary.alpha * controlsAlpha)
    val valueColor = c.inkMuted.copy(alpha = c.inkMuted.alpha * controlsAlpha)
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text("均衡器", style = MaterialTheme.typography.titleMedium, color = c.inkPrimary)
            if (!state.enabled) Text("已关闭", fontSize = 12.sp, color = c.inkSecondary)
            CloudySwitch(checked = state.enabled, onCheckedChange = onToggleEnabled)
        }

        if (state.supported) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .alpha(controlsAlpha)
                    .horizontalScroll(rememberScrollState(), enabled = state.enabled),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                AudioEffectPreset.entries.filter { it != AudioEffectPreset.CUSTOM }.forEach { preset ->
                    val active = state.preset == preset
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(if (active) c.accent else c.hoverVeil)
                            .clickable(enabled = state.enabled) { onSelectPreset(preset) }
                            .padding(horizontal = 12.dp, vertical = 6.dp),
                    ) {
                        Text(preset.label, fontSize = 12.sp, color = if (active) c.accentOnSolid else c.inkPrimary)
                    }
                }
            }

            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                state.bands.forEach { band ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(band.freqLabel, fontSize = 11.5.sp, color = secondary, modifier = Modifier.width(56.dp))
                        CloudySlider(
                            value = band.levelMb.toFloat(),
                            onValueChange = { onSetBand(band.index, it.roundToInt()) },
                            valueRange = band.minLevelMb.toFloat()..band.maxLevelMb.toFloat(),
                            enabled = state.enabled,
                            modifier = Modifier.weight(1f).padding(horizontal = 10.dp),
                        )
                        Text(
                            text = "${band.levelMb / 100}dB",
                            fontSize = 11.sp,
                            color = valueColor,
                            modifier = Modifier.width(42.dp),
                        )
                    }
                }
            }
        } else {
            // Without a session nothing is known yet about what this phone offers.
            Text(state.unsupportedReason ?: "开始播放后可调节频段", fontSize = 12.sp, color = c.inkMuted)
        }

        if (state.bassBoostSupported) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("低音增强", fontSize = 13.sp, color = labelColor, modifier = Modifier.width(68.dp))
                CloudySlider(
                    value = state.bassBoostStrength.toFloat(),
                    onValueChange = { onSetBassBoost(it.roundToInt()) },
                    valueRange = 0f..1000f,
                    enabled = state.enabled,
                    modifier = Modifier.weight(1f).padding(horizontal = 10.dp),
                )
                Text("${state.bassBoostStrength / 10}%", fontSize = 11.5.sp, color = valueColor, modifier = Modifier.width(40.dp))
            }
        }

        if (state.balanceSupported) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text("声道平衡", fontSize = 13.sp, color = labelColor, modifier = Modifier.width(68.dp))
                CloudySlider(
                    value = state.channelBalance,
                    onValueChange = onSetBalance,
                    valueRange = -1f..1f,
                    enabled = state.enabled,
                    modifier = Modifier.weight(1f).padding(horizontal = 10.dp),
                )
                val label = when {
                    state.channelBalance < -0.05f -> "左"
                    state.channelBalance > 0.05f -> "右"
                    else -> "中"
                }
                Text(label, fontSize = 11.5.sp, color = valueColor, modifier = Modifier.width(30.dp))
            }
        }
    }
}
